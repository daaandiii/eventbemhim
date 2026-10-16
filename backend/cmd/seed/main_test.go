package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestRunValidatesEnv(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"tanpa DATABASE_URL", map[string]string{}, "DATABASE_URL"},
		{"sandi demo pendek", map[string]string{"DATABASE_URL": "postgres://x@127.0.0.1:1/x", "DEMO_PASSWORD": "pendek"}, "DEMO_PASSWORD"},
		{"kunci audit kosong", map[string]string{"DATABASE_URL": "postgres://x@127.0.0.1:1/x", "DEMO_PASSWORD": "sandi-demo-panjang"}, "AUDIT_HMAC_KEY"},
	}
	for _, c := range cases {
		err := run(context.Background(), env(c.env), log)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, mau memuat %q", c.name, err, c.want)
		}
	}
}

func TestSeedData(t *testing.T) {
	if len(demoEvents) != 4 {
		t.Fatalf("event demo = %d, mau 4", len(demoEvents))
	}
	a, b, c, d := demoEvents[0], demoEvents[1], demoEvents[2], demoEvents[3]
	if !d.Closed || d.StartsIn+d.Duration >= 0 || d.Slug != eventDSlug {
		t.Errorf("Event D harus sudah lewat dan ditutup: %+v", d)
	}
	if a.Slug != eventASlug || b.Slug != eventBSlug || a.Closed || b.Closed || c.Closed {
		t.Errorf("urutan/slug event A-C berubah: %s %s %s", a.Slug, b.Slug, c.Slug)
	}
	if a.PriceIDR != 25000 || a.Capacity != 150 || a.OrgSlug != "bem-unipi" || a.StartsIn >= 0 || a.StartsIn+a.Duration <= 0 {
		t.Errorf("Event A tidak sesuai (berbayar Rp25.000, kapasitas 150, BEM, sedang berlangsung): %+v", a)
	}
	if b.PriceIDR != 0 {
		t.Errorf("Event B harus gratis: %+v", b)
	}
	if c.PriceIDR == 0 || c.Capacity != 2 {
		t.Errorf("Event C harus berbayar dengan sisa 2 kursi: %+v", c)
	}
	for _, e := range demoEvents {
		if !slugOK(e.Slug) {
			t.Errorf("slug tidak valid: %s", e.Slug)
		}
	}
	for _, u := range demoUsers {
		if !strings.HasSuffix(u.Email, "@example.com") {
			t.Errorf("akun demo harus @example.com: %s", u.Email)
		}
	}
}

func slugOK(s string) bool {
	if len(s) < 3 || len(s) > 80 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
