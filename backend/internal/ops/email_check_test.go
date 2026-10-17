package ops

import (
	"strings"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
)

// Pemeriksaan "email" menampilkan mode email efektif (BL-03).
func TestHealthEmailMode(t *testing.T) {
	check := func(e map[string]string) Check {
		t.Helper()
		for _, c := range NewService(deps.Deps{}, env(e)).Health(t.Context()).Checks {
			if c.Name == "email" {
				return c
			}
		}
		t.Fatal("pemeriksaan email hilang")
		return Check{}
	}
	smtp := map[string]string{"MAIL_DELIVERY": "smtp", "SMTP_HOST": "127.0.0.1", "SMTP_PORT": "1", "MAIL_FROM_ADDRESS": "noreply@kampus.ac.id"}
	with := func(k, v string) map[string]string {
		out := map[string]string{k: v}
		for kk, vv := range smtp {
			out[kk] = vv
		}
		return out
	}
	if c := check(map[string]string{"MAIL_DELIVERY": "log"}); c.Status != StatusOK || !strings.Contains(c.Detail, "Mode log") {
		t.Fatalf("log: %+v", c)
	}
	if c := check(with("MAIL_SMTP_RECIPIENT_ALLOWLIST", "*")); c.Status != StatusOK || !strings.Contains(c.Detail, "SMTP terbuka") {
		t.Fatalf("terbuka: %+v", c)
	}
	if c := check(with("MAIL_SMTP_RECIPIENT_ALLOWLIST", "admin@kampus.ac.id")); c.Status != StatusOK ||
		!strings.Contains(c.Detail, "SMTP terbatas") || strings.Contains(c.Detail, "admin@") {
		t.Fatalf("terbatas: %+v", c)
	}
	if c := check(smtp); c.Status != StatusDegraded || !strings.Contains(c.Detail, "allowlist kosong") {
		t.Fatalf("tertutup: %+v", c)
	}
	if c := check(with("MAIL_GLOBAL_PER_HOUR", "-1")); c.Status != StatusDegraded || !strings.Contains(c.Detail, "MAIL_GLOBAL_PER_HOUR") {
		t.Fatalf("tidak valid: %+v", c)
	}
	// BL-41: pembayaran produksi tetapi email masih mode log atau allowlist terbatas = degraded.
	prod := "https://tripay.co.id/api"
	if c := check(map[string]string{"MAIL_DELIVERY": "log", "TRIPAY_BASE_URL": prod}); c.Status != StatusDegraded ||
		!strings.Contains(c.Detail, "MAIL_DELIVERY=log") {
		t.Fatalf("produksi log: %+v", c)
	}
	limited := with("MAIL_SMTP_RECIPIENT_ALLOWLIST", "admin@kampus.ac.id")
	limited["TRIPAY_BASE_URL"] = prod
	if c := check(limited); c.Status != StatusDegraded || !strings.Contains(c.Detail, "allowlist SMTP masih terbatas") || strings.Contains(c.Detail, "admin@") {
		t.Fatalf("produksi terbatas: %+v", c)
	}
	open := with("MAIL_SMTP_RECIPIENT_ALLOWLIST", "*")
	open["TRIPAY_BASE_URL"] = prod
	if c := check(open); c.Status != StatusOK || !strings.Contains(c.Detail, "SMTP terbuka") {
		t.Fatalf("produksi terbuka: %+v", c)
	}
}

// Kartu peringatan email (BL-41): gagal, tertunda, dan tertahan konfigurasi; bukan
// domain uji, throttle, atau email basi.
func TestEmailWarnings(t *testing.T) {
	in := []EmailReason{
		{Status: "sent", Count: 90, Level: "info"},
		{Status: "queued", Count: 2, Level: "info"},
		{Status: "sending", Count: 1, Level: "info", Label: "Sedang dikirim"},
		{Status: "failed", Count: 1, Level: "warning", Label: "Gagal dikirim", Hint: "Periksa SMTP."},
		{Status: "deferred", Reason: "global_quota", Count: 12, Level: "info", Label: "Menunggu kuota per jam"},
		{Status: "deferred", Reason: "max_sends", Count: 3, Level: "warning", Label: "Menunggu batas total kiriman"},
		{Status: "suppressed", Reason: "not_allowlisted", Count: 4, Level: "warning", Label: "Di luar allowlist SMTP"},
		{Status: "suppressed", Reason: "reserved_domain", Count: 7, Level: "info"},
		{Status: "suppressed", Reason: "throttled", Count: 1, Level: "info"},
		{Status: "suppressed", Reason: "delivery_log", Count: 0, Level: "warning"},
	}
	got := EmailWarnings(in)
	var keys []string
	for _, w := range got {
		keys = append(keys, w.Key)
		if !strings.Contains(w.Detail, "email dalam 24 jam terakhir") || strings.ContainsAny(w.Detail+w.Title, "—·") {
			t.Errorf("detail %s: %q", w.Key, w.Detail)
		}
	}
	want := "failed,deferred:global_quota,deferred:max_sends,suppressed:not_allowlisted"
	if strings.Join(keys, ",") != want {
		t.Fatalf("kartu = %v, mau %s", keys, want)
	}
	if len(EmailWarnings(nil)) != 0 {
		t.Fatal("tanpa data: tanpa kartu")
	}
}
