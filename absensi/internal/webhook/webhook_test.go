package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestSignMatchesStandardWebhooks(t *testing.T) {
	secret := []byte("rahasia-webhook-uji-0123456789")
	body := []byte(`{"type":"scan.accepted"}`)
	got := Sign(secret, "msg_1", 1700000000, body)

	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("msg_1.1700000000." + string(body)))
	want := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if got != want {
		t.Fatalf("Sign = %s, want %s", got, want)
	}
}

func TestSignatureHeaderRotation(t *testing.T) {
	body := []byte(`{}`)
	h := SignatureHeader([][]byte{[]byte("baru-0123456789abcdef"), nil, []byte("lama-0123456789abcdef")}, "msg_2", 42, body)
	parts := strings.Split(h, " ")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "v1,") || !strings.HasPrefix(parts[1], "v1,") {
		t.Fatalf("header rotasi = %q", h)
	}
	now := time.Unix(42, 0)
	for _, s := range []string{"baru-0123456789abcdef", "lama-0123456789abcdef"} {
		if !Verify([]byte(s), "msg_2", "42", h, body, now, 5*time.Minute) {
			t.Fatalf("tanda tangan untuk %s tidak terverifikasi", s)
		}
	}
	if Verify([]byte("lain-0123456789abcdef"), "msg_2", "42", h, body, now, 5*time.Minute) {
		t.Fatal("secret lain seharusnya ditolak")
	}
	if Verify([]byte("baru-0123456789abcdef"), "msg_2", "42", h, body, now.Add(6*time.Minute), 5*time.Minute) {
		t.Fatal("timestamp di luar toleransi seharusnya ditolak")
	}
	if Verify([]byte("baru-0123456789abcdef"), "msg_2", "42", h, []byte(`{"x":1}`), now, 5*time.Minute) {
		t.Fatal("body berubah seharusnya ditolak")
	}
}

func TestDefaultScheduleSequence(t *testing.T) {
	s := DefaultSchedule()
	created := time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC)
	now := created
	want := []time.Duration{10 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, time.Hour, time.Hour, time.Hour}
	for i, w := range want {
		next, ok := s.Next(i+1, created, now)
		if !ok {
			t.Fatalf("percobaan %d: menyerah terlalu cepat", i+1)
		}
		if got := next.Sub(now); got != w {
			t.Fatalf("percobaan %d: jeda %v, want %v", i+1, got, w)
		}
		now = next
	}
	// Terus per jam sampai melewati 24 jam sejak dibuat, lalu failed.
	attempts := len(want)
	for {
		next, ok := s.Next(attempts+1, created, now)
		if !ok {
			break
		}
		if next.Sub(now) != time.Hour {
			t.Fatalf("jeda setelah tahap awal = %v, want 1 jam", next.Sub(now))
		}
		now = next
		attempts++
		if attempts > 100 {
			t.Fatal("tidak pernah menyerah")
		}
	}
	if now.Sub(created) > 24*time.Hour || now.Sub(created) < 23*time.Hour {
		t.Fatalf("percobaan terakhir pada %v setelah dibuat, want mendekati 24 jam", now.Sub(created))
	}
}

func TestScheduleScaled(t *testing.T) {
	s := DefaultSchedule().Scaled(10)
	if s.Delays[0] != time.Second || s.Repeat != 6*time.Minute || s.MaxAge != 144*time.Minute {
		t.Fatalf("jadwal dipadatkan = %+v", s)
	}
	if DefaultSchedule().Scaled(1).Delays[0] != 10*time.Second {
		t.Fatal("pembagi 1 harus tidak mengubah jadwal")
	}
}
