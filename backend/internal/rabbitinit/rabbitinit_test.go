package rabbitinit

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRunIdempotent(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "admin" || p != "adminpw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/overview" {
			_, _ = io.WriteString(w, `{}`)
			return
		}
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		_, existed := calls[r.URL.Path]
		calls[r.URL.Path] = body
		mu.Unlock()
		if existed {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer srv.Close()

	cfg := Config{MgmtURL: srv.URL, AdminUser: "admin", AdminPass: "adminpw", AppPassword: "apppw", MonitorPassword: "monpw", WaitTimeout: 2 * time.Second}
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	for i := 0; i < 2; i++ {
		if err := Run(context.Background(), log, cfg); err != nil {
			t.Fatalf("run #%d: %v", i+1, err)
		}
	}
	if calls["/api/permissions/eventbem/eventbem_app"]["configure"] != ".*" {
		t.Fatalf("izin app salah: %v", calls)
	}
	mon := calls["/api/permissions/eventbem/eventbem_monitor"]
	if mon["read"] != ".*" || mon["write"] != "^$" || mon["configure"] != "^$" {
		t.Fatalf("izin monitor harus read saja: %v", mon)
	}
	if calls["/api/users/eventbem_monitor"]["tags"] != "monitoring" || calls["/api/users/eventbem_app"]["password"] != "apppw" {
		t.Fatalf("user salah: %v", calls)
	}
	if _, ok := calls["/api/vhosts/eventbem"]; !ok {
		t.Fatal("vhost tidak dibuat")
	}
	for _, pw := range []string{"adminpw", "apppw", "monpw"} {
		if strings.Contains(logs.String(), pw) {
			t.Fatalf("password bocor di log: %s", logs.String())
		}
	}
}

func TestFromEnvMissing(t *testing.T) {
	_, err := FromEnv(func(string) string { return "" })
	if err == nil {
		t.Fatal("harus gagal")
	}
	for _, n := range []string{"RABBITMQ_DEFAULT_USER", "RABBITMQ_DEFAULT_PASS", "RABBITMQ_APP_PASSWORD", "RABBITMQ_MONITOR_PASSWORD"} {
		if !strings.Contains(err.Error(), n) {
			t.Fatalf("error tidak menyebut %s: %v", n, err)
		}
	}
}

func TestWrongAdminCredentialsFailFast(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	cfg := Config{MgmtURL: srv.URL, AdminUser: "x", AdminPass: "y", AppPassword: "a", MonitorPassword: "m", WaitTimeout: 30 * time.Second}
	start := time.Now()
	if err := Run(context.Background(), slog.New(slog.NewJSONHandler(io.Discard, nil)), cfg); err == nil {
		t.Fatal("harus gagal")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("kredensial salah harus gagal cepat")
	}
}
