package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// MaxCallbackBytes membatasi body callback Tripay (64 KiB).
const MaxCallbackBytes = 64 << 10

// NewService membuat Service dari deps dan env (TRIPAY_*). Tidak memvalidasi
// keamanan konfigurasi callback (lihat Register dan Config.Validate).
func NewService(d deps.Deps) *Service {
	cfg := ConfigFromEnv(os.Getenv, d.Cfg.PublicBaseURL)
	s := &Service{DB: d.DB, Cfg: cfg, Log: d.Log, Provider: NewTripayProvider(cfg), TrustedProxies: d.Cfg.EdgeSubnets}
	if d.Clock != nil {
		s.Now = d.Clock.Now
	}
	return s
}

// Register mendaftarkan rute pembayaran. Konfigurasi Tripay yang tidak aman
// (Config.Validate, BL-04) membuat api menolak start: panic saat merangkai rute,
// sama seperti rute tanpa policy.
func Register(r *httpx.Registrar, d deps.Deps) {
	s := NewService(d)
	if err := s.Cfg.Validate(); err != nil {
		s.log().Error("payment: konfigurasi Tripay tidak aman; api menolak start", "error", err.Error())
		panic("payment: konfigurasi Tripay tidak aman: " + err.Error())
	}
	for _, w := range s.Cfg.Warnings() {
		s.log().Warn("payment: " + w)
	}
	if len(s.Cfg.CallbackIPAllowlist) > 0 && len(s.TrustedProxies) == 0 {
		s.log().Warn("payment: TRIPAY_CALLBACK_IP_ALLOWLIST aktif tetapi EDGE_SUBNET kosong; alamat callback terbaca sebagai alamat proxy sehingga callback Tripay bisa ditolak")
	}
	if s.Provider == nil {
		s.log().Warn("payment: TRIPAY_* belum lengkap; pembayaran online nonaktif")
	} else {
		s.log().Info("payment: Tripay aktif", "mode", s.Cfg.Mode(), "callback_verify", s.Cfg.CallbackVerify,
			"ip_allowlist", len(s.Cfg.CallbackIPAllowlist) > 0)
	}
	Routes(r, s)
}

// CreateRateLimit membatasi POST /registrations/{id}/payments per pengguna (BL-64).
const (
	CreateRateLimit  = 10
	CreateRateWindow = time.Minute
)

// Routes mendaftarkan rute untuk Service s (dipakai Register dan tes).
func Routes(r *httpx.Registrar, s *Service) {
	h := &handler{s: s, createLimiter: httprate.NewRateLimiter(CreateRateLimit, CreateRateWindow,
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			httpx.Problem(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan pembayaran. Silakan coba lagi sebentar lagi.")
		}))}
	r.Handle(http.MethodGet, "/payments/channels", httpx.Public, h.channels)
	r.Handle(http.MethodGet, "/payments/mode", httpx.Public, h.mode)
	r.Handle(http.MethodPost, "/registrations/{id}/payments", httpx.Participant, h.create)
	r.Handle(http.MethodGet, "/payments/{id}", httpx.Participant, h.get)
	r.Handle(http.MethodPost, "/payments/{id}/check", httpx.Participant, h.check)
	r.Handle(http.MethodGet, "/payments/{id}/receipt", httpx.Participant, h.receipt)
	r.Handle(http.MethodPost, "/payments/callback/tripay", httpx.HMACTripay, h.callback)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/payments/{paymentID}/receipt", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.orgReceipt)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/registrations/{registrationId}/manual-payment", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.manualPayment)
	// Antrean pembayaran perlu ditinjau dan rekonsiliasi harian (BL-58).
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/payments/review", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.reviews)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/payments/{paymentID}/review", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara), h.review)
	r.Handle(http.MethodGet, "/admin/payments/review", httpx.Admin, h.adminReviews)
	r.Handle(http.MethodGet, "/admin/payments/reconciliations", httpx.Admin, h.adminReconciliations)
	r.Handle(http.MethodPost, "/admin/payments/reconciliations", httpx.Admin, h.adminRunReconciliation)
}

type handler struct {
	s             *Service
	createLimiter *httprate.RateLimiter
}

// auditSampler membatasi entri audit untuk callback bersignature salah (sec-m9, OWASP API4).
// Tanpa batas, banjir callback palsu dari banyak IP menulis satu entri audit berantai per
// permintaan (semua append audit diserialisasi lewat audit_head). Jumlah yang ditahan ikut
// dicatat di entri berikutnya (suppressed_since_last).
type auditSampler struct {
	mu         sync.Mutex
	every      time.Duration
	last       time.Time
	suppressed int64
}

// invalidSignatureAudit: maksimal satu entri payment.callback_rejected per menit per proses.
var invalidSignatureAudit = &auditSampler{every: time.Minute}

// allow mengembalikan true (beserta jumlah yang ditahan sejak entri terakhir) bila entri
// audit boleh ditulis pada waktu now.
func (a *auditSampler) allow(now time.Time) (bool, int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.last.IsZero() && !now.Before(a.last) && now.Sub(a.last) < a.every {
		a.suppressed++
		return false, 0
	}
	n := a.suppressed
	a.last, a.suppressed = now, 0
	return true, n
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error, op string) {
	var de *Error
	if errors.As(err, &de) {
		switch {
		case de.RetryAfter > 0:
			w.Header().Set("Retry-After", strconv.Itoa(de.RetryAfter))
		case de.Status == http.StatusTooManyRequests:
			w.Header().Set("Retry-After", "30")
		}
		httpx.Problem(w, r, de.Status, de.Code, de.Detail)
		return
	}
	h.s.log().ErrorContext(r.Context(), "payment: "+op, "err", err)
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan. Silakan coba lagi.")
}

func userID(r *http.Request) string {
	if p, ok := authn.PrincipalFrom(r.Context()); ok {
		return p.UserID.String()
	}
	return ""
}

func pathUUID(r *http.Request, name string) (string, bool) {
	u, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return "", false
	}
	return u.String(), true
}

func (h *handler) channels(w http.ResponseWriter, r *http.Request) {
	var amount int64
	if v := r.URL.Query().Get("amount"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_AMOUNT", "Parameter amount tidak valid.")
			return
		}
		amount = n
	}
	chs, err := h.s.Channels(r.Context(), amount)
	if err != nil {
		if IsAuthError(err) {
			h.s.log().ErrorContext(r.Context(), "payment: Tripay menolak kredensial merchant (401/403); periksa TRIPAY_API_KEY, TRIPAY_MERCHANT_CODE, dan TRIPAY_BASE_URL", "err", err)
		} else {
			h.s.log().WarnContext(r.Context(), "payment: kanal", "err", err)
		}
		httpx.Problem(w, r, http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Daftar metode pembayaran belum bisa dimuat. Silakan coba lagi beberapa saat.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": h.s.Cfg.ViewChannels(chs, amount), "payment_mode": h.s.Cfg.Mode()})
}

// mode menyajikan mode pembayaran (sandbox | production) tanpa memanggil Tripay,
// untuk banner global dan halaman yang tidak memuat daftar kanal (BL-11).
func (h *handler) mode(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{"payment_mode": h.s.Cfg.Mode()})
}

type createReq struct {
	Method string `json:"method"`
	// CustomerPhone opsional: hanya dipakai kanal requires_phone, selain itu diabaikan.
	CustomerPhone *string `json:"customer_phone"`
	// TermsVersion opsional: versi S&K yang disetujui (centang "tiket tidak dapat di-refund").
	TermsVersion *string `json:"terms_version"`
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	regID, ok := pathUUID(r, "id")
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
		return
	}
	if h.createLimiter != nil && h.createLimiter.RespondOnLimit(w, r, "payment-create:"+userID(r)) {
		return
	}
	var in createReq
	if !httpx.DecodeOrProblem(w, r, &in) {
		return
	}
	req := AttemptRequest{UserID: userID(r), RegistrationID: regID, Method: in.Method,
		IdempotencyKey: strings.TrimSpace(r.Header.Get("Idempotency-Key"))}
	if in.CustomerPhone != nil {
		req.CustomerPhone = *in.CustomerPhone
	}
	if in.TermsVersion != nil {
		req.TermsVersion = *in.TermsVersion
	}
	res, err := h.s.Create(r.Context(), req)
	if err != nil {
		h.fail(w, r, err, "create")
		return
	}
	httpx.JSON(w, res.Status, res.View)
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(r, "id")
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
		return
	}
	v, err := GetView(r.Context(), h.s.DB.Pool, id, userID(r))
	if err != nil {
		h.fail(w, r, err, "get")
		return
	}
	if v == nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *handler) check(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(r, "id")
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
		return
	}
	v, err := h.s.Check(r.Context(), userID(r), id)
	if err != nil {
		h.fail(w, r, err, "check")
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func tripayReply(w http.ResponseWriter, status int, success bool, msg string) {
	body := map[string]any{"success": success}
	if msg != "" {
		body["message"] = msg
	}
	httpx.JSON(w, status, body)
}

// callbackSource mengembalikan alamat penuh pengirim callback: RemoteAddr, atau
// entri X-Forwarded-For paling kanan yang tidak tepercaya bila RemoteAddr berada
// di subnet proxy tepercaya (EDGE_SUBNET). Algoritmanya sama dengan
// reqctx.ClientIPMiddleware, tetapi tanpa pemotongan /24 atau /48 agar allowlist
// bisa dicocokkan per alamat (BL-62).
func (s *Service) callbackSource(r *http.Request) (netip.Addr, bool) {
	parse := func(v string) (netip.Addr, bool) {
		v = strings.TrimSpace(v)
		if host, _, err := net.SplitHostPort(v); err == nil {
			v = host
		}
		a, err := netip.ParseAddr(strings.Trim(v, "[]"))
		if err != nil {
			return netip.Addr{}, false
		}
		return a.Unmap().WithZone(""), true
	}
	trusted := func(a netip.Addr) bool {
		for _, p := range s.TrustedProxies {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	remote, ok := parse(r.RemoteAddr)
	if !ok || !trusted(remote) {
		return remote, ok
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		if a, ok := parse(parts[i]); ok && !trusted(a) {
			return a, true
		}
	}
	return remote, true
}

// ipAllowed: allowlist kosong = semua diterima (log saja). Terisi = hanya alamat
// yang tercakup salah satu entri (IP tunggal atau CIDR), dicocokkan penuh.
func (s *Service) ipAllowed(a netip.Addr, ok bool) bool {
	if len(s.Cfg.CallbackIPAllowlist) == 0 {
		return true
	}
	if !ok {
		return false
	}
	for _, p := range s.Cfg.CallbackIPAllowlist {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ipRejectAudit: maksimal satu entri payment.callback_rejected (ip_not_allowed) per menit per proses.
var ipRejectAudit = &auditSampler{every: time.Minute}

// callback menerima callback Tripay: body mentah dibatasi 64 KiB, signature
// diverifikasi atas byte mentah (hmac.Equal), X-Callback-Event harus
// payment_status, semua callback disimpan di payment_callbacks. Balasan: 200
// success:true (diproses/duplikat/usang/orphan), 401 signature salah, 5xx
// galat transien.
func (h *handler) callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := h.s
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxCallbackBytes))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			tripayReply(w, http.StatusRequestEntityTooLarge, false, "Payload too large")
			return
		}
		tripayReply(w, http.StatusBadRequest, false, "Unreadable body")
		return
	}
	if s.Provider == nil {
		tripayReply(w, http.StatusServiceUnavailable, false, "Not configured")
		return
	}
	src, srcOK := s.callbackSource(r)
	sum := sha256.Sum256(body)
	cb, perr := s.Provider.ParseCallback(r.Header, body)
	rec := callbackRecord{event: r.Header.Get("X-Callback-Event"), sha: hex.EncodeToString(sum[:]), body: body,
		valid: !errors.Is(perr, ErrInvalidSignature)}
	if cb != nil {
		rec.merchantRef, rec.reference, rec.status = cb.MerchantRef, cb.Reference, cb.Status
	}
	cbID, err := s.saveCallback(ctx, rec)
	if err != nil {
		s.log().ErrorContext(ctx, "payment: simpan callback", "err", err)
		tripayReply(w, http.StatusServiceUnavailable, false, "Temporary error")
		return
	}
	if !s.ipAllowed(src, srcOK) {
		// BL-62: allowlist terisi = tolak 403. Sweeper tetap merekonsiliasi status
		// lewat transaction/detail, jadi salah konfigurasi tidak menghilangkan pembayaran.
		s.finishCallback(ctx, cbID, "", "rejected", "ip_not_allowed")
		if perr == nil {
			// Bertanda tangan valid (Tripay atau pemegang kunci): alamat penuh dicatat
			// agar allowlist/rantai proxy bisa diperiksa.
			s.log().ErrorContext(ctx, "payment: callback bertanda tangan valid dari alamat di luar TRIPAY_CALLBACK_IP_ALLOWLIST ditolak; periksa allowlist dan rantai proxy",
				"ip", src.String(), "merchant_ref", rec.merchantRef)
		} else {
			s.log().WarnContext(ctx, "payment: callback dari alamat di luar allowlist ditolak", "ip", reqctx.TruncateIP(src.String()))
		}
		if ok, suppressed := ipRejectAudit.allow(s.now()); ok {
			if err := s.DB.WriteAuditStandalone(ctx, audit.Entry{ActorType: "provider", ActorID: "tripay", SourceSystem: "tripay",
				Action: "payment.callback_rejected", EntityType: "payment_callback", EntityID: cbID,
				Details: map[string]any{"reason": "ip_not_allowed", "signature_valid": perr == nil, "suppressed_since_last": suppressed}}); err != nil {
				s.log().ErrorContext(ctx, "payment: audit callback ditolak", "err", err)
			}
		}
		tripayReply(w, http.StatusForbidden, false, "Forbidden")
		return
	}
	switch {
	case errors.Is(perr, ErrInvalidSignature):
		s.finishCallback(ctx, cbID, "", "rejected", "invalid_signature")
		// Audit disampel (PLAN §8.5: counter + sampel); baris payment_callbacks tetap per permintaan.
		if ok, suppressed := invalidSignatureAudit.allow(s.now()); ok {
			if err := s.DB.WriteAuditStandalone(ctx, audit.Entry{ActorType: "provider", ActorID: "tripay", SourceSystem: "tripay",
				Action: "payment.callback_rejected", EntityType: "payment_callback", EntityID: cbID,
				Details: map[string]any{"reason": "invalid_signature", "body_sha256": rec.sha, "suppressed_since_last": suppressed}}); err != nil {
				s.log().ErrorContext(ctx, "payment: audit callback ditolak", "err", err)
			}
		}
		tripayReply(w, http.StatusUnauthorized, false, "Invalid signature")
		return
	case errors.Is(perr, ErrUnsupportedEvent):
		s.finishCallback(ctx, cbID, "", "rejected", "unsupported_event")
		tripayReply(w, http.StatusBadRequest, false, "Unrecognized callback event")
		return
	case perr != nil:
		s.finishCallback(ctx, cbID, "", "rejected", "malformed")
		tripayReply(w, http.StatusBadRequest, false, "Invalid payload")
		return
	}

	txn := cb.Txn
	if s.Cfg.CallbackVerify == "detail" && cb.Reference != "" {
		dctx, cancel := context.WithTimeout(ctx, s.Cfg.DetailTimeout)
		d, err := s.Provider.Status(dctx, cb.Reference)
		cancel()
		if err != nil {
			s.finishCallback(ctx, cbID, "", "error", "detail_unavailable")
			tripayReply(w, http.StatusServiceUnavailable, false, "Temporary error")
			return
		}
		txn = *d
		if txn.MerchantRef == "" {
			txn.MerchantRef = cb.MerchantRef
		}
	}
	outcome, paymentID, err := s.ApplyProviderStatus(ctx, Update{MerchantRef: txn.MerchantRef, Reference: txn.Reference,
		Status: txn.Status, Txn: &txn, Actor: ActorProvider})
	if err != nil {
		s.log().ErrorContext(ctx, "payment: proses callback", "err", err, "merchant_ref", cb.MerchantRef)
		s.finishCallback(ctx, cbID, "", "error", "transient")
		tripayReply(w, http.StatusServiceUnavailable, false, "Temporary error")
		return
	}
	s.finishCallback(ctx, cbID, paymentID, string(outcome), "")
	if outcome == OutcomeOrphan {
		s.log().WarnContext(ctx, "payment: callback orphan", "merchant_ref", cb.MerchantRef, "reference", cb.Reference)
	}
	// Alamat penuh pengirim callback bertanda tangan valid dicatat agar operator bisa
	// memastikan IP resmi Tripay sebelum mengisi TRIPAY_CALLBACK_IP_ALLOWLIST (BL-62).
	s.log().InfoContext(ctx, "payment: callback Tripay diproses", "ip", src.String(), "outcome", string(outcome),
		"merchant_ref", cb.MerchantRef)
	tripayReply(w, http.StatusOK, true, "")
}

type callbackRecord struct {
	event, merchantRef, reference, status, sha string
	body                                       []byte
	valid                                      bool
}

func (s *Service) saveCallback(ctx context.Context, c callbackRecord) (string, error) {
	payload := "{}"
	// Body tanpa signature valid tidak disimpan isinya (hanya sha256).
	if c.valid && json.Valid(c.body) && len(c.body) > 0 && c.body[0] == '{' {
		payload = string(c.body)
	}
	var id string
	err := s.DB.Pool.QueryRow(ctx, `INSERT INTO payment_callbacks
			(provider, callback_event, merchant_ref, provider_ref, status, signature_valid, body_sha256, payload)
		VALUES ('tripay', $1, $2, $3, $4, $5, $6, $7::jsonb) RETURNING id::text`,
		nullable(truncate(c.event, 64)), nullable(truncate(c.merchantRef, 64)), nullable(truncate(c.reference, 64)),
		nullable(truncate(c.status, 32)), c.valid, c.sha, payload).Scan(&id)
	return id, err
}

func (s *Service) finishCallback(ctx context.Context, id, paymentID, outcome, errText string) {
	if _, err := s.DB.Pool.Exec(context.WithoutCancel(ctx), `UPDATE payment_callbacks SET outcome = $2, error = $3,
			payment_id = $4::uuid, processed_at = now() WHERE id = $1::uuid`,
		id, outcome, nullable(errText), nullable(paymentID)); err != nil {
		s.log().ErrorContext(ctx, "payment: update callback", "err", err)
	}
}
