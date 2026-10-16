package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

const testDSN = "postgres://absensi:rahasia123@absensi-db:5432/absensi?sslmode=disable"

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := LoadConfig(envMap(map[string]string{"ABSENSI_DATABASE_URL": testDSN}))
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("LogLevel = %v", cfg.LogLevel)
	}
	if cfg.DatabaseURL.Reveal() != testDSN {
		t.Fatal("DSN tidak terbaca")
	}
}

func TestLoadConfigErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"DSN kosong":          {},
		"DSN bukan postgres":  {"ABSENSI_DATABASE_URL": "mysql://x@y/z"},
		"HTTP_ADDR rusak":     {"ABSENSI_DATABASE_URL": testDSN, "HTTP_ADDR": "8080"},
		"webhook bukan http":  {"ABSENSI_DATABASE_URL": testDSN, "CORE_WEBHOOK_URL": "ftp://api/x"},
		"LOG_LEVEL rusak":     {"ABSENSI_DATABASE_URL": testDSN, "LOG_LEVEL": "ramai"},
		"klien core sebagian": {"ABSENSI_DATABASE_URL": testDSN, "ABSENSI_API_KEY": "kunci-api-0123456789abcdef"}, // gitleaks:allow nilai dummy tes
		"API key pendek": {"ABSENSI_DATABASE_URL": testDSN, "ABSENSI_API_KEY": "pendek",
			"ABSENSI_WEBHOOK_SECRET": "rahasia-webhook-0123456789", "CORE_WEBHOOK_URL": "http://api:8080/api/v1/webhooks/absensi"},
		"divisor rusak": {"ABSENSI_DATABASE_URL": testDSN, "ABSENSI_WEBHOOK_RETRY_DIVISOR": "0"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadConfig(envMap(env)); err == nil {
				t.Fatal("seharusnya galat")
			}
		})
	}
}

func TestLoadConfigCoreClient(t *testing.T) {
	cfg, err := LoadConfig(envMap(map[string]string{
		"ABSENSI_DATABASE_URL":            testDSN,
		"ABSENSI_API_KEY":                 "kunci-api-0123456789abcdef",
		"ABSENSI_WEBHOOK_SECRET":          "rahasia-webhook-0123456789",
		"ABSENSI_WEBHOOK_SECRET_PREVIOUS": "rahasia-lama-0123456789ab", // gitleaks:allow nilai dummy tes
		"CORE_WEBHOOK_URL":                "http://api:8080/api/v1/webhooks/absensi",
		"ABSENSI_WEBHOOK_RETRY_DIVISOR":   "60",
	}))
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if !cfg.CoreClientConfigured() || cfg.WebhookRetryDivisor != 60 || !cfg.WebhookSecretPrevious.IsSet() {
		t.Fatalf("cfg = %+v", cfg)
	}
	if def, _ := LoadConfig(envMap(map[string]string{"ABSENSI_DATABASE_URL": testDSN})); def.CoreClientConfigured() || def.WebhookRetryDivisor != 1 {
		t.Fatalf("bawaan = %+v", def)
	}
}

func TestLoadConfigErrorDoesNotLeakDSN(t *testing.T) {
	_, err := LoadConfig(envMap(map[string]string{"ABSENSI_DATABASE_URL": "mysql://u:sangatrahasia@h/d"}))
	if err == nil || strings.Contains(err.Error(), "sangatrahasia") {
		t.Fatalf("galat membocorkan DSN atau nil: %v", err)
	}
}

func TestHealthcheckURL(t *testing.T) {
	cases := map[string]string{
		"":             "http://127.0.0.1:8080/healthz",
		":8080":        "http://127.0.0.1:8080/healthz",
		"0.0.0.0:9090": "http://127.0.0.1:9090/healthz",
		"[::]:8081":    "http://127.0.0.1:8081/healthz",
	}
	for in, want := range cases {
		got, err := HealthcheckURL(in)
		if err != nil || got != want {
			t.Fatalf("HealthcheckURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := HealthcheckURL("8080"); err == nil {
		t.Fatal("seharusnya galat untuk alamat tanpa port")
	}
}

func TestSecretRedaction(t *testing.T) {
	s := Secret("nilai-asli")
	var buf bytes.Buffer
	NewLogger(&buf, slog.LevelInfo).Info("tes", slog.Any("dsn", s))
	out := buf.String()
	if strings.Contains(out, "nilai-asli") || !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("log tidak disamarkan: %s", out)
	}
	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("log bukan JSON: %v", err)
	}
	if line["service"] != "absensi" {
		t.Fatalf("atribut service = %v", line["service"])
	}
	if got := fmt.Sprintf("%v %s %#v", s, s, s); strings.Contains(got, "nilai-asli") {
		t.Fatalf("fmt membocorkan rahasia: %s", got)
	}
	b, _ := json.Marshal(struct{ K Secret }{s})
	if strings.Contains(string(b), "nilai-asli") {
		t.Fatalf("json membocorkan rahasia: %s", b)
	}
	if s.Reveal() != "nilai-asli" || !s.IsSet() {
		t.Fatal("Reveal/IsSet salah")
	}
}

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer ok.Close()
	if err := Healthcheck(context.Background(), ok.URL); err != nil {
		t.Fatalf("server sehat dianggap gagal: %v", err)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer bad.Close()
	if err := Healthcheck(context.Background(), bad.URL); err == nil {
		t.Fatal("status 503 seharusnya gagal")
	}
}

func TestServerTimeouts(t *testing.T) {
	srv := NewHTTPServer(":0", http.NotFoundHandler(), NewLogger(&bytes.Buffer{}, slog.LevelInfo))
	if srv.ReadHeaderTimeout != ReadHeaderTimeout || srv.IdleTimeout != IdleTimeout {
		t.Fatalf("timeout salah: %v %v", srv.ReadHeaderTimeout, srv.IdleTimeout)
	}
}

func TestRunServerGracefulShutdown(t *testing.T) {
	logger := NewLogger(&bytes.Buffer{}, slog.LevelInfo)
	srv := NewHTTPServer("127.0.0.1:0", http.NotFoundHandler(), logger)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- RunServer(ctx, srv, logger) }()
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("RunServer = %v", err)
	}
}
