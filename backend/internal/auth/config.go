package auth

import (
	"crypto/subtle"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// DefaultGoogleIssuer adalah issuer OIDC Google (bisa ditimpa GOOGLE_ISSUER untuk tes).
const DefaultGoogleIssuer = "https://accounts.google.com"

// DefaultTurnstileVerifyURL adalah endpoint siteverify Cloudflare Turnstile.
const DefaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// Batas kebijakan §8.1.
const (
	CodeTTL          = 10 * time.Minute    // umur OTP
	CodeMaxAttempts  = 5                   // percobaan OTP maksimal
	CodeSendLimit    = 3                   // kirim OTP per jam per alamat (per purpose)
	CodeSendWindow   = time.Hour           // jendela batas kirim
	LoginMaxFailures = 10                  // gagal login per (akun, IP) per jendela
	LoginWindow      = 15 * time.Minute    // jendela throttle login
	RefreshTTL       = 14 * 24 * time.Hour // umur refresh token (bergeser saat rotasi)
	ReuseWindow      = 20 * time.Second    // toleransi refresh paralel
	UnverifiedMaxAge = 7 * 24 * time.Hour  // akun belum terverifikasi dihapus sweeper
	OAuthCookieTTL   = 10 * time.Minute    // Max-Age cookie OAuth
)

// Batas anti-penyalahgunaan dan sesi admin (BL-40, BL-79).
const (
	// LoginMaxFailuresAccount adalah rem global per akun (semua IP) per LoginWindow;
	// lebih longgar dari LoginMaxFailures agar satu IP tidak bisa mengunci akun.
	LoginMaxFailuresAccount = 50
	// LoginKnownNetworkTTL: jaringan yang berhasil masuk ke akun dalam rentang ini
	// dikecualikan dari rem global, sehingga penyerang dari banyak jaringan lain
	// tidak bisa mengunci pemilik akun di jaringan yang biasa ia pakai.
	LoginKnownNetworkTTL = 30 * 24 * time.Hour
	// Batas bawaan per IP (prefix /24 atau /48) per jam; longgar karena Wi-Fi
	// kampus dan CGNAT operator seluler berbagi satu alamat publik.
	DefaultRegisterPerHour = 60
	DefaultForgotPerHour   = 30
	DefaultResendPerHour   = 30
	maxPerHour             = 100_000
	// DefaultAdminRefreshTTL adalah umur sesi akun ADMIN_EMAILS sejak login.
	DefaultAdminRefreshTTL = 12 * time.Hour
	MinAdminRefreshTTL     = 15 * time.Minute
)

// Config konfigurasi paket auth.
type Config struct {
	BaseURL            platform.BaseURL
	AdminEmails        []string
	AuthCodeKey        []byte // wajib
	OAuthCookieKey     []byte // kosong: login Google nonaktif
	GoogleClientID     string // kosong: login Google nonaktif
	GoogleClientSecret string
	GoogleIssuer       string
	// DemoMode (DEMO_MODE): false = akun is_demo (sandi demo bersama) tidak bisa
	// masuk, refresh, atau memakai token yang masih beredar (kill-switch BL-13).
	DemoMode bool
	// DemoPassword (DEMO_PASSWORD): sandi bersama akun buatan seed. Saat DemoMode
	// false, login dengan sandi ini ditolak untuk akun mana pun (termasuk admin
	// buatan seed yang bukan is_demo), seperti sandi salah. Kosong = tidak diperiksa.
	DemoPassword platform.Secret

	// Batas per IP per jam untuk rute publik pengirim email (BL-40); 0 = tanpa batas.
	// AUTH_RATE_REGISTER_PER_HOUR, AUTH_RATE_FORGOT_PER_HOUR, AUTH_RATE_RESEND_PER_HOUR.
	RegisterPerHour int
	ForgotPerHour   int
	ResendPerHour   int
	// Cloudflare Turnstile (TURNSTILE_SITE_KEY publik, TURNSTILE_SECRET_KEY rahasia):
	// diverifikasi di server hanya bila keduanya terisi.
	TurnstileSiteKey   string
	TurnstileSecret    string
	TurnstileVerifyURL string // kosong = DefaultTurnstileVerifyURL (diganti di tes)
	// AdminRefreshTTL (ADMIN_REFRESH_TTL): umur sesi akun ADMIN_EMAILS dihitung
	// sejak login dan tidak bergeser saat rotasi; 0 = DefaultAdminRefreshTTL.
	AdminRefreshTTL time.Duration
	// AdminRequireGoogle (ADMIN_REQUIRE_GOOGLE): peran admin hanya efektif pada
	// sesi hasil login Google (2FA akun Google); sesi sandi tetap peserta.
	AdminRequireGoogle bool
	// Warnings berisi pesan konfigurasi (nama variabel saja, tanpa nilai) yang
	// dicatat WARN saat layanan dibuat; nilai bawaan yang aman dipakai.
	Warnings []string
}

// GoogleEnabled bernilai true bila konfigurasi Google lengkap.
func (c Config) GoogleEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != "" && len(c.OAuthCookieKey) >= 32
}

// TurnstileEnabled bernilai true bila site key dan secret Turnstile terisi.
func (c Config) TurnstileEnabled() bool {
	return c.TurnstileSiteKey != "" && c.TurnstileSecret != ""
}

func (c Config) adminRefreshTTL() time.Duration {
	if c.AdminRefreshTTL <= 0 {
		return DefaultAdminRefreshTTL
	}
	return c.AdminRefreshTTL
}

// sharedDemoPassword bernilai true bila instans ini bukan instans demo
// (DEMO_MODE=false) dan pw sama dengan DEMO_PASSWORD, yaitu sandi bersama yang
// diberikan seed ke akun demo dan akun ADMIN_EMAILS (kill-switch BL-13).
func (c Config) sharedDemoPassword(pw string) bool {
	return !c.DemoMode && !c.DemoPassword.IsZero() &&
		subtle.ConstantTimeCompare([]byte(pw), []byte(c.DemoPassword.Reveal())) == 1
}

// logEffective mencatat konfigurasi auth yang benar-benar dipakai proses ini
// (tanpa nilai rahasia), agar variabel .env yang tidak sampai ke kontainer
// (tidak diteruskan compose) terlihat di log, bukan diam-diam memakai bawaan.
func (c Config) logEffective(log *slog.Logger) {
	log.Info("auth: konfigurasi efektif",
		slog.Bool("demo_mode", c.DemoMode),
		slog.Bool("demo_password_known", !c.DemoPassword.IsZero()),
		slog.Int("register_per_hour", c.RegisterPerHour),
		slog.Int("forgot_per_hour", c.ForgotPerHour),
		slog.Int("resend_per_hour", c.ResendPerHour),
		slog.Bool("turnstile", c.TurnstileEnabled()),
		slog.Bool("google", c.GoogleEnabled()),
		slog.String("admin_refresh_ttl", c.adminRefreshTTL().String()),
		slog.Bool("admin_require_google", c.AdminRequireGoogle),
		slog.Int("admin_emails", len(c.AdminEmails)))
}

func (c Config) turnstileURL() string {
	if c.TurnstileVerifyURL == "" {
		return DefaultTurnstileVerifyURL
	}
	return c.TurnstileVerifyURL
}

// perHourFromEnv membaca batas per jam (bilangan bulat 0..100000). Kosong =
// bawaan; tidak valid = bawaan + peringatan.
func perHourFromEnv(get platform.Getenv, key string, def int, warn *[]string) int {
	v := strings.TrimSpace(get(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > maxPerHour {
		*warn = append(*warn, key+" tidak valid (bilangan bulat 0 sampai 100000); memakai bawaan "+strconv.Itoa(def))
		return def
	}
	return n
}

// AdminRequireGoogleFromEnv membaca ADMIN_REQUIRE_GOOGLE. Kosong = false; nilai
// yang tidak bisa dibaca dianggap true (gagal-tertutup) dan ok=false.
func AdminRequireGoogleFromEnv(get platform.Getenv) (on, ok bool) {
	v := strings.TrimSpace(get("ADMIN_REQUIRE_GOOGLE"))
	if v == "" {
		return false, true
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return true, false
	}
	return b, true
}

// ConfigFromEnv membaca konfigurasi auth. AUTH_CODE_KEY wajib; kunci cookie
// OAuth dan kredensial Google opsional (tanpa itu login Google mengembalikan 503).
func ConfigFromEnv(cfg platform.Config, get platform.Getenv) (Config, error) {
	c := Config{
		BaseURL:            cfg.PublicBaseURL,
		AdminEmails:        cfg.AdminEmails,
		GoogleClientID:     strings.TrimSpace(get("GOOGLE_CLIENT_ID")),
		GoogleClientSecret: strings.TrimSpace(get("GOOGLE_CLIENT_SECRET")),
		GoogleIssuer:       strings.TrimSpace(get("GOOGLE_ISSUER")),
		DemoMode:           cfg.DemoMode,
		// Apa adanya (tanpa trim), sama dengan yang di-hash seed.
		DemoPassword: platform.Secret(get("DEMO_PASSWORD")),
	}
	if c.GoogleIssuer == "" {
		c.GoogleIssuer = DefaultGoogleIssuer
	}
	key, err := authn.ParseKey("AUTH_CODE_KEY", get("AUTH_CODE_KEY"))
	if err != nil {
		return c, err
	}
	c.AuthCodeKey = key
	if v := strings.TrimSpace(get("OAUTH_COOKIE_KEY")); v != "" {
		if c.OAuthCookieKey, err = authn.ParseKey("OAUTH_COOKIE_KEY", v); err != nil {
			return c, err
		}
	}
	c.RegisterPerHour = perHourFromEnv(get, "AUTH_RATE_REGISTER_PER_HOUR", DefaultRegisterPerHour, &c.Warnings)
	c.ForgotPerHour = perHourFromEnv(get, "AUTH_RATE_FORGOT_PER_HOUR", DefaultForgotPerHour, &c.Warnings)
	c.ResendPerHour = perHourFromEnv(get, "AUTH_RATE_RESEND_PER_HOUR", DefaultResendPerHour, &c.Warnings)
	c.TurnstileSiteKey = strings.TrimSpace(get("TURNSTILE_SITE_KEY"))
	c.TurnstileSecret = strings.TrimSpace(get("TURNSTILE_SECRET_KEY"))
	if (c.TurnstileSiteKey == "") != (c.TurnstileSecret == "") {
		c.Warnings = append(c.Warnings, "TURNSTILE_SITE_KEY dan TURNSTILE_SECRET_KEY harus diisi berpasangan; Turnstile nonaktif")
		c.TurnstileSiteKey, c.TurnstileSecret = "", ""
	}
	c.AdminRefreshTTL = DefaultAdminRefreshTTL
	if v := strings.TrimSpace(get("ADMIN_REFRESH_TTL")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < MinAdminRefreshTTL || d > RefreshTTL {
			c.Warnings = append(c.Warnings, "ADMIN_REFRESH_TTL tidak valid (durasi 15m sampai 336h); memakai bawaan 12h")
		} else {
			c.AdminRefreshTTL = d
		}
	}
	var ok bool
	if c.AdminRequireGoogle, ok = AdminRequireGoogleFromEnv(get); !ok {
		c.Warnings = append(c.Warnings, "ADMIN_REQUIRE_GOOGLE tidak valid (true/false); dianggap true")
	}
	if c.AdminRequireGoogle && !c.GoogleEnabled() {
		c.Warnings = append(c.Warnings, "ADMIN_REQUIRE_GOOGLE=true tetapi login Google belum dikonfigurasi; tidak ada sesi admin yang efektif")
	}
	return c, nil
}
