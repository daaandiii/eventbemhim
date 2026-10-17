package notify

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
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
	want := map[string]bool{outbox.PassRegistered: true, outbox.UserErased: true, outbox.PaymentExpired: true,
		outbox.CertificateIssued: true, outbox.CertificateReissued: true}
	for _, b := range c.Bindings {
		if b == "auth.*" {
			t.Fatal("auth.* harus di antrean notifications-auth, bukan notifications")
		}
		delete(want, b)
	}
	if len(want) > 0 {
		t.Fatalf("binding hilang: %v", want)
	}
	a := AuthConsumer(deps.Deps{})
	if a.Queue != mq.QueueNotificationsAuth || a.Prefetch != 5 || a.Handle == nil || len(a.Bindings) != 1 || a.Bindings[0] != "auth.*" {
		t.Fatalf("auth consumer = %+v", a)
	}
	// Topologi hasil kedua consumer: auth.* hanya ke notifications-auth dan binding lama dilepas.
	top := mq.BuildTopology(mq.DefaultRetryTiers(), []mq.Consumer{c, a})
	for _, b := range top.Bindings {
		if b.Key == "auth.*" && b.Queue != mq.QueueNotificationsAuth {
			t.Fatalf("auth.* masih ke %s", b.Queue)
		}
	}
	if len(top.Unbindings) != 1 || top.Unbindings[0].Queue != mq.QueueNotifications {
		t.Fatalf("unbindings = %+v", top.Unbindings)
	}
}

// fakeSender meniru mailer untuk uji pemetaan galat dan penutupan email tertunda.
type fakeSender struct {
	err     error
	dropped []string
}

func (f *fakeSender) Send(context.Context, mailer.Email) (mailer.Result, error) {
	if f.err != nil {
		return mailer.Result{Status: mailer.StatusDeferred}, f.err
	}
	return mailer.Result{Status: mailer.StatusSent}, nil
}

func (f *fakeSender) DropDeferred(_ context.Context, key string) error {
	f.dropped = append(f.dropped, key)
	return nil
}

func TestSendMapsQuotaToDefer(t *testing.T) {
	f := &fakeSender{err: &mailer.DeferredError{Reason: mailer.ReasonGlobalQuota, Wait: 42 * time.Minute}}
	s := &Service{Mail: f, Log: slog.Default()}
	_, err := s.send(context.Background(), mailer.Email{})
	wait, ok := mq.DeferWait(err)
	if !ok || wait != 42*time.Minute || mq.Decide(err, mq.MaxAttempts) != mq.OutcomeDefer {
		t.Fatalf("kuota harus ditunda tanpa memakan percobaan: %v %v", wait, err)
	}
	f.err = errors.New("smtp 451")
	if _, err := s.send(context.Background(), mailer.Email{}); mq.IsDeferred(err) || mq.Decide(err, 0) != mq.OutcomeRetry {
		t.Fatalf("galat transport tetap retry biasa: %v", err)
	}
	s.dropStale(context.Background(), "k1")
	if len(f.dropped) != 1 || f.dropped[0] != "k1" {
		t.Fatalf("dropStale = %v", f.dropped)
	}
	// Sender tanpa DropDeferred: tidak panik.
	(&Service{Mail: plainSender{}, Log: slog.Default()}).dropStale(context.Background(), "k2")
}

type plainSender struct{}

func (plainSender) Send(context.Context, mailer.Email) (mailer.Result, error) {
	return mailer.Result{}, nil
}

func TestHariWIB(t *testing.T) {
	// 17.30 UTC = 00.30 WIB hari berikutnya: dedupe harian memakai tanggal WIB.
	if got := hariWIB(time.Date(2026, 10, 17, 17, 30, 0, 0, time.UTC)); got != "20261018" {
		t.Fatalf("hariWIB = %s", got)
	}
}

// v7At membuat UUIDv7 dengan waktu pembuatan at (milidetik).
func v7At(at time.Time) string {
	u := uuid.NewV7()
	ms := uint64(at.UnixMilli())
	for i := 0; i < 6; i++ {
		u[i] = byte(ms >> (8 * (5 - i)))
	}
	return u.String()
}

func TestMsgDayFromMessageTime(t *testing.T) {
	// Pesan dibuat 23.50 WIB, ditunda kuota, diproses ulang 00.20 WIB: kunci tetap
	// memakai tanggal pembuatan sehingga baris deferred lama ikut diselesaikan.
	created := time.Date(2026, 10, 17, 16, 50, 0, 0, time.UTC)
	s := &Service{Now: func() time.Time { return created.Add(30 * time.Minute) }}
	if got := s.msgDay(v7At(created)); got != "20261017" {
		t.Fatalf("msgDay = %s, mau 20261017 (tanggal pembuatan pesan)", got)
	}
	if got := s.msgDay(uuid.New().String()); got != "20261018" { // v4: waktu sekarang
		t.Fatalf("msgDay v4 = %s, mau 20261018", got)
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
