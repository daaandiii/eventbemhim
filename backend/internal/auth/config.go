package auth

import (
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// DefaultGoogleIssuer adalah issuer OIDC Google (bisa ditimpa GOOGLE_ISSUER untuk tes).
const DefaultGoogleIssuer = "https://accounts.google.com"

// Batas kebijakan §8.1.
const (
	CodeTTL          = 10 * time.Minute    // umur OTP
	CodeMaxAttempts  = 5                   // percobaan OTP maksimal
	CodeSendLimit    = 3                   // kirim OTP per jam per alamat (per purpose)
	CodeSendWindow   = time.Hour           // jendela batas kirim
	LoginMaxFailures = 10                  // gagal login per jendela
	LoginWindow      = 15 * time.Minute    // jendela throttle login
	RefreshTTL       = 14 * 24 * time.Hour // umur refresh token (bergeser saat rotasi)
	ReuseWindow      = 20 * time.Second    // toleransi refresh paralel
	UnverifiedMaxAge = 7 * 24 * time.Hour  // akun belum terverifikasi dihapus sweeper
	OAuthCookieTTL   = 10 * time.Minute    // Max-Age cookie OAuth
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
}

// GoogleEnabled bernilai true bila konfigurasi Google lengkap.
func (c Config) GoogleEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != "" && len(c.OAuthCookieKey) >= 32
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
	return c, nil
}
