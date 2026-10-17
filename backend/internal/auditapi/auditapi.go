// Package auditapi menyajikan jejak audit (docs/PLAN.md §8.2): timeline per
// org untuk panitia, seluruh log untuk admin, dan verifikasi rantai MAC.
package auditapi

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// ChainValid adalah gauge audit_chain_valid (1 utuh, 0 rusak), diperbarui saat verify.
var ChainValid = prometheus.NewGauge(prometheus.GaugeOpts{
	Name: "audit_chain_valid",
	Help: "1 bila rantai MAC audit_log utuh pada verifikasi terakhir, 0 bila rusak.",
})

// Collectors mengembalikan metrik paket auditapi (didaftarkan cmd/api).
func Collectors() []prometheus.Collector { return []prometheus.Collector{ChainValid} }

// Register mendaftarkan rute audit.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &handler{d: d}
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/audit", httpx.OrgRole(httpx.RoleKetua), h.orgAudit)
	r.Handle(http.MethodGet, "/admin/audit", httpx.Admin, h.adminAudit)
	r.Handle(http.MethodGet, "/admin/audit/verify", httpx.Admin, h.verify)
}

type handler struct{ d deps.Deps }

func (h *handler) log() *slog.Logger {
	if h.d.Log == nil {
		return slog.Default()
	}
	return h.d.Log
}

// Item adalah satu baris audit untuk API.
type Item struct {
	Seq           int64           `json:"seq"`
	TS            time.Time       `json:"ts"`
	ActorType     string          `json:"actor_type"`
	ActorID       *string         `json:"actor_id"`
	SourceSystem  string          `json:"source_system"`
	Action        string          `json:"action"`
	EntityType    *string         `json:"entity_type"`
	EntityID      *string         `json:"entity_id"`
	SubjectUserID *string         `json:"subject_user_id"`
	OrgID         *string         `json:"org_id"`
	EventID       *string         `json:"event_id"`
	RequestID     *string         `json:"request_id"`
	CorrelationID *string         `json:"correlation_id"`
	IPTrunc       *string         `json:"ip_trunc,omitempty"`
	Details       json.RawMessage `json:"details"`
}

// Filter adalah filter query audit.
type Filter struct {
	OrgID, EventID, SubjectUserID string // UUID atau kosong
	EntityType, EntityID, Action  string
	SourceSystem                  string
	BeforeSeq                     int64
	Limit                         int
	IncludeIP                     bool
}

const maxLimit = 200

// ParseFilter membaca query string. ok=false bila ada UUID tidak valid.
func ParseFilter(r *http.Request) (Filter, bool) {
	q := r.URL.Query()
	f := Filter{
		EventID: strings.TrimSpace(q.Get("event_id")), SubjectUserID: strings.TrimSpace(q.Get("subject_user_id")),
		OrgID:      strings.TrimSpace(q.Get("org_id")),
		EntityType: strings.TrimSpace(q.Get("entity_type")), EntityID: strings.TrimSpace(q.Get("entity_id")),
		Action: strings.TrimSpace(q.Get("action")), SourceSystem: strings.TrimSpace(q.Get("source_system")),
		Limit: 50,
	}
	for _, v := range []string{f.EventID, f.SubjectUserID, f.OrgID} {
		if v != "" {
			if _, err := uuid.Parse(v); err != nil {
				return f, false
			}
		}
	}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		f.Limit = min(n, maxLimit)
	}
	if n, err := strconv.ParseInt(q.Get("before_seq"), 10, 64); err == nil && n > 0 {
		f.BeforeSeq = n
	}
	return f, true
}

// BuildQuery menyusun SQL berparameter (murni, dites unit).
func BuildQuery(f Filter) (string, []any) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.OrgID != "" {
		add("org_id = ?::uuid", f.OrgID)
	}
	if f.EventID != "" {
		add("event_id = ?::uuid", f.EventID)
	}
	if f.SubjectUserID != "" {
		add("subject_user_id = ?::uuid", f.SubjectUserID)
	}
	if f.EntityType != "" {
		add("entity_type = ?", f.EntityType)
	}
	if f.EntityID != "" {
		add("entity_id = ?", f.EntityID)
	}
	if f.Action != "" {
		add("action = ?", f.Action)
	}
	if f.SourceSystem != "" {
		add("source_system = ?", f.SourceSystem)
	}
	if f.BeforeSeq > 0 {
		add("seq < ?", f.BeforeSeq)
	}
	limit := f.Limit
	if limit <= 0 || limit > maxLimit {
		limit = 50
	}
	sql := `SELECT seq, ts, actor_type, actor_id, source_system, action, entity_type, entity_id,
		subject_user_id::text, org_id::text, event_id::text, request_id, correlation_id, ip_trunc, details_text
		FROM audit_log`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, limit+1)
	sql += " ORDER BY seq DESC LIMIT $" + strconv.Itoa(len(args))
	return sql, args
}

// List menjalankan query audit dan mengembalikan item + next_before_seq.
func List(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, f Filter) ([]Item, *int64, error) {
	sql, args := BuildQuery(f)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var it Item
		var details string
		if err := rows.Scan(&it.Seq, &it.TS, &it.ActorType, &it.ActorID, &it.SourceSystem, &it.Action,
			&it.EntityType, &it.EntityID, &it.SubjectUserID, &it.OrgID, &it.EventID, &it.RequestID,
			&it.CorrelationID, &it.IPTrunc, &details); err != nil {
			return nil, nil, err
		}
		if !f.IncludeIP {
			it.IPTrunc = nil
		}
		it.Details = json.RawMessage(details)
		if !json.Valid(it.Details) {
			it.Details = json.RawMessage(`{}`)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	limit := f.Limit
	if limit <= 0 || limit > maxLimit {
		limit = 50
	}
	var next *int64
	if len(items) > limit {
		items = items[:limit]
		n := items[len(items)-1].Seq
		next = &n
	}
	return items, next, nil
}

func (h *handler) respond(w http.ResponseWriter, r *http.Request, f Filter) {
	items, next, err := List(r.Context(), h.d.DB.Pool, f)
	if err != nil {
		h.log().Error("auditapi: list", slog.String("error", err.Error()), slog.String("request_id", reqctx.RequestID(r.Context())))
		httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan. Silakan coba lagi.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "next_before_seq": next})
}

// orgAudit: panitia hanya melihat baris org-nya sendiri (tanpa IP).
func (h *handler) orgAudit(w http.ResponseWriter, r *http.Request) {
	f, ok := ParseFilter(r)
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_FILTER", "Filter audit tidak valid.")
		return
	}
	f.OrgID = chi.URLParam(r, authn.OrgParam)
	f.IncludeIP = false
	h.respond(w, r, f)
}

func (h *handler) adminAudit(w http.ResponseWriter, r *http.Request) {
	f, ok := ParseFilter(r)
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_FILTER", "Filter audit tidak valid.")
		return
	}
	f.IncludeIP = true
	h.respond(w, r, f)
}

// VerifyResponse adalah hasil /admin/audit/verify.
type VerifyResponse struct {
	Valid          bool      `json:"valid"`
	ValidUntilSeq  int64     `json:"valid_until_seq"`
	FirstBrokenSeq *int64    `json:"first_broken_seq"`
	Head           HeadJSON  `json:"head"`
	CheckpointOK   bool      `json:"checkpoint_ok"`
	CheckpointSeq  int64     `json:"checkpoint_seq"`
	CheckedAt      time.Time `json:"checked_at"`
}

// HeadJSON adalah audit_head dalam bentuk JSON.
type HeadJSON struct {
	Seq     int64  `json:"seq"`
	LastMAC string `json:"last_mac"`
}

// ToResponse mengubah audit.Result menjadi respons API (murni).
func ToResponse(res audit.Result, now time.Time) VerifyResponse {
	out := VerifyResponse{
		Valid: res.Valid(), ValidUntilSeq: res.ValidUntilSeq, CheckpointOK: res.CheckpointOK,
		CheckpointSeq: res.CheckpointSeq, CheckedAt: now.UTC(),
		Head: HeadJSON{Seq: res.Head.Seq, LastMAC: hex.EncodeToString(res.Head.LastMAC)},
	}
	if res.FirstBrokenSeq != 0 {
		v := res.FirstBrokenSeq
		out.FirstBrokenSeq = &v
	}
	return out
}

func (h *handler) verify(w http.ResponseWriter, r *http.Request) {
	if h.d.DB == nil || h.d.DB.Audit == nil {
		httpx.Problem(w, r, http.StatusServiceUnavailable, "AUDIT_NOT_CONFIGURED", "Kunci audit belum dikonfigurasi.")
		return
	}
	res, err := audit.Verify(r.Context(), h.d.DB.Pool, h.d.DB.Audit.Keys)
	if err != nil {
		h.log().Error("auditapi: verify", slog.String("error", err.Error()))
		httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Verifikasi audit gagal dijalankan.")
		return
	}
	if res.Valid() {
		ChainValid.Set(1)
	} else {
		ChainValid.Set(0)
	}
	httpx.JSON(w, http.StatusOK, ToResponse(res, time.Now()))
}
