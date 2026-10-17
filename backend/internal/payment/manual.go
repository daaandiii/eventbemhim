package payment

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/ledger"
)

// Pembayaran manual (BL-47): uang tunai atau transfer yang diterima langsung
// oleh panitia (meja registrasi, atau saat Tripay gangguan). Dicatat sebagai
// payments provider "manual" berstatus PAID, rinciannya di manual_payments,
// lalu melewati konfirmasi yang sama dengan PAID dari Tripay
// (confirmRegistration): tiket terbit, outbox payment.received, ticket_income
// di buku kas, dan audit. Bukti (nomor kuitansi atau referensi transfer) dan
// catatan wajib; keduanya teks bebas panitia sehingga tidak masuk audit,
// outbox, maupun log.

// ProviderManual adalah payments.provider untuk pembayaran manual.
const ProviderManual = "manual"

// Kanal pembayaran manual (manual_payments.channel) dan kodenya di payments.method.
const (
	ManualCash           = "cash"
	ManualTransfer       = "transfer"
	MethodManualCash     = "MANUAL_CASH"
	MethodManualTransfer = "MANUAL_TRANSFER"
)

// Batas isian pembayaran manual (sama dengan CHECK manual_payments di 00092).
const (
	ManualProofMin = 3
	ManualProofMax = 100
	ManualNoteMax  = 500
)

// ManualPayment (skema ManualPaymentCreate) adalah isian panitia.
type ManualPayment struct {
	Method string `json:"method"` // cash | transfer
	Proof  string `json:"proof"`  // nomor kuitansi atau referensi bukti transfer
	Note   string `json:"note"`
}

func hasControl(s string, allowNewline bool) bool {
	for _, r := range s {
		if allowNewline && (r == '\n' || r == '\r') {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return true
		}
	}
	return false
}

// Normalize merapikan lalu memvalidasi isian. Galat berupa *Error 422.
func (m ManualPayment) Normalize() (ManualPayment, error) {
	m.Method = strings.ToLower(strings.TrimSpace(m.Method))
	m.Proof = strings.Join(strings.Fields(m.Proof), " ")
	m.Note = strings.TrimSpace(m.Note)
	switch {
	case m.Method != ManualCash && m.Method != ManualTransfer:
		return m, apiErr(http.StatusUnprocessableEntity, "INVALID_METHOD", "Metode pembayaran manual harus cash (tunai) atau transfer.")
	case utf8.RuneCountInString(m.Proof) < ManualProofMin || utf8.RuneCountInString(m.Proof) > ManualProofMax || hasControl(m.Proof, false):
		return m, apiErr(http.StatusUnprocessableEntity, "PROOF_REQUIRED", "Bukti pembayaran wajib diisi: nomor kuitansi atau referensi transfer, 3 sampai 100 karakter.")
	case m.Note == "" || utf8.RuneCountInString(m.Note) > ManualNoteMax || hasControl(m.Note, true):
		return m, apiErr(http.StatusUnprocessableEntity, "NOTE_REQUIRED", "Catatan wajib diisi (maksimal 500 karakter).")
	}
	return m, nil
}

// ManualMethodCode memetakan kanal manual ke kode payments.method.
func ManualMethodCode(channel string) string {
	if channel == ManualTransfer {
		return MethodManualTransfer
	}
	return MethodManualCash
}

// ManualResult (skema ManualPaymentResult) adalah hasil pencatatan pembayaran manual.
type ManualResult struct {
	PaymentID          string    `json:"payment_id"`
	MerchantRef        string    `json:"merchant_ref"`
	RegistrationID     string    `json:"registration_id"`
	RegistrationStatus string    `json:"registration_status"`
	Method             string    `json:"method"`
	AmountIDR          int64     `json:"amount_idr"`
	PaidAt             time.Time `json:"paid_at"`
	// SupersededAttempts: kode bayar Tripay peserta yang masih aktif dan kini dibatalkan.
	SupersededAttempts int    `json:"superseded_attempts"`
	Warning            string `json:"warning,omitempty"`
}

const manualSupersedeWarning = "Kode bayar Tripay peserta yang masih aktif sudah dibatalkan di sistem. Minta peserta tidak membayarnya; bila tetap dibayar, pembayaran itu tercatat sebagai pengecualian pembayaran ganda."

// ConfirmManual mencatat pembayaran manual untuk registrasi pending_payment di
// dalam tx pemanggil, lalu mengonfirmasi registrasi lewat jalur yang sama
// dengan PAID Tripay.
//
//   - orgID tidak kosong: registrasi wajib milik org itu (selain itu 404).
//   - Urutan kunci baku: registrasi (FOR UPDATE) -> payments -> event (FOR SHARE).
//     Pemanggil yang sudah mengunci event (mis. pendaftaran di tempat) aman
//     memanggilnya untuk registrasi yang baru dibuat di tx yang sama.
//   - Galat domain berupa *Error: 404 NOT_FOUND, 409 REGISTRATION_NOT_PENDING,
//     409 FREE_EVENT, 409 EVENT_NOT_OPEN, 422 dari ManualPayment.Normalize.
func ConfirmManual(ctx context.Context, tx *db.Tx, orgID, regID string, in ManualPayment, a Actor, now time.Time) (*ManualResult, error) {
	m, err := in.Normalize()
	if err != nil {
		return nil, err
	}
	reg, err := lockReg(ctx, tx, regID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apiErr(http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
	}
	if err != nil {
		return nil, err
	}
	if orgID != "" && reg.OrgID != orgID {
		return nil, apiErr(http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
	}
	if reg.Status != "pending_payment" {
		return nil, apiErr(http.StatusConflict, "REGISTRATION_NOT_PENDING", "Pendaftaran ini tidak sedang menunggu pembayaran.")
	}
	if reg.AmountIDR <= 0 {
		return nil, apiErr(http.StatusConflict, "FREE_EVENT", "Event ini gratis, tidak perlu pembayaran.")
	}
	var active int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM payments WHERE registration_id = $1::uuid
		AND status IN ('CREATING', 'UNPAID') AND superseded_at IS NULL`, reg.ID).Scan(&active); err != nil {
		return nil, err
	}
	p := &payRow{RegistrationID: reg.ID, EventID: reg.EventID, OrgID: reg.OrgID, MerchantRef: NewMerchantRef(),
		Provider: ProviderManual, Method: ManualMethodCode(m.Method), Status: StatusPaid, Amount: reg.AmountIDR, CreatedAt: now}
	if err := tx.QueryRow(ctx, `INSERT INTO payments
			(registration_id, event_id, org_id, provider, merchant_ref, method, status, amount,
			 fee_merchant, fee_customer, total_fee, total_amount, amount_received, paid_at, sandbox, simulated)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, 'PAID', $7, 0, 0, 0, $7, $7, $8, false, false)
		RETURNING id::text`, reg.ID, reg.EventID, reg.OrgID, ProviderManual, p.MerchantRef, p.Method, p.Amount, now).
		Scan(&p.ID); err != nil {
		return nil, err
	}
	recorder := ""
	if a.Type == "user" || a.Type == "admin" {
		recorder = a.ID
	}
	if _, err := tx.Exec(ctx, `INSERT INTO manual_payments (payment_id, channel, proof, note, recorded_by)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid)`, p.ID, m.Method, m.Proof, m.Note, nullable(recorder)); err != nil {
		return nil, err
	}
	desc := "Pemasukan tunai " + p.MerchantRef
	if m.Method == ManualTransfer {
		desc = "Pemasukan transfer manual " + p.MerchantRef
	}
	if _, _, err := ledger.Insert(ctx, tx, ledger.Entry{OrgID: p.OrgID, EventID: p.EventID, Amount: p.Amount,
		Direction: ledger.DirIn, Kind: ledger.KindTicketIncome, SourceType: ledger.SourcePayment, SourceID: p.ID,
		Description: desc, CreatedBy: recorder, OccurredAt: now}); err != nil {
		return nil, err
	}
	// Event dikunci terakhir (urutan baku); event batal/tutup tidak menerima pembayaran.
	var evStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM events WHERE id = $1::uuid FOR SHARE`, reg.EventID).Scan(&evStatus); err != nil {
		return nil, err
	}
	if evStatus != "published" {
		return nil, apiErr(http.StatusConflict, "EVENT_NOT_OPEN", "Event ini tidak lagi menerima pembayaran.")
	}
	// Aksi sama dengan PAID Tripay (aktivitas peserta: "Pembayaran diterima"); pembeda
	// ada di aktor (panitia, sumber panel) dan details.provider.
	tx.Audit(a.entry("payment.paid", "payment", p.ID, reg, map[string]any{
		"merchant_ref": p.MerchantRef, "provider": ProviderManual, "method": p.Method, "amount": p.Amount,
		"superseded_attempts": active}))
	if err := confirmRegistration(ctx, tx, reg, p, a, "registration.confirmed"); err != nil {
		return nil, err
	}
	res := &ManualResult{PaymentID: p.ID, MerchantRef: p.MerchantRef, RegistrationID: reg.ID, RegistrationStatus: "confirmed",
		Method: p.Method, AmountIDR: p.Amount, PaidAt: now.UTC(), SupersededAttempts: active}
	if active > 0 {
		res.Warning = manualSupersedeWarning
	}
	return res, nil
}

func isAdmin(r *http.Request) bool {
	p, ok := authn.PrincipalFrom(r.Context())
	return ok && p.IsAdmin
}

// manualPayment: POST /orgs/{orgID}/registrations/{registrationId}/manual-payment.
// Panitia mengonfirmasi pembayaran tunai/transfer untuk registrasi yang masih
// menunggu pembayaran. Klik ganda aman: permintaan kedua mendapat 409
// REGISTRATION_NOT_PENDING tanpa pembayaran baru.
func (h *handler) manualPayment(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := pathUUID(r, "orgID")
	regID, ok2 := pathUUID(r, "registrationId")
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
		return
	}
	var in ManualPayment
	if !httpx.DecodeOrProblem(w, r, &in) {
		return
	}
	if _, err := in.Normalize(); err != nil {
		h.fail(w, r, err, "manual-payment")
		return
	}
	ctx := r.Context()
	actor := PanelActor(userID(r), isAdmin(r))
	var res *ManualResult
	err := h.s.DB.InTx(ctx, func(tx *db.Tx) error {
		var err error
		res, err = ConfirmManual(ctx, tx, orgID, regID, in, actor, h.s.now())
		return err
	})
	if err != nil {
		h.fail(w, r, err, "manual-payment")
		return
	}
	httpx.JSON(w, http.StatusCreated, res)
}
