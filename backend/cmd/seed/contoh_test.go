package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
)

func TestContohGuard(t *testing.T) {
	cases := []struct {
		name, base, confirm string
		ok                  bool
	}{
		{"cocok", "https://bemhim.dandi.biz.id", "bemhim.dandi.biz.id", true},
		{"cocok huruf besar", "https://bemhim.dandi.biz.id", " BEMHIM.dandi.biz.id ", true},
		{"lokal setara", "http://127.0.0.1:3017", "localhost", true},
		{"lokal localhost", "http://localhost:3017", "localhost", true},
		{"tanpa konfirmasi", "https://bemhim.dandi.biz.id", "", false},
		{"host lain", "https://bemhim.dandi.biz.id", "localhost", false},
		{"subdomain mirip", "https://bemhim.dandi.biz.id", "dandi.biz.id", false},
		{"base kosong", "", "localhost", false},
	}
	for _, c := range cases {
		env := map[string]string{"PUBLIC_BASE_URL": c.base, "CONTOH_CONFIRM": c.confirm}
		err := contohGuard(func(k string) string { return env[k] })
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, mau ok=%v", c.name, err, c.ok)
		}
	}
	// DEMO_MODE tidak berpengaruh (pagar contoh berdiri sendiri).
	env := map[string]string{"PUBLIC_BASE_URL": "https://bemhim.dandi.biz.id", "CONTOH_CONFIRM": "bemhim.dandi.biz.id", "DEMO_MODE": "false"}
	if err := contohGuard(func(k string) string { return env[k] }); err != nil {
		t.Errorf("DEMO_MODE=false tidak boleh menolak mode contoh: %v", err)
	}
}

func TestRunContohRejectsBeforeDB(t *testing.T) {
	env := map[string]string{"PUBLIC_BASE_URL": "https://bemhim.dandi.biz.id", "DATABASE_URL": "postgres://x@127.0.0.1:1/x"}
	err := runContoh(context.Background(), func(k string) string { return env[k] }, slog.New(slog.NewTextHandler(io.Discard, nil)), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "CONTOH_CONFIRM") {
		t.Fatalf("err = %v, mau penolakan CONTOH_CONFIRM", err)
	}
}

func TestContohData(t *testing.T) {
	now := time.Date(2026, 10, 17, 3, 0, 0, 0, time.UTC)
	free, paid := 0, 0
	seen := map[string]bool{}
	for _, e := range contohEvents {
		if seen[e.Slug] || !slugOK(e.Slug) || strings.HasPrefix(e.Slug, "demo-") {
			t.Errorf("slug tidak valid/ganda: %s", e.Slug)
		}
		seen[e.Slug] = true
		if strings.ContainsAny(e.Title+e.Summary+e.Body+e.Venue, "—–") {
			t.Errorf("%s: teks UI tidak boleh memuat em-dash/en-dash", e.Slug)
		}
		if strings.HasPrefix(strings.ToLower(e.Title), "[") || strings.Contains(strings.ToLower(e.Title), "contoh") {
			t.Errorf("%s: judul tidak boleh diberi prefiks/penanda", e.Slug)
		}
		if len([]rune(contohMarker+" "+e.Summary)) > 280 || len(e.Title) > 200 {
			t.Errorf("%s: ringkasan/judul terlalu panjang", e.Slug)
		}
		if n := strings.Count(e.Body, ". ") + 1; n < 2 || n > 4 {
			t.Errorf("%s: deskripsi %d kalimat, mau 2-4", e.Slug, n)
		}
		if !strings.HasSuffix(e.ContactEmail, "@example.com") || !mailer.IsReservedDomain(e.ContactEmail) {
			t.Errorf("%s: kontak harus @example.com", e.Slug)
		}
		if e.Capacity < 40 || e.Capacity > 200 {
			t.Errorf("%s: kapasitas %d di luar 40-200", e.Slug, e.Capacity)
		}
		if e.Day < 3 || e.Day > 42 {
			t.Errorf("%s: hari %d di luar 3 hari s.d. 6 minggu", e.Slug, e.Day)
		}
		starts, ends := contohSchedule(e, now)
		w := starts.In(wibZone)
		if w.Hour() < 7 || ends.In(wibZone).Hour() > 21 || !starts.After(now.Add(48*time.Hour)) {
			t.Errorf("%s: jadwal tidak wajar %s - %s", e.Slug, w, ends.In(wibZone))
		}
		opens, closes := contohWindow(e, now, starts)
		if !closes.After(opens) {
			t.Errorf("%s: jendela pendaftaran terbalik", e.Slug)
		}
		if e.RegClosed {
			paid++
			if e.PriceIDR <= 0 || !closes.Before(now) || contohTarget(e) != 0 {
				t.Errorf("%s: event berbayar contoh harus berharga, tertutup, dan tanpa pendaftar", e.Slug)
			}
			continue
		}
		free++
		if e.PriceIDR != 0 {
			t.Errorf("%s: event contoh terbuka harus gratis", e.Slug)
		}
		if opens.After(now) || !closes.After(now) {
			t.Errorf("%s: jendela pendaftaran harus terbuka saat seed", e.Slug)
		}
		if e.FillPct < 10 || e.FillPct > 60 || contohTarget(e) < 1 {
			t.Errorf("%s: pengisian %d%% di luar 10-60%%", e.Slug, e.FillPct)
		}
	}
	if free != 6 || paid != 1 {
		t.Fatalf("event contoh: gratis %d (mau 6), berbayar tertutup %d (mau 1)", free, paid)
	}
	for i := range contohPoolSize() {
		email, name := contohUser(i)
		e2, n2 := contohUser(i)
		if email != e2 || name != n2 {
			t.Fatalf("nama peserta contoh tidak deterministik: %s/%s", name, n2)
		}
		if !mailer.IsReservedDomain(email) || !strings.HasPrefix(email, "peserta.contoh") || len(strings.Fields(name)) != 2 {
			t.Fatalf("peserta contoh tidak valid: %s %q", email, name)
		}
	}
}
