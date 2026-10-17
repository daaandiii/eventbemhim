package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemoGuard(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		ok   bool
		want string // potongan pesan galat
	}{
		{"tanpa DEMO_MODE", map[string]string{"PUBLIC_BASE_URL": "http://localhost:3017"}, false, "DEMO_MODE"},
		{"DEMO_MODE=false", map[string]string{"DEMO_MODE": "false", "PUBLIC_BASE_URL": "http://localhost:3017"}, false, "DEMO_MODE"},
		{"DEMO_MODE tidak valid", map[string]string{"DEMO_MODE": "ya", "PUBLIC_BASE_URL": "http://localhost:3017"}, false, "DEMO_MODE"},
		{"localhost", map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "http://localhost:3017"}, true, ""},
		{"LOCALHOST huruf besar", map[string]string{"DEMO_MODE": "TRUE", "PUBLIC_BASE_URL": "http://LOCALHOST:3017/"}, true, ""},
		{"127.0.0.1", map[string]string{"DEMO_MODE": "1", "PUBLIC_BASE_URL": "http://127.0.0.1:3017"}, true, ""},
		{"::1", map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "http://[::1]:3017"}, true, ""},
		{"host produksi", map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "https://bemhim.dandi.biz.id"}, false, "bemhim.dandi.biz.id"},
		{"host menyamar localhost", map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "http://localhost.evil.test:3017"}, false, "localhost.evil.test"},
		{"subdomain 127.0.0.1", map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "http://127.0.0.1.nip.io"}, false, "127.0.0.1.nip.io"},
		{"userinfo ditolak", map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "http://127.0.0.1@evil.test"}, false, "userinfo"},
		{"PUBLIC_BASE_URL kosong", map[string]string{"DEMO_MODE": "true"}, false, "kosong"},
		{"host produksi + penanda terverifikasi", map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "https://demo.example.org",
			"DEMO_HOST_VERIFIED": "1"}, true, ""},
		{"penanda tanpa DEMO_MODE", map[string]string{"DEMO_MODE": "false", "PUBLIC_BASE_URL": "https://demo.example.org",
			"DEMO_HOST_VERIFIED": "1"}, false, "DEMO_MODE"},
		{"DEMO_HOST_VERIFIED selain 1", map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "https://demo.example.org",
			"DEMO_HOST_VERIFIED": "true"}, false, "demo.example.org"},
	}
	for _, c := range cases {
		err := demoGuard(func(k string) string { return c.env[k] })
		if c.ok && err != nil {
			t.Errorf("%s: harus lolos, dapat %v", c.name, err)
		}
		if !c.ok && (err == nil || !strings.Contains(err.Error(), c.want) || !strings.HasPrefix(err.Error(), "seed ditolak")) {
			t.Errorf("%s: harus ditolak dengan pesan memuat %q, dapat %v", c.name, c.want, err)
		}
	}
}

// Pagar diperiksa sebelum apa pun (DB tidak pernah dihubungi bila ditolak).
func TestRunRejectsNonDemoBeforeDB(t *testing.T) {
	env := map[string]string{"DEMO_MODE": "true", "PUBLIC_BASE_URL": "https://bemhim.dandi.biz.id",
		"DATABASE_URL": "postgres://x@127.0.0.1:1/x", "DEMO_PASSWORD": "sandi-demo-panjang", "AUDIT_HMAC_KEY": "k1:" + strings.Repeat("ab", 32)}
	err := run(context.Background(), func(k string) string { return env[k] }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil || !strings.HasPrefix(err.Error(), "seed ditolak") {
		t.Fatalf("seed di host produksi harus ditolak oleh pagar, dapat %v", err)
	}
}

// Jalur penolakan pagar skrip demo (scripts/demo/guard_test.sh) memakai compose tiruan:
// tidak menyentuh docker dan tidak menjalankan reset sungguhan.
func TestShellDemoGuards(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash tidak tersedia")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "..", "scripts", "demo", "guard_test.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Skipf("scripts/demo tidak tersedia: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), bash, script)
	cmd.Env = append(os.Environ(), "COMPOSE=") // stub dipasang oleh skrip; jangan pernah docker sungguhan
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("guard_test.sh gagal: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "0 gagal") {
		t.Fatalf("ringkasan tak terduga:\n%s", out)
	}
}
