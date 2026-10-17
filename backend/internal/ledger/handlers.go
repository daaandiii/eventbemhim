package ledger

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

// MaxManualAmount membatasi nominal sponsor/pengeluaran manual (Rp1 miliar).
const MaxManualAmount int64 = 1_000_000_000

type handler struct {
	d deps.Deps
}

// Register mendaftarkan rute panitia: ledger, ekspor CSV, setor ke bendahara,
// rekonsiliasi, pengecualian refund, ringkasan LPJ, dan laporan pembayaran event.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &handler{d: d}
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/ledger", httpx.AllRoles, h.list)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/ledger/sponsor", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.manual(KindSponsor, DirIn))
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/ledger/expense", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.manual(KindExpense, DirOut))
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/ledger/payout", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.payout)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/ledger/{entryID}/reverse", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.reverse)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/ledger/export", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.export)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/ledger/reconciliation", httpx.AllRoles, h.reconciliation)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/refunds", httpx.AllRoles, h.refunds)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/refunds/{refundID}/mark-completed", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.markCompleted)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/refunds/{refundID}/decide", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.decideRefund)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/finance-summary", httpx.AllRoles, h.financeSummary)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/payments/export", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.paymentReport)
}

func (h *handler) now() time.Time {
	if h.d.Clock != nil {
		return h.d.Clock.Now()
	}
	return time.Now()
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error, op string) {
	if h.d.Log != nil {
		h.d.Log.ErrorContext(r.Context(), "ledger: "+op, "err", err)
	}
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan. Silakan coba lagi.")
}

func parseUUID(s string) (string, bool) {
	u, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		return "", false
	}
	return u.String(), true
}

func ptrUUID(s string) *uuid.UUID {
	u, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &u
}

func actorID(r *http.Request) string {
	if p, ok := authn.PrincipalFrom(r.Context()); ok {
		return p.UserID.String()
	}
	return ""
}

// actorType: "admin" bila admin efektif (akses lintas org), selain itu "user".
func actorType(r *http.Request) string {
	if p, ok := authn.PrincipalFrom(r.Context()); ok && p.IsAdmin {
		return "admin"
	}
	return "user"
}

// orgEvent memastikan event milik org (data lintas org tidak boleh bercampur).
func orgEvent(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID, eventID string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE id = $1::uuid AND org_id = $2::uuid)`, eventID, orgID).Scan(&ok)
	return ok, err
}

// Summary adalah ringkasan kas.
type Summary struct {
	In  int64 `json:"total_in"`
	Out int64 `json:"total_out"`
	Net int64 `json:"net"`
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := parseUUID(chi.URLParam(r, "orgID"))
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	q := r.URL.Query()
	eventID := ""
	if v := q.Get("event_id"); v != "" {
		if eventID, ok = parseUUID(v); !ok {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_EVENT", "event_id tidak valid.")
			return
		}
	}
	limit := 100
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 && v <= 500 {
		limit = v
	}
	var before *time.Time
	if v := q.Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_CURSOR", "Parameter before tidak valid.")
			return
		}
		before = &t
	}
	rows, err := h.d.DB.Pool.Query(ctx, `SELECT l.id::text, l.org_id::text, l.event_id::text, e.title, l.amount, l.direction,
			l.kind, l.source_type, l.source_id, l.reverses_entry_id::text, rv.id::text, l.description, l.occurred_at, l.created_at,
			l.funds_source
		FROM ledger_entries l
		LEFT JOIN events e ON e.id = l.event_id
		LEFT JOIN ledger_entries rv ON rv.reverses_entry_id = l.id
		WHERE l.org_id = $1::uuid AND ($2::uuid IS NULL OR l.event_id = $2::uuid)
		  AND ($3::timestamptz IS NULL OR l.occurred_at < $3)
		ORDER BY l.occurred_at DESC, l.id DESC LIMIT $4`, orgID, nullable(eventID), before, limit)
	if err != nil {
		h.fail(w, r, err, "list")
		return
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Stored, error) {
		var s Stored
		err := row.Scan(&s.ID, &s.OrgID, &s.EventID, &s.EventTitle, &s.Amount, &s.Direction, &s.Kind, &s.SourceType,
			&s.SourceID, &s.ReversesEntryID, &s.ReversedBy, &s.Description, &s.OccurredAt, &s.CreatedAt, &s.FundsSource)
		return s, err
	})
	if err != nil {
		h.fail(w, r, err, "list scan")
		return
	}
	var sum Summary
	err = h.d.DB.Pool.QueryRow(ctx, `SELECT
			COALESCE(SUM(amount) FILTER (WHERE direction = 'in'), 0),
			COALESCE(SUM(amount) FILTER (WHERE direction = 'out'), 0)
		FROM ledger_entries WHERE org_id = $1::uuid AND ($2::uuid IS NULL OR event_id = $2::uuid)`,
		orgID, nullable(eventID)).Scan(&sum.In, &sum.Out)
	if err != nil {
		h.fail(w, r, err, "summary")
		return
	}
	sum.Net = sum.In - sum.Out
	var next *string
	if len(items) == limit {
		c := items[len(items)-1].OccurredAt.Format(time.RFC3339Nano)
		next = &c
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "summary": sum, "next_before": next})
}

type manualReq struct {
	Amount      int64      `json:"amount"`
	Description string     `json:"description"`
	EventID     string     `json:"event_id"`
	OccurredAt  *time.Time `json:"occurred_at"`
}

func (h *handler) manual(kind, dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orgID, ok := parseUUID(chi.URLParam(r, "orgID"))
		if !ok {
			httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
			return
		}
		var in manualReq
		if !httpx.DecodeOrProblem(w, r, &in) {
			return
		}
		h.recordManual(w, r, orgID, in, kind, dir, "")
	}
}

// payoutReq (skema LedgerPayoutRequest): setor ke bendahara.
type payoutReq struct {
	Amount      int64      `json:"amount"`
	Description string     `json:"description"`
	EventID     string     `json:"event_id"`
	OccurredAt  *time.Time `json:"occurred_at"`
	FundsSource string     `json:"funds_source"`
}

// payout: POST /orgs/{orgID}/ledger/payout. Dana diserahkan ke bendahara org
// (kind payout, arah keluar) dari saldo merchant Tripay (bawaan) atau dari uang
// tunai/transfer yang diterima panitia. Diaudit ledger.payout_recorded.
func (h *handler) payout(w http.ResponseWriter, r *http.Request) {
	orgID, ok := parseUUID(chi.URLParam(r, "orgID"))
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	var in payoutReq
	if !httpx.DecodeOrProblem(w, r, &in) {
		return
	}
	src := strings.TrimSpace(in.FundsSource)
	if src == "" {
		src = FundsMerchant
	}
	if !ValidFundsSource(src) {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_FUNDS_SOURCE", "Sumber dana harus merchant (saldo Tripay) atau manual (uang tunai/transfer yang diterima panitia).")
		return
	}
	h.recordManual(w, r, orgID, manualReq{Amount: in.Amount, Description: in.Description, EventID: in.EventID, OccurredAt: in.OccurredAt},
		KindPayout, DirOut, src)
}

// recordManual memvalidasi lalu menulis entri manual (sponsor, pengeluaran,
// atau payout) beserta audit ledger.<kind>_recorded.
func (h *handler) recordManual(w http.ResponseWriter, r *http.Request, orgID string, in manualReq, kind, dir, fundsSource string) {
	ctx := r.Context()
	in.Description = strings.TrimSpace(in.Description)
	if in.Amount <= 0 || in.Amount > MaxManualAmount {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_AMOUNT", "Nominal harus lebih dari Rp0 dan paling banyak Rp1.000.000.000.")
		return
	}
	if in.Description == "" || utf8.RuneCountInString(in.Description) > 300 {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_DESCRIPTION", "Keterangan wajib diisi (maksimal 300 karakter).")
		return
	}
	eventID := ""
	if in.EventID != "" {
		var ok bool
		if eventID, ok = parseUUID(in.EventID); !ok {
			httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_EVENT", "Event tidak valid.")
			return
		}
	}
	occurred := h.now()
	if in.OccurredAt != nil {
		if in.OccurredAt.After(occurred.Add(24 * time.Hour)) {
			httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_DATE", "Tanggal transaksi tidak boleh di masa depan.")
			return
		}
		occurred = *in.OccurredAt
	}
	actor := actorID(r)
	sourceID := uuid.NewV7().String()
	var id string
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		if eventID != "" {
			ok, err := orgEvent(ctx, tx, orgID, eventID)
			if err != nil {
				return err
			}
			if !ok {
				return errEventNotInOrg
			}
		}
		var err error
		id, _, err = Insert(ctx, tx, Entry{OrgID: orgID, EventID: eventID, Amount: in.Amount, Direction: dir, Kind: kind,
			SourceType: SourceManual, SourceID: sourceID, Description: in.Description, CreatedBy: actor, OccurredAt: occurred,
			FundsSource: fundsSource})
		if err != nil {
			return err
		}
		details := map[string]any{"amount": in.Amount, "direction": dir}
		if fundsSource != "" {
			details["funds_source"] = fundsSource
		}
		tx.Audit(audit.Entry{ActorType: actorType(r), ActorID: actor, SourceSystem: "panel", Action: "ledger." + kind + "_recorded",
			EntityType: "ledger_entry", EntityID: id, OrgID: ptrUUID(orgID), EventID: ptrUUID(eventID), Details: details})
		return nil
	})
	if errors.Is(err, errEventNotInOrg) {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_EVENT", "Event tidak ditemukan di organisasi ini.")
		return
	}
	if err != nil {
		h.fail(w, r, err, "manual")
		return
	}
	out := map[string]any{"id": id, "kind": kind, "direction": dir, "amount": in.Amount}
	if fundsSource != "" {
		out["funds_source"] = fundsSource
	}
	httpx.JSON(w, http.StatusCreated, out)
}

var errEventNotInOrg = errors.New("event bukan milik org")

type noteReq struct {
	Note   string `json:"note"`
	Method string `json:"method"`
}

func validNote(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && utf8.RuneCountInString(s) <= 500
}

// reverse membalik entri manual (sponsor, pengeluaran, atau setoran ke
// bendahara). Pemasukan tiket dan fee dibalik lewat alur refund, bukan di sini.
func (h *handler) reverse(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok1 := parseUUID(chi.URLParam(r, "orgID"))
	entryID, ok2 := parseUUID(chi.URLParam(r, "entryID"))
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Entri tidak ditemukan.")
		return
	}
	var in noteReq
	if !httpx.DecodeOrProblem(w, r, &in) {
		return
	}
	note, ok := validNote(in.Note)
	if !ok {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "NOTE_REQUIRED", "Catatan wajib diisi (maksimal 500 karakter).")
		return
	}
	actor := actorID(r)
	var newID string
	var status int
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		var kind, dir, sourceType string
		var eventID, fundsSource *string
		var amount int64
		var reversed bool
		err := tx.QueryRow(ctx, `SELECT l.kind, l.direction, l.source_type, l.event_id::text, l.amount, l.funds_source,
				EXISTS (SELECT 1 FROM ledger_entries x WHERE x.reverses_entry_id = l.id)
			FROM ledger_entries l WHERE l.id = $1::uuid AND l.org_id = $2::uuid`, entryID, orgID).
			Scan(&kind, &dir, &sourceType, &eventID, &amount, &fundsSource, &reversed)
		if errors.Is(err, pgx.ErrNoRows) {
			status = http.StatusNotFound
			return nil
		}
		if err != nil {
			return err
		}
		if sourceType != SourceManual || (kind != KindSponsor && kind != KindExpense && kind != KindPayout) {
			status = http.StatusUnprocessableEntity
			return nil
		}
		if reversed {
			status = http.StatusConflict
			return nil
		}
		opp := DirIn
		if dir == DirIn {
			opp = DirOut
		}
		ev := ""
		if eventID != nil {
			ev = *eventID
		}
		src := ""
		if fundsSource != nil {
			src = *fundsSource
		}
		var inserted bool
		newID, inserted, err = Insert(ctx, tx, Entry{OrgID: orgID, EventID: ev, Amount: amount, Direction: opp, Kind: kind,
			SourceType: SourceReversal, SourceID: entryID, ReversesEntryID: entryID, Description: "Pembalikan: " + note, CreatedBy: actor,
			FundsSource: src})
		if err != nil {
			return err
		}
		if !inserted {
			status = http.StatusConflict
			return nil
		}
		tx.Audit(audit.Entry{ActorType: actorType(r), ActorID: actor, SourceSystem: "panel", Action: "ledger.entry_reversed",
			EntityType: "ledger_entry", EntityID: entryID, OrgID: ptrUUID(orgID), EventID: ptrUUID(ev),
			Details: map[string]any{"reversal_entry_id": newID, "amount": amount, "kind": kind}})
		status = http.StatusCreated
		return nil
	})
	if err != nil {
		h.fail(w, r, err, "reverse")
		return
	}
	switch status {
	case http.StatusNotFound:
		httpx.Problem(w, r, status, "NOT_FOUND", "Entri tidak ditemukan.")
	case http.StatusUnprocessableEntity:
		httpx.Problem(w, r, status, "NOT_REVERSIBLE", "Hanya entri sponsor, pengeluaran, atau setoran ke bendahara yang bisa dibalik di sini. Pemasukan tiket dibalik lewat refund.")
	case http.StatusConflict:
		httpx.Problem(w, r, status, "ALREADY_REVERSED", "Entri ini sudah pernah dibalik.")
	default:
		httpx.JSON(w, http.StatusCreated, map[string]any{"id": newID, "reverses_entry_id": entryID})
	}
}

// NeutralizeCSV mencegah formula injection: sel yang diawali = + - @ tab atau
// CR diberi awalan apostrof.
func NeutralizeCSV(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

func (h *handler) export(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := parseUUID(chi.URLParam(r, "orgID"))
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	eventID := ""
	if v := r.URL.Query().Get("event_id"); v != "" {
		if eventID, ok = parseUUID(v); !ok {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_EVENT", "event_id tidak valid.")
			return
		}
	}
	rows, err := h.d.DB.Pool.Query(ctx, `SELECT l.id::text, l.occurred_at, COALESCE(e.title, ''), l.kind, l.direction, l.amount,
			l.description, l.source_type, l.source_id, COALESCE(l.reverses_entry_id::text, '')
		FROM ledger_entries l LEFT JOIN events e ON e.id = l.event_id
		WHERE l.org_id = $1::uuid AND ($2::uuid IS NULL OR l.event_id = $2::uuid)
		ORDER BY l.occurred_at, l.id LIMIT 50000`, orgID, nullable(eventID))
	if err != nil {
		h.fail(w, r, err, "export")
		return
	}
	defer rows.Close()
	type line struct {
		id, title, kind, dir, desc, st, sid, rev string
		at                                       time.Time
		amount                                   int64
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.id, &l.at, &l.title, &l.kind, &l.dir, &l.amount, &l.desc, &l.st, &l.sid, &l.rev); err != nil {
			h.fail(w, r, err, "export scan")
			return
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		h.fail(w, r, err, "export rows")
		return
	}
	// Fail-closed: audit wajib tercatat sebelum data dikirim.
	actor := actorID(r)
	if err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		tx.Audit(audit.Entry{ActorType: actorType(r), ActorID: actor, SourceSystem: "panel", Action: "ledger.exported",
			EntityType: "organization", EntityID: orgID, OrgID: ptrUUID(orgID), EventID: ptrUUID(eventID),
			Details: map[string]any{"rows": len(lines)}})
		return nil
	}); err != nil {
		h.fail(w, r, err, "export audit")
		return
	}
	loc := wib()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="ledger-%s.csv"`, h.now().In(loc).Format("20060102-1504")))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "waktu", "event", "jenis", "arah", "nominal", "keterangan", "sumber", "id_sumber", "membalik_entri"})
	for _, l := range lines {
		_ = cw.Write([]string{l.id, l.at.In(loc).Format("2006-01-02 15:04:05"), NeutralizeCSV(l.title), l.kind, l.dir,
			strconv.FormatInt(l.amount, 10), NeutralizeCSV(l.desc), l.st, NeutralizeCSV(l.sid), l.rev})
	}
	cw.Flush()
}
