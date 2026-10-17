package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// MaxCallbackBytes membatasi body callback Tripay (64 KiB).
const MaxCallbackBytes = 64 << 10

// NewService membuat Service dari deps dan env (TRIPAY_*).
func NewService(d deps.Deps) *Service {
	cfg := ConfigFromEnv(os.Getenv, d.Cfg.PublicBaseURL)
	s := &Service{DB: d.DB, Cfg: cfg, Log: d.Log, Provider: NewTripayProvider(cfg)}
	if d.Clock != nil {
		s.Now = d.Clock.Now
	}
	return s
}

// Register mendaftarkan rute pembayaran.
func Register(r *httpx.Registrar, d deps.Deps) {
	s := NewService(d)
	if s.Provider == nil && s.Log != nil {
		s.Log.Warn("payment: TRIPAY_* belum lengkap; pembayaran online nonaktif")
	}
	Routes(r, s)
}

// Routes mendaftarkan rute untuk Service s (dipakai Register dan tes).
func Routes(r *httpx.Registrar, s *Service) {
	h := &handler{s: s}
	r.Handle(http.MethodGet, "/payments/channels", httpx.Public, h.channels)
	r.Handle(http.MethodPost, "/registrations/{id}/payments", httpx.Participant, h.create)
	r.Handle(http.MethodGet, "/payments/{id}", httpx.Participant, h.get)
	r.Handle(http.MethodPost, "/payments/{id}/check", httpx.Participant, h.check)
	r.Handle(http.MethodPost, "/payments/callback/tripay", httpx.HMACTripay, h.callback)
}

type handler struct {
	s *Service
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
		if de.Status == http.StatusTooManyRequests {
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
		h.s.log().WarnContext(r.Context(), "payment: kanal", "err", err)
		httpx.Problem(w, r, http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Daftar metode pembayaran belum bisa dimuat. Silakan coba lagi beberapa saat.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": h.s.Cfg.ViewChannels(chs, amount)})
}

type createReq struct {
	Method string `json:"method"`
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	regID, ok := pathUUID(r, "id")
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
		return
	}
	var in createReq
	if !httpx.DecodeOrProblem(w, r, &in) {
		return
	}
	res, err := h.s.CreateAttempt(r.Context(), userID(r), regID, in.Method, strings.TrimSpace(r.Header.Get("Idempotency-Key")))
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

// ipAllowed: allowlist kosong = log-only (selalu true). IP di reqctx sudah
// dipotong (/24 atau /48), jadi alamat allowlist dipotong dengan cara sama.
func (s *Service) ipAllowed(ctx context.Context) bool {
	if len(s.Cfg.CallbackIPAllowlist) == 0 {
		return true
	}
	got := reqctx.ClientIP(ctx)
	for _, p := range s.Cfg.CallbackIPAllowlist {
		if reqctx.TruncateIP(p.Addr().String()) == got {
			return true
		}
	}
	return false
}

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
	if !s.ipAllowed(ctx) {
		// Log-only: IP sudah dipotong dan bisa berada di balik proxy.
		s.log().WarnContext(ctx, "payment: callback dari IP di luar allowlist", "ip", reqctx.ClientIP(ctx))
	}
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
