// Package platform berisi utilitas dasar layanan absensi: konfigurasi,
// logger slog JSON, server HTTP dengan timeout, dan healthcheck.
package platform

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
)

// DefaultHTTPAddr adalah alamat listen bawaan layanan absensi.
const DefaultHTTPAddr = ":8080"

// Config memuat konfigurasi runtime layanan absensi dari environment.
//
// Nama variabel mengikuti kontrak compose M0:
//   - HTTP_ADDR (default ":8080")
//   - ABSENSI_DATABASE_URL (wajib untuk serve)
//   - CORE_WEBHOOK_URL (tujuan webhook scan.accepted/scan.rejected, dipakai M5)
//   - ABSENSI_WEBHOOK_SECRET (kunci HMAC Standard Webhooks, dipakai M5)
//   - ABSENSI_API_KEY (kunci API klien core; hanya hash-nya yang disimpan di DB, dipakai M5)
//   - PUBLIC_BASE_URL (untuk tautan pendaftaran perangkat, opsional)
//   - LOG_LEVEL (debug|info|warn|error, default info)
type Config struct {
	HTTPAddr       string
	DatabaseURL    Secret
	CoreWebhookURL string
	WebhookSecret  Secret
	APIKey         Secret
	PublicBaseURL  string
	LogLevel       slog.Level
}

// LoadConfig membaca konfigurasi lewat getenv (biasanya os.Getenv).
// DSN database wajib ada; variabel integrasi lain opsional di skeleton M0.
func LoadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:       strings.TrimSpace(getenv("HTTP_ADDR")),
		DatabaseURL:    Secret(strings.TrimSpace(getenv("ABSENSI_DATABASE_URL"))),
		CoreWebhookURL: strings.TrimSpace(getenv("CORE_WEBHOOK_URL")),
		WebhookSecret:  Secret(getenv("ABSENSI_WEBHOOK_SECRET")),
		APIKey:         Secret(getenv("ABSENSI_API_KEY")),
		PublicBaseURL:  strings.TrimRight(strings.TrimSpace(getenv("PUBLIC_BASE_URL")), "/"),
		LogLevel:       slog.LevelInfo,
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
	if cfg.CoreWebhookURL != "" {
		if err := validateURL("CORE_WEBHOOK_URL", cfg.CoreWebhookURL, "http", "https"); err != nil {
			errs = append(errs, err)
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
