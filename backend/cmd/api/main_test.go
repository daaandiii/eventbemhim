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
	if rec := httptest.NewRecorder(); true {
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "go_goroutines") {
			t.Fatalf("/metrics = %d", rec.Code)
		}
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
	if code := run([]string{"nggak-ada"}); code != 2 {
		t.Fatalf("subcommand asing harus exit 2, dapat %d", code)
	}
	if code := run([]string{"migrate", "turun"}); code == 0 {
		t.Fatal("aksi migrate tidak dikenal harus gagal")
	}
}
