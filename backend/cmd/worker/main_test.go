package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthMux(t *testing.T) {
	h := newHealthMux()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"service":"worker"`) {
		t.Fatalf("/healthz = %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "go_goroutines") {
		t.Fatalf("/metrics = %d", rec.Code)
	}
	// Metrik email per kelas/alasan terdaftar sejak start (seri bernilai 0).
	for _, m := range []string{`email_throttled_total{class="reset"}`, `email_suppressed_total{reason="not_allowlisted"}`,
		`email_deferred_total{reason="global_quota"}`} {
		if !strings.Contains(rec.Body.String(), m) {
			t.Errorf("metrik %s tidak ada", m)
		}
	}
}

func TestUnknownSubcommand(t *testing.T) {
	if code := runCmd([]string{"nggak-ada"}); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestMailtestSubcommand(t *testing.T) {
	// Validasi argumen terjadi sebelum koneksi DB/SMTP.
	t.Setenv("ADMIN_EMAILS", "")
	t.Setenv("DATABASE_URL", "")
	for _, args := range [][]string{{"mailtest"}, {"mailtest", "-to", "bukan-email"}, {"mailtest", "-x"}, {"mailtest", "-to", "uji@gmail.com"}} {
		if code := runCmd(args); code != 1 {
			t.Errorf("%v: exit %d, mau 1", args, code)
		}
	}
}
