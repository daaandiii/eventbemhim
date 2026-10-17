package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/httprate"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Anti-penyalahgunaan rute publik pengirim email (BL-40): batas per IP di
// aplikasi (melengkapi batas per menit di gateway) dan Cloudflare Turnstile.
// Juga jawaban 503 saat slot argon2id penuh (login, daftar, atur ulang sandi).

const (
	msgRateLimited     = "Terlalu banyak permintaan dari jaringan Anda. Silakan coba lagi beberapa saat lagi."
	msgTurnstileFailed = "Verifikasi keamanan gagal atau sudah kedaluwarsa. Ulangi verifikasi lalu kirim kembali."
	msgPasswordBusy    = "Layanan akun sedang sibuk memproses banyak permintaan. Silakan coba lagi dalam beberapa detik."
	// Batas token Turnstile (dokumentasi Cloudflare: maksimal 2048 karakter).
	maxTurnstileToken = 2048
	turnstileTimeout  = 5 * time.Second
	// rateWindow adalah jendela batas per jaringan pengunjung.
	rateWindow = time.Hour
	// passwordBusyRetry adalah Retry-After (detik) saat slot argon2id penuh.
	passwordBusyRetry = 5
)

// Nama rute untuk label metrik.
const (
	routeRegister = "register"
	routeForgot   = "forgot_password"
	routeResend   = "resend_verification"
	routeLogin    = "login"
	routeReset    = "reset_password"
)

var (
	rateLimitedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "auth_rate_limited_total",
		Help: "Permintaan auth publik yang ditolak batas per IP aplikasi (429), per rute.",
	}, []string{"route"})
	untrustedIPTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "auth_rate_limit_untrusted_ip_total",
		Help: "Permintaan auth publik yang tidak dibatasi per IP karena IP klien tidak dapat dipercaya (alamat privat, loopback, atau CGNAT: api tidak melihat IP asli).",
	}, []string{"route"})
	cloudflareIPTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "auth_rate_limit_cloudflare_ip_total",
		Help: "Permintaan auth publik dari rentang IP Cloudflare (mis. Worker lintas zona) yang tetap dibatasi per prefix. Porsi mendekati seluruh permintaan berarti proxy depan tidak meneruskan CF-Connecting-IP.",
	}, []string{"route"})
	turnstileTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "auth_turnstile_verifications_total",
		Help: "Hasil verifikasi Turnstile: ok, invalid (ditolak 400), unavailable (Cloudflare tidak terjangkau, diloloskan), error (secret ditolak, 400).",
	}, []string{"result"})
	loginThrottledTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "auth_login_throttled_total",
		Help: "Login yang ditolak throttle (429), per lingkup: account_ip atau account.",
	}, []string{"scope"})
	passwordBusyTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "auth_password_busy_total",
		Help: "Permintaan yang dijawab 503 karena slot argon2id (hash/verifikasi sandi) penuh, per rute.",
	}, []string{"route"})
)

func init() {
	for _, r := range []string{routeRegister, routeForgot, routeResend} {
		rateLimitedTotal.WithLabelValues(r)
		untrustedIPTotal.WithLabelValues(r)
		cloudflareIPTotal.WithLabelValues(r)
	}
	for _, r := range []string{"ok", "invalid", "unavailable", "error"} {
		turnstileTotal.WithLabelValues(r)
	}
	for _, s := range []string{"account_ip", "account"} {
		loginThrottledTotal.WithLabelValues(s)
	}
	for _, r := range []string{routeLogin, routeRegister, routeReset} {
		passwordBusyTotal.WithLabelValues(r)
	}
}

// Collectors mengembalikan metrik paket auth untuk registry /metrics api.
func Collectors() []prometheus.Collector {
	return []prometheus.Collector{rateLimitedTotal, untrustedIPTotal, cloudflareIPTotal, turnstileTotal,
		loginThrottledTotal, passwordBusyTotal}
}

// cloudflareEdge adalah rentang IP Cloudflare (https://www.cloudflare.com/ips/,
// sama dengan docs/ops/nginx-existing.conf.example). IP klien di rentang ini
// adalah egress Cloudflare (mis. subrequest Worker lintas zona, yang oleh
// Cloudflare diberi CF-Connecting-IP 2a06:98c0:3600::103), atau tanda proxy
// depan belum memakai CF-Connecting-IP. Keduanya tetap dibatasi per prefix:
// egress Worker adalah satu sumber nyata yang bisa dipakai siapa saja.
var cloudflareEdge = mustPrefixes(
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18",
	"108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
	"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32",
	"2a06:98c0::/29", "2c0f:f248::/32",
)

// sharedAddressSpace (100.64.0.0/10, RFC 6598) bukan alamat klien internet.
var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(ss))
	for _, s := range ss {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// ipClass mengelompokkan IP klien untuk kunci batas per jaringan pengunjung.
type ipClass int

const (
	ipPublic     ipClass = iota // alamat internet biasa
	ipCloudflare                // rentang Cloudflare: tetap dibatasi per prefix, dihitung di metrik sendiri
	ipUntrusted                 // privat/loopback/link-local/CGNAT: api tidak melihat IP asli pengunjung
)

func classifyIP(a netip.Addr) ipClass {
	a = a.Unmap()
	if !a.IsValid() || a.IsUnspecified() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() ||
		a.IsMulticast() || sharedAddressSpace.Contains(a) {
		return ipUntrusted
	}
	for _, p := range cloudflareEdge {
		if p.Contains(a) {
			return ipCloudflare
		}
	}
	return ipPublic
}

// clientNet mengembalikan kunci jaringan pengunjung (IP klien dari reqctx yang
// sudah dipotong /24 IPv4, /48 IPv6) beserta kelasnya. Kunci kosong bila IP
// klien tidak dapat dipercaya, mis. api belum menerima EDGE_SUBNET sehingga
// semua request tampak dari gateway: satu kunci itu mewakili semua pengunjung.
func clientNet(r *http.Request) (string, ipClass) {
	ip := reqctx.ClientIP(r.Context())
	if ip == "" {
		ip = reqctx.TruncateIP(r.RemoteAddr)
	}
	p, err := netip.ParsePrefix(ip)
	if err != nil {
		return "", ipUntrusted
	}
	c := classifyIP(p.Addr())
	if c == ipUntrusted {
		return "", c
	}
	return p.Masked().String(), c
}

// clientKey mengembalikan kunci jaringan pengunjung; ok=false bila IP klien
// tidak dapat dipercaya (lihat clientNet).
func clientKey(r *http.Request) (string, bool) {
	k, c := clientNet(r)
	return k, c != ipUntrusted
}

// rateLimit adalah batas per jaringan pengunjung untuk satu rute (jendela geser 1 jam).
type rateLimit struct {
	perHour int
	rl      *httprate.RateLimiter
}

// abuseGuard memegang batas per rute dan verifikator Turnstile.
type abuseGuard struct {
	log            *slog.Logger
	untrustedOnce  sync.Once
	cloudflareOnce sync.Once
	turnstile      *turnstileVerifier    // nil = Turnstile nonaktif
	limits         map[string]*rateLimit // per rute; tidak ada = tanpa batas
}

// newAbuseGuard membuat batas per jaringan pengunjung dari konfigurasi
// (0 = tanpa batas untuk rute itu). Penghitung di memori proses api.
func newAbuseGuard(log *slog.Logger, cfg Config) *abuseGuard {
	g := &abuseGuard{log: log, limits: map[string]*rateLimit{}}
	for route, perHour := range map[string]int{
		routeRegister: cfg.RegisterPerHour, routeForgot: cfg.ForgotPerHour, routeResend: cfg.ResendPerHour,
	} {
		if perHour > 0 {
			g.limits[route] = &rateLimit{perHour: perHour, rl: httprate.NewRateLimiter(perHour, rateWindow)}
		}
	}
	return g
}

// netLimit mengembalikan batas rute dan kunci jaringan pengunjung; nil bila rute
// tanpa batas atau IP klien tidak dapat dipercaya. IP yang tidak dapat dipercaya
// tidak dibatasi (dicatat WARN sekali per proses dan metrik) agar salah
// konfigurasi proxy tidak berubah menjadi batas global untuk seluruh situs.
// record=true mencatat metrik kelas IP (sekali per permintaan yang dihitung).
func (g *abuseGuard) netLimit(r *http.Request, route string, record bool) (*rateLimit, string) {
	if g == nil || g.limits[route] == nil {
		return nil, ""
	}
	key, class := clientNet(r)
	switch class {
	case ipUntrusted:
		if record {
			untrustedIPTotal.WithLabelValues(route).Inc()
			g.untrustedOnce.Do(func() {
				g.log.Warn("auth: IP klien tidak dapat dipercaya (alamat privat, loopback, atau CGNAT); batas per IP dilewati. "+
					"Periksa EDGE_SUBNET pada api (IP gateway) dan penerusan IP asli (X-Real-IP) dari proxy depan.", slog.String("route", route))
			})
		}
		return nil, ""
	case ipCloudflare:
		if record {
			cloudflareIPTotal.WithLabelValues(route).Inc()
			g.cloudflareOnce.Do(func() {
				g.log.Info("auth: permintaan dari rentang IP Cloudflare (mis. Worker lintas zona) dibatasi per prefix seperti klien lain. "+
					"Bila hampir semua permintaan berasal dari rentang ini, proxy depan belum memakai CF-Connecting-IP.", slog.String("route", route))
			})
		}
	}
	return g.limits[route], key
}

// rejectIfFull menulis 429 bila jaringan pengunjung sudah mencapai batas rute,
// tanpa menambah hitungan. Dipanggil sebelum Turnstile agar token sekali pakai
// tidak terbuang untuk permintaan yang pasti ditolak.
func (g *abuseGuard) rejectIfFull(w http.ResponseWriter, r *http.Request, route string) bool {
	lim, key := g.netLimit(r, route, false)
	if lim == nil {
		return false
	}
	// Aritmetika sama dengan httprate OnLimit: permintaan berikutnya ditolak bila rate+1 > batas.
	if _, rate, err := lim.rl.Status(key); err != nil || int(math.Round(rate))+1 <= lim.perHour {
		return false
	}
	g.tooMany(w, r, route)
	return true
}

// countRequest menambah hitungan jaringan pengunjung untuk rute; true bila batas
// terlampaui (429 sudah ditulis). Dipanggil setelah validasi isian dan Turnstile,
// tepat sebelum pekerjaan mahal (hash, OTP, email), sehingga permintaan sampah
// dari satu host tidak menghabiskan kuota bersama satu jaringan (Wi-Fi kampus).
func (g *abuseGuard) countRequest(w http.ResponseWriter, r *http.Request, route string) bool {
	lim, key := g.netLimit(r, route, true)
	if lim == nil {
		return false
	}
	// Penghitung lokal httprate tidak pernah galat, jadi true = batas terlampaui.
	if !lim.rl.OnLimit(w, r, key) {
		return false
	}
	g.tooMany(w, r, route)
	return true
}

func (g *abuseGuard) tooMany(w http.ResponseWriter, r *http.Request, route string) {
	rateLimitedTotal.WithLabelValues(route).Inc()
	w.Header().Set("Retry-After", strconv.Itoa(int(rateWindow/time.Second)))
	httpx.Problem(w, r, http.StatusTooManyRequests, "RATE_LIMITED", msgRateLimited)
}

// checkTurnstile memverifikasi token bila Turnstile aktif; false = respons 400
// generik sudah ditulis.
func (g *abuseGuard) checkTurnstile(w http.ResponseWriter, r *http.Request, token string) bool {
	if g == nil || g.turnstile == nil {
		return true
	}
	if err := g.turnstile.verify(r.Context(), token); err != nil {
		httpx.Problem(w, r, http.StatusBadRequest, "TURNSTILE_FAILED", msgTurnstileFailed)
		return false
	}
	return true
}

// Pemanggilan argon2id lewat variabel paket agar tes bisa mensimulasikan slot penuh.
var (
	hashPassword   = authn.HashPasswordContext
	verifyPassword = authn.VerifyPasswordContext
	dummyVerify    = authn.DummyVerifyContext
)

// passwordBusy menjawab 503 bila slot argon2id penuh (authn.ErrBusy); true =
// respons sudah ditulis. Bukan kegagalan masuk: tidak menambah hitungan throttle,
// tidak diaudit, dan sama untuk akun yang ada maupun tidak ada.
func passwordBusy(w http.ResponseWriter, r *http.Request, route string, err error) bool {
	if !errors.Is(err, authn.ErrBusy) {
		return false
	}
	passwordBusyTotal.WithLabelValues(route).Inc()
	w.Header().Set("Retry-After", strconv.Itoa(passwordBusyRetry))
	httpx.Problem(w, r, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", msgPasswordBusy)
	return true
}

var errTurnstileRejected = errors.New("token Turnstile ditolak")

// turnstileVerifier memanggil siteverify Cloudflare. Gagal-terbuka HANYA saat
// Cloudflare tidak terjangkau (galat jaringan, timeout, 5xx/429, jawaban tidak
// terbaca); token kosong/tidak valid/kedaluwarsa dan secret yang ditolak = tolak.
type turnstileVerifier struct {
	secret  string
	url     string
	http    *http.Client
	log     *slog.Logger
	timeout time.Duration
}

func (t *turnstileVerifier) unavailable(msg string, attrs ...any) error {
	turnstileTotal.WithLabelValues("unavailable").Inc()
	t.log.Warn("auth: "+msg+"; permintaan diloloskan tanpa Turnstile", attrs...)
	return nil
}

func (t *turnstileVerifier) verify(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > maxTurnstileToken {
		turnstileTotal.WithLabelValues("invalid").Inc()
		return errTurnstileRejected
	}
	timeout := t.timeout
	if timeout <= 0 {
		timeout = turnstileTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	form := url.Values{"secret": {t.secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url, strings.NewReader(form.Encode()))
	if err != nil {
		return t.unavailable("permintaan Turnstile tidak bisa dibuat", slog.String("error", err.Error()))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.http.Do(req)
	if err != nil {
		// Pesan galat bisa memuat URL; tidak ada rahasia di URL (secret di body).
		return t.unavailable("Turnstile tidak terjangkau", slog.String("error", err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		return t.unavailable("Turnstile menjawab status gagal", slog.Int("status", resp.StatusCode))
	}
	var out struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return t.unavailable("jawaban Turnstile tidak terbaca", slog.Int("status", resp.StatusCode))
	}
	if out.Success {
		turnstileTotal.WithLabelValues("ok").Inc()
		return nil
	}
	for _, c := range out.ErrorCodes {
		if c == "missing-input-secret" || c == "invalid-input-secret" {
			turnstileTotal.WithLabelValues("error").Inc()
			t.log.Error("auth: TURNSTILE_SECRET_KEY ditolak Cloudflare; formulir daftar dan lupa sandi menolak semua permintaan sampai secret diperbaiki",
				slog.String("code", c))
			return errTurnstileRejected
		}
	}
	turnstileTotal.WithLabelValues("invalid").Inc()
	return errTurnstileRejected
}

// authConfigBody mengikuti skema AuthConfig.
type authConfigBody struct {
	TurnstileSiteKey *string `json:"turnstile_site_key"`
	GoogleEnabled    bool    `json:"google_enabled"`
	// DemoMode (DEMO_MODE yang dibaca api ini): skrip demo memeriksa bahwa api
	// sudah dibuat ulang setelah .env diubah; web bisa menandai instans demo.
	DemoMode bool `json:"demo_mode"`
}

// handleAuthConfig: GET /auth/config (publik). Site key hanya dikirim bila
// server memverifikasi Turnstile, agar widget tampil tepat saat token diwajibkan.
func (s *Service) handleAuthConfig(w http.ResponseWriter, r *http.Request) {
	body := authConfigBody{GoogleEnabled: s.google != nil && s.sealer != nil, DemoMode: s.cfg.DemoMode}
	if s.abuse != nil && s.abuse.turnstile != nil {
		key := s.cfg.TurnstileSiteKey
		body.TurnstileSiteKey = &key
	}
	httpx.JSON(w, http.StatusOK, body)
}
