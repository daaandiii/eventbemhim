package ledger

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
)

// Kebijakan refund (keputusan user 17-10): tiket tidak dapat di-refund atas
// permintaan peserta. Baris refunds hanya mencatat pengecualian (pembayaran
// ganda, pembayaran terlambat saat kuota penuh, event dibatalkan, keputusan
// panitia, atau refund dari Tripay) yang diputuskan panitia secara manual:
// dikembalikan (completed, entri ledger pembalik) atau tidak dikembalikan
// (declined, alasan wajib, tanpa entri ledger).

// Status baris refunds (CHECK di 00030 dan 00091).
const (
	RefundStatusPending   = "pending"
	RefundStatusCompleted = "completed"
	RefundStatusDeclined  = "declined"
)

// Keputusan panitia atas satu pengecualian (POST .../decide).
const (
	DecisionRefunded    = "refunded"
	DecisionNotRefunded = "not_refunded"
)

// Batas daftar dan isian panel refund.
const (
	RefundListDefaultLimit = 50
	RefundListMaxLimit     = 200
	MaxRefundMethodRunes   = 50
	defaultRefundMethod    = "manual_transfer"
)

// refundReasonLabels menerjemahkan jenis pengecualian untuk panel dan ekspor.
var refundReasonLabels = map[string]string{
	"duplicate_payment": "Pembayaran ganda",
	"late_payment_full": "Pembayaran terlambat saat kuota penuh",
	"event_cancelled":   "Event dibatalkan penyelenggara",
	"provider_refund":   "Dikembalikan oleh Tripay",
	"manual":            "Keputusan panitia",
}

// refundStatusLabels menerjemahkan status keputusan.
var refundStatusLabels = map[string]string{
	RefundStatusPending:   "Menunggu keputusan panitia",
	RefundStatusCompleted: "Dana sudah dikembalikan",
	RefundStatusDeclined:  "Tidak dikembalikan",
}

// RefundReasonLabel mengembalikan label alasan berbahasa Indonesia (kode mentah
// bila belum dikenal).
func RefundReasonLabel(reason string) string { return labelOr(refundReasonLabels, reason) }

// RefundStatusLabel mengembalikan label status keputusan berbahasa Indonesia.
func RefundStatusLabel(status string) string { return labelOr(refundStatusLabels, status) }

func labelOr(m map[string]string, v string) string {
	if l, ok := m[v]; ok {
		return l
	}
	return v
}

// Refund (skema Refund) adalah satu pengecualian refund untuk panel, lengkap
// dengan data pembayaran yang diperlukan untuk menindaklanjutinya. Email
// peserta selalu dimasking.
type Refund struct {
	ID                     string     `json:"id"`
	PaymentID              string     `json:"payment_id"`
	RegistrationID         string     `json:"registration_id"`
	RegistrationStatus     string     `json:"registration_status"`
	EventID                string     `json:"event_id"`
	EventTitle             string     `json:"event_title"`
	ParticipantName        string     `json:"participant_name"`
	ParticipantEmailMasked string     `json:"participant_email_masked"`
	MerchantRef            string     `json:"merchant_ref"`
	ProviderRef            *string    `json:"provider_ref"`
	PaymentMethod          string     `json:"payment_method"`
	PaymentProvider        string     `json:"payment_provider"`
	PaymentStatus          string     `json:"payment_status"`
	PaidAt                 *time.Time `json:"paid_at"`
	PaymentTotalIDR        int64      `json:"payment_total_idr"` // total yang dibayar peserta (harga + biaya layanan)
	FeeCustomerIDR         *int64     `json:"fee_customer_idr"`  // biaya layanan yang dibayar peserta
	FeeMerchantIDR         *int64     `json:"fee_merchant_idr"`  // biaya Tripay yang ditanggung penyelenggara
	Amount                 int64      `json:"amount"`            // nominal pengecualian (harga tiket)
	Reason                 string     `json:"reason"`
	ReasonLabel            string     `json:"reason_label"`
	ReasonNote             *string    `json:"reason_note"` // catatan saat refund dibuat (00090)
	Status                 string     `json:"status"`
	StatusLabel            string     `json:"status_label"`
	Method                 *string    `json:"method"`
	Note                   *string    `json:"note"` // catatan keputusan; untuk declined = alasan tidak dikembalikan
	DecidedAt              *time.Time `json:"decided_at"`
	CompletedAt            *time.Time `json:"completed_at"`
	CreatedAt              time.Time  `json:"created_at"`
}

// refundCursor adalah posisi halaman daftar refund (created_at, id menurun).
type refundCursor struct {
	At time.Time
	ID string
}

func (c refundCursor) encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.At.UTC().Format(time.RFC3339Nano) + "|" + c.ID))
}

func decodeRefundCursor(s string) (*refundCursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	at, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return nil, errors.New("cursor tidak valid")
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, err
	}
	u, ok := parseUUID(id)
	if !ok {
		return nil, errors.New("cursor tidak valid")
	}
	return &refundCursor{At: t, ID: u}, nil
}

// parseRefundQuery membaca status, limit (1-200, bawaan 50), dan cursor.
func parseRefundQuery(r *http.Request) (status string, limit int, cur *refundCursor, ok bool) {
	q := r.URL.Query()
	status = q.Get("status")
	switch status {
	case "", RefundStatusPending, RefundStatusCompleted, RefundStatusDeclined:
	default:
		return "", 0, nil, false
	}
	limit = RefundListDefaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > RefundListMaxLimit {
			return "", 0, nil, false
		}
		limit = n
	}
	cur, err := decodeRefundCursor(q.Get("cursor"))
	if err != nil {
		return "", 0, nil, false
	}
	return status, limit, cur, true
}

// refunds: GET /orgs/{orgID}/refunds?status&limit&cursor. Urut terbaru, 50 per
// halaman (pagination.next_cursor untuk halaman berikutnya, total = jumlah yang
// cocok dengan filter).
func (h *handler) refunds(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := parseUUID(chi.URLParam(r, "orgID"))
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	status, limit, cur, ok := parseRefundQuery(r)
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_STATUS", "Parameter status (pending, completed, atau declined), limit (1-200), atau cursor tidak valid.")
		return
	}
	var curAt *time.Time
	curID := ""
	if cur != nil {
		curAt, curID = &cur.At, cur.ID
	}
	rows, err := h.d.DB.Pool.Query(ctx, `SELECT f.id::text, f.payment_id::text, f.registration_id::text, g.status,
			f.event_id::text, e.title,
			CASE WHEN u.erased_at IS NULL THEN u.full_name ELSE '(dihapus)' END,
			CASE WHEN u.erased_at IS NULL THEN u.email::text ELSE '' END,
			p.merchant_ref, p.provider_ref, p.method, p.provider, p.status, p.paid_at,
			COALESCE(p.total_amount, p.amount + COALESCE(p.fee_customer, 0)), p.fee_customer, p.fee_merchant,
			f.amount, f.reason, f.reason_note, f.status, f.method, f.note, f.decided_at, f.completed_at, f.created_at
		FROM refunds f
		JOIN payments p ON p.id = f.payment_id
		JOIN events e ON e.id = f.event_id
		JOIN registrations g ON g.id = f.registration_id
		JOIN users u ON u.id = g.user_id
		WHERE f.org_id = $1::uuid AND ($2 = '' OR f.status = $2)
		  AND ($3::timestamptz IS NULL OR (f.created_at, f.id) < ($3::timestamptz, $4::uuid))
		ORDER BY f.created_at DESC, f.id DESC LIMIT $5`, orgID, status, curAt, nullable(curID), limit+1)
	if err != nil {
		h.fail(w, r, err, "refunds")
		return
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Refund, error) {
		var f Refund
		var email string
		err := row.Scan(&f.ID, &f.PaymentID, &f.RegistrationID, &f.RegistrationStatus, &f.EventID, &f.EventTitle,
			&f.ParticipantName, &email, &f.MerchantRef, &f.ProviderRef, &f.PaymentMethod, &f.PaymentProvider, &f.PaymentStatus,
			&f.PaidAt, &f.PaymentTotalIDR, &f.FeeCustomerIDR, &f.FeeMerchantIDR, &f.Amount, &f.Reason, &f.ReasonNote,
			&f.Status, &f.Method, &f.Note, &f.DecidedAt, &f.CompletedAt, &f.CreatedAt)
		if email != "" {
			f.ParticipantEmailMasked = regview.MaskEmail(email)
		}
		f.ReasonLabel, f.StatusLabel = RefundReasonLabel(f.Reason), RefundStatusLabel(f.Status)
		return f, err
	})
	if err != nil {
		h.fail(w, r, err, "refunds scan")
		return
	}
	var total int
	if err := h.d.DB.Pool.QueryRow(ctx, `SELECT count(*) FROM refunds WHERE org_id = $1::uuid AND ($2 = '' OR status = $2)`,
		orgID, status).Scan(&total); err != nil {
		h.fail(w, r, err, "refunds count")
		return
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		c := refundCursor{At: last.CreatedAt, ID: last.ID}.encode()
		next = &c
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items,
		"pagination": map[string]any{"next_cursor": next, "limit": limit, "total": total}})
}

// decisionReq (skema RefundDecision).
type decisionReq struct {
	Decision string `json:"decision"`
	Method   string `json:"method"`
	Note     string `json:"note"`
}

// refundDecision adalah keputusan yang sudah divalidasi.
type refundDecision struct {
	Decision string
	Method   string // hanya untuk refunded
	Note     string // refunded: catatan transfer; not_refunded: alasan
}

// decisionError adalah galat validasi keputusan (dipetakan ke 422).
type decisionError struct{ code, detail string }

func (e *decisionError) Error() string { return e.code }

// validateDecision menormalkan keputusan panitia: catatan/alasan wajib (maks
// 500 karakter); metode hanya untuk "dikembalikan" (maks 50 karakter, bawaan
// manual_transfer) dan diabaikan untuk "tidak dikembalikan".
func validateDecision(in decisionReq) (refundDecision, *decisionError) {
	d := refundDecision{Decision: strings.TrimSpace(in.Decision)}
	switch d.Decision {
	case DecisionRefunded, DecisionNotRefunded:
	default:
		return d, &decisionError{"INVALID_DECISION", "Keputusan harus refunded (dana dikembalikan) atau not_refunded (tidak dikembalikan)."}
	}
	note, ok := validNote(in.Note)
	if !ok {
		if d.Decision == DecisionNotRefunded {
			return d, &decisionError{"NOTE_REQUIRED", "Alasan tidak dikembalikan wajib diisi (maksimal 500 karakter)."}
		}
		return d, &decisionError{"NOTE_REQUIRED", "Catatan wajib diisi (maksimal 500 karakter)."}
	}
	d.Note = note
	if d.Decision == DecisionRefunded {
		d.Method = strings.TrimSpace(in.Method)
		if d.Method == "" {
			d.Method = defaultRefundMethod
		}
		if utf8.RuneCountInString(d.Method) > MaxRefundMethodRunes {
			return d, &decisionError{"INVALID_METHOD", "Metode pengembalian maksimal 50 karakter."}
		}
	}
	return d, nil
}

// markCompleted: POST .../mark-completed (bentuk lama, dipakai web live) =
// keputusan "dikembalikan".
func (h *handler) markCompleted(w http.ResponseWriter, r *http.Request) {
	var in noteReq
	if !httpx.DecodeOrProblem(w, r, &in) {
		return
	}
	h.decide(w, r, decisionReq{Decision: DecisionRefunded, Method: in.Method, Note: in.Note}, false)
}

// decideRefund: POST .../decide. Dikembalikan (metode + catatan, entri ledger
// pembalik) atau tidak dikembalikan (alasan wajib, tanpa entri ledger).
func (h *handler) decideRefund(w http.ResponseWriter, r *http.Request) {
	var in decisionReq
	if !httpx.DecodeOrProblem(w, r, &in) {
		return
	}
	h.decide(w, r, in, true)
}

// decide menerapkan keputusan panitia. Urutan kunci baku: registrasi ->
// payment -> refund (sama dengan mesin status Tripay dan CreatePendingRefund).
// Keputusan "tidak dikembalikan" masih boleh diubah menjadi "dikembalikan";
// refund yang sudah dikembalikan bersifat final (409). Keduanya diaudit dan
// mengemisi outbox refund.completed {refund_id}: consumer membaca status dari DB.
func (h *handler) decide(w http.ResponseWriter, r *http.Request, in decisionReq, withDecision bool) {
	ctx := r.Context()
	orgID, ok1 := parseUUID(chi.URLParam(r, "orgID"))
	refundID, ok2 := parseUUID(chi.URLParam(r, "refundID"))
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Refund tidak ditemukan.")
		return
	}
	d, verr := validateDecision(in)
	if verr != nil {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, verr.code, verr.detail)
		return
	}
	actor := actorID(r)
	var (
		status    int
		conflict  string
		ledgerID  string
		newStatus string
	)
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		status, conflict, ledgerID, newStatus = 0, "", "", ""
		var paymentID, regID string
		err := tx.QueryRow(ctx, `SELECT payment_id::text, registration_id::text FROM refunds
			WHERE id = $1::uuid AND org_id = $2::uuid`, refundID, orgID).Scan(&paymentID, &regID)
		if errors.Is(err, pgx.ErrNoRows) {
			status = http.StatusNotFound
			return nil
		}
		if err != nil {
			return err
		}
		var userID string
		if err := tx.QueryRow(ctx, `SELECT user_id::text FROM registrations WHERE id = $1::uuid FOR UPDATE`, regID).Scan(&userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM payments WHERE id = $1::uuid FOR UPDATE`, paymentID); err != nil {
			return err
		}
		var current, eventID string
		var amount int64
		if err := tx.QueryRow(ctx, `SELECT status, event_id::text, amount FROM refunds WHERE id = $1::uuid FOR UPDATE`, refundID).
			Scan(&current, &eventID, &amount); err != nil {
			return err
		}
		switch {
		case current == RefundStatusCompleted:
			status, conflict = http.StatusConflict, "ALREADY_COMPLETED"
			return nil
		case current == RefundStatusDeclined && d.Decision == DecisionNotRefunded:
			status, conflict = http.StatusConflict, "ALREADY_DECIDED"
			return nil
		}
		details := map[string]any{"payment_id": paymentID, "registration_id": regID, "amount": amount,
			"decision": d.Decision, "from": current}
		action := "refund.completed"
		if d.Decision == DecisionRefunded {
			newStatus = RefundStatusCompleted
			if _, err := tx.Exec(ctx, `UPDATE refunds SET status = 'completed', method = $2, note = $3, decided_by = $4::uuid,
					decided_at = now(), completed_at = now(), updated_at = now() WHERE id = $1::uuid`,
				refundID, d.Method, d.Note, nullable(actor)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE payments SET refund_state = 'completed', updated_at = now() WHERE id = $1::uuid`, paymentID); err != nil {
				return err
			}
			if ledgerID, err = RecordRefund(ctx, tx, refundID, paymentID, amount, actor, d.Note); err != nil {
				return err
			}
			details["ledger_entry_id"] = ledgerID
		} else {
			newStatus, action = RefundStatusDeclined, "refund.declined"
			if _, err := tx.Exec(ctx, `UPDATE refunds SET status = 'declined', method = NULL, note = $2, decided_by = $3::uuid,
					decided_at = now(), updated_at = now() WHERE id = $1::uuid`, refundID, d.Note, nullable(actor)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE payments SET refund_state = 'declined', updated_at = now() WHERE id = $1::uuid`, paymentID); err != nil {
				return err
			}
		}
		if err := tx.Emit(outbox.Event{Type: outbox.RefundCompleted, AggregateType: "refund", AggregateID: refundID,
			Payload: map[string]any{"refund_id": refundID}}); err != nil {
			return err
		}
		// Catatan/alasan dan metode adalah teks bebas panitia: tidak masuk audit.
		tx.Audit(audit.Entry{ActorType: actorType(r), ActorID: actor, SourceSystem: "panel", Action: action,
			EntityType: "refund", EntityID: refundID, SubjectUserID: ptrUUID(userID), OrgID: ptrUUID(orgID), EventID: ptrUUID(eventID),
			Details: details})
		status = http.StatusOK
		return nil
	})
	if err != nil {
		h.fail(w, r, err, "refund decide")
		return
	}
	switch {
	case status == http.StatusNotFound:
		httpx.Problem(w, r, status, "NOT_FOUND", "Refund tidak ditemukan.")
	case conflict == "ALREADY_COMPLETED":
		httpx.Problem(w, r, http.StatusConflict, conflict, "Refund ini sudah ditandai dikembalikan.")
	case conflict == "ALREADY_DECIDED":
		httpx.Problem(w, r, http.StatusConflict, conflict, "Pengecualian ini sudah diputuskan tidak dikembalikan.")
	case !withDecision:
		httpx.JSON(w, http.StatusOK, map[string]any{"id": refundID, "status": newStatus, "ledger_entry_id": ledgerID})
	default:
		var lid *string
		if ledgerID != "" {
			lid = &ledgerID
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"id": refundID, "status": newStatus, "decision": d.Decision, "ledger_entry_id": lid})
	}
}
