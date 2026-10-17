package payment

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

func TestMerchantRefFormat(t *testing.T) {
	re := regexp.MustCompile(`^EBH-[0-9a-f]{32}$`)
	a, b := NewMerchantRef(), NewMerchantRef()
	if !re.MatchString(a) || a == b {
		t.Fatalf("merchant_ref %q %q", a, b)
	}
}

func TestConfigAndExpiry(t *testing.T) {
	base, _ := platform.ParseBaseURL("http://localhost:3017")
	env := map[string]string{"TRIPAY_MERCHANT_CODE": "T1", "TRIPAY_API_KEY": "a", "TRIPAY_PRIVATE_KEY": "p",
		"PAYMENT_CHANNELS_ALLOWLIST": "qris, briva", "TRIPAY_CALLBACK_IP_ALLOWLIST": "95.111.200.230,2a04:3543:1000:2310::/64,bukan-ip",
		"TRIPAY_CALLBACK_VERIFY": "DETAIL"}
	c := ConfigFromEnv(func(k string) string { return env[k] }, base)
	if !c.Configured() || c.BaseURL != tripay.DefaultBaseURL || c.CallbackURL != "http://localhost:3017/api/v1/payments/callback/tripay" {
		t.Fatalf("config: %+v", c)
	}
	if len(c.ChannelsAllowlist) != 2 || c.ChannelsAllowlist[0] != "QRIS" || len(c.CallbackIPAllowlist) != 2 || c.CallbackVerify != "detail" {
		t.Fatalf("list: %+v", c)
	}
	if got := c.ReturnBase.Abs("/app/pendaftaran/x"); got != "http://localhost:3017/app/pendaftaran/x" {
		t.Fatal(got)
	}
	// Kanal tak dikenal: 60 mnt (BL-66), satu-satunya nilai di dalam semua rentang resmi.
	cases := map[string]time.Duration{"QRIS": 45 * time.Minute, "DANA": 45 * time.Minute, "BRIVA": 120 * time.Minute,
		"BCAVA": 120 * time.Minute, "MUAMALATVA": 120 * time.Minute, "XYZ": 60 * time.Minute}
	for m, want := range cases {
		if got := c.ExpiryFor(m); got != want {
			t.Errorf("%s: %v want %v", m, got, want)
		}
	}
	c.LongExpiry = 300 * time.Minute
	if got := c.ExpiryFor("MUAMALATVA"); got != 180*time.Minute { // dijepit ke rentang resmi 60–180
		t.Fatalf("clamp: %v", got)
	}
	empty := ConfigFromEnv(func(string) string { return "" }, base)
	if empty.Configured() || NewTripayProvider(empty) != nil || len(empty.ChannelsAllowlist) != len(DefaultChannelsAllowlist) || empty.CallbackVerify != "off" {
		t.Fatalf("default: %+v", empty)
	}
}

func TestChannelsFilter(t *testing.T) {
	fake := tripaytest.New()
	defer fake.Close()
	s := &Service{Provider: &TripayProvider{C: fake.Client(2 * time.Second)},
		Cfg: Config{ChannelsAllowlist: []string{"QRIS", "BRIVA", "BCAVA", "ALFAMART"}}}
	chs, err := s.Channels(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	// ALFAMART tidak aktif; urutan mengikuti allowlist.
	if len(chs) != 3 || chs[0].Code != "QRIS" || chs[1].Code != "BRIVA" || chs[2].Code != "BCAVA" {
		t.Fatalf("channels: %+v", chs)
	}
	if chs[0].FeePercent != 0.7 || chs[0].FeeFlat != 750 {
		t.Fatalf("fee: %+v", chs[0])
	}
	// Rp5.000: VA (minimum Rp10.000) tersaring, QRIS tetap.
	chs, _ = s.Channels(context.Background(), 5000)
	if len(chs) != 1 || chs[0].Code != "QRIS" {
		t.Fatalf("filter nominal: %+v", chs)
	}
	// Rp6 juta: QRIS (maks Rp5 juta) tersaring.
	chs, _ = s.Channels(context.Background(), 6_000_000)
	if len(chs) != 2 || chs[0].Code != "BRIVA" {
		t.Fatalf("filter maks: %+v", chs)
	}
	if _, err := (&Service{}).Channels(context.Background(), 0); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("tanpa provider: %v", err)
	}
}

func TestParseCallback(t *testing.T) {
	p := &TripayProvider{C: tripay.New("", "T1", "a", tripaytest.PrivateKey, nil)}
	tx := tripaytest.Tx{Reference: "R1", MerchantRef: "EBH-1", Method: "BRIVA", Price: 25000, FeeCustomer: 4250}
	body, sig := tripaytest.BuildCallback(tx, "PAID", 0, tripaytest.PrivateKey)
	h := http.Header{}
	h.Set("X-Callback-Signature", sig)
	h.Set("X-Callback-Event", "payment_status")
	cb, err := p.ParseCallback(h, body)
	if err != nil {
		t.Fatal(err)
	}
	if cb.Status != "PAID" || cb.MerchantRef != "EBH-1" || cb.TotalAmount != 29250 || cb.FeeCustomer != 4250 ||
		cb.AmountReceived != 25000 || !cb.HasAmounts || cb.PaidAt.IsZero() {
		t.Fatalf("callback: %+v", cb)
	}
	h.Set("X-Callback-Signature", sig[:62]+"00")
	if _, err := p.ParseCallback(h, body); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("signature salah: %v", err)
	}
	h.Set("X-Callback-Signature", sig)
	h.Set("X-Callback-Event", "other")
	if _, err := p.ParseCallback(h, body); !errors.Is(err, ErrUnsupportedEvent) {
		t.Fatalf("event: %v", err)
	}
	h.Set("X-Callback-Event", "payment_status")
	bad := []byte(`{"status":`)
	h.Set("X-Callback-Signature", tripay.CallbackSignature(tripaytest.PrivateKey, bad))
	if _, err := p.ParseCallback(h, bad); !errors.Is(err, ErrMalformedCallback) {
		t.Fatalf("malformed: %v", err)
	}
}

func TestValidIdempotencyKey(t *testing.T) {
	for k, want := range map[string]bool{"": false, "abc-123": true, "dengan spasi": false, string(make([]byte, 101)): false} {
		if validIdempotencyKey(k) != want {
			t.Errorf("%q", k)
		}
	}
}

func TestCallbackEarlyRejects(t *testing.T) {
	// Tanpa provider: 503 (Tripay akan mengulang).
	h := &handler{s: &Service{}}
	rec := httptest.NewRecorder()
	h.callback(rec, httptest.NewRequest(http.MethodPost, "/api/v1/payments/callback/tripay", strings.NewReader(`{}`)))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("tanpa provider: %d %s", rec.Code, rec.Body.String())
	}
	// Body > 64 KiB: 413 sebelum menyentuh DB.
	h = &handler{s: &Service{Provider: &TripayProvider{C: tripay.New("", "T1", "a", "p", nil)}}}
	rec = httptest.NewRecorder()
	big := strings.NewReader(`{"x":"` + strings.Repeat("a", MaxCallbackBytes) + `"}`)
	h.callback(rec, httptest.NewRequest(http.MethodPost, "/api/v1/payments/callback/tripay", big))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("body besar: %d", rec.Code)
	}
}

func TestCreateAttemptValidation(t *testing.T) {
	ctx := context.Background()
	var de *Error
	if _, err := (&Service{}).CreateAttempt(ctx, "u", "r", "QRIS", "k"); !errors.As(err, &de) || de.Status != http.StatusServiceUnavailable {
		t.Fatalf("tanpa provider: %v", err)
	}
	s := &Service{Provider: &TripayProvider{C: tripay.New("", "T1", "a", "p", nil)}}
	if _, err := s.CreateAttempt(ctx, "u", "r", "QRIS", ""); !errors.As(err, &de) || de.Code != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Fatalf("tanpa key: %v", err)
	}
	if _, err := s.CreateAttempt(ctx, "u", "r", " ", "k"); !errors.As(err, &de) || de.Code != "METHOD_REQUIRED" {
		t.Fatalf("tanpa metode: %v", err)
	}
}
