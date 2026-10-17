package payment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

const (
	sandboxURL    = "https://tripay.co.id/api-sandbox"
	productionURL = "https://tripay.co.id/api"
)

func mustBase(t *testing.T, raw string) platform.BaseURL {
	t.Helper()
	b, err := platform.ParseBaseURL(raw)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func envOf(m map[string]string) platform.Getenv { return func(k string) string { return m[k] } }

func tripayEnv(extra map[string]string) map[string]string {
	m := map[string]string{"TRIPAY_MERCHANT_CODE": "T1", "TRIPAY_API_KEY": "a", "TRIPAY_PRIVATE_KEY": "p"}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// BL-04: nilai selain off|detail ditolak, dan server publik wajib detail.
func TestConfigCallbackVerifyGuard(t *testing.T) {
	public := mustBase(t, "https://bemhim.example.id")
	cases := []struct {
		name, base, verify string
		configured         bool
		wantVerify         string
		wantErr            bool
	}{
		{"publik off", "https://bemhim.example.id", "off", true, "off", true},
		{"publik kosong = detail", "https://bemhim.example.id", "", true, "detail", false},
		{"publik detail", "https://bemhim.example.id", "detail", true, "detail", false},
		{"publik DETAIL berspasi", "https://bemhim.example.id", " DETAIL ", true, "detail", false},
		{"localhost https off", "https://localhost:3017", "off", true, "off", false},
		{"127.0.0.1 https off", "https://127.0.0.1:3017", "off", true, "off", false},
		{"sub.localhost off", "https://app.localhost", "off", true, "off", false},
		{"http publik off", "http://bemhim.example.id", "off", true, "off", false},
		{"lokal kosong = off", "http://localhost:3017", "", true, "off", false},
		{"salah ketik lokal", "http://localhost:3017", "on", true, "detail", true},
		{"salah ketik details", "https://bemhim.example.id", "details", true, "detail", true},
		{"publik off tanpa kredensial", "https://bemhim.example.id", "off", false, "off", false},
	}
	for _, c := range cases {
		env := map[string]string{"TRIPAY_CALLBACK_VERIFY": c.verify}
		if c.configured {
			env = tripayEnv(env)
		}
		cfg := ConfigFromEnv(envOf(env), mustBase(t, c.base))
		err := cfg.Validate()
		if cfg.CallbackVerify != c.wantVerify || (err != nil) != c.wantErr {
			t.Errorf("%s: verify=%q err=%v", c.name, cfg.CallbackVerify, err)
		}
		if err != nil && !strings.Contains(err.Error(), "TRIPAY_CALLBACK_VERIFY") {
			t.Errorf("%s: pesan galat harus menyebut nama variabel: %v", c.name, err)
		}
	}
	if !PublicHTTPS(public) || PublicHTTPS(mustBase(t, "https://[::1]:3017")) || PublicHTTPS(platform.BaseURL{}) {
		t.Fatal("PublicHTTPS")
	}
}

func TestConfigWarningsAndLimits(t *testing.T) {
	public, local := mustBase(t, "https://bemhim.example.id"), mustBase(t, "http://localhost:3017")
	c := ConfigFromEnv(envOf(tripayEnv(map[string]string{"TRIPAY_BASE_URL": sandboxURL})), public)
	if c.Mode() != platform.PaymentModeSandbox || !hasWarning(c.Warnings(), "sandbox") {
		t.Fatalf("sandbox di domain publik harus diperingatkan: %v", c.Warnings())
	}
	c = ConfigFromEnv(envOf(tripayEnv(map[string]string{"TRIPAY_BASE_URL": productionURL})), local)
	if c.Mode() != platform.PaymentModeProduction || !hasWarning(c.Warnings(), "produksi") {
		t.Fatalf("produksi di alamat lokal harus diperingatkan: %v", c.Warnings())
	}
	c = ConfigFromEnv(envOf(tripayEnv(map[string]string{"TRIPAY_BASE_URL": productionURL})), public)
	if len(c.Warnings()) != 0 || c.Validate() != nil {
		t.Fatalf("produksi di domain publik: %v %v", c.Warnings(), c.Validate())
	}
	if c.MaxAttempts != DefaultMaxAttempts || c.MaxHold != DefaultMaxHold {
		t.Fatalf("bawaan: %d %v", c.MaxAttempts, c.MaxHold)
	}
	c = ConfigFromEnv(envOf(map[string]string{"PAYMENT_MAX_ATTEMPTS": "5", "PAYMENT_MAX_HOLD_MINUTES": "240"}), local)
	if c.MaxAttempts != 5 || c.MaxHold != 4*time.Hour {
		t.Fatalf("env: %d %v", c.MaxAttempts, c.MaxHold)
	}
	c = ConfigFromEnv(envOf(map[string]string{"PAYMENT_MAX_ATTEMPTS": "0", "PAYMENT_MAX_HOLD_MINUTES": "10",
		"TRIPAY_CALLBACK_IP_ALLOWLIST": "1.2.3.4,bukan-ip"}), local)
	if c.MaxAttempts != DefaultMaxAttempts || c.MaxHold != DefaultMaxHold || len(c.Warnings()) != 3 ||
		len(c.CallbackIPAllowlist) != 1 {
		t.Fatalf("nilai di luar rentang: %d %v %v", c.MaxAttempts, c.MaxHold, c.Warnings())
	}
}

func hasWarning(ws []string, sub string) bool {
	for _, w := range ws {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

// BL-04: api menolak start (panic saat merangkai rute) bila konfigurasi tidak aman.
func TestRegisterRejectsUnsafeConfig(t *testing.T) {
	for k, v := range tripayEnv(map[string]string{"TRIPAY_CALLBACK_VERIFY": "off", "TRIPAY_BASE_URL": productionURL}) {
		t.Setenv(k, v)
	}
	register := func(base string) (panicked bool) {
		defer func() { panicked = recover() != nil }()
		reg := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.Participant: deny, httpx.OrgMember: deny,
			httpx.Admin: deny, httpx.Internal: deny})
		Register(reg, deps.Deps{Cfg: platform.Config{PublicBaseURL: mustBase(t, base)}})
		return false
	}
	if !register("https://bemhim.example.id") {
		t.Fatal("verify=off di domain publik harus menolak start")
	}
	if register("http://localhost:3017") {
		t.Fatal("verify=off di lokal tetap boleh (tripaysim)")
	}
	t.Setenv("TRIPAY_CALLBACK_VERIFY", "detail")
	if register("https://bemhim.example.id") {
		t.Fatal("verify=detail di domain publik harus lolos")
	}
}

func deny(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
}

func TestModeHealth(t *testing.T) {
	cases := []struct {
		env    map[string]string
		ok     bool
		detail string
	}{
		{tripayEnv(map[string]string{"PUBLIC_BASE_URL": "https://bemhim.example.id", "TRIPAY_BASE_URL": sandboxURL}), false, "mode sandbox di domain publik"},
		{tripayEnv(map[string]string{"PUBLIC_BASE_URL": "https://bemhim.example.id", "TRIPAY_BASE_URL": productionURL}), true, "mode produksi"},
		{tripayEnv(map[string]string{"PUBLIC_BASE_URL": "https://bemhim.example.id", "TRIPAY_BASE_URL": productionURL,
			"TRIPAY_CALLBACK_VERIFY": "off"}), false, "TRIPAY_CALLBACK_VERIFY wajib detail"},
		{tripayEnv(map[string]string{"PUBLIC_BASE_URL": "http://localhost:3017", "TRIPAY_BASE_URL": sandboxURL}), true, "mode sandbox"},
		{map[string]string{"PUBLIC_BASE_URL": "https://bemhim.example.id"}, true, "belum lengkap"},
	}
	for i, c := range cases {
		ok, detail := ModeHealth(envOf(c.env))
		if ok != c.ok || !strings.Contains(detail, c.detail) {
			t.Errorf("#%d: ok=%v detail=%q", i, ok, detail)
		}
	}
}

// countingChannels menghitung panggilan Channels (memastikan /payments/mode tidak memanggil Tripay).
type countingChannels struct {
	Provider
	chs   []Channel
	calls *int
}

func (c countingChannels) Channels(context.Context) ([]Channel, error) { *c.calls++; return c.chs, nil }

// BL-11: payment_mode di respons kanal (objek) dan endpoint ringan /payments/mode, kedua mode.
func TestPaymentModeEndpoints(t *testing.T) {
	for _, tc := range []struct{ base, want string }{{sandboxURL, "sandbox"}, {"", "sandbox"}, {productionURL, "production"}} {
		calls := 0
		s := &Service{Provider: countingChannels{chs: []Channel{{Code: "QRIS", Group: "E-Wallet", Active: true}}, calls: &calls},
			Cfg: Config{BaseURL: tc.base, ChannelsAllowAll: true}}
		h := routerFor(s)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/payments/mode", nil))
		var mode map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &mode)
		if rec.Code != http.StatusOK || mode["payment_mode"] != tc.want || calls != 0 {
			t.Fatalf("%q /payments/mode: %d %s calls=%d", tc.base, rec.Code, rec.Body.String(), calls)
		}
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/payments/channels?amount=25000", nil))
		var list struct {
			Items       []ChannelView `json:"items"`
			PaymentMode string        `json:"payment_mode"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		if rec.Code != http.StatusOK || list.PaymentMode != tc.want || len(list.Items) != 1 || list.Items[0].GroupKey != GroupQRIS {
			t.Fatalf("%q /payments/channels: %d %s", tc.base, rec.Code, rec.Body.String())
		}
	}
}

// routerFor memasang Routes dengan guard yang menyuntikkan principal dari X-Test-User.
func routerFor(s *Service) http.Handler {
	r := chi.NewRouter()
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			id := req.Header.Get("X-Test-User")
			if id == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, req.WithContext(authn.WithPrincipal(req.Context(), &authn.Principal{UserID: uuid.MustParse(id)})))
		})
	}
	reg := httpx.NewRegistrar(r, map[httpx.Policy]httpx.Guard{httpx.Participant: guard, httpx.OrgMember: httpx.KetuaGuard(guard),
		httpx.Admin: guard, httpx.Internal: guard})
	Routes(reg, s)
	return r
}

// BL-66: grup dinormalisasi, ritel paling akhir di mode "*", kanal tak dikenal 60 mnt.
func TestGroupKeyAndRetailLast(t *testing.T) {
	cases := map[string]Channel{
		GroupQRIS:    {Code: "QRIS2", Group: "E-Wallet"},
		GroupVA:      {Code: "BRIVA", Group: "Virtual Account"},
		GroupEWallet: {Code: "DANA", Group: "E-Wallet"},
		GroupRetail:  {Code: "INDOMARET", Group: "Gerai"},
		GroupOther:   {Code: "PAYLATER", Group: "Paylater"},
	}
	for want, c := range cases {
		if got := GroupKey(c); got != want {
			t.Errorf("%s: %s, mau %s", c.Code, got, want)
		}
	}
	if GroupKey(Channel{Code: "ALFAMIDI", Group: "Convenience Store"}) != GroupRetail {
		t.Fatal("Convenience Store = retail")
	}
	chs := []Channel{
		{Code: "ALFAMART", Group: "Convenience Store", Active: true},
		{Code: "PAYLATER", Group: "Paylater", Active: true},
		{Code: "BRIVA", Group: "Virtual Account", Active: true},
		{Code: "QRIS", Group: "E-Wallet", Active: true},
	}
	s := &Service{Provider: stubChannels{chs: chs}, Cfg: Config{ChannelsAllowAll: true}}
	got, err := s.Channels(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if w := []string{"QRIS", "BRIVA", "PAYLATER", "ALFAMART"}; strings.Join(codes(got), ",") != strings.Join(w, ",") {
		t.Fatalf("urutan = %v, mau %v", codes(got), w)
	}
	cfg := Config{ShortExpiry: 45 * time.Minute, LongExpiry: 120 * time.Minute}
	if v := cfg.ViewChannels(got, 0); v[3].GroupKey != GroupRetail || v[2].ExpiryMinutes != 60 {
		t.Fatalf("view = %+v", v)
	}
}

func TestPriceAllowed(t *testing.T) {
	chs := []Channel{
		{Code: "QRIS", MaxAmount: 5_000_000}, // minimum tidak dicantumkan -> Rp1.000
		{Code: "BRIVA", MinAmount: 10_000, MaxAmount: 10_000_000},
	}
	cases := map[int64]bool{0: true, -1: false, 1: false, 999: false, 1000: true, 25_000: true, 9_000_000: true, 10_000_001: false}
	for price, want := range cases {
		if got := PriceAllowed(price, chs); got != want {
			t.Errorf("harga %d: %v, mau %v", price, got, want)
		}
	}
	if !PriceAllowed(1000, nil) || PriceAllowed(999, nil) || !PriceAllowed(0, nil) {
		t.Fatal("tanpa daftar kanal: batas bawah Rp1.000")
	}
	if lo, hi := PriceBounds(chs); lo != 1000 || hi != 10_000_000 {
		t.Fatalf("bounds = %d %d", lo, hi)
	}
	if lo, hi := PriceBounds(append(chs, Channel{Code: "X", MinAmount: 500})); lo != 500 || hi != 0 {
		t.Fatalf("bounds tanpa batas atas = %d %d", lo, hi)
	}
	if lo, hi := PriceBounds(nil); lo != FallbackMinPriceIDR || hi != 0 {
		t.Fatalf("bounds kosong = %d %d", lo, hi)
	}
	// Tripay mati: CheckPrice memakai batas bawah saja.
	ok, lo, _ := (&Service{}).CheckPrice(context.Background(), 1500)
	if !ok || lo != FallbackMinPriceIDR {
		t.Fatalf("CheckPrice tanpa provider: %v %d", ok, lo)
	}
}

// BL-02: format HP Indonesia 08xx atau +62, 9-13 digit.
func TestNormalizePhone(t *testing.T) {
	ok := map[string]string{
		"081234567890":      "081234567890",
		"0812-3456-7890":    "081234567890",
		"+62 812 3456 7890": "081234567890",
		"6281234567":        "081234567",
		"081234567":         "081234567",
		"0812345678901":     "0812345678901",
	}
	for in, want := range ok {
		if got, valid := normalizePhone(in); !valid || got != want {
			t.Errorf("%q: %q %v, mau %q", in, got, valid, want)
		}
	}
	for _, in := range []string{"", "08123456", "08123456789012", "021234567", "+6221234567", "0812a4567890", "62+81234567", "++6281234567"} {
		if got, valid := normalizePhone(in); valid {
			t.Errorf("%q harus ditolak, dapat %q", in, got)
		}
	}
	if s := redactDigits("tripay create: status 400: phone 0812-3456-7890 invalid"); strings.Contains(s, "3456") {
		t.Fatalf("nomor harus disamarkan: %s", s)
	}
}

// BL-63: kunci idempotensi yang sama untuk metode lain atau attempt gagal = 409.
func TestReplayAttempt(t *testing.T) {
	var de *Error
	if _, err := replayAttempt(&View{Method: "BRIVA", Status: StatusUnpaid}, "QRIS"); !errors.As(err, &de) || de.Code != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("metode lain: %v", err)
	}
	if _, err := replayAttempt(&View{Method: "QRIS", Status: StatusCreateFailed}, "QRIS"); !errors.As(err, &de) || de.Status != http.StatusConflict {
		t.Fatalf("attempt gagal: %v", err)
	}
	if res, err := replayAttempt(&View{Method: "QRIS", Status: StatusUnpaid}, "QRIS"); err != nil || res.Status != http.StatusOK {
		t.Fatalf("replay sah: %v %v", res, err)
	}
}

// BL-64: attempt baru kedaluwarsa paling lambat created_at + MaxHold - HoldExtra.
func TestAttemptExpiryHoldCap(t *testing.T) {
	s := &Service{Cfg: Config{ShortExpiry: 45 * time.Minute, LongExpiry: 120 * time.Minute, HoldExtra: 15 * time.Minute,
		MaxHold: 3 * time.Hour}}
	now := time.Date(2026, 10, 17, 3, 0, 0, 0, time.UTC)
	code := func(err error) string {
		var de *Error
		if errors.As(err, &de) {
			return de.Code
		}
		return ""
	}
	// Baru daftar: durasi kanal utuh.
	if exp, err := s.attemptExpiry(now, "BRIVA", now); err != nil || !exp.Equal(now.Add(120*time.Minute)) {
		t.Fatalf("utuh: %v %v", exp, err)
	}
	// Daftar 1 jam lalu: VA dipotong ke created+2j45m.
	created := now.Add(-time.Hour)
	if exp, err := s.attemptExpiry(created, "BRIVA", now); err != nil || !exp.Equal(created.Add(165*time.Minute)) {
		t.Fatalf("dipotong: %v %v", exp, err)
	}
	// Sisa 40 mnt: BRIVA (min 60) ditolak, QRIS (min 10) dipotong.
	created = now.Add(-125 * time.Minute)
	if _, err := s.attemptExpiry(created, "BRIVA", now); code(err) != "PAYMENT_WINDOW_TOO_SHORT" {
		t.Fatalf("BRIVA sisa 40 mnt: %v", err)
	}
	if exp, err := s.attemptExpiry(created, "QRIS", now); err != nil || !exp.Equal(now.Add(40*time.Minute)) {
		t.Fatalf("QRIS sisa 40 mnt: %v %v", exp, err)
	}
	// Sisa 5 mnt: semua ditolak.
	if _, err := s.attemptExpiry(now.Add(-160*time.Minute), "QRIS", now); code(err) != "PAYMENT_WINDOW_ENDED" {
		t.Fatalf("habis: %v", err)
	}
	// MaxHold 0 (Config tes) = tanpa batas.
	s.Cfg.MaxHold = 0
	if _, err := s.attemptExpiry(now.Add(-24*time.Hour), "BRIVA", now); err != nil {
		t.Fatalf("tanpa batas: %v", err)
	}
}

// BL-64: POST /registrations/{id}/payments dibatasi per pengguna.
func TestCreateRateLimitPerUser(t *testing.T) {
	h := routerFor(&Service{})
	post := func(user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/registrations/"+uuid.NewV7().String()+"/payments",
			strings.NewReader(`{"method":"QRIS","customer_phone":"0812"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewV7().String())
		req.Header.Set("X-Test-User", user)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	alice, bob := uuid.NewV7().String(), uuid.NewV7().String()
	for i := range CreateRateLimit {
		// Tanpa provider: 503 (customer_phone diterima sebagai field, tidak 400).
		if rec := post(alice); rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("permintaan #%d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	rec := post(alice)
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "RATE_LIMITED") || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("melewati batas: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(bob); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("pengguna lain tidak ikut dibatasi: %d", rec.Code)
	}
}

// BL-62: alamat penuh dari RemoteAddr atau X-Forwarded-For (hanya bila proxy tepercaya).
func TestCallbackSourceAndAllowlist(t *testing.T) {
	s := &Service{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("172.30.17.0/24")},
		Cfg: Config{CallbackIPAllowlist: []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32"), netip.MustParsePrefix("2001:db8::/64")}}}
	req := func(remote, xff string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/payments/callback/tripay", nil)
		r.RemoteAddr = remote
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		return r
	}
	cases := []struct {
		remote, xff, want string
		allowed           bool
	}{
		{"203.0.113.7:4000", "", "203.0.113.7", true},
		{"203.0.113.8:4000", "", "203.0.113.8", false},                         // tetangga /24 tidak lolos
		{"203.0.113.8:4000", "203.0.113.7", "203.0.113.8", false},              // XFF dari klien tak tepercaya diabaikan
		{"172.30.17.2:5000", "198.51.100.1, 203.0.113.7", "203.0.113.7", true}, // gateway tepercaya
		{"172.30.17.2:5000", "203.0.113.7, 198.51.100.1", "198.51.100.1", false},
		{"172.30.17.2:5000", "", "172.30.17.2", false},
		{"[2001:db8::5]:443", "", "2001:db8::5", true},
		{"[::ffff:203.0.113.7]:443", "", "203.0.113.7", true},
	}
	for _, c := range cases {
		a, ok := s.callbackSource(req(c.remote, c.xff))
		if !ok || a.String() != c.want || s.ipAllowed(a, ok) != c.allowed {
			t.Errorf("%s | %s: %v %v allowed=%v", c.remote, c.xff, a, ok, s.ipAllowed(a, ok))
		}
	}
	empty := &Service{}
	if !empty.ipAllowed(netip.Addr{}, false) {
		t.Fatal("allowlist kosong = semua diterima")
	}
}
