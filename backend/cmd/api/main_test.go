package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func get(t *testing.T, h http.Handler, path string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func TestRoutes(t *testing.T) {
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	h := newRouter(log, fakeDB{})

	rec, body := get(t, h, "/api/healthz")
	if rec.Code != http.StatusOK || body["status"] != "ok" || body["service"] != "api" {
		t.Fatalf("/api/healthz = %d %v", rec.Code, body)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("X-Request-ID harus diset")
	}
	if rec, _ := get(t, h, "/healthz"); rec.Code != http.StatusOK {
		t.Fatalf("/healthz = %d", rec.Code)
	}
	if rec, body := get(t, h, "/api/v1/ping"); rec.Code != http.StatusOK || body["pong"] != true {
		t.Fatalf("/api/v1/ping = %d %v", rec.Code, body)
	}
	if rec, _ := get(t, h, "/readyz"); rec.Code != http.StatusOK {
		t.Fatalf("/readyz = %d", rec.Code)
	}
	// /metrics hanya di listener internal (BL-77), bukan di port API.
	if rec, _ := get(t, h, "/metrics"); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "go_goroutines") {
		t.Fatalf("/metrics di port API = %d, mau 404", rec.Code)
	}
	internal := internalHandler()
	if rec := httptest.NewRecorder(); true {
		internal.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		// go_sched_gomaxprocs_threads dan go_gc_gomemlimit_bytes dipakai verifikasi BL-72 di server;
		// metrik auth dibaca saat uji beban BL-39.
		for _, m := range []string{"go_goroutines", "audit_chain_valid", "go_sched_gomaxprocs_threads", "go_gc_gomemlimit_bytes",
			"auth_rate_limited_total", "auth_login_throttled_total", "auth_rate_limit_untrusted_ip_total"} {
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), m) {
				t.Fatalf("/metrics internal = %d, metrik %s tidak ada", rec.Code, m)
			}
		}
	}
	if rec, body := get(t, internal, "/healthz"); rec.Code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("/healthz internal = %d %v", rec.Code, body)
	}
	if rec, _ := get(t, internal, "/api/v1/ping"); rec.Code != http.StatusNotFound {
		t.Fatalf("listener internal tidak boleh melayani API: %d", rec.Code)
	}
	if rec, body := get(t, h, "/api/v1/tidak-ada"); rec.Code != http.StatusNotFound || body["code"] != "NOT_FOUND" || body["request_id"] == "" ||
		rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("404 = %d %v", rec.Code, body)
	}

	down := newRouter(log, fakeDB{err: errors.New("down")})
	if rec, _ := get(t, down, "/readyz"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz saat DB mati = %d", rec.Code)
	}
	if rec, _ := get(t, down, "/healthz"); rec.Code != http.StatusOK {
		t.Fatalf("/healthz (liveness) tidak boleh bergantung DB: %d", rec.Code)
	}
}

func TestSubcommands(t *testing.T) {
	t.Setenv("ADMIN_EMAILS", "")
	if code := run([]string{"mailtest"}); code != 1 {
		t.Fatalf("mailtest tanpa ADMIN_EMAILS harus exit 1, dapat %d", code)
	}
	// -to diteruskan ke mailer (validasi sebelum koneksi DB/SMTP; allowlist dan
	// batas kirim berlaku di jalur Send yang sama).
	t.Setenv("DATABASE_URL", "")
	for _, args := range [][]string{{"mailtest", "-to", "bukan-email"}, {"mailtest", "-x"}, {"mailtest", "-to", "uji@gmail.com", "lebih"}, {"mailtest", "-to", "uji@gmail.com"}} {
		if code := run(args); code != 1 {
			t.Errorf("%v: exit %d, mau 1", args, code)
		}
	}
	if code := run([]string{"nggak-ada"}); code != 2 {
		t.Fatalf("subcommand asing harus exit 2, dapat %d", code)
	}
	if code := run([]string{"migrate", "turun"}); code == 0 {
		t.Fatal("aksi migrate tidak dikenal harus gagal")
	}
}
