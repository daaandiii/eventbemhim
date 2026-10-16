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

// Register mendaftarkan rute panitia: ledger, ekspor CSV, dan refund.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &handler{d: d}
	r.Handle(http.MethodGet, "/orgs/{orgID}/ledger", httpx.OrgMember, h.list)
	r.Handle(http.MethodPost, "/orgs/{orgID}/ledger/sponsor", httpx.OrgMember, h.manual(KindSponsor, DirIn))
	r.Handle(http.MethodPost, "/orgs/{orgID}/ledger/expense", httpx.OrgMember, h.manual(KindExpense, DirOut))
	r.Handle(http.MethodPost, "/orgs/{orgID}/ledger/{entryID}/reverse", httpx.OrgMember, h.reverse)
	r.Handle(http.MethodGet, "/orgs/{orgID}/ledger/export", httpx.OrgMember, h.export)
	r.Handle(http.MethodGet, "/orgs/{orgID}/refunds", httpx.OrgMember, h.refunds)
	r.Handle(http.MethodPost, "/orgs/{orgID}/refunds/{refundID}/mark-completed", httpx.OrgMember, h.markCompleted)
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
			l.kind, l.source_type, l.source_id, l.reverses_entry_id::text, rv.id::text, l.description, l.occurred_at, l.created_at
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
			&s.SourceID, &s.ReversesEntryID, &s.ReversedBy, &s.Description, &s.OccurredAt, &s.CreatedAt)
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
		ctx := r.Context()
		orgID, ok := parseUUID(chi.URLParam(r, "orgID"))
		if !ok {
			httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
			return
		}
		var in manualReq
		if !httpx.DecodeOrProblem(w, r, &in) {
			return
		}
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
				SourceType: SourceManual, SourceID: sourceID, Description: in.Description, CreatedBy: actor, OccurredAt: occurred})
			if err != nil {
				return err
			}
			tx.Audit(audit.Entry{ActorType: "user", ActorID: actor, SourceSystem: "panel", Action: "ledger." + kind + "_recorded",
				EntityType: "ledger_entry", EntityID: id, OrgID: ptrUUID(orgID), EventID: ptrUUID(eventID),
				Details: map[string]any{"amount": in.Amount, "direction": dir}})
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
		httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "kind": kind, "direction": dir, "amount": in.Amount})
	}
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

// reverse membalik entri manual (sponsor/pengeluaran). Pemasukan tiket dan fee
// dibalik lewat alur refund, bukan di sini.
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
		var eventID *string
		var amount int64
		var reversed bool
		err := tx.QueryRow(ctx, `SELECT l.kind, l.direction, l.source_type, l.event_id::text, l.amount,
				EXISTS (SELECT 1 FROM ledger_entries x WHERE x.reverses_entry_id = l.id)
			FROM ledger_entries l WHERE l.id = $1::uuid AND l.org_id = $2::uuid`, entryID, orgID).
			Scan(&kind, &dir, &sourceType, &eventID, &amount, &reversed)
		if errors.Is(err, pgx.ErrNoRows) {
			status = http.StatusNotFound
			return nil
		}
		if err != nil {
			return err
		}
		if sourceType != SourceManual || (kind != KindSponsor && kind != KindExpense) {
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
		var inserted bool
		newID, inserted, err = Insert(ctx, tx, Entry{OrgID: orgID, EventID: ev, Amount: amount, Direction: opp, Kind: kind,
			SourceType: SourceReversal, SourceID: entryID, ReversesEntryID: entryID, Description: "Pembalikan: " + note, CreatedBy: actor})
		if err != nil {
			return err
		}
		if !inserted {
			status = http.StatusConflict
			return nil
		}
		tx.Audit(audit.Entry{ActorType: "user", ActorID: actor, SourceSystem: "panel", Action: "ledger.entry_reversed",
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
		httpx.Problem(w, r, status, "NOT_REVERSIBLE", "Hanya entri sponsor atau pengeluaran yang bisa dibalik di sini. Pemasukan tiket dibalik lewat refund.")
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
	actor := actorID(r)
	_ = h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		tx.Audit(audit.Entry{ActorType: "user", ActorID: actor, SourceSystem: "panel", Action: "ledger.exported",
			EntityType: "organization", EntityID: orgID, OrgID: ptrUUID(orgID), EventID: ptrUUID(eventID),
			Details: map[string]any{"rows": len(lines)}})
		return nil
	})
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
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

// Refund adalah baris refund untuk panel.
type Refund struct {
	ID              string     `json:"id"`
	PaymentID       string     `json:"payment_id"`
	RegistrationID  string     `json:"registration_id"`
	EventID         string     `json:"event_id"`
	EventTitle      string     `json:"event_title"`
	ParticipantName string     `json:"participant_name"`
	MerchantRef     string     `json:"merchant_ref"`
	PaymentMethod   string     `json:"payment_method"`
	Amount          int64      `json:"amount"`
	Reason          string     `json:"reason"`
	Status          string     `json:"status"`
	Method          *string    `json:"method"`
	Note            *string    `json:"note"`
	CompletedAt     *time.Time `json:"completed_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

func (h *handler) refunds(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := parseUUID(chi.URLParam(r, "orgID"))
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "pending" && status != "completed" {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_STATUS", "Status harus pending atau completed.")
		return
	}
	rows, err := h.d.DB.Pool.Query(ctx, `SELECT f.id::text, f.payment_id::text, f.registration_id::text, f.event_id::text,
			e.title, CASE WHEN u.erased_at IS NULL THEN u.full_name ELSE '(dihapus)' END, p.merchant_ref, p.method,
			f.amount, f.reason, f.status, f.method, f.note, f.completed_at, f.created_at
		FROM refunds f
		JOIN payments p ON p.id = f.payment_id
		JOIN events e ON e.id = f.event_id
		JOIN registrations g ON g.id = f.registration_id
		JOIN users u ON u.id = g.user_id
		WHERE f.org_id = $1::uuid AND ($2 = '' OR f.status = $2)
		ORDER BY f.created_at DESC LIMIT 500`, orgID, status)
	if err != nil {
		h.fail(w, r, err, "refunds")
		return
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Refund, error) {
		var f Refund
		err := row.Scan(&f.ID, &f.PaymentID, &f.RegistrationID, &f.EventID, &f.EventTitle, &f.ParticipantName, &f.MerchantRef,
			&f.PaymentMethod, &f.Amount, &f.Reason, &f.Status, &f.Method, &f.Note, &f.CompletedAt, &f.CreatedAt)
		return f, err
	})
	if err != nil {
		h.fail(w, r, err, "refunds scan")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// markCompleted: "Tandai sudah dikembalikan" (catatan wajib) -> refund
// completed + entri ledger pembalik + audit.
func (h *handler) markCompleted(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok1 := parseUUID(chi.URLParam(r, "orgID"))
	refundID, ok2 := parseUUID(chi.URLParam(r, "refundID"))
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Refund tidak ditemukan.")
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
	method := strings.TrimSpace(in.Method)
	if method == "" {
		method = "manual_transfer"
	}
	if utf8.RuneCountInString(method) > 50 {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_METHOD", "Metode pengembalian terlalu panjang.")
		return
	}
	actor := actorID(r)
	var status int
	var ledgerID string
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		var paymentID, eventID, regID, current string
		var amount int64
		var userID string
		err := tx.QueryRow(ctx, `SELECT f.payment_id::text, f.event_id::text, f.registration_id::text, f.status, f.amount, g.user_id::text
			FROM refunds f JOIN registrations g ON g.id = f.registration_id
			WHERE f.id = $1::uuid AND f.org_id = $2::uuid FOR UPDATE OF f`, refundID, orgID).
			Scan(&paymentID, &eventID, &regID, &current, &amount, &userID)
		if errors.Is(err, pgx.ErrNoRows) {
			status = http.StatusNotFound
			return nil
		}
		if err != nil {
			return err
		}
		if current == "completed" {
			status = http.StatusConflict
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE refunds SET status = 'completed', method = $2, note = $3, decided_by = $4::uuid,
				completed_at = now(), updated_at = now() WHERE id = $1::uuid`, refundID, method, note, nullable(actor)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE payments SET refund_state = 'completed', updated_at = now() WHERE id = $1::uuid`, paymentID); err != nil {
			return err
		}
		if ledgerID, err = RecordRefund(ctx, tx, refundID, paymentID, amount, actor, note); err != nil {
			return err
		}
		tx.Audit(audit.Entry{ActorType: "user", ActorID: actor, SourceSystem: "panel", Action: "refund.completed",
			EntityType: "refund", EntityID: refundID, SubjectUserID: ptrUUID(userID), OrgID: ptrUUID(orgID), EventID: ptrUUID(eventID),
			Details: map[string]any{"payment_id": paymentID, "registration_id": regID, "amount": amount, "method": method, "ledger_entry_id": ledgerID}})
		status = http.StatusOK
		return nil
	})
	if err != nil {
		h.fail(w, r, err, "mark-completed")
		return
	}
	switch status {
	case http.StatusNotFound:
		httpx.Problem(w, r, status, "NOT_FOUND", "Refund tidak ditemukan.")
	case http.StatusConflict:
		httpx.Problem(w, r, status, "ALREADY_COMPLETED", "Refund ini sudah ditandai selesai.")
	default:
		httpx.JSON(w, http.StatusOK, map[string]any{"id": refundID, "status": "completed", "ledger_entry_id": ledgerID})
	}
}
