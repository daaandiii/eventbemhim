package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func freshRun(context.Context) (time.Time, error) { return time.Now(), nil }

func TestPublicReadyz(t *testing.T) {
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cases := []struct {
		name     string
		db       pinger
		lastRun  func(context.Context) (time.Time, error)
		code     int
		database string
		monitor  string
	}{
		{"sehat", fakeDB{}, freshRun, http.StatusOK, "ok", "ok"},
		{"monitor lebih tua dari 2 menit", fakeDB{}, func(context.Context) (time.Time, error) {
			return time.Now().Add(-3 * time.Minute), nil
		}, http.StatusServiceUnavailable, "ok", "stale"},
		{"metrics worker tidak terjangkau", fakeDB{}, func(context.Context) (time.Time, error) {
			return time.Time{}, errors.New("dial tcp worker:8081: connection refused")
		}, http.StatusServiceUnavailable, "ok", "stale"},
		{"tanpa sumber monitor", fakeDB{}, nil, http.StatusServiceUnavailable, "ok", "stale"},
		{"DB mati", fakeDB{err: errors.New("down")}, freshRun, http.StatusServiceUnavailable, "down", "ok"},
	}
	for _, c := range cases {
		h := newRouter(log, c.db, routerOpts{lastRun: c.lastRun})
		rec, body := get(t, h, "/api/readyz")
		checks, _ := body["checks"].(map[string]any)
		wantStatus := "ok"
		if c.code != http.StatusOK {
			wantStatus = "degraded"
		}
		if rec.Code != c.code || body["status"] != wantStatus || checks["database"] != c.database || checks["monitor"] != c.monitor {
			t.Errorf("%s: %d %v", c.name, rec.Code, body)
		}
		if len(body) != 3 || body["checked_at"] == nil {
			t.Errorf("%s: jawaban hanya status, checked_at, checks: %v", c.name, body)
		}
		if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Errorf("%s: header %v", c.name, rec.Header())
		}
	}
}

func TestReadinessCacheAndClientCancel(t *testing.T) {
	calls := 0
	now := time.Date(2026, 10, 17, 7, 0, 0, 0, time.UTC)
	rd := &readiness{db: fakeDB{}, now: func() time.Time { return now }, lastRun: func(ctx context.Context) (time.Time, error) {
		calls++
		if ctx.Err() != nil {
			return time.Time{}, ctx.Err()
		}
		return now, nil
	}}
	// Klien yang sudah memutus koneksi tidak boleh menghasilkan degraded palsu.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := rd.result(ctx); !ok || calls != 1 {
		t.Fatalf("pemeriksaan pertama: ok=%v calls=%d", ok, calls)
	}
	now = now.Add(readyTTL - time.Second)
	if _, ok := rd.result(context.Background()); !ok || calls != 1 {
		t.Fatalf("masih dalam cache: ok=%v calls=%d", ok, calls)
	}
	now = now.Add(time.Second)
	if _, ok := rd.result(context.Background()); !ok || calls != 2 {
		t.Fatalf("cache kedaluwarsa harus memeriksa ulang: calls=%d", calls)
	}
}

func TestMonitorLastRunURL(t *testing.T) {
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "monitor_last_run_timestamp_seconds 1.76e+09\n")
	}))
	defer srv.Close()
	fn := monitorLastRun(log, func(k string) string {
		if k == "MONITOR_METRICS_URL" {
			return srv.URL + "/metrics"
		}
		return ""
	})
	got, err := fn(context.Background())
	if err != nil || got.Unix() != 1760000000 {
		t.Fatalf("waktu %v galat %v", got, err)
	}
	bad := monitorLastRun(log, func(string) string { return "::bukan-url" })
	if _, err := bad(context.Background()); err == nil {
		t.Fatal("URL tidak valid harus galat (readyz degraded)")
	}
}
