package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// counterValue membaca nilai satu seri CounterVec lewat registry baru (tanpa
// dependensi tambahan).
func counterValue(t *testing.T, c *prometheus.CounterVec, label string) float64 {
	t.Helper()
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(c)
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		for _, m := range mf.GetMetric() {
			for _, lp := range m.GetLabel() {
				if lp.GetValue() == label {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func problemOf(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	p := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &p)
	return p
}

func TestClassifyIP(t *testing.T) {
	cases := map[string]ipClass{
		"203.0.113.7":         ipPublic,     // TEST-NET-3: publik untuk keperluan ini
		"36.72.10.4":          ipPublic,     // operator seluler Indonesia
		"2001:db8:1::1":       ipPublic,     // IPv6 publik
		"10.1.2.3":            ipUntrusted,  // privat
		"172.30.17.5":         ipUntrusted,  // jaringan edge compose (gateway)
		"192.168.1.10":        ipUntrusted,  // privat
		"127.0.0.1":           ipUntrusted,  // loopback
		"::1":                 ipUntrusted,  // loopback IPv6
		"fd00::1":             ipUntrusted,  // ULA
		"fe80::1":             ipUntrusted,  // link-local
		"100.64.3.2":          ipUntrusted,  // CGNAT/shared address space
		"0.0.0.0":             ipUntrusted,  // tidak ditentukan
		"104.16.10.1":         ipCloudflare, // rentang Cloudflare
		"172.70.1.1":          ipCloudflare, // 172.64.0.0/13
		"2606:4700::1111":     ipCloudflare, // Cloudflare IPv6
		"2a06:98c0:3600::103": ipCloudflare, // egress Worker lintas zona (CF-Connecting-IP terdokumentasi)
	}
	for in, want := range cases {
		if got := classifyIP(netip.MustParseAddr(in)); got != want {
			t.Errorf("classifyIP(%s) = %v, mau %v", in, got, want)
		}
	}
}

func reqFrom(ctxIP, remote string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.RemoteAddr = remote
	if ctxIP != "" {
		r = r.WithContext(reqctx.WithClientIP(r.Context(), ctxIP))
	}
	return r
}

func TestClientKeyUsesTruncatedIP(t *testing.T) {
	// IP dari reqctx (hasil ClientIPMiddleware) dipotong /24 dan /48.
	if k, ok := clientKey(reqFrom("36.72.10.4", "172.30.17.2:5000")); !ok || k != "36.72.10.0/24" {
		t.Fatalf("kunci IPv4 = %q %v", k, ok)
	}
	if k, ok := clientKey(reqFrom("2001:db8:1:2::9", "172.30.17.2:5000")); !ok || k != "2001:db8:1::/48" {
		t.Fatalf("kunci IPv6 = %q %v", k, ok)
	}
	// Rentang Cloudflare = kunci biasa (egress Worker adalah satu sumber nyata).
	if k, ok := clientKey(reqFrom("2a06:98c0:3600::103", "172.30.17.2:5000")); !ok || k != "2a06:98c0:3600::/48" {
		t.Fatalf("kunci egress Worker = %q %v", k, ok)
	}
	// Tanpa reqctx: RemoteAddr. Gateway (privat) = tidak dapat dipercaya.
	if _, ok := clientKey(reqFrom("", "172.30.17.2:5000")); ok {
		t.Fatal("RemoteAddr gateway tidak boleh dipakai sebagai kunci")
	}
	if k, ok := clientKey(reqFrom("", "203.0.113.9:443")); !ok || k != "203.0.113.0/24" {
		t.Fatalf("kunci RemoteAddr publik = %q %v", k, ok)
	}
	if _, ok := clientKey(reqFrom("", "bukan-ip")); ok {
		t.Fatal("alamat rusak harus tidak dapat dipercaya")
	}
}

func TestNetworkRateLimit(t *testing.T) {
	g := newAbuseGuard(discardLog(), Config{RegisterPerHour: 2})
	count := func(remote string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		g.countRequest(w, reqFrom("", remote), routeRegister)
		return w
	}
	before := counterValue(t, rateLimitedTotal, routeRegister)
	for i := 0; i < 2; i++ {
		if w := count("203.0.113.10:1000"); w.Code != http.StatusOK || w.Body.Len() != 0 {
			t.Fatalf("permintaan %d ditolak: %d %s", i+1, w.Code, w.Body.String())
		}
	}
	w := count("203.0.113.99:1000") // jaringan /24 yang sama
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "3600" || problemOf(t, w)["code"] != "RATE_LIMITED" {
		t.Fatalf("permintaan ke-3 = %d Retry-After=%q %s", w.Code, w.Header().Get("Retry-After"), w.Body.String())
	}
	if got := counterValue(t, rateLimitedTotal, routeRegister) - before; got != 1 {
		t.Fatalf("metrik rate_limited bertambah %v, mau 1", got)
	}
	// rejectIfFull: jaringan yang penuh ditolak tanpa menambah hitungan; jaringan lain lolos.
	w = httptest.NewRecorder()
	if !g.rejectIfFull(w, reqFrom("", "203.0.113.50:1"), routeRegister) || w.Code != http.StatusTooManyRequests {
		t.Fatalf("rejectIfFull jaringan penuh = %d", w.Code)
	}
	if g.rejectIfFull(httptest.NewRecorder(), reqFrom("", "198.51.100.1:1"), routeRegister) {
		t.Fatal("rejectIfFull jaringan lain harus lolos")
	}
	if w := count("198.51.100.1:1000"); w.Code != http.StatusOK {
		t.Fatalf("jaringan lain = %d", w.Code)
	}

	// Egress Cloudflare (Worker lintas zona, WARP) tetap dibatasi per prefix.
	cf := counterValue(t, cloudflareIPTotal, routeRegister)
	codes := []int{}
	for i := 0; i < 3; i++ {
		codes = append(codes, count("[2a06:98c0:3600::103]:443").Code)
	}
	if codes[0] != 200 || codes[1] != 200 || codes[2] != 429 {
		t.Fatalf("egress Worker = %v, mau [200 200 429]", codes)
	}
	if got := counterValue(t, cloudflareIPTotal, routeRegister) - cf; got != 3 {
		t.Fatalf("metrik cloudflare_ip bertambah %v, mau 3", got)
	}

	// IP tidak dapat dipercaya (gateway/privat) tidak pernah dibatasi: salah
	// konfigurasi proxy tidak boleh menjadi batas global seluruh situs.
	untrusted := counterValue(t, untrustedIPTotal, routeRegister)
	for i := 0; i < 5; i++ {
		if w := count("172.30.17.2:1000"); w.Code != http.StatusOK {
			t.Fatalf("IP privat ke-%d = %d", i+1, w.Code)
		}
		if g.rejectIfFull(httptest.NewRecorder(), reqFrom("", "172.30.17.2:1000"), routeRegister) {
			t.Fatal("rejectIfFull IP privat harus lolos")
		}
	}
	if got := counterValue(t, untrustedIPTotal, routeRegister) - untrusted; got != 5 {
		t.Fatalf("metrik untrusted_ip bertambah %v, mau 5 (rejectIfFull tidak ikut menghitung)", got)
	}

	// Rute tanpa batas (0) dan guard nil tidak pernah menolak.
	for i := 0; i < 5; i++ {
		if g.countRequest(httptest.NewRecorder(), reqFrom("", "203.0.113.10:1"), routeForgot) {
			t.Fatal("rute tanpa batas tidak boleh menolak")
		}
	}
	var nilGuard *abuseGuard
	if nilGuard.rejectIfFull(httptest.NewRecorder(), reqFrom("", "203.0.113.10:1"), routeRegister) ||
		nilGuard.countRequest(httptest.NewRecorder(), reqFrom("", "203.0.113.10:1"), routeRegister) {
		t.Fatal("guard nil tidak boleh menolak")
	}
}

// rejectIfFull hanya mengintip: berapa pun panggilannya, kuota tetap utuh.
func TestRejectIfFullDoesNotCount(t *testing.T) {
	g := newAbuseGuard(discardLog(), Config{ForgotPerHour: 1})
	for i := 0; i < 20; i++ {
		if g.rejectIfFull(httptest.NewRecorder(), reqFrom("", "203.0.113.10:1"), routeForgot) {
			t.Fatalf("intip ke-%d menolak", i+1)
		}
	}
	if g.countRequest(httptest.NewRecorder(), reqFrom("", "203.0.113.10:1"), routeForgot) {
		t.Fatal("permintaan pertama yang dihitung harus lolos")
	}
	if !g.countRequest(httptest.NewRecorder(), reqFrom("", "203.0.113.10:1"), routeForgot) {
		t.Fatal("permintaan kedua harus melewati batas 1")
	}
}

// Temuan review BL-40: permintaan sampah (isian tidak valid, token Turnstile
// salah) dari satu host tidak boleh menghabiskan kuota bersama satu jaringan.
func TestJunkDoesNotSpendNetworkQuota(t *testing.T) {
	var verifyCalls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		verifyCalls.Add(1)
		_ = r.ParseForm()
		if r.Form.Get("response") == "lulus" {
			_, _ = io.WriteString(w, `{"success":true}`)
			return
		}
		_, _ = io.WriteString(w, `{"success":false,"error-codes":["invalid-input-response"]}`)
	}))
	defer ts.Close()
	cfg := Config{RegisterPerHour: 1, ForgotPerHour: 1}
	s := &Service{cfg: cfg, log: discardLog(), abuse: newAbuseGuard(discardLog(), cfg)}
	s.abuse.turnstile = &turnstileVerifier{secret: "s", url: ts.URL, http: ts.Client(), log: discardLog()}
	post := func(h http.HandlerFunc, path string, body any) int {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		r.RemoteAddr = "203.0.113.10:5000"
		w := httptest.NewRecorder()
		h(w, r)
		return w.Code
	}
	valid := map[string]any{"email": "mahasiswa@example.com", "password": "sandi-panjang-sekali", "full_name": "Budi Santoso",
		"adult_confirmed": true, "privacy_notice_version": "1.0"}
	for i := 0; i < 60; i++ {
		if c := post(s.handleRegister, "/api/v1/auth/register", map[string]any{}); c != http.StatusUnprocessableEntity {
			t.Fatalf("register sampah ke-%d = %d", i+1, c)
		}
		if c := post(s.handleForgotPassword, "/api/v1/auth/forgot-password", map[string]any{"email": "bukan-email"}); c != http.StatusUnprocessableEntity {
			t.Fatalf("lupa sandi sampah ke-%d = %d", i+1, c)
		}
	}
	bad := map[string]any{}
	for k, v := range valid {
		bad[k] = v
	}
	bad["turnstile_token"] = "palsu"
	for i := 0; i < 10; i++ {
		if c := post(s.handleRegister, "/api/v1/auth/register", bad); c != http.StatusBadRequest {
			t.Fatalf("register token palsu ke-%d = %d", i+1, c)
		}
		if c := post(s.handleForgotPassword, "/api/v1/auth/forgot-password", map[string]any{"email": "a@example.com", "turnstile_token": "palsu"}); c != http.StatusBadRequest {
			t.Fatalf("lupa sandi token palsu ke-%d = %d", i+1, c)
		}
	}
	if verifyCalls.Load() != 20 {
		t.Fatalf("siteverify dipanggil %d kali, mau 20 (isian tidak valid tidak boleh memanggil)", verifyCalls.Load())
	}
	// Kuota jaringan 203.0.113.0/24 masih utuh untuk pengguna sah di Wi-Fi yang sama.
	for _, route := range []string{routeRegister, routeForgot} {
		if s.abuse.rejectIfFull(httptest.NewRecorder(), reqFrom("", "203.0.113.77:1"), route) ||
			s.abuse.countRequest(httptest.NewRecorder(), reqFrom("", "203.0.113.77:1"), route) {
			t.Fatalf("%s: kuota jaringan habis oleh permintaan sampah", route)
		}
	}
}

func TestTurnstileVerify(t *testing.T) {
	var mode atomic.Value
	mode.Store("ok")
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = r.ParseForm()
		if r.Form.Get("secret") != "rahasia" || r.Form.Get("response") == "" {
			t.Errorf("form siteverify salah: secret=%q response=%q", r.Form.Get("secret"), r.Form.Get("response"))
		}
		switch mode.Load().(string) {
		case "ok":
			_, _ = io.WriteString(w, `{"success":true}`)
		case "invalid":
			_, _ = io.WriteString(w, `{"success":false,"error-codes":["invalid-input-response"]}`)
		case "secret":
			_, _ = io.WriteString(w, `{"success":false,"error-codes":["invalid-input-secret"]}`)
		case "5xx":
			w.WriteHeader(http.StatusBadGateway)
		case "garbage":
			_, _ = io.WriteString(w, `<html>bukan json</html>`)
		case "slow":
			time.Sleep(200 * time.Millisecond)
			_, _ = io.WriteString(w, `{"success":false}`)
		}
	}))
	defer srv.Close()
	v := &turnstileVerifier{secret: "rahasia", url: srv.URL, http: srv.Client(), log: discardLog(), timeout: 50 * time.Millisecond}
	ctx := context.Background()
	check := func(m string, wantPass bool) {
		t.Helper()
		mode.Store(m)
		err := v.verify(ctx, "token-uji")
		if (err == nil) != wantPass {
			t.Fatalf("mode %s: err=%v, mau lolos=%v", m, err, wantPass)
		}
	}
	check("ok", true)
	check("invalid", false)
	check("secret", false) // salah konfigurasi secret = tolak (bukan galat jaringan)
	check("5xx", true)     // Cloudflare bermasalah = lolos + WARN
	check("garbage", true)
	check("slow", true) // timeout = lolos
	// Token kosong/terlalu panjang ditolak tanpa memanggil Cloudflare.
	n := calls.Load()
	if v.verify(ctx, "  ") == nil || v.verify(ctx, strings.Repeat("x", maxTurnstileToken+1)) == nil {
		t.Fatal("token kosong/terlalu panjang harus ditolak")
	}
	if calls.Load() != n {
		t.Fatal("token kosong tidak boleh memanggil siteverify")
	}
	// Server mati (galat jaringan) = lolos.
	dead := &turnstileVerifier{secret: "rahasia", url: "http://127.0.0.1:1/siteverify", http: &http.Client{Timeout: time.Second},
		log: discardLog(), timeout: time.Second}
	if err := dead.verify(ctx, "token-uji"); err != nil {
		t.Fatalf("Cloudflare tidak terjangkau harus lolos: %v", err)
	}
}

func TestCheckTurnstileWritesGeneric400(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"success":false,"error-codes":["timeout-or-duplicate"]}`)
	}))
	defer srv.Close()
	g := &abuseGuard{log: discardLog(), turnstile: &turnstileVerifier{secret: "s", url: srv.URL, http: srv.Client(), log: discardLog()}}
	w := httptest.NewRecorder()
	if g.checkTurnstile(w, httptest.NewRequest(http.MethodPost, "/", nil), "tok") {
		t.Fatal("token ditolak harus menghentikan handler")
	}
	p := problemOf(t, w)
	if w.Code != http.StatusBadRequest || p["code"] != "TURNSTILE_FAILED" || p["detail"] != msgTurnstileFailed {
		t.Fatalf("respons = %d %v", w.Code, p)
	}
	// Turnstile nonaktif: selalu lolos.
	off := &abuseGuard{log: discardLog()}
	if !off.checkTurnstile(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "") {
		t.Fatal("Turnstile nonaktif harus lolos")
	}
}

// Slot argon2id penuh = 503 AUTH_UNAVAILABLE + Retry-After (kode yang sudah
// dikenal web), bukan 401: tidak menghitung throttle dan tidak membedakan akun.
func TestPasswordBusy(t *testing.T) {
	before := counterValue(t, passwordBusyTotal, routeLogin)
	w := httptest.NewRecorder()
	if !passwordBusy(w, httptest.NewRequest(http.MethodPost, "/", nil), routeLogin, authn.ErrBusy) {
		t.Fatal("ErrBusy harus menulis respons")
	}
	p := problemOf(t, w)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "5" || p["code"] != "AUTH_UNAVAILABLE" || p["detail"] != msgPasswordBusy {
		t.Fatalf("respons sibuk = %d %q %v", w.Code, w.Header().Get("Retry-After"), p)
	}
	if got := counterValue(t, passwordBusyTotal, routeLogin) - before; got != 1 {
		t.Fatalf("metrik password_busy bertambah %v", got)
	}
	for _, err := range []error{nil, authn.ErrBadHash, context.Canceled} {
		w := httptest.NewRecorder()
		if passwordBusy(w, httptest.NewRequest(http.MethodPost, "/", nil), routeLogin, err) || w.Body.Len() != 0 {
			t.Fatalf("galat %v tidak boleh dijawab sibuk", err)
		}
	}
}

// Login saat slot argon2id penuh: 503 untuk akun yang tidak ada/isian tidak valid,
// tanpa menyentuh DB (sama dengan akun yang ada, lihat tes integrasi).
func TestLoginBusyAnswers503(t *testing.T) {
	orig := dummyVerify
	t.Cleanup(func() { dummyVerify = orig })
	dummyVerify = func(context.Context, string) error { return authn.ErrBusy }
	s := &Service{log: discardLog()}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"bukan-email","password":"x"}`))
	w := httptest.NewRecorder()
	s.handleLogin(w, r)
	if w.Code != http.StatusServiceUnavailable || problemOf(t, w)["code"] != "AUTH_UNAVAILABLE" {
		t.Fatalf("login saat sibuk = %d %s", w.Code, w.Body.String())
	}
}

func TestAuthConfigEndpoint(t *testing.T) {
	get := func(s *Service) map[string]any {
		w := httptest.NewRecorder()
		s.handleAuthConfig(w, httptest.NewRequest(http.MethodGet, "/api/v1/auth/config", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status %d", w.Code)
		}
		out := map[string]any{}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	off := get(&Service{abuse: &abuseGuard{log: discardLog()}})
	if v, ok := off["turnstile_site_key"]; !ok || v != nil || off["google_enabled"] != false || off["demo_mode"] != false {
		t.Fatalf("nonaktif = %v", off)
	}
	on := get(&Service{cfg: Config{TurnstileSiteKey: "0x4AAA-site", DemoMode: true}, google: &googleClient{}, sealer: &authn.Sealer{},
		abuse: &abuseGuard{log: discardLog(), turnstile: &turnstileVerifier{}}})
	if on["turnstile_site_key"] != "0x4AAA-site" || on["google_enabled"] != true || on["demo_mode"] != true {
		t.Fatalf("aktif = %v", on)
	}
	if len(on) != 3 {
		t.Fatalf("AuthConfig hanya 3 field publik: %v", on)
	}
}

func TestConfigFromEnvAbuseAndSession(t *testing.T) {
	env := map[string]string{"AUTH_CODE_KEY": strings.Repeat("ab", 32)}
	get := func(k string) string { return env[k] }
	c, err := ConfigFromEnv(configStub(), get)
	if err != nil {
		t.Fatal(err)
	}
	if c.RegisterPerHour != 60 || c.ForgotPerHour != 30 || c.ResendPerHour != 30 || c.TurnstileEnabled() ||
		c.AdminRefreshTTL != 12*time.Hour || c.AdminRequireGoogle || len(c.Warnings) != 0 || !c.DemoPassword.IsZero() {
		t.Fatalf("bawaan = %+v", c)
	}
	env["AUTH_RATE_REGISTER_PER_HOUR"], env["AUTH_RATE_FORGOT_PER_HOUR"], env["AUTH_RATE_RESEND_PER_HOUR"] = "200", "0", "5"
	env["TURNSTILE_SITE_KEY"], env["TURNSTILE_SECRET_KEY"] = "site", "secret"
	env["ADMIN_REFRESH_TTL"], env["ADMIN_REQUIRE_GOOGLE"] = "8h", "true"
	if c, err = ConfigFromEnv(configStub(), get); err != nil {
		t.Fatal(err)
	}
	if c.RegisterPerHour != 200 || c.ForgotPerHour != 0 || c.ResendPerHour != 5 || !c.TurnstileEnabled() ||
		c.AdminRefreshTTL != 8*time.Hour || !c.AdminRequireGoogle {
		t.Fatalf("override = %+v", c)
	}
	// Google belum dikonfigurasi + ADMIN_REQUIRE_GOOGLE=true: peringatan.
	if len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0], "ADMIN_REQUIRE_GOOGLE") {
		t.Fatalf("peringatan = %v", c.Warnings)
	}
	// Nilai tidak valid: bawaan aman + peringatan tanpa nilai rahasia.
	env["AUTH_RATE_REGISTER_PER_HOUR"], env["ADMIN_REFRESH_TTL"], env["ADMIN_REQUIRE_GOOGLE"] = "-1", "1m", "ya"
	env["TURNSTILE_SECRET_KEY"] = ""
	if c, err = ConfigFromEnv(configStub(), get); err != nil {
		t.Fatal(err)
	}
	if c.RegisterPerHour != DefaultRegisterPerHour || c.AdminRefreshTTL != DefaultAdminRefreshTTL || !c.AdminRequireGoogle || c.TurnstileEnabled() {
		t.Fatalf("tidak valid = %+v", c)
	}
	joined := strings.Join(c.Warnings, "|")
	for _, want := range []string{"AUTH_RATE_REGISTER_PER_HOUR", "ADMIN_REFRESH_TTL", "ADMIN_REQUIRE_GOOGLE", "TURNSTILE_SITE_KEY"} {
		if !strings.Contains(joined, want) {
			t.Errorf("peringatan %s tidak ada: %v", want, c.Warnings)
		}
	}
	// Peringatan hanya memuat nama variabel, tidak pernah nilainya.
	for _, val := range []string{"-1", "ya", "1m", "site"} {
		for _, w := range c.Warnings {
			if strings.Contains(" "+w+" ", " "+val+" ") {
				t.Errorf("peringatan memuat nilai %q: %s", val, w)
			}
		}
	}
	if on, ok := AdminRequireGoogleFromEnv(func(string) string { return "false" }); on || !ok {
		t.Fatal("ADMIN_REQUIRE_GOOGLE=false")
	}
}

// Kill-switch sandi demo bersama: hanya di instans non-demo, hanya sandi yang
// persis sama dengan DEMO_PASSWORD (dibaca apa adanya, rahasia tidak tercetak).
func TestSharedDemoPassword(t *testing.T) {
	const demoPW = " sandi-demo-bersama-123"
	env := map[string]string{"AUTH_CODE_KEY": strings.Repeat("ab", 32), "DEMO_PASSWORD": demoPW}
	c, err := ConfigFromEnv(configStub(), func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if c.DemoPassword.Reveal() != demoPW {
		t.Fatal("DEMO_PASSWORD harus dibaca apa adanya (tanpa trim), sama dengan yang di-hash seed")
	}
	if strings.Contains(fmt.Sprintf("%+v %v", c, c), "sandi-demo-bersama") {
		t.Fatal("Config tercetak memuat DEMO_PASSWORD")
	}
	if !c.sharedDemoPassword(demoPW) {
		t.Fatal("DEMO_MODE=false + sandi demo harus ditolak")
	}
	for _, pw := range []string{"sandi-demo-bersama-123", demoPW + "x", "", "sandi-pribadi-panjang"} {
		if c.sharedDemoPassword(pw) {
			t.Errorf("sandi lain %q tidak boleh dianggap sandi demo", pw)
		}
	}
	c.DemoMode = true
	if c.sharedDemoPassword(demoPW) {
		t.Fatal("instans demo (DEMO_MODE=true) tetap menerima sandi demo")
	}
	c.DemoMode, c.DemoPassword = false, ""
	if c.sharedDemoPassword("") {
		t.Fatal("DEMO_PASSWORD kosong tidak memblokir apa pun")
	}
}

// Log konfigurasi efektif memuat nilai yang dipakai, tanpa rahasia apa pun.
func TestLogEffectiveHasNoSecrets(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	c := Config{DemoPassword: platform.Secret("sandi-demo-rahasia"), TurnstileSiteKey: "site-publik", TurnstileSecret: "turnstile-rahasia",
		GoogleClientSecret: "google-rahasia", AuthCodeKey: []byte(strings.Repeat("k", 32)), RegisterPerHour: 200, AdminEmails: []string{"a@kampus.ac.id"}}
	c.logEffective(log)
	out := buf.String()
	for _, want := range []string{"register_per_hour=200", "turnstile=true", "demo_mode=false", "demo_password_known=true", "admin_require_google=false", "admin_refresh_ttl=12h0m0s"} {
		if !strings.Contains(out, want) {
			t.Errorf("log tidak memuat %s: %s", want, out)
		}
	}
	for _, secret := range []string{"sandi-demo-rahasia", "turnstile-rahasia", "google-rahasia", "kkkk", "kampus.ac.id"} {
		if strings.Contains(out, secret) {
			t.Errorf("log memuat rahasia/PII %q: %s", secret, out)
		}
	}
}

func TestEffectiveAdmin(t *testing.T) {
	admins := []string{"admin@example.com"}
	if !effectiveAdmin(admins, "admin@example.com", true, false, authn.MethodPassword) {
		t.Fatal("tanpa ADMIN_REQUIRE_GOOGLE, sesi sandi tetap admin")
	}
	if effectiveAdmin(admins, "admin@example.com", true, true, authn.MethodPassword) ||
		effectiveAdmin(admins, "admin@example.com", true, true, "") {
		t.Fatal("ADMIN_REQUIRE_GOOGLE: sesi sandi atau token lama bukan admin")
	}
	if !effectiveAdmin(admins, "admin@example.com", true, true, authn.MethodGoogle) {
		t.Fatal("ADMIN_REQUIRE_GOOGLE: sesi Google tetap admin")
	}
	if effectiveAdmin(admins, "lain@example.com", true, true, authn.MethodGoogle) || effectiveAdmin(admins, "admin@example.com", false, false, "") {
		t.Fatal("email di luar daftar atau belum terverifikasi bukan admin")
	}
}

func TestPrivacyConsentRequired(t *testing.T) {
	t0 := time.Date(2026, 10, 17, 1, 0, 0, 0, time.UTC)
	granted := func(v string, at time.Time) ConsentRow {
		return ConsentRow{Purpose: PurposePrivacyNotice, Granted: true, Version: v, At: at}
	}
	cases := []struct {
		name   string
		rows   []ConsentRow
		active string
		want   bool
	}{
		{"belum ada notice berlaku", nil, "", false},
		{"akun Google tanpa consent", nil, "1.0", true},
		{"hanya promosi", []ConsentRow{{Purpose: PurposePromotion, Granted: true, Version: "1.0", At: t0}}, "1.0", true},
		{"setuju versi aktif", []ConsentRow{granted("1.0", t0)}, "1.0", false},
		{"versi baru berlaku", []ConsentRow{granted("1.0", t0)}, "1.1", true},
		{"sudah ditarik", []ConsentRow{granted("1.0", t0), {Purpose: PurposePrivacyNotice, Version: "1.0", At: t0.Add(time.Hour)}}, "1.0", true},
		{"setuju ulang setelah tarik", []ConsentRow{granted("1.0", t0), {Purpose: PurposePrivacyNotice, Version: "1.0", At: t0.Add(time.Hour)},
			granted("1.0", t0.Add(2*time.Hour))}, "1.0", false},
	}
	for _, c := range cases {
		if got := privacyConsentRequired(c.rows, c.active); got != c.want {
			t.Errorf("%s: %v, mau %v", c.name, got, c.want)
		}
	}
}
