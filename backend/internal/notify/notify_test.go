package notify

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

func TestErasedEmailRoundTrip(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	uid := uuid.New()
	enc, err := SealErasedEmail(key, uid, "budi@gmail.com")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(enc, "budi") {
		t.Fatal("email tidak terenkripsi")
	}
	got, err := OpenErasedEmail(key, uid, enc)
	if err != nil || got != "budi@gmail.com" {
		t.Fatalf("got %q err %v", got, err)
	}
	if _, err := OpenErasedEmail(key, uuid.New(), enc); err == nil {
		t.Fatal("AAD user_id lain harus gagal")
	}
	// Pesan lama dengan label legacy (api sebelum perbaikan G3) tetap terbuka; AAD tetap dicek.
	sealed, err := authn.Seal(authn.DeriveKey(key, erasedEmailLabelLegacy), []byte("budi@gmail.com"), []byte(uid.String()))
	if err != nil {
		t.Fatal(err)
	}
	legacy := base64.RawURLEncoding.EncodeToString(sealed)
	if got, err := OpenErasedEmail(key, uid, legacy); err != nil || got != "budi@gmail.com" {
		t.Fatalf("legacy: got %q err %v", got, err)
	}
	if _, err := OpenErasedEmail(key, uuid.New(), legacy); err == nil {
		t.Fatal("legacy dengan AAD user_id lain harus gagal")
	}
	// Label lain sama sekali: gagal.
	other, _ := authn.Seal(authn.DeriveKey(key, "label/lain"), []byte("budi@gmail.com"), []byte(uid.String()))
	if _, err := OpenErasedEmail(key, uid, base64.RawURLEncoding.EncodeToString(other)); err == nil {
		t.Fatal("label tidak dikenal harus gagal")
	}
}

func TestConsumerSpec(t *testing.T) {
	c := Consumer(deps.Deps{})
	if c.Queue != mq.QueueNotifications || c.Prefetch != 5 || c.Handle == nil {
		t.Fatalf("consumer = %+v", c)
	}
	want := map[string]bool{"auth.*": true, outbox.PassRegistered: true, outbox.UserErased: true, outbox.PaymentExpired: true}
	for _, b := range c.Bindings {
		delete(want, b)
	}
	if len(want) > 0 {
		t.Fatalf("binding hilang: %v", want)
	}
}

func TestHandleValidation(t *testing.T) {
	s := &Service{Mail: nil}
	if err := s.Handle(context.Background(), mq.Message{Type: outbox.PassRegistered}); err == nil || mq.IsPermanent(err) {
		t.Fatalf("tanpa DB harus galat transien, got %v", err)
	}
}

func TestReasonLabelAndTime(t *testing.T) {
	if ReasonLabel("name_typo") != "perbaikan ejaan nama" || ReasonLabel("??") != "pembaruan data sertifikat" {
		t.Fatal("ReasonLabel")
	}
	ts := time.Date(2026, 10, 17, 2, 15, 0, 0, time.UTC)
	if jam(ts) != "09.15" || strings.HasSuffix(tanggalJam(ts), "WIB") {
		t.Fatalf("jam=%q tanggalJam=%q", jam(ts), tanggalJam(ts))
	}
}

func TestShouldSendPaymentExpired(t *testing.T) {
	cases := []struct {
		erased   bool
		reg, pay string
		want     bool
	}{
		{false, "expired", "EXPIRED", true},
		{false, "expired", "expired", true},
		{false, "expired", "PAID", false},      // PAID terlambat (refund), bukan kedaluwarsa
		{false, "confirmed", "EXPIRED", false}, // sudah lunas lewat attempt lain
		{false, "cancelled", "EXPIRED", false},
		{true, "expired", "EXPIRED", false},
	}
	for _, c := range cases {
		if got := ShouldSendPaymentExpired(c.erased, c.reg, c.pay); got != c.want {
			t.Errorf("ShouldSendPaymentExpired(%v,%s,%s) = %v", c.erased, c.reg, c.pay, got)
		}
	}
}
