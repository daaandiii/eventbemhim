package payment

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"sort"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/events/seats"
	"github.com/daaandiii/eventbemhim/backend/internal/ledger"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// Service adalah inti domain pembayaran.
type Service struct {
	DB       *db.DB
	Provider Provider // nil = Tripay belum dikonfigurasi
	Cfg      Config
	Log      *slog.Logger
	Now      func() time.Time
	// TrustedProxies adalah subnet proxy tepercaya (EDGE_SUBNET) untuk membaca
	// alamat penuh pengirim callback dari X-Forwarded-For (allowlist IP, BL-62).
	TrustedProxies []netip.Prefix
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

// Actor adalah pelaku perubahan untuk audit.
type Actor struct {
	Type   string
	ID     string
	Source string
}

var (
	// ActorProvider: perubahan dari callback Tripay.
	ActorProvider = Actor{Type: "provider", ID: "tripay", Source: "tripay"}
	// ActorSweeper: perubahan dari sweeper worker.
	ActorSweeper = Actor{Type: "system", ID: "payment-sweeper", Source: "worker:payment-sweeper"}
)

// UserActor adalah pelaku pengguna (peserta) lewat API core.
func UserActor(id string) Actor { return Actor{Type: "user", ID: id, Source: "core"} }

// Error adalah galat domain yang dipetakan ke Problem HTTP. RetryAfter (detik)
// dikirim sebagai header Retry-After bila > 0.
type Error struct {
	Status     int
	Code       string
	Detail     string
	RetryAfter int
}

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

func apiErr(status int, code, detail string) *Error {
	return &Error{Status: status, Code: code, Detail: detail}
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(v int64, ok bool) any {
	if !ok {
		return nil
	}
	return v
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func ptrUUID(s string) *uuid.UUID {
	u, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &u
}

// NewMerchantRef membuat merchant_ref 'EBH-' + 32 hex UUIDv7.
func NewMerchantRef() string {
	u := uuid.NewV7()
	return "EBH-" + hex.EncodeToString(u[:])
}

// regRow adalah registrasi yang dikunci.
type regRow struct {
	ID                 string
	EventID            string
	OrgID              string
	UserID             string
	Status             string
	ConfirmedPaymentID *string
	AmountIDR          int64
	HoldUntil          *time.Time
	CreatedAt          time.Time
}

func lockReg(ctx context.Context, tx *db.Tx, id string) (*regRow, error) {
	var r regRow
	err := tx.QueryRow(ctx, `SELECT id::text, event_id::text, org_id::text, user_id::text, status,
			confirmed_payment_id::text, amount_idr, hold_until, created_at
		FROM registrations WHERE id = $1::uuid FOR UPDATE`, id).
		Scan(&r.ID, &r.EventID, &r.OrgID, &r.UserID, &r.Status, &r.ConfirmedPaymentID, &r.AmountIDR, &r.HoldUntil, &r.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// payRow adalah payment yang dikunci.
type payRow struct {
	ID             string
	RegistrationID string
	EventID        string
	OrgID          string
	MerchantRef    string
	ProviderRef    *string
	Provider       string
	Method         string
	Status         string
	Amount         int64
	FeeMerchant    *int64
	Simulated      bool
	ExpiresAt      *time.Time
	SupersededAt   *time.Time
	CreatedAt      time.Time
	NeedsReview    bool    // tanda "perlu ditinjau" saat baris dikunci (BL-58)
	ReviewReason   *string // alasan tanda; juga alasan CREATE_FAILED bila tidak ditandai
}

const payCols = `id::text, registration_id::text, event_id::text, org_id::text, merchant_ref, provider_ref, provider,
	method, status, amount, fee_merchant, simulated, expires_at, superseded_at, created_at, needs_review, review_reason`

func scanPay(row pgx.Row) (*payRow, error) {
	var p payRow
	err := row.Scan(&p.ID, &p.RegistrationID, &p.EventID, &p.OrgID, &p.MerchantRef, &p.ProviderRef, &p.Provider,
		&p.Method, &p.Status, &p.Amount, &p.FeeMerchant, &p.Simulated, &p.ExpiresAt, &p.SupersededAt, &p.CreatedAt,
		&p.NeedsReview, &p.ReviewReason)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func lockPayment(ctx context.Context, tx *db.Tx, id string) (*payRow, error) {
	return scanPay(tx.QueryRow(ctx, `SELECT `+payCols+` FROM payments WHERE id = $1::uuid FOR UPDATE`, id))
}

func (a Actor) entry(action, entityType, entityID string, reg *regRow, details map[string]any) audit.Entry {
	e := audit.Entry{ActorType: a.Type, ActorID: a.ID, SourceSystem: a.Source, Action: action,
		EntityType: entityType, EntityID: entityID, Details: details}
	if reg != nil {
		e.SubjectUserID, e.OrgID, e.EventID = ptrUUID(reg.UserID), ptrUUID(reg.OrgID), ptrUUID(reg.EventID)
	}
	return e
}

// extendHold memperpanjang hold kursi: max(expires_at attempt yang masih bisa
// dibayar) + 15 mnt, paling jauh created_at + MaxHold (BL-64). Hold yang sudah
// ada tidak pernah diperpendek (registrasi sudah dikunci pemanggil).
func (s *Service) extendHold(ctx context.Context, tx *db.Tx, regID string) error {
	var maxHold any // NULL = tanpa batas
	if s.Cfg.MaxHold > 0 {
		maxHold = s.Cfg.MaxHold.Seconds()
	}
	_, err := tx.Exec(ctx, `UPDATE registrations r SET hold_until = GREATEST(COALESCE(r.hold_until, now()),
			LEAST(sub.until, r.created_at + make_interval(secs => $3::double precision))), updated_at = now()
		FROM (SELECT max(expires_at) + make_interval(secs => $2) AS until FROM payments
		      WHERE registration_id = $1::uuid AND status IN ('CREATING', 'UNPAID') AND expires_at IS NOT NULL) sub
		WHERE r.id = $1::uuid AND r.status = 'pending_payment' AND sub.until IS NOT NULL`,
		regID, s.Cfg.HoldExtra.Seconds(), maxHold)
	return err
}

// Outcome adalah hasil ApplyProviderStatus.
type Outcome string

// Nilai Outcome (juga disimpan di payment_callbacks.outcome).
const (
	OutcomeProcessed Outcome = "processed"
	OutcomeDuplicate Outcome = "duplicate"
	OutcomeStale     Outcome = "stale"
	OutcomeOrphan    Outcome = "orphan"
	OutcomeRejected  Outcome = "rejected"
)

// Update adalah status dari provider (callback, sweeper, atau cek manual).
type Update struct {
	MerchantRef string
	Reference   string
	Status      string
	Txn         *Txn // nominal/kode bayar bila tersedia
	Actor       Actor
}

// ApplyProviderStatus adalah SATU-SATUNYA jalur perubahan status dari
// provider. Idempoten: status sama = duplicate, transisi mundur = stale.
func (s *Service) ApplyProviderStatus(ctx context.Context, u Update) (Outcome, string, error) {
	outcome := OutcomeOrphan
	var paymentID string
	err := s.DB.InTx(ctx, func(tx *db.Tx) error {
		outcome, paymentID = OutcomeOrphan, ""
		var regID string
		err := tx.QueryRow(ctx, `SELECT id::text, registration_id::text FROM payments
			WHERE ($1 <> '' AND merchant_ref = $1) OR ($2 <> '' AND provider_ref = $2)
			ORDER BY (merchant_ref = $1) DESC LIMIT 1`, u.MerchantRef, u.Reference).Scan(&paymentID, &regID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		reg, err := lockReg(ctx, tx, regID)
		if err != nil {
			return err
		}
		p, err := lockPayment(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		outcome, err = s.apply(ctx, tx, reg, p, u)
		return err
	})
	if err != nil {
		return "", paymentID, err
	}
	return outcome, paymentID, nil
}

func (s *Service) apply(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, u Update) (Outcome, error) {
	st := strings.ToUpper(strings.TrimSpace(u.Status))
	ref := u.Reference
	if ref == "" && u.Txn != nil {
		ref = u.Txn.Reference
	}
	switch st {
	case StatusPaid:
		return s.applyPaid(ctx, tx, reg, p, u, ref)
	case StatusExpired, StatusFailed:
		if p.Status != StatusCreating && p.Status != StatusUnpaid {
			// Konfirmasi status akhir dari Tripay menutup tanda tinjauan attempt yang
			// kedaluwarsa tanpa kepastian (mis. provider_unreachable, BL-58).
			if p.Status == StatusExpired || p.Status == StatusFailed || p.Status == StatusCreateFailed {
				if err := autoResolve(ctx, tx, reg, p, ResolutionProviderExpired, u.Actor); err != nil {
					return "", err
				}
			}
			if p.Status == st {
				return OutcomeDuplicate, nil
			}
			return OutcomeStale, nil
		}
		if _, err := tx.Exec(ctx, `UPDATE payments SET status = $2, provider_ref = COALESCE(provider_ref, $3),
				next_check_at = NULL, updated_at = now() WHERE id = $1::uuid`, p.ID, st, nullable(ref)); err != nil {
			return "", err
		}
		action := "payment.failed"
		if st == StatusExpired {
			action = "payment.expired"
			if err := tx.Emit(outbox.Event{Type: "payment.expired", AggregateType: "payment", AggregateID: p.ID,
				Payload: map[string]any{"payment_id": p.ID}}); err != nil {
				return "", err
			}
		}
		tx.Audit(u.Actor.entry(action, "payment", p.ID, reg, map[string]any{"from": p.Status, "merchant_ref": p.MerchantRef}))
		p.Status = st
		if err := autoResolve(ctx, tx, reg, p, ResolutionProviderExpired, u.Actor); err != nil {
			return "", err
		}
		return OutcomeProcessed, nil
	case StatusRefund:
		return s.applyRefund(ctx, tx, reg, p, u, ref)
	case StatusUnpaid:
		if p.Status == StatusUnpaid {
			return OutcomeDuplicate, nil
		}
		if p.Status != StatusCreating {
			return OutcomeStale, nil
		}
		if u.Txn == nil {
			u.Txn = &Txn{Reference: ref}
		}
		if err := s.storeCreated(ctx, tx, reg, p, u.Txn, u.Actor, "reconcile"); err != nil {
			return "", err
		}
		return OutcomeProcessed, nil
	}
	s.log().WarnContext(ctx, "payment: status provider tidak dikenal", "status", st, "payment_id", p.ID)
	return OutcomeStale, nil
}

// storeCreated menyimpan detail respons create dan menaikkan CREATING ->
// UNPAID (tidak pernah menurunkan status yang sudah maju: tx2 terlambat aman).
func (s *Service) storeCreated(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, t *Txn, a Actor, via string) error {
	instr := []byte("null")
	if len(t.Instructions) > 0 {
		instr, _ = json.Marshal(t.Instructions)
	}
	mismatch := t.HasAmounts && t.TotalAmount-t.FeeCustomer != p.Amount
	if mismatch {
		s.log().WarnContext(ctx, "payment: nominal create tidak cocok", "payment_id", p.ID,
			"amount", p.Amount, "total_amount", t.TotalAmount, "fee_customer", t.FeeCustomer)
	}
	var status string
	err := tx.QueryRow(ctx, `UPDATE payments SET
			provider_ref = COALESCE(provider_ref, $2), pay_code = COALESCE($3, pay_code),
			checkout_url = COALESCE($4, checkout_url), qr_string = COALESCE($5, qr_string), qr_url = COALESCE($6, qr_url),
			instructions = COALESCE($7::jsonb, instructions),
			fee_merchant = COALESCE($8, fee_merchant), fee_customer = COALESCE($9, fee_customer),
			total_fee = COALESCE($10, total_fee), total_amount = COALESCE($11, total_amount),
			amount_received = COALESCE($12, amount_received), expires_at = COALESCE($13, expires_at),
			status = CASE WHEN status = 'CREATING' THEN 'UNPAID' ELSE status END,
			next_check_at = CASE WHEN status IN ('CREATING', 'UNPAID') THEN LEAST(COALESCE($13, expires_at), now() + interval '10 minutes') ELSE next_check_at END,
			updated_at = now()
		WHERE id = $1::uuid RETURNING status`,
		p.ID, nullable(t.Reference), nullable(t.PayCode), nullable(firstNonEmpty(t.CheckoutURL, t.PayURL)),
		nullable(t.QRString), nullable(t.QRURL), nullJSON(instr),
		nullInt(t.FeeMerchant, t.HasAmounts), nullInt(t.FeeCustomer, t.HasAmounts), nullInt(t.TotalFee, t.HasAmounts),
		nullInt(t.TotalAmount, t.HasAmounts), nullInt(t.AmountReceived, t.HasAmounts), nullTime(t.ExpiresAt)).Scan(&status)
	if err != nil {
		return err
	}
	// Nominal transaksi yang dibuat Tripay tidak sama dengan harga: ditandai (tanda
	// ringan, BL-58) hanya selama attempt belum lunas; PAID tetap dicek nominalnya.
	if mismatch && (status == StatusUnpaid || status == StatusCreating) {
		if _, err := flagReview(ctx, tx, p, ReviewCreateAmountMismatch); err != nil {
			return err
		}
	}
	if err := s.extendHold(ctx, tx, reg.ID); err != nil {
		return err
	}
	tx.Audit(a.entry("payment.created", "payment", p.ID, reg, map[string]any{
		"merchant_ref": p.MerchantRef, "reference": t.Reference, "method": p.Method, "amount": p.Amount,
		"total_amount": t.TotalAmount, "status": status, "via": via}))
	// Instruksi bayar baru tersedia: hanya transisi CREATING -> UNPAID untuk attempt
	// yang masih berlaku (bukan superseded, registrasi masih menunggu pembayaran).
	if p.Status == StatusCreating && status == StatusUnpaid && p.SupersededAt == nil && reg.Status == "pending_payment" {
		if err := tx.Emit(outbox.Event{Type: outbox.PaymentPending, AggregateType: "payment", AggregateID: p.ID,
			Payload: map[string]any{"payment_id": p.ID}}); err != nil {
			return err
		}
	}
	return nil
}

func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return string(b)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// amountMismatch: cek nominal total_amount - fee_customer == amount dan
// amount_received == total_amount - total_fee.
func amountMismatch(t *Txn, amount int64) bool {
	return t.TotalAmount-t.FeeCustomer != amount || (t.HasReceived && t.AmountReceived != t.TotalAmount-t.TotalFee)
}

func (s *Service) applyPaid(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, u Update, ref string) (Outcome, error) {
	if p.Status == StatusPaid || p.Status == StatusRefund {
		return OutcomeDuplicate, nil
	}
	if t := u.Txn; t != nil && t.HasAmounts && amountMismatch(t, p.Amount) {
		// Nominal tidak cocok (BL-58): ditandai sekali lalu ditahan dari polling sweeper
		// (heldReasons) sampai panitia memutuskan. Audit hanya saat tanda berubah,
		// sehingga callback ulang dan cek status tidak menulis audit berulang.
		changed, err := flagReview(ctx, tx, p, ReviewAmountMismatch)
		if err != nil {
			return "", err
		}
		if changed {
			tx.Audit(u.Actor.entry("payment.amount_mismatch", "payment", p.ID, reg, map[string]any{
				"expected_amount": p.Amount, "total_amount": t.TotalAmount, "fee_customer": t.FeeCustomer,
				"total_fee": t.TotalFee, "amount_received": t.AmountReceived}))
		}
		return OutcomeRejected, nil
	}
	if err := s.recordPaid(ctx, tx, reg, p, u.Txn, ref, u.Actor); err != nil {
		return "", err
	}
	if err := autoResolve(ctx, tx, reg, p, ResolutionProviderPaid, u.Actor); err != nil {
		return "", err
	}
	return s.decidePaid(ctx, tx, reg, p, u.Actor)
}

// recordPaid mencatat pembayaran lunas (registrasi dan payment sudah dikunci
// pemanggil): status PAID dengan nominal dari provider, ledger (pemasukan tiket
// = harga, biaya Tripay bila > 0), dan audit payment.paid. p.Status menjadi PAID.
func (s *Service) recordPaid(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, t *Txn, ref string, a Actor) error {
	paidAt := s.now()
	hasAmounts := t != nil && t.HasAmounts
	var tt Txn
	if t != nil {
		tt = *t
		if !t.PaidAt.IsZero() {
			paidAt = t.PaidAt
		}
	}
	var feeMerchant int64
	err := tx.QueryRow(ctx, `UPDATE payments SET status = 'PAID', paid_at = $2, provider_ref = COALESCE(provider_ref, $3),
			fee_merchant = COALESCE($4, fee_merchant), fee_customer = COALESCE($5, fee_customer),
			total_fee = COALESCE($6, total_fee), total_amount = COALESCE($7, total_amount),
			amount_received = COALESCE($8, amount_received), next_check_at = NULL, updated_at = now()
		WHERE id = $1::uuid RETURNING COALESCE(fee_merchant, 0)`,
		p.ID, paidAt, nullable(ref), nullInt(tt.FeeMerchant, hasAmounts), nullInt(tt.FeeCustomer, hasAmounts),
		nullInt(tt.TotalFee, hasAmounts), nullInt(tt.TotalAmount, hasAmounts), nullInt(tt.AmountReceived, hasAmounts)).Scan(&feeMerchant)
	if err != nil {
		return err
	}
	// Setiap PAID terverifikasi selalu tercatat di ledger: ticket_income =
	// harga tiket, fee = fee_merchant bila > 0.
	if _, _, err := ledger.Insert(ctx, tx, ledger.Entry{OrgID: p.OrgID, EventID: p.EventID, Amount: p.Amount,
		Direction: ledger.DirIn, Kind: ledger.KindTicketIncome, SourceType: ledger.SourcePayment, SourceID: p.ID,
		Description: "Pemasukan tiket " + p.MerchantRef, OccurredAt: paidAt}); err != nil {
		return err
	}
	if feeMerchant > 0 {
		if _, _, err := ledger.Insert(ctx, tx, ledger.Entry{OrgID: p.OrgID, EventID: p.EventID, Amount: feeMerchant,
			Direction: ledger.DirOut, Kind: ledger.KindFee, SourceType: ledger.SourcePayment, SourceID: p.ID,
			Description: "Biaya Tripay " + p.MerchantRef, OccurredAt: paidAt}); err != nil {
			return err
		}
	}
	tx.Audit(a.entry("payment.paid", "payment", p.ID, reg, map[string]any{
		"merchant_ref": p.MerchantRef, "reference": ref, "from": p.Status, "amount": p.Amount, "fee_merchant": feeMerchant}))
	p.Status = StatusPaid
	return nil
}

// decidePaid menentukan nasib registrasi untuk payment yang baru dicatat PAID.
// Event dikunci terakhir (urutan baku).
func (s *Service) decidePaid(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, a Actor) (Outcome, error) {
	late := reg.Status == "expired" || reg.Status == "cancelled"
	lockMode := "FOR SHARE"
	if late {
		lockMode = "FOR UPDATE"
	}
	var evStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM events WHERE id = $1::uuid `+lockMode, p.EventID).
		Scan(&evStatus); err != nil {
		return "", err
	}
	switch {
	case evStatus == "cancelled":
		return OutcomeProcessed, s.createRefund(ctx, tx, reg, p, "event_cancelled", a)
	case reg.Status == "pending_payment":
		return OutcomeProcessed, s.confirm(ctx, tx, reg, p, a, "registration.confirmed")
	case late:
		var dup bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM registrations WHERE event_id = $1::uuid AND user_id = $2::uuid
				AND id <> $3::uuid AND status IN ('pending_payment', 'confirmed'))`, p.EventID, reg.UserID, reg.ID).Scan(&dup); err != nil {
			return "", err
		}
		if dup {
			return OutcomeProcessed, s.createRefund(ctx, tx, reg, p, "duplicate_payment", a)
		}
		eventUUID, err := uuid.Parse(p.EventID)
		if err != nil {
			return "", err
		}
		// PAID terlambat: jendela daftar diabaikan (pembayaran dimulai saat
		// jendela masih terbuka), kursi dan status published tetap dicek.
		_, err = seats.Acquire(ctx, tx, eventUUID, s.now(), seats.IgnoreWindow())
		switch {
		case errors.Is(err, seats.ErrFull), errors.Is(err, seats.ErrNotPublished):
			return OutcomeProcessed, s.createRefund(ctx, tx, reg, p, "late_payment_full", a)
		case err != nil:
			return "", err
		}
		return OutcomeProcessed, s.confirm(ctx, tx, reg, p, a, "payment.late_accepted")
	case reg.Status == "confirmed" && reg.ConfirmedPaymentID != nil && *reg.ConfirmedPaymentID == p.ID:
		return OutcomeProcessed, nil
	default: // confirmed lewat payment lain, atau sudah refunded
		return OutcomeProcessed, s.createRefund(ctx, tx, reg, p, "duplicate_payment", a)
	}
}

func (s *Service) confirm(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, a Actor, action string) error {
	return confirmRegistration(ctx, tx, reg, p, a, action)
}

// confirmRegistration adalah satu-satunya jalur konfirmasi registrasi berbayar
// (PAID dari Tripay maupun pembayaran manual panitia): registrasi confirmed,
// attempt aktif lain superseded, outbox ticket.requested + payment.received, audit.
func confirmRegistration(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, a Actor, action string) error {
	if _, err := tx.Exec(ctx, `UPDATE registrations SET status = 'confirmed', confirmed_payment_id = $2::uuid,
			confirmed_at = now(), hold_until = NULL, updated_at = now() WHERE id = $1::uuid`, reg.ID, p.ID); err != nil {
		return err
	}
	// Attempt lain yang masih aktif ditandai superseded (bila tetap dibayar -> refund duplicate_payment).
	if _, err := tx.Exec(ctx, `UPDATE payments SET superseded_at = now(), updated_at = now()
		WHERE registration_id = $1::uuid AND id <> $2::uuid AND status IN ('CREATING', 'UNPAID') AND superseded_at IS NULL`,
		reg.ID, p.ID); err != nil {
		return err
	}
	if err := tx.Emit(outbox.Event{Type: "ticket.requested", AggregateType: "registration", AggregateID: reg.ID,
		Payload: map[string]any{"registration_id": reg.ID}}); err != nil {
		return err
	}
	// Bukti bayar: hanya PAID yang mengonfirmasi registrasi (termasuk diterima
	// terlambat). PAID yang berujung refund mengemisi refund.created.
	if err := tx.Emit(outbox.Event{Type: outbox.PaymentReceived, AggregateType: "payment", AggregateID: p.ID,
		Payload: map[string]any{"payment_id": p.ID}}); err != nil {
		return err
	}
	tx.Audit(a.entry(action, "registration", reg.ID, reg, map[string]any{"payment_id": p.ID, "from": reg.Status}))
	return nil
}

// createRefund mencatat refund pending dari mesin status (PAID yang tidak bisa
// mengonfirmasi registrasi): refund.created ikut diemisi (lihat insertPendingRefund).
func (s *Service) createRefund(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, reason string, a Actor) error {
	_, _, err := insertPendingRefund(ctx, tx, reg, p, reason, "", a)
	return err
}

func (s *Service) applyRefund(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, u Update, ref string) (Outcome, error) {
	if p.Status == StatusRefund {
		return OutcomeDuplicate, nil
	}
	if p.Status != StatusPaid {
		// Tripay melaporkan refund untuk attempt yang tidak tercatat lunas: ditandai
		// sekali dan ditahan dari polling sweeper sampai ditinjau (BL-58).
		changed, err := flagReview(ctx, tx, p, ReviewRefundWithoutPaid)
		if err != nil {
			return "", err
		}
		if changed {
			tx.Audit(u.Actor.entry("payment.refund_unexpected", "payment", p.ID, reg, map[string]any{"from": p.Status}))
		}
		return OutcomeStale, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE payments SET status = 'REFUND', refund_state = 'completed',
			provider_ref = COALESCE(provider_ref, $2), updated_at = now() WHERE id = $1::uuid`, p.ID, nullable(ref)); err != nil {
		return "", err
	}
	var refundID string
	if err := tx.QueryRow(ctx, `INSERT INTO refunds (payment_id, registration_id, event_id, org_id, amount, reason, status, method, note, completed_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 'provider_refund', 'completed', 'tripay', 'Refund oleh Tripay', now())
		ON CONFLICT (payment_id) DO UPDATE SET status = 'completed', completed_at = COALESCE(refunds.completed_at, now()),
			method = COALESCE(refunds.method, 'tripay'), updated_at = now()
		RETURNING id::text`, p.ID, reg.ID, p.EventID, p.OrgID, p.Amount).Scan(&refundID); err != nil {
		return "", err
	}
	ledgerID, err := ledger.RecordRefund(ctx, tx, refundID, p.ID, p.Amount, "", "Refund oleh Tripay")
	if err != nil {
		return "", err
	}
	if err := tx.Emit(outboxRefund(outbox.RefundCompleted, refundID)); err != nil {
		return "", err
	}
	details := map[string]any{"refund_id": refundID, "ledger_entry_id": ledgerID, "amount": p.Amount}
	if reg.ConfirmedPaymentID != nil && *reg.ConfirmedPaymentID == p.ID {
		var ticketID, ticketStatus string
		err := tx.QueryRow(ctx, `SELECT id::text, status FROM tickets WHERE registration_id = $1::uuid FOR UPDATE`, reg.ID).
			Scan(&ticketID, &ticketStatus)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		var attended bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attendances WHERE registration_id = $1::uuid)`, reg.ID).Scan(&attended); err != nil {
			return "", err
		}
		if ticketStatus == "used" || attended {
			// Sudah hadir: registrasi tetap confirmed, ditandai untuk ditinjau.
			if _, err := flagReview(ctx, tx, p, ReviewRefundAfterAttendance); err != nil {
				return "", err
			}
			details["attended"] = true
		} else {
			if _, err := tx.Exec(ctx, `UPDATE registrations SET status = 'refunded', refunded_at = now(), updated_at = now()
				WHERE id = $1::uuid`, reg.ID); err != nil {
				return "", err
			}
			if ticketID != "" && ticketStatus == "issued" {
				if _, err := tx.Exec(ctx, `UPDATE tickets SET status = 'void', voided_at = now(), void_reason = 'refunded',
						version = version + 1, updated_at = now() WHERE id = $1::uuid`, ticketID); err != nil {
					return "", err
				}
				if err := tx.Emit(outbox.Event{Type: "ticket.revoked", AggregateType: "ticket", AggregateID: ticketID,
					Payload: map[string]any{"ticket_id": ticketID}}); err != nil {
					return "", err
				}
				details["ticket_id"] = ticketID
			}
			tx.Audit(u.Actor.entry("registration.refunded", "registration", reg.ID, reg, map[string]any{"payment_id": p.ID}))
		}
	}
	tx.Audit(u.Actor.entry("payment.refunded", "payment", p.ID, reg, details))
	return OutcomeProcessed, nil
}

// markCreateFailed menandai attempt CREATING sebagai CREATE_FAILED (tidak
// menyentuh attempt yang sudah maju).
func (s *Service) markCreateFailed(ctx context.Context, paymentID, reason string, a Actor) error {
	return s.DB.InTx(ctx, func(tx *db.Tx) error {
		var regID string
		if err := tx.QueryRow(ctx, `SELECT registration_id::text FROM payments WHERE id = $1::uuid`, paymentID).Scan(&regID); err != nil {
			return err
		}
		reg, err := lockReg(ctx, tx, regID)
		if err != nil {
			return err
		}
		p, err := lockPayment(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		if p.Status != StatusCreating {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE payments SET status = CASE WHEN status = 'CREATING' THEN 'CREATE_FAILED' ELSE status END,
				review_reason = COALESCE(review_reason, $2), next_check_at = NULL, updated_at = now() WHERE id = $1::uuid`,
			paymentID, truncate(reason, 200)); err != nil {
			return err
		}
		tx.Audit(a.entry("payment.create_failed", "payment", paymentID, reg, map[string]any{"merchant_ref": p.MerchantRef, "reason": truncate(reason, 200)}))
		return nil
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// ErrNotConfigured dikembalikan bila provider belum dikonfigurasi.
var ErrNotConfigured = errors.New("payment: provider belum dikonfigurasi")

// Channels mengembalikan kanal aktif yang lolos allowlist dan (bila amount >
// 0) rentang minimum/maksimum. Mode allowlist "*" menampilkan semua kanal aktif
// dari Tripay (kecuali yang wajib nomor HP), diurutkan QRIS, virtual account,
// e-wallet, lainnya, lalu gerai ritel paling akhir.
func (s *Service) Channels(ctx context.Context, amount int64) ([]Channel, error) {
	if s.Provider == nil {
		return nil, ErrNotConfigured
	}
	all, err := s.Provider.Channels(ctx)
	if err != nil {
		return nil, err
	}
	allowed := map[string]int{}
	for i, c := range s.Cfg.ChannelsAllowlist {
		allowed[c] = i
	}
	out := make([]Channel, 0, len(all))
	for _, c := range all {
		if !c.Active {
			continue
		}
		if s.Cfg.ChannelsAllowAll {
			if phoneRequired[c.Code] {
				continue
			}
		} else if _, ok := allowed[c.Code]; !ok {
			continue
		}
		if amount > 0 && ((c.MinAmount > 0 && amount < c.MinAmount) || (c.MaxAmount > 0 && amount > c.MaxAmount)) {
			continue
		}
		out = append(out, c)
	}
	if s.Cfg.ChannelsAllowAll {
		sort.SliceStable(out, func(i, j int) bool { return channelRank(out[i]) < channelRank(out[j]) })
		return out, nil
	}
	// Urutan mengikuti allowlist.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && allowed[out[j].Code] < allowed[out[j-1].Code]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// channelRank menentukan urutan kanal pada mode allowlist "*": QRIS lebih dulu,
// lalu virtual account, e-wallet, kanal lain, dan gerai ritel paling akhir
// (BL-66). Urutan Tripay dipertahankan di dalam kelompok yang sama.
func channelRank(c Channel) int { return groupRank[GroupKey(c)] }

func describe(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprint(err)
}
