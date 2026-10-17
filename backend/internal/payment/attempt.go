package payment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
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
	// TotalPending: biaya layanan belum diketahui (attempt masih CREATING), jadi
	// total_idr baru harga tiket; UI menampilkan "Menghitung total…" (BL-65).
	TotalPending bool `json:"total_pending"`
	// UnderReview: pembayaran belum lunas sedang ditinjau panitia (mis. nominal dari
	// Tripay tidak cocok, atau status akhirnya sedang dipastikan ke Tripay; BL-58).
	UnderReview bool `json:"under_review"`

	needsReview bool
}

const viewCols = `p.id::text, p.registration_id::text, p.merchant_ref, p.provider_ref, p.method, p.status, p.amount,
	p.fee_customer, p.total_amount, p.pay_code, p.checkout_url, p.qr_string, p.qr_url, p.instructions,
	p.expires_at, p.paid_at, p.superseded_at, p.simulated, p.refund_state, p.created_at, p.updated_at, p.needs_review`

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func scanView(row pgx.Row) (*View, error) {
	var v View
	var instr []byte
	err := row.Scan(&v.ID, &v.RegistrationID, &v.MerchantRef, &v.Reference, &v.Method, &v.Status, &v.Amount,
		&v.FeeCustomer, &v.TotalAmount, &v.PayCode, &v.CheckoutURL, &v.QRString, &v.QRURL, &instr,
		&v.ExpiresAt, &v.PaidAt, &v.SupersededAt, &v.Simulated, &v.RefundState, &v.CreatedAt, &v.UpdatedAt, &v.needsReview)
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
	v.TotalPending = v.Status == StatusCreating && v.TotalAmount == nil && v.FeeCustomer == nil
	v.UnderReview = v.needsReview && v.Status != StatusPaid && v.Status != StatusRefund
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
// halaman /app/pendaftaran/{id}); nil bila belum ada. Attempt yang ditahan
// untuk ditinjau (needs_review terbuka, belum PAID/REFUND) didahulukan agar
// tidak tertutup attempt aktif lain dan peserta tidak diajak membayar ulang
// (BL-58); setelah itu attempt aktif, lalu yang terbaru.
func LatestForRegistration(ctx context.Context, q queryRower, regID string) (*View, error) {
	v, err := scanView(q.QueryRow(ctx, `SELECT `+viewCols+` FROM payments p WHERE p.registration_id = $1::uuid
		ORDER BY (p.needs_review AND p.status NOT IN ('PAID', 'REFUND')) DESC,
			(p.status IN ('CREATING', 'UNPAID') AND p.superseded_at IS NULL) DESC, p.created_at DESC LIMIT 1`, regID))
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

// AttemptRequest adalah permintaan membuat attempt pembayaran.
type AttemptRequest struct {
	UserID         string
	RegistrationID string
	Method         string
	IdempotencyKey string
	// CustomerPhone hanya dipakai untuk kanal yang mewajibkan nomor HP (requires_phone);
	// untuk kanal lain diabaikan. Diteruskan ke Tripay tanpa disimpan.
	CustomerPhone string
	// TermsVersion opsional: versi S&K yang disetujui di checkout (BL-45). Bila
	// diisi, dicatat di consents (purpose terms) sekali per registrasi dan versi.
	TermsVersion string
}

// rateLimitBackoff adalah jeda percobaan ulang create saat Tripay membalas 429
// (permintaan ditolak sebelum diproses). Variabel agar tes bisa mempercepat.
var rateLimitBackoff = []time.Duration{time.Second, 2 * time.Second}

// normalizePhone menerima nomor HP Indonesia 08xx, 628xx, atau +628xx (spasi,
// titik, dan tanda hubung diabaikan) dengan 9-13 digit dalam bentuk nasional,
// lalu mengembalikan bentuk 08xx.
func normalizePhone(raw string) (string, bool) {
	var b strings.Builder
	for i, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '.':
		default:
			return "", false
		}
	}
	n := b.String()
	switch {
	case strings.HasPrefix(n, "+62"):
		n = "0" + n[3:]
	case strings.HasPrefix(n, "62"):
		n = "0" + n[2:]
	}
	if !strings.HasPrefix(n, "08") || len(n) < 9 || len(n) > 13 {
		return "", false
	}
	return n, true
}

// digitRun menyamarkan deret angka panjang (mis. nomor HP yang mungkin dikutip
// pesan galat provider) sebelum masuk log, review_reason, atau audit.
var digitRun = regexp.MustCompile(`\+?\d[\d .-]{7,}\d`)

func redactDigits(s string) string { return digitRun.ReplaceAllString(s, "[angka disamarkan]") }

// replayAttempt menjawab permintaan yang Idempotency-Key-nya sudah pernah dipakai
// untuk registrasi yang sama (BL-63): metode berbeda atau attempt lama gagal
// dibuat -> 409 IDEMPOTENCY_KEY_REUSED (klien wajib membuat kunci baru); selain
// itu attempt lama dikembalikan (200).
func replayAttempt(v *View, method string) (*CreateResult, error) {
	switch {
	case v.Method != method:
		return nil, apiErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "Kunci permintaan ini sudah dipakai untuk metode pembayaran lain. Muat ulang halaman lalu coba lagi.")
	case v.Status == StatusCreateFailed:
		return nil, apiErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "Permintaan sebelumnya dengan kunci ini gagal. Muat ulang halaman lalu coba lagi.")
	}
	return &CreateResult{View: v, Status: http.StatusOK}, nil
}

// attemptExpiry menghitung expires_at attempt baru: durasi kanal, dipotong agar
// tahan kursi tidak melewati created_at + MaxHold (BL-64). Bila sisa waktu lebih
// pendek dari minimum kanal (+1 mnt toleransi jam), attempt ditolak 409.
func (s *Service) attemptExpiry(regCreated time.Time, method string, now time.Time) (time.Time, error) {
	exp := now.Add(s.Cfg.ExpiryFor(method))
	if s.Cfg.MaxHold > 0 {
		deadline := regCreated.Add(s.Cfg.MaxHold - s.Cfg.HoldExtra)
		if exp.After(deadline) {
			left := deadline.Sub(now)
			if left < shortestExpiry+time.Minute {
				return time.Time{}, apiErr(http.StatusConflict, "PAYMENT_WINDOW_ENDED",
					"Batas waktu pembayaran untuk pendaftaran ini sudah habis. Selesaikan kode bayar yang masih aktif, atau batalkan pendaftaran lalu daftar ulang bila kuota masih tersedia.")
			}
			if left < minExpiryFor(method)+time.Minute {
				return time.Time{}, apiErr(http.StatusConflict, "PAYMENT_WINDOW_TOO_SHORT",
					"Sisa waktu pembayaran pendaftaran ini tidak cukup untuk metode tersebut. Silakan pilih metode lain, misalnya QRIS.")
			}
			exp = deadline
		}
	}
	return exp.Truncate(time.Second), nil
}

// shortestExpiry adalah minimum expired_time terpendek di antara kanal yang dikenal (QRIS 10 mnt).
var shortestExpiry = func() time.Duration {
	d := UnknownChannelExpiry
	for _, r := range expiryRange {
		d = min(d, time.Duration(r[0])*time.Minute)
	}
	return d
}()

// createWithBackoff memanggil create; pada 429 dicoba ulang dengan jeda
// rateLimitBackoff (atau Retry-After bila lebih lama) selama ctx masih berlaku.
func (s *Service) createWithBackoff(ctx context.Context, in CreateInput) (*Txn, error) {
	txn, err := s.Provider.Create(ctx, in)
	for _, wait := range rateLimitBackoff {
		if !IsRateLimited(err) {
			break
		}
		wait = max(wait, RetryAfter(err))
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return txn, err
		case <-t.C:
		}
		// Timer dan batas waktu bisa siap bersamaan (select memilih acak): jangan
		// memulai percobaan dengan context yang sudah habis; galat 429 terakhir dipakai.
		if ctx.Err() != nil {
			return txn, err
		}
		txn, err = s.Provider.Create(ctx, in)
	}
	return txn, err
}

// CreateAttempt membuat attempt tanpa nomor HP (lihat Create).
func (s *Service) CreateAttempt(ctx context.Context, userID, regID, method, idemKey string) (*CreateResult, error) {
	return s.Create(ctx, AttemptRequest{UserID: userID, RegistrationID: regID, Method: method, IdempotencyKey: idemKey})
}

// Create membuat attempt pembayaran tanpa memegang lock selama HTTP:
// tx1 (kunci registrasi, batas attempt dan tahan kursi, INSERT CREATING,
// perpanjang hold, audit) -> HTTP create (15 dtk; 429 dicoba ulang) -> tx2
// (CASE status = 'CREATING' THEN 'UNPAID').
func (s *Service) Create(ctx context.Context, req AttemptRequest) (*CreateResult, error) {
	userID, regID, idemKey := req.UserID, req.RegistrationID, req.IdempotencyKey
	if s.Provider == nil {
		return nil, apiErr(http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Pembayaran online belum tersedia. Silakan coba lagi nanti.")
	}
	if !validIdempotencyKey(idemKey) {
		return nil, apiErr(http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Header Idempotency-Key wajib diisi.")
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		return nil, apiErr(http.StatusUnprocessableEntity, "METHOD_REQUIRED", "Pilih metode pembayaran.")
	}
	termsVersion, ok := NormalizeTermsVersion(req.TermsVersion)
	if !ok {
		return nil, errInvalidTerms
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
			return replayAttempt(v, method)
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
		if IsAuthError(err) {
			s.log().ErrorContext(ctx, "payment: Tripay menolak kredensial merchant (401/403); periksa TRIPAY_API_KEY, TRIPAY_MERCHANT_CODE, dan TRIPAY_BASE_URL", "err", err)
		} else {
			s.log().WarnContext(ctx, "payment: kanal tidak tersedia", "err", err)
		}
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
	// Nomor HP hanya untuk kanal yang mewajibkannya (BL-02); kanal lain mengabaikannya.
	phone := ""
	if phoneRequired[method] {
		if strings.TrimSpace(req.CustomerPhone) == "" {
			return nil, apiErr(http.StatusUnprocessableEntity, "PHONE_REQUIRED", "Nomor HP wajib diisi untuk metode pembayaran ini.")
		}
		var ok bool
		if phone, ok = normalizePhone(req.CustomerPhone); !ok {
			return nil, apiErr(http.StatusUnprocessableEntity, "INVALID_PHONE", "Nomor HP tidak valid. Gunakan format 08xx atau +62 dengan 9 sampai 13 digit.")
		}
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
		// Persetujuan S&K checkout (opsional, BL-45); registrasi sudah dikunci di atas.
		if termsVersion != "" {
			if _, err := RecordTermsConsent(ctx, tx, reg.UserID, reg.OrgID, reg.EventID, reg.ID, termsVersion, actor); err != nil {
				return err
			}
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
		}
		// Tripay sudah melaporkan uang untuk attempt sebelumnya tetapi belum bisa
		// diterapkan (ditahan untuk ditinjau, BL-58): kode bayar baru ditolak agar
		// peserta tidak membayar dua kali sebelum panitia memutuskan.
		var held bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payments WHERE registration_id = $1::uuid
			AND needs_review AND review_reason = ANY($2::text[]))`, regID, heldReasons).Scan(&held); err != nil {
			return err
		}
		if held {
			return apiErr(http.StatusConflict, "PAYMENT_UNDER_REVIEW",
				"Pembayaran Anda sebelumnya sedang ditinjau panitia. Jangan membayar lagi; hubungi panitia event bila perlu bantuan.")
		}
		// Batas attempt per registrasi (BL-64); attempt yang gagal dibuat tidak dihitung.
		if s.Cfg.MaxAttempts > 0 {
			var attempts int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM payments WHERE registration_id = $1::uuid
				AND status <> 'CREATE_FAILED'`, regID).Scan(&attempts); err != nil {
				return err
			}
			if attempts >= s.Cfg.MaxAttempts {
				return apiErr(http.StatusConflict, "PAYMENT_ATTEMPTS_EXCEEDED",
					"Anda sudah mencapai batas pembuatan kode bayar untuk pendaftaran ini. Selesaikan pembayaran dengan kode yang masih aktif, atau tunggu sampai kedaluwarsa lalu daftar ulang.")
			}
		}
		if expiresAt, err = s.attemptExpiry(reg.CreatedAt, method, now); err != nil {
			return err
		}
		if activeID != "" {
			if _, err := tx.Exec(ctx, `UPDATE payments SET superseded_at = now(), updated_at = now() WHERE id = $1::uuid`, activeID); err != nil {
				return err
			}
			tx.Audit(actor.entry("payment.superseded", "payment", activeID, reg, map[string]any{"new_method": method, "old_method": activeMethod}))
			warning = supersedeWarning
		}
		merchantRef = NewMerchantRef()
		eventID = reg.EventID
		// sandbox: mode Tripay saat attempt dibuat (bukti bayar dan laporan memisahkan
		// pembayaran sandbox dari uang sungguhan setelah beralih ke produksi).
		if err := tx.QueryRow(ctx, `INSERT INTO payments
				(registration_id, event_id, org_id, provider, merchant_ref, method, status, amount, idempotency_key, expires_at, next_check_at, sandbox)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, 'CREATING', $7, $8, $9, now() + interval '1 minute', $10)
			RETURNING id::text`, regID, reg.EventID, reg.OrgID, s.Provider.Name(), merchantRef, method, reg.AmountIDR, idemKey, expiresAt,
			s.Cfg.Mode() == platform.PaymentModeSandbox).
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
			return replayAttempt(v, method)
		}
		return nil, err
	}
	if existing != nil {
		return replayAttempt(existing, method)
	}

	// HTTP create (tanpa lock DB).
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.Cfg.CreateTimeout)
	txn, cerr := s.createWithBackoff(cctx, CreateInput{
		Method: method, MerchantRef: merchantRef, Amount: amount,
		ItemSKU: "EV-" + strings.ToUpper(strings.ReplaceAll(eventID, "-", "")[:8]), ItemName: truncate("Tiket "+eventTitle, 100),
		CustomerName: truncate(custName, 100), CustomerEmail: custEmail, CustomerPhone: phone,
		CallbackURL: s.Cfg.CallbackURL, ReturnURL: s.Cfg.ReturnBase.Abs("/app/pendaftaran/" + regID), ExpiresAt: expiresAt,
	})
	cancel()
	reason := describe(cerr)
	if phone != "" {
		reason = redactDigits(reason)
	}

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
	case IsAuthError(cerr):
		// Kredensial merchant ditolak (BL-63): masalah konfigurasi, bukan metode.
		s.log().ErrorContext(ctx, "payment: Tripay menolak kredensial merchant (401/403); periksa TRIPAY_API_KEY, TRIPAY_MERCHANT_CODE, dan TRIPAY_BASE_URL",
			"payment_id", paymentID, "err", reason)
		if err := s.markCreateFailed(wctx, paymentID, "provider_auth_failed: "+reason, actor); err != nil {
			return nil, err
		}
		return nil, apiErr(http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Pembayaran online sedang tidak tersedia. Silakan coba lagi nanti.")
	case IsRateLimited(cerr):
		// Masih 429 setelah dicoba ulang: transaksi belum dibuat Tripay.
		s.log().WarnContext(ctx, "payment: create dibatasi laju oleh provider", "payment_id", paymentID, "err", reason)
		if err := s.markCreateFailed(wctx, paymentID, "provider_rate_limited: "+reason, actor); err != nil {
			return nil, err
		}
		return nil, &Error{Status: http.StatusServiceUnavailable, Code: "PAYMENT_BUSY", RetryAfter: 30,
			Detail: "Layanan pembayaran sedang sibuk. Silakan coba lagi dalam 30 detik."}
	case IsPermanent(cerr):
		s.log().WarnContext(ctx, "payment: create ditolak provider", "payment_id", paymentID, "err", reason)
		if err := s.markCreateFailed(wctx, paymentID, "provider_rejected: "+reason, actor); err != nil {
			return nil, err
		}
		return nil, apiErr(http.StatusBadGateway, "PAYMENT_CREATE_FAILED", "Pembayaran tidak bisa dibuat dengan metode ini. Silakan pilih metode lain.")
	default:
		// Timeout/5xx/galat parse: tetap CREATING, direkonsiliasi sweeper.
		s.log().WarnContext(ctx, "payment: create belum pasti, menunggu rekonsiliasi", "payment_id", paymentID, "err", reason)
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
		return nil, &Error{Status: http.StatusTooManyRequests, Code: "CHECK_THROTTLED", RetryAfter: 30,
			Detail: "Status baru saja dicek. Coba lagi dalam 30 detik."}
	}
	if err != nil {
		return nil, err
	}
	if s.Provider == nil || simulated || provider == "seed" || provider == ProviderManual {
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
