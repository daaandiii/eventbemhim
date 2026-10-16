package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const secretValue = "s3cr3t-JANGAN-BOCOR" // gitleaks:allow nilai dummy untuk uji redaksi log

func TestSecretNeverLeaks(t *testing.T) {
	s := Secret(secretValue)
	var buf bytes.Buffer
	log := NewLogger(&buf, "test")
	log.Info("uji", slog.Any("password", s), slog.Any("nested", struct{ P Secret }{s}))
	outputs := []string{
		buf.String(),
		fmt.Sprintf("%v %s %+v %#v %q", s, s, s, s, s),
		fmt.Sprint(struct{ P Secret }{s}),
	}
	b, err := json.Marshal(map[string]any{"p": s, "q": struct{ P Secret }{s}})
	if err != nil {
		t.Fatal(err)
	}
	outputs = append(outputs, string(b))
	for _, o := range outputs {
		if strings.Contains(o, secretValue) {
			t.Fatalf("nilai rahasia bocor: %s", o)
		}
		if !strings.Contains(o, "[REDACTED]") {
			t.Fatalf("keluaran tidak berisi [REDACTED]: %s", o)
		}
	}
	if s.Reveal() != secretValue {
		t.Fatal("Reveal harus mengembalikan nilai asli")
	}
}

func envMap(m map[string]string) Getenv {
	return func(k string) string { return m[k] }
}

func TestConfigMissingNamesOnly(t *testing.T) {
	rep := Check(ServiceAPI, envMap(map[string]string{}))
	if rep.OK() {
		t.Fatal("harus gagal tanpa variabel wajib")
	}
	want := []string{"PUBLIC_BASE_URL", "DATABASE_URL"}
	if strings.Join(rep.Missing, ",") != strings.Join(want, ",") {
		t.Fatalf("Missing = %v, want %v", rep.Missing, want)
	}
	_, err := Load(ServiceAPI, envMap(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("error harus menyebut nama variabel: %v", err)
	}
}

func TestConfigInvalidDoesNotPrintValue(t *testing.T) {
	env := map[string]string{
		"PUBLIC_BASE_URL": "ftp://" + secretValue,
		"DATABASE_URL":    "mysql://u:" + secretValue + "@h/db",
		"DEMO_MODE":       "mungkin",
		"EDGE_SUBNET":     "bukan-cidr",
	}
	rep := Check(ServiceAPI, envMap(env))
	var buf bytes.Buffer
	WriteReport(&buf, ServiceAPI, rep)
	out := buf.String()
	if strings.Contains(out, secretValue) {
		t.Fatalf("laporan membocorkan nilai: %s", out)
	}
	for _, n := range []string{"PUBLIC_BASE_URL", "DATABASE_URL", "DEMO_MODE", "EDGE_SUBNET"} {
		if !strings.Contains(out, n) {
			t.Fatalf("laporan tidak menyebut %s: %s", n, out)
		}
	}
	_, err := Load(ServiceAPI, envMap(env))
	if err == nil || strings.Contains(err.Error(), secretValue) {
		t.Fatalf("error Load tidak boleh berisi nilai: %v", err)
	}
}

func TestConfigValid(t *testing.T) {
	env := map[string]string{
		"PUBLIC_BASE_URL": "http://localhost:3017/",
		"DATABASE_URL":    "postgres://eventbem_app:abc@postgres:5432/eventbem?sslmode=disable",
		"DEMO_MODE":       "true",
		"EDGE_SUBNET":     "172.30.0.0/24",
		"ADMIN_EMAILS":    "Admin@Example.com, b@example.com",
	}
	cfg, err := Load(ServiceAPI, envMap(env))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || !cfg.DemoMode || len(cfg.EdgeSubnets) != 1 || cfg.AdminEmails[0] != "admin@example.com" {
		t.Fatalf("cfg tidak sesuai: %+v", cfg)
	}
	if got := cfg.PublicBaseURL.Abs("/api/v1/auth/google/callback"); got != "http://localhost:3017/api/v1/auth/google/callback" {
		t.Fatalf("Abs = %q", got)
	}
	if cfg.PublicBaseURL.Secure() {
		t.Fatal("http lokal tidak boleh Secure")
	}
	if s := fmt.Sprintf("%+v", cfg); strings.Contains(s, "abc@postgres") {
		t.Fatalf("DSN bocor lewat %%+v: %s", s)
	}
}

func TestBaseURL(t *testing.T) {
	b, err := ParseBaseURL("https://event.example.ac.id")
	if err != nil {
		t.Fatal(err)
	}
	if !b.Secure() {
		t.Fatal("https harus Secure")
	}
	if got := b.Abs("verify?t=1"); got != "https://event.example.ac.id/verify?t=1" {
		t.Fatalf("Abs = %q", got)
	}
	if got := b.Abs(""); got != "https://event.example.ac.id/" {
		t.Fatalf("Abs kosong = %q", got)
	}
	for _, bad := range []string{"", "localhost:3017", "javascript:alert(1)", "http://u:p@h", "http://h/?q=1", "http://h/#f"} {
		if _, err := ParseBaseURL(bad); err == nil {
			t.Fatalf("ParseBaseURL(%q) harus gagal", bad)
		}
	}
}

func TestRequestIDMiddleware(t *testing.T) {
	var buf bytes.Buffer
	log := NewLogger(&buf, "test")
	var seen string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestIDFrom(r.Context())
		log.InfoContext(r.Context(), "di handler")
	}))

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(HeaderRequestID, "abc-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if seen != "abc-123" || rec.Header().Get(HeaderRequestID) != "abc-123" {
		t.Fatalf("request id tidak diteruskan: seen=%q header=%q", seen, rec.Header().Get(HeaderRequestID))
	}
	if !strings.Contains(buf.String(), `"request_id":"abc-123"`) || !strings.Contains(buf.String(), `"correlation_id":"abc-123"`) {
		t.Fatalf("log tidak berisi request_id/correlation_id: %s", buf.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(HeaderRequestID, "bad\nid")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if seen == "bad\nid" || len(seen) != 36 {
		t.Fatalf("ID tidak valid harus diganti UUID baru, dapat %q", seen)
	}
}

func TestPortFromAddr(t *testing.T) {
	cases := map[string]string{":8080": "8080", "0.0.0.0:8081": "8081", "": "9", "garbage": "9"}
	for in, want := range cases {
		if got := PortFromAddr(in, "9"); got != want {
			t.Errorf("PortFromAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHealthcheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	port := PortFromAddr(strings.TrimPrefix(srv.URL, "http://"), "")
	if err := Healthcheck(port); err != nil {
		t.Fatalf("healthcheck harus sukses: %v", err)
	}
}
