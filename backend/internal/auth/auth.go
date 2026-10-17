// Package auth mengimplementasi identitas dan akses (§8.1): register + OTP
// verifikasi email, login password (throttle per akun+IP + hash dummy), refresh
// token berotasi dengan deteksi reuse, logout/logout-all, reset sandi OTP, login
// Google OIDC dengan kebijakan penautan akun, profil /me + pemberian/penarikan
// consent, batas per IP + Turnstile untuk rute pengirim email, PrincipalLoader
// (admin efektif, opsional wajib sesi Google) dan job pembersihan.
// Pemilik: A2-auth.
package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/org"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Service menangani seluruh alur auth dan /me.
type Service struct {
	db      *db.DB
	jwt     *authn.Issuer
	cfg     Config
	log     *slog.Logger
	now     func() time.Time
	cookies authn.Cookies
	sealer  *authn.Sealer
	google  *googleClient
	abuse   *abuseGuard
	// throttleKey (turunan AUTH_CODE_KEY) meng-HMAC prefix IP di login_throttle.
	throttleKey []byte
}

// New membuat Service. d.DB dan d.JWT wajib ada.
func New(d deps.Deps, cfg Config) (*Service, error) {
	if d.DB == nil || d.DB.Pool == nil {
		return nil, errors.New("auth: DB belum tersedia")
	}
	if d.JWT == nil {
		return nil, errors.New("auth: JWT issuer belum tersedia")
	}
	if len(cfg.AuthCodeKey) < 32 {
		return nil, errors.New("auth: AUTH_CODE_KEY kosong atau kurang dari 32 byte")
	}
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	now := time.Now
	if d.Clock != nil {
		now = d.Clock.Now
	}
	hc := d.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	s := &Service{
		db:          d.DB,
		jwt:         d.JWT,
		cfg:         cfg,
		log:         log,
		now:         now,
		cookies:     authn.Cookies{Secure: cfg.BaseURL.Secure()},
		abuse:       newAbuseGuard(log, cfg),
		throttleKey: authn.DeriveKey(cfg.AuthCodeKey, "login-throttle-ip"),
	}
	for _, w := range cfg.Warnings {
		log.Warn("auth: konfigurasi: " + w)
	}
	cfg.logEffective(log)
	if cfg.TurnstileEnabled() {
		s.abuse.turnstile = &turnstileVerifier{secret: cfg.TurnstileSecret, url: cfg.turnstileURL(), http: hc, log: log}
	}
	if cfg.GoogleEnabled() {
		sealer, err := authn.NewSealer(cfg.OAuthCookieKey)
		if err != nil {
			return nil, err
		}
		s.sealer = sealer
		s.google = newGoogleClient(cfg, hc)
	}
	return s, nil
}

// Register mendaftarkan rute auth dan /me. Bila dependensi atau AUTH_CODE_KEY
// belum ada, rute tetap didaftarkan tetapi menjawab 503 (fail-closed).
func Register(r *httpx.Registrar, d deps.Deps) {
	cfg, err := ConfigFromEnv(d.Cfg, os.Getenv)
	var s *Service
	if err == nil {
		s, err = New(d, cfg)
	}
	if err != nil {
		log := d.Log
		if log == nil {
			log = slog.Default()
		}
		log.Warn("auth: layanan auth nonaktif", slog.String("error", err.Error()))
		mountUnavailable(r)
		return
	}
	s.Mount(r)
}

// Hooks mengembalikan PrincipalLoader dan OrgMembership untuk middleware
// authn (dipanggil cmd/api). Mengembalikan (nil, nil) bila DB belum ada.
// ADMIN_REQUIRE_GOOGLE dibaca dari env yang sama dengan ConfigFromEnv.
func Hooks(d deps.Deps) (authn.PrincipalLoader, authn.OrgMembership) {
	if d.DB == nil || d.DB.Pool == nil {
		return nil, nil
	}
	requireGoogle, _ := AdminRequireGoogleFromEnv(os.Getenv)
	return NewLoader(d.DB.Pool, d.Cfg.AdminEmails).AllowDemo(d.Cfg.DemoMode).RequireGoogleForAdmin(requireGoogle),
		org.NewMembership(d.DB)
}

type route struct {
	method  string
	pattern string
	policy  httpx.Policy
	handler func(s *Service) http.HandlerFunc
}

// Batas per jaringan pengunjung (register, kirim ulang, lupa sandi) dihitung di
// dalam handler setelah validasi isian dan Turnstile (abuseGuard.countRequest).
func routes() []route {
	return []route{
		{http.MethodGet, "/auth/config", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleAuthConfig }},
		{http.MethodPost, "/auth/register", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleRegister }},
		{http.MethodPost, "/auth/verify-email", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleVerifyEmail }},
		{http.MethodPost, "/auth/resend-verification", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleResendVerification }},
		{http.MethodPost, "/auth/login", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleLogin }},
		{http.MethodPost, "/auth/refresh", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleRefresh }},
		{http.MethodPost, "/auth/logout", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleLogout }},
		{http.MethodPost, "/auth/logout-all", httpx.Participant, func(s *Service) http.HandlerFunc { return s.handleLogoutAll }},
		{http.MethodPost, "/auth/forgot-password", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleForgotPassword }},
		{http.MethodPost, "/auth/reset-password", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleResetPassword }},
		{http.MethodGet, "/auth/google/login", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleGoogleLogin }},
		{http.MethodGet, "/auth/google/callback", httpx.Public, func(s *Service) http.HandlerFunc { return s.handleGoogleCallback }},
		{http.MethodPost, "/auth/google/unlink", httpx.Participant, func(s *Service) http.HandlerFunc { return s.handleGoogleUnlink }},
		{http.MethodGet, "/me", httpx.Participant, func(s *Service) http.HandlerFunc { return s.handleGetMe }},
		{http.MethodPatch, "/me", httpx.Participant, func(s *Service) http.HandlerFunc { return s.handlePatchMe }},
		{http.MethodPost, "/me/consents", httpx.Participant, func(s *Service) http.HandlerFunc { return s.handleGrantConsent }},
		{http.MethodPost, "/me/consents/{purpose}/withdraw", httpx.Participant, func(s *Service) http.HandlerFunc { return s.handleWithdrawConsent }},
	}
}

// Mount mendaftarkan semua rute Service ke Registrar.
func (s *Service) Mount(r *httpx.Registrar) {
	for _, rt := range routes() {
		r.Handle(rt.method, rt.pattern, rt.policy, rt.handler(s))
	}
}

func mountUnavailable(r *httpx.Registrar) {
	unavailable := func(w http.ResponseWriter, req *http.Request) {
		httpx.Problem(w, req, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Layanan akun sedang tidak tersedia. Silakan coba lagi nanti.")
	}
	for _, rt := range routes() {
		r.Handle(rt.method, rt.pattern, rt.policy, unavailable)
	}
}

// --- helper bersama ---

// querier adalah subset pgxpool.Pool / db.Tx.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type auditEntry = audit.Entry

// entry membuat audit.Entry dengan pelaku dari context (anonymous bila belum login).
func entry(ctx context.Context, source, action string) audit.Entry {
	e := audit.Entry{ActorType: "anonymous", SourceSystem: source, Action: action}
	if a, ok := reqctx.ActorFrom(ctx); ok && a.Type != "" {
		e.ActorType, e.ActorID = a.Type, a.ID
	}
	return e
}

// userEntry membuat audit.Entry dengan subjek userID. Bila pelaku belum
// diketahui dari context, pelaku = pengguna itu sendiri.
func userEntry(ctx context.Context, source, action string, userID uuid.UUID, details map[string]any) audit.Entry {
	e := entry(ctx, source, action)
	if e.ActorType == "anonymous" {
		e.ActorType, e.ActorID = "user", userID.String()
	}
	id := userID
	e.SubjectUserID = &id
	e.EntityType, e.EntityID = "user", userID.String()
	e.Details = details
	return e
}

// auditStandalone menulis audit event keamanan gagal di tx terpisah; galat
// hanya dicatat di log (respons ke pengguna tidak berubah).
func (s *Service) auditStandalone(ctx context.Context, e audit.Entry) {
	if err := s.db.WriteAuditStandalone(ctx, e); err != nil {
		s.log.Error("auth: audit standalone gagal", slog.String("action", e.Action), slog.String("error", err.Error()))
	}
}

func (s *Service) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	s.log.Error("auth: "+op, slog.String("error", err.Error()), slog.String("request_id", reqctx.RequestID(r.Context())))
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server. Silakan coba lagi.")
}

func parseUUID(s string) uuid.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil()
	}
	return id
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

type acceptedBody struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type messageBody struct {
	Message string `json:"message"`
}

func accepted(w http.ResponseWriter, msg string) {
	httpx.JSON(w, http.StatusAccepted, acceptedBody{Status: "accepted", Message: msg})
}
