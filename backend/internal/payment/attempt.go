package payment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
)

// View adalah attempt pembayaran untuk peserta (tanpa data pelanggan).
type View struct {
	ID             string          `json:"id"`
	RegistrationID string          `json:"registration_id"`
	MerchantRef    string          `json:"merchant_ref"`
	Reference      *string         `json:"reference"`
	Method         string          `json:"method"`
	Status         string          `json:"status"`
	Amount         int64           `json:"amount"`
	FeeCustomer    *int64          `json:"fee_customer"`
	TotalAmount    *int64          `json:"total_amount"`
	PayCode        *string         `json:"pay_code"`
	CheckoutURL    *string         `json:"checkout_url"`
	QRString       *string         `json:"qr_string"`
	QRURL          *string         `json:"qr_url"`
	Instructions   json.RawMessage `json:"instructions"`
	ExpiresAt      *time.Time      `json:"expires_at"`
	PaidAt         *time.Time      `json:"paid_at"`
	Superseded     bool            `json:"superseded"`
	Simulated      bool            `json:"simulated"`
	RefundState    *string         `json:"refund_state"`
	CreatedAt      time.Time       `json:"created_at"`
	Warning        string          `json:"warning,omitempty"`

	// Bidang skema Payment di OpenAPI (dipakai web). Bidang lama di atas
	// (reference, amount, fee_customer, total_amount, superseded) tetap dikirim
	// untuk kompatibilitas skrip e2e dan ditandai deprecated di kontrak.
	AmountIDR      int64      `json:"amount_idr"`
	FeeCustomerIDR *int64     `json:"fee_customer_idr,omitempty"`
	TotalIDR       int64      `json:"total_idr"`
	ProviderRef    *string    `json:"provider_ref"`
	SupersededAt   *time.Time `json:"superseded_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

const viewCols = `p.id::text, p.registration_id::text, p.merchant_ref, p.provider_ref, p.method, p.status, p.amount,
	p.fee_customer, p.total_amount, p.pay_code, p.checkout_url, p.qr_string, p.qr_url, p.instructions,
	p.expires_at, p.paid_at, p.superseded_at, p.simulated, p.refund_state, p.created_at, p.updated_at`

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func scanView(row pgx.Row) (*View, error) {
	var v View
	var instr []byte
	err := row.Scan(&v.ID, &v.RegistrationID, &v.MerchantRef, &v.Reference, &v.Method, &v.Status, &v.Amount,
		&v.FeeCustomer, &v.TotalAmount, &v.PayCode, &v.CheckoutURL, &v.QRString, &v.QRURL, &instr,
		&v.ExpiresAt, &v.PaidAt, &v.SupersededAt, &v.Simulated, &v.RefundState, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		return nil, err
	}
	v.fillContract()
	if len(instr) > 0 {
		v.Instructions = instr
	} else {
		v.Instructions = json.RawMessage("[]")
	}
	return &v, nil
}

// fillContract mengisi bidang kontrak OpenAPI dari bidang internal.
func (v *View) fillContract() {
	v.Superseded = v.SupersededAt != nil
	v.AmountIDR = v.Amount
	v.FeeCustomerIDR = v.FeeCustomer
	v.ProviderRef = v.Reference
	switch {
	case v.TotalAmount != nil:
		v.TotalIDR = *v.TotalAmount
	case v.FeeCustomer != nil:
		v.TotalIDR = v.Amount + *v.FeeCustomer
	default:
		v.TotalIDR = v.Amount
	}
}

// GetView membaca attempt milik userID (userID kosong = tanpa cek pemilik).
func GetView(ctx context.Context, q queryRower, paymentID, userID string) (*View, error) {
	v, err := scanView(q.QueryRow(ctx, `SELECT `+viewCols+` FROM payments p JOIN registrations r ON r.id = p.registration_id
		WHERE p.id = $1::uuid AND ($2 = '' OR r.user_id::text = $2)`, paymentID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

// LatestForRegistration membaca attempt terbaru sebuah registrasi (untuk
// halaman /app/pendaftaran/{id}); nil bila belum ada.
func LatestForRegistration(ctx context.Context, q queryRower, regID string) (*View, error) {
	v, err := scanView(q.QueryRow(ctx, `SELECT `+viewCols+` FROM payments p WHERE p.registration_id = $1::uuid
		ORDER BY (p.status IN ('CREATING', 'UNPAID') AND p.superseded_at IS NULL) DESC, p.created_at DESC LIMIT 1`, regID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

func validIdempotencyKey(k string) bool {
	if k == "" || len(k) > 100 {
		return false
	}
	for _, c := range k {
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	return true
}

// CreateResult adalah hasil CreateAttempt.
type CreateResult struct {
	View   *View
	Status int // 201 baru, 200 attempt aktif/idempoten, 202 masih CREATING
}

const supersedeWarning = "Kode bayar sebelumnya masih aktif sampai kedaluwarsa. Jangan membayar dua kali."

// CreateAttempt membuat attempt pembayaran tanpa memegang lock selama HTTP:
// tx1 (kunci registrasi, INSERT CREATING, perpanjang hold, audit) -> HTTP
// create (15 dtk) -> tx2 (CASE status = 'CREATING' THEN 'UNPAID').
func (s *Service) CreateAttempt(ctx context.Context, userID, regID, method, idemKey string) (*CreateResult, error) {
	if s.Provider == nil {
		return nil, apiErr(http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Pembayaran online belum tersedia. Silakan coba lagi nanti.")
	}
	if !validIdempotencyKey(idemKey) {
		return nil, apiErr(http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Header Idempotency-Key wajib diisi.")
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		return nil, apiErr(http.StatusUnprocessableEntity, "METHOD_REQUIRED", "Pilih metode pembayaran.")
	}
	pool := s.DB.Pool

	// Pra-baca tanpa lock: pemilik, nominal, dan idempotensi.
	var owner, status string
	var amount int64
	err := pool.QueryRow(ctx, `SELECT user_id::text, status, amount_idr FROM registrations WHERE id = $1::uuid`, regID).
		Scan(&owner, &status, &amount)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != userID) {
		return nil, apiErr(http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
	}
	if err != nil {
		return nil, err
	}
	if v, err := s.byIdempotency(ctx, pool, regID, idemKey); err != nil || v != nil {
		if v != nil {
			return &CreateResult{View: v, Status: http.StatusOK}, nil
		}
		return nil, err
	}
	if status != "pending_payment" {
		return nil, apiErr(http.StatusConflict, "REGISTRATION_NOT_PENDING", "Pendaftaran ini tidak sedang menunggu pembayaran.")
	}
	if amount <= 0 {
		return nil, apiErr(http.StatusConflict, "FREE_EVENT", "Event ini gratis, tidak perlu pembayaran.")
	}
	// Validasi kanal di luar tx (I/O jaringan, cache 5 mnt).
	chs, err := s.Channels(ctx, amount)
	if err != nil {
		s.log().WarnContext(ctx, "payment: kanal tidak tersedia", "err", err)
		return nil, apiErr(http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Layanan pembayaran sedang tidak tersedia. Silakan coba lagi beberapa saat.")
	}
	okMethod := false
	for _, c := range chs {
		if c.Code == method {
			okMethod = true
			break
		}
	}
	if !okMethod {
		return nil, apiErr(http.StatusUnprocessableEntity, "METHOD_NOT_AVAILABLE", "Metode pembayaran ini tidak tersedia untuk nominal tersebut. Silakan pilih metode lain.")
	}

	actor := UserActor(userID)
	now := s.now()
	var (
		paymentID, merchantRef, eventTitle, eventID, custName, custEmail string
		expiresAt                                                        time.Time
		existing                                                         *View
		warning                                                          string
	)
	// tx1.
	err = s.DB.InTx(ctx, func(tx *db.Tx) error {
		existing, warning = nil, ""
		reg, err := lockReg(ctx, tx, regID)
		if err != nil {
			return err
		}
		if v, err := s.byIdempotency(ctx, tx, regID, idemKey); err != nil || v != nil {
			existing = v
			return err
		}
		if reg.Status != "pending_payment" {
			return apiErr(http.StatusConflict, "REGISTRATION_NOT_PENDING", "Pendaftaran ini tidak sedang menunggu pembayaran.")
		}
		var evStatus string
		var endsAt time.Time
		if err := tx.QueryRow(ctx, `SELECT e.status, e.ends_at, e.title, u.full_name, u.email::text
			FROM events e, users u WHERE e.id = $1::uuid AND u.id = $2::uuid`, reg.EventID, reg.UserID).
			Scan(&evStatus, &endsAt, &eventTitle, &custName, &custEmail); err != nil {
			return err
		}
		if evStatus != "published" || !now.Before(endsAt) {
			return apiErr(http.StatusConflict, "EVENT_NOT_OPEN", "Event ini tidak lagi menerima pembayaran.")
		}
		// Attempt aktif: metode sama -> kembalikan (double-click); CREATING ->
		// tunggu; UNPAID metode lain -> ganti metode (superseded).
		var activeID, activeMethod, activeStatus string
		err = tx.QueryRow(ctx, `SELECT id::text, method, status FROM payments WHERE registration_id = $1::uuid
			AND status IN ('CREATING', 'UNPAID') AND superseded_at IS NULL FOR UPDATE`, regID).Scan(&activeID, &activeMethod, &activeStatus)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		case activeMethod == method:
			existing, err = GetView(ctx, tx, activeID, "")
			return err
		case activeStatus == StatusCreating:
			return apiErr(http.StatusConflict, "PAYMENT_IN_PROGRESS", "Pembayaran sebelumnya masih diproses. Tunggu sebentar lalu muat ulang halaman.")
		default:
			if _, err := tx.Exec(ctx, `UPDATE payments SET superseded_at = now(), updated_at = now() WHERE id = $1::uuid`, activeID); err != nil {
				return err
			}
			tx.Audit(actor.entry("payment.superseded", "payment", activeID, reg, map[string]any{"new_method": method, "old_method": activeMethod}))
			warning = supersedeWarning
		}
		merchantRef = NewMerchantRef()
		expiresAt = now.Add(s.Cfg.ExpiryFor(method)).Truncate(time.Second)
		eventID = reg.EventID
		if err := tx.QueryRow(ctx, `INSERT INTO payments
				(registration_id, event_id, org_id, provider, merchant_ref, method, status, amount, idempotency_key, expires_at, next_check_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, 'CREATING', $7, $8, $9, now() + interval '1 minute')
			RETURNING id::text`, regID, reg.EventID, reg.OrgID, s.Provider.Name(), merchantRef, method, reg.AmountIDR, idemKey, expiresAt).
			Scan(&paymentID); err != nil {
			return err
		}
		amount = reg.AmountIDR
		if err := s.extendHold(ctx, tx, regID); err != nil {
			return err
		}
		tx.Audit(actor.entry("payment.create_started", "payment", paymentID, reg, map[string]any{
			"merchant_ref": merchantRef, "method": method, "amount": amount}))
		return nil
	})
	var de *Error
	if errors.As(err, &de) {
		return nil, de
	}
	if err != nil {
		// Balapan double-click: indeks unik attempt aktif / idempotensi.
		if v, verr := s.byIdempotency(ctx, pool, regID, idemKey); verr == nil && v != nil {
			return &CreateResult{View: v, Status: http.StatusOK}, nil
		}
		return nil, err
	}
	if existing != nil {
		return &CreateResult{View: existing, Status: http.StatusOK}, nil
	}

	// HTTP create (tanpa lock DB).
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.Cfg.CreateTimeout)
	txn, cerr := s.Provider.Create(cctx, CreateInput{
		Method: method, MerchantRef: merchantRef, Amount: amount,
		ItemSKU: "EV-" + strings.ToUpper(strings.ReplaceAll(eventID, "-", "")[:8]), ItemName: truncate("Tiket "+eventTitle, 100),
		CustomerName: truncate(custName, 100), CustomerEmail: custEmail,
		CallbackURL: s.Cfg.CallbackURL, ReturnURL: s.Cfg.ReturnBase.Abs("/app/pendaftaran/" + regID), ExpiresAt: expiresAt,
	})
	cancel()

	wctx := context.WithoutCancel(ctx)
	switch {
	case cerr == nil:
		// tx2.
		err = s.DB.InTx(wctx, func(tx *db.Tx) error {
			reg, err := lockReg(wctx, tx, regID)
			if err != nil {
				return err
			}
			p, err := lockPayment(wctx, tx, paymentID)
			if err != nil {
				return err
			}
			return s.storeCreated(wctx, tx, reg, p, txn, actor, "create")
		})
		if err != nil {
			return nil, err
		}
	case IsPermanent(cerr):
		s.log().WarnContext(ctx, "payment: create ditolak provider", "payment_id", paymentID, "err", cerr)
		if err := s.markCreateFailed(wctx, paymentID, "provider_rejected: "+describe(cerr), actor); err != nil {
			return nil, err
		}
		return nil, apiErr(http.StatusBadGateway, "PAYMENT_CREATE_FAILED", "Pembayaran tidak bisa dibuat dengan metode ini. Silakan pilih metode lain.")
	default:
		// Timeout/5xx/galat parse: tetap CREATING, direkonsiliasi sweeper.
		s.log().WarnContext(ctx, "payment: create belum pasti, menunggu rekonsiliasi", "payment_id", paymentID, "err", cerr)
	}
	v, err := GetView(wctx, pool, paymentID, "")
	if err != nil {
		return nil, err
	}
	v.Warning = warning
	code := http.StatusCreated
	if v.Status == StatusCreating {
		code = http.StatusAccepted
	}
	return &CreateResult{View: v, Status: code}, nil
}

func (s *Service) byIdempotency(ctx context.Context, q queryRower, regID, key string) (*View, error) {
	v, err := scanView(q.QueryRow(ctx, `SELECT `+viewCols+` FROM payments p
		WHERE p.registration_id = $1::uuid AND p.idempotency_key = $2`, regID, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

// Check menjalankan "Cek status" milik peserta (throttle 30 dtk per attempt).
func (s *Service) Check(ctx context.Context, userID, paymentID string) (*View, error) {
	v, err := GetView(ctx, s.DB.Pool, paymentID, userID)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, apiErr(http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
	}
	var merchantRef, status, provider string
	var ref *string
	var simulated bool
	err = s.DB.Pool.QueryRow(ctx, `UPDATE payments SET last_checked_at = now()
		WHERE id = $1::uuid AND (last_checked_at IS NULL OR last_checked_at < now() - interval '30 seconds')
		RETURNING merchant_ref, status, provider_ref, provider, simulated`, paymentID).Scan(&merchantRef, &status, &ref, &provider, &simulated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apiErr(http.StatusTooManyRequests, "CHECK_THROTTLED", "Status baru saja dicek. Coba lagi dalam 30 detik.")
	}
	if err != nil {
		return nil, err
	}
	if s.Provider == nil || simulated || provider == "seed" {
		return v, nil
	}
	pctx, cancel := context.WithTimeout(ctx, s.Cfg.DetailTimeout)
	defer cancel()
	var txn *Txn
	switch {
	case ref != nil && *ref != "":
		txn, err = s.Provider.Status(pctx, *ref)
	case status == StatusCreating:
		txn, err = s.Provider.Lookup(pctx, merchantRef)
	default:
		return v, nil
	}
	if err != nil {
		s.log().WarnContext(ctx, "payment: cek status gagal", "payment_id", paymentID, "err", err)
		return nil, apiErr(http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE", "Status pembayaran belum bisa dicek. Silakan coba lagi beberapa saat.")
	}
	if txn != nil {
		if _, _, err := s.ApplyProviderStatus(ctx, Update{MerchantRef: merchantRef, Reference: txn.Reference,
			Status: txn.Status, Txn: txn, Actor: UserActor(userID)}); err != nil {
			return nil, err
		}
	}
	return GetView(ctx, s.DB.Pool, paymentID, userID)
}
