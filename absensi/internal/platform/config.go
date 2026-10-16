// Package platform berisi utilitas dasar layanan absensi: konfigurasi,
// logger slog JSON, server HTTP dengan timeout, dan healthcheck.
package platform

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// DefaultHTTPAddr adalah alamat listen bawaan layanan absensi.
const DefaultHTTPAddr = ":8080"

// Config memuat konfigurasi runtime layanan absensi dari environment.
//
// Nama variabel mengikuti kontrak compose M0:
//   - HTTP_ADDR (default ":8080")
//   - ABSENSI_DATABASE_URL (wajib untuk serve; role aplikasi tanpa hak DDL)
//   - ABSENSI_MIGRATE_DATABASE_URL (opsional; role owner khusus migrasi, bawaan = ABSENSI_DATABASE_URL)
//   - EDGE_SUBNET (opsional; CIDR proxy tepercaya, dipisah koma; X-Real-IP hanya dipercaya dari sini)
//   - CORE_WEBHOOK_URL (tujuan webhook scan.accepted/scan.rejected, dipakai M5)
//   - ABSENSI_WEBHOOK_SECRET (kunci HMAC Standard Webhooks, dipakai M5)
//   - ABSENSI_API_KEY (kunci API klien core; hanya hash-nya yang disimpan di DB, dipakai M5)
//   - ABSENSI_WEBHOOK_SECRET_PREVIOUS (opsional, secret lama saat rotasi: dua tanda tangan)
//   - ABSENSI_WEBHOOK_RETRY_DIVISOR (opsional, bilangan bulat >= 1; membagi jadwal retry
//     webhook untuk uji "TTL dipadatkan", bawaan 1)
//   - PUBLIC_BASE_URL (untuk tautan pendaftaran perangkat, opsional)
//   - LOG_LEVEL (debug|info|warn|error, default info)
//
// ABSENSI_API_KEY, CORE_WEBHOOK_URL, dan ABSENSI_WEBHOOK_SECRET diisi bersama:
// ketiganya membentuk baris klien "core" yang di-bootstrap saat start.
type Config struct {
	HTTPAddr              string
	DatabaseURL           Secret
	MigrateDatabaseURL    Secret
	TrustedProxies        []netip.Prefix
	CoreWebhookURL        string
	WebhookSecret         Secret
	WebhookSecretPrevious Secret
	WebhookRetryDivisor   int
	APIKey                Secret
	PublicBaseURL         string
	LogLevel              slog.Level
}

// Panjang minimum rahasia integrasi (API key dan secret webhook).
const minSecretLen = 16

// CoreClientConfigured melaporkan apakah klien core lengkap untuk di-bootstrap.
func (c Config) CoreClientConfigured() bool {
	return c.APIKey.IsSet() && c.WebhookSecret.IsSet() && c.CoreWebhookURL != ""
}

// MigrateDSN mengembalikan DSN untuk migrasi: role owner bila diisi, selain itu DSN runtime.
func (c Config) MigrateDSN() string {
	if c.MigrateDatabaseURL.IsSet() {
		return c.MigrateDatabaseURL.Reveal()
	}
	return c.DatabaseURL.Reveal()
}

// LoadConfig membaca konfigurasi lewat getenv (biasanya os.Getenv).
// DSN database wajib ada; variabel integrasi lain opsional di skeleton M0.
func LoadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:       strings.TrimSpace(getenv("HTTP_ADDR")),
		DatabaseURL:    Secret(strings.TrimSpace(getenv("ABSENSI_DATABASE_URL"))),
		CoreWebhookURL: strings.TrimSpace(getenv("CORE_WEBHOOK_URL")),

		MigrateDatabaseURL: Secret(strings.TrimSpace(getenv("ABSENSI_MIGRATE_DATABASE_URL"))),
		WebhookSecret:      Secret(strings.TrimSpace(getenv("ABSENSI_WEBHOOK_SECRET"))),
		APIKey:             Secret(strings.TrimSpace(getenv("ABSENSI_API_KEY"))),
		PublicBaseURL:      strings.TrimRight(strings.TrimSpace(getenv("PUBLIC_BASE_URL")), "/"),
		LogLevel:           slog.LevelInfo,

		WebhookSecretPrevious: Secret(strings.TrimSpace(getenv("ABSENSI_WEBHOOK_SECRET_PREVIOUS"))),
		WebhookRetryDivisor:   1,
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = DefaultHTTPAddr
	}

	var errs []error
	if _, err := HealthcheckURL(cfg.HTTPAddr); err != nil {
		errs = append(errs, err)
	}
	if cfg.DatabaseURL.Reveal() == "" {
		errs = append(errs, errors.New("ABSENSI_DATABASE_URL wajib diisi"))
	} else if err := validateURL("ABSENSI_DATABASE_URL", cfg.DatabaseURL.Reveal(), "postgres", "postgresql"); err != nil {
		errs = append(errs, err)
	}
	if cfg.MigrateDatabaseURL.IsSet() {
		if err := validateURL("ABSENSI_MIGRATE_DATABASE_URL", cfg.MigrateDatabaseURL.Reveal(), "postgres", "postgresql"); err != nil {
			errs = append(errs, err)
		}
	}
	if v := strings.TrimSpace(getenv("EDGE_SUBNET")); v != "" {
		for _, part := range strings.Split(v, ",") {
			p, err := netip.ParsePrefix(strings.TrimSpace(part))
			if err != nil {
				errs = append(errs, fmt.Errorf("EDGE_SUBNET tidak valid: %q", strings.TrimSpace(part)))
				continue
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, p.Masked())
		}
	}
	if cfg.CoreWebhookURL != "" {
		if err := validateURL("CORE_WEBHOOK_URL", cfg.CoreWebhookURL, "http", "https"); err != nil {
			errs = append(errs, err)
		}
	}
	set := 0
	for _, ok := range []bool{cfg.APIKey.IsSet(), cfg.WebhookSecret.IsSet(), cfg.CoreWebhookURL != ""} {
		if ok {
			set++
		}
	}
	if set != 0 && set != 3 {
		errs = append(errs, errors.New("ABSENSI_API_KEY, CORE_WEBHOOK_URL, dan ABSENSI_WEBHOOK_SECRET harus diisi bersama"))
	}
	if cfg.APIKey.IsSet() && len(cfg.APIKey.Reveal()) < minSecretLen {
		errs = append(errs, fmt.Errorf("ABSENSI_API_KEY minimal %d karakter", minSecretLen))
	}
	if cfg.WebhookSecret.IsSet() && len(cfg.WebhookSecret.Reveal()) < minSecretLen {
		errs = append(errs, fmt.Errorf("ABSENSI_WEBHOOK_SECRET minimal %d karakter", minSecretLen))
	}
	if v := strings.TrimSpace(getenv("ABSENSI_WEBHOOK_RETRY_DIVISOR")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 86400 {
			errs = append(errs, fmt.Errorf("ABSENSI_WEBHOOK_RETRY_DIVISOR tidak valid: %q", v))
		} else {
			cfg.WebhookRetryDivisor = n
		}
	}
	if cfg.PublicBaseURL != "" {
		if err := validateURL("PUBLIC_BASE_URL", cfg.PublicBaseURL, "http", "https"); err != nil {
			errs = append(errs, err)
		}
	}
	if lv := strings.TrimSpace(getenv("LOG_LEVEL")); lv != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(lv)); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL tidak valid: %q", lv))
		}
	}
	return cfg, errors.Join(errs...)
}

// validateURL memastikan nilai adalah URL absolut dengan skema yang diizinkan.
// Nilai URL tidak pernah dimasukkan ke pesan galat karena bisa memuat kata sandi.
func validateURL(name, raw string, schemes ...string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%s bukan URL absolut yang valid", name)
	}
	for _, s := range schemes {
		if strings.EqualFold(u.Scheme, s) {
			return nil
		}
	}
	return fmt.Errorf("%s harus memakai skema %s", name, strings.Join(schemes, "/"))
}

// HealthcheckURL menurunkan URL healthcheck lokal dari alamat listen.
// Kontraknya selalu http://127.0.0.1:<port>/healthz, apa pun host listen-nya.
func HealthcheckURL(addr string) (string, error) {
	if addr == "" {
		addr = DefaultHTTPAddr
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return "", fmt.Errorf("HTTP_ADDR tidak valid: %q (contoh: \":8080\")", addr)
	}
	return "http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz", nil
}
