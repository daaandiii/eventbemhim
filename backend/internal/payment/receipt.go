package payment

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/ledger"
)

// Bukti pembayaran (BL-46): data untuk halaman cetak/PDF milik peserta dan
// panitia org. Hanya pembayaran yang pernah lunas (PAID atau REFUND). Bukti
// dari mode sandbox atau data simulasi selalu ditandai bukan bukti sah.

// ReceiptOrg adalah penyelenggara pada bukti pembayaran.
type ReceiptOrg struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ShortCode string `json:"short_code"`
}

// ReceiptEvent adalah event pada bukti pembayaran.
type ReceiptEvent struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

// ReceiptRefund adalah pengecualian refund yang tercatat untuk pembayaran ini.
type ReceiptRefund struct {
	Status      string     `json:"status"` // pending | completed | declined
	StatusLabel string     `json:"status_label"`
	Reason      string     `json:"reason"`
	ReasonLabel string     `json:"reason_label"`
	AmountIDR   int64      `json:"amount_idr"`
	DecidedAt   *time.Time `json:"decided_at"`
}

// Receipt (skema PaymentReceipt).
type Receipt struct {
	ReceiptNumber   string         `json:"receipt_number"` // = merchant_ref
	PaymentID       string         `json:"payment_id"`
	RegistrationID  string         `json:"registration_id"`
	Status          string         `json:"status"` // paid | refund_pending | refunded | refund_declined
	StatusLabel     string         `json:"status_label"`
	Org             ReceiptOrg     `json:"org"`
	Event           ReceiptEvent   `json:"event"`
	ParticipantName string         `json:"participant_name"`
	PriceIDR        int64          `json:"price_idr"`
	FeeCustomerIDR  int64          `json:"fee_customer_idr"`
	TotalIDR        int64          `json:"total_idr"`
	Method          string         `json:"method"`
	MethodLabel     string         `json:"method_label"`
	Source          string         `json:"source"` // online | sandbox | manual
	SourceLabel     string         `json:"source_label"`
	MerchantRef     string         `json:"merchant_ref"`
	ProviderRef     *string        `json:"provider_ref"`
	PaidAt          *time.Time     `json:"paid_at"`
	Refund          *ReceiptRefund `json:"refund"`
	ValidAsProof    bool           `json:"valid_as_proof"`
	Notice          string         `json:"notice,omitempty"`
	IssuedAt        time.Time      `json:"issued_at"`

	userID string // subjek audit (tidak dikirim)
}

// Teks pemberitahuan pada bukti pembayaran.
const (
	receiptNoticeSandbox = "Pembayaran ini dibuat dalam mode uji coba (sandbox) atau data simulasi. Tidak ada uang yang ditarik, sehingga dokumen ini bukan bukti pembayaran yang sah."
	receiptNoticeManual  = "Pembayaran diterima langsung oleh panitia dan dicatat di sistem."
)

// methodLabel menamai metode bayar; kode kanal Tripay ditampilkan apa adanya
// (web memetakannya ke nama kanal).
func methodLabel(method string) string {
	switch method {
	case MethodManualCash:
		return "Tunai"
	case MethodManualTransfer:
		return "Transfer"
	}
	return method
}

// errReceiptUnavailable: pembayaran belum pernah lunas.
var errReceiptUnavailable = apiErr(http.StatusConflict, "RECEIPT_NOT_AVAILABLE", "Bukti pembayaran hanya tersedia untuk pembayaran yang sudah lunas.")

// LoadReceipt membaca bukti pembayaran. userID tidak kosong = hanya pemilik
// registrasi; orgID tidak kosong = hanya pembayaran milik org itu. nil bila
// tidak ditemukan (404); *Error 409 bila pembayaran belum pernah lunas.
func LoadReceipt(ctx context.Context, q queryRower, paymentID, userID, orgID string, now time.Time) (*Receipt, error) {
	var rc Receipt
	var payStatus, provider string
	var channel, refundStatus, refundReason *string
	var refundAmount *int64
	var refundDecided *time.Time
	var sandbox *bool
	var simulated bool
	err := q.QueryRow(ctx, `SELECT p.id::text, p.registration_id::text, p.status, p.provider, p.method, p.merchant_ref, p.provider_ref,
			p.amount, COALESCE(p.fee_customer, 0), COALESCE(p.total_amount, p.amount + COALESCE(p.fee_customer, 0)),
			p.paid_at, p.sandbox, p.simulated,
			o.id::text, o.name, o.short_code, e.id::text, e.title, e.venue, e.starts_at, e.ends_at,
			CASE WHEN u.erased_at IS NULL THEN u.full_name ELSE '(dihapus)' END, u.id::text,
			f.status, f.reason, f.amount, f.decided_at, m.channel
		FROM payments p
		JOIN registrations g ON g.id = p.registration_id
		JOIN users u ON u.id = g.user_id
		JOIN events e ON e.id = p.event_id
		JOIN organizations o ON o.id = p.org_id
		LEFT JOIN refunds f ON f.payment_id = p.id
		LEFT JOIN manual_payments m ON m.payment_id = p.id
		WHERE p.id = $1::uuid AND ($2 = '' OR g.user_id::text = $2) AND ($3 = '' OR p.org_id::text = $3)`,
		paymentID, userID, orgID).
		Scan(&rc.PaymentID, &rc.RegistrationID, &payStatus, &provider, &rc.Method, &rc.MerchantRef, &rc.ProviderRef,
			&rc.PriceIDR, &rc.FeeCustomerIDR, &rc.TotalIDR, &rc.PaidAt, &sandbox, &simulated,
			&rc.Org.ID, &rc.Org.Name, &rc.Org.ShortCode, &rc.Event.ID, &rc.Event.Title, &rc.Event.Venue,
			&rc.Event.StartsAt, &rc.Event.EndsAt, &rc.ParticipantName, &rc.userID,
			&refundStatus, &refundReason, &refundAmount, &refundDecided, &channel)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if payStatus != StatusPaid && payStatus != StatusRefund {
		return nil, errReceiptUnavailable
	}
	rc.ReceiptNumber = rc.MerchantRef
	rc.Event.StartsAt, rc.Event.EndsAt = rc.Event.StartsAt.UTC(), rc.Event.EndsAt.UTC()
	if rc.PaidAt != nil {
		t := rc.PaidAt.UTC()
		rc.PaidAt = &t
	}
	rs := ""
	if refundStatus != nil {
		rs = *refundStatus
		rf := &ReceiptRefund{Status: rs, StatusLabel: ledger.RefundStatusLabel(rs), DecidedAt: refundDecided}
		if refundReason != nil {
			rf.Reason, rf.ReasonLabel = *refundReason, ledger.RefundReasonLabel(*refundReason)
		}
		if refundAmount != nil {
			rf.AmountIDR = *refundAmount
		}
		if rf.DecidedAt != nil {
			t := rf.DecidedAt.UTC()
			rf.DecidedAt = &t
		}
		rc.Refund = rf
	}
	rc.Status = ledger.ReportStatus(payStatus, rs)
	rc.StatusLabel = ledger.ReportStatusLabel(rc.Status)
	ch := ""
	if channel != nil {
		ch = *channel
	}
	rc.Source = ledger.PayClass(provider, sandbox, simulated)
	rc.SourceLabel = ledger.SourceLabel(rc.Source, provider, ch)
	rc.MethodLabel = methodLabel(rc.Method)
	switch rc.Source {
	case ledger.PayClassSandbox:
		rc.Notice = receiptNoticeSandbox
	case ledger.PayClassManual:
		rc.ValidAsProof, rc.Notice = true, receiptNoticeManual
	default:
		rc.ValidAsProof = true
	}
	rc.IssuedAt = now.UTC()
	return &rc, nil
}

// receipt: GET /payments/{id}/receipt (pemilik registrasi; milik orang lain = 404).
func (h *handler) receipt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(r, "id")
	uid := userID(r)
	if !ok || uid == "" {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
		return
	}
	rc, err := LoadReceipt(r.Context(), h.s.DB.Pool, id, uid, "", h.s.now())
	if err != nil {
		h.fail(w, r, err, "receipt")
		return
	}
	if rc == nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, rc)
}

// orgReceipt: GET /orgs/{orgID}/payments/{paymentID}/receipt. Panitia org
// (pembayaran org lain = 404). Setiap pembukaan diaudit payment_receipt.viewed
// secara fail-closed karena memuat nama peserta (bukan awalan "payment." agar
// tidak muncul sebagai aktivitas pembayaran peserta).
func (h *handler) orgReceipt(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := pathUUID(r, "orgID")
	id, ok2 := pathUUID(r, "paymentID")
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
		return
	}
	ctx := r.Context()
	rc, err := LoadReceipt(ctx, h.s.DB.Pool, id, "", orgID, h.s.now())
	if err != nil {
		h.fail(w, r, err, "org receipt")
		return
	}
	if rc == nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
		return
	}
	a := PanelActor(userID(r), isAdmin(r))
	if err := h.s.DB.InTx(ctx, func(tx *db.Tx) error {
		tx.Audit(audit.Entry{ActorType: a.Type, ActorID: a.ID, SourceSystem: a.Source,
			Action: "payment_receipt.viewed", EntityType: "payment", EntityID: rc.PaymentID, SubjectUserID: ptrUUID(rc.userID),
			OrgID: ptrUUID(rc.Org.ID), EventID: ptrUUID(rc.Event.ID), Details: map[string]any{"merchant_ref": rc.MerchantRef}})
		return nil
	}); err != nil {
		h.fail(w, r, err, "org receipt audit")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, rc)
}
