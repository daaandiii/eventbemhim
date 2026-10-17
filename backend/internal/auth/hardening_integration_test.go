//go:build integration

package auth_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
)

// fakeTurnstile meniru siteverify Cloudflare: token "lulus" diterima, selain itu
// ditolak; down=true menjawab 503 (Cloudflare bermasalah).
type fakeTurnstile struct {
	srv   *httptest.Server
	calls atomic.Int32
	down  atomic.Bool
}

func newFakeTurnstile(t *testing.T) *fakeTurnstile {
	f := &fakeTurnstile{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if f.down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = r.ParseForm()
		if r.Form.Get("secret") == "rahasia-turnstile" && r.Form.Get("response") == "lulus" {
			_, _ = io.WriteString(w, `{"success":true}`)
			return
		}
		_, _ = io.WriteString(w, `{"success":false,"error-codes":["invalid-input-response"]}`)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

// BL-40: batas per IP + Turnstile pada register dan lupa sandi; kirim ulang hanya batas per IP.
// Kuota jaringan hanya dipakai permintaan yang lolos validasi isian dan Turnstile.
func TestRegisterForgotRateLimitAndTurnstile(t *testing.T) {
	e := setup(t, nil)
	ts := newFakeTurnstile(t)
	e.cfg.RegisterPerHour, e.cfg.ForgotPerHour, e.cfg.ResendPerHour = 4, 2, 2
	e.cfg.TurnstileSiteKey, e.cfg.TurnstileSecret, e.cfg.TurnstileVerifyURL = "0x4AAA-situs", "rahasia-turnstile", ts.srv.URL
	e.mount(false)

	rec := e.do("GET", "/api/v1/auth/config", nil)
	mustStatus(t, rec, 200, "auth config")
	var cfg map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	if cfg["turnstile_site_key"] != "0x4AAA-situs" || cfg["google_enabled"] != true || cfg["demo_mode"] != false {
		t.Fatalf("auth config = %v", cfg)
	}

	body := func(email, token string) map[string]any {
		b := registerBody(email)
		if token != "" {
			b["turnstile_token"] = token
		}
		return b
	}
	// Validasi lokal gagal: 422 dan token tidak dikirim ke Cloudflare.
	bad := body("bukan-email", "lulus")
	mustStatus(t, e.do("POST", "/api/v1/auth/register", bad), 422, "email rusak")
	if ts.calls.Load() != 0 {
		t.Fatal("token tidak boleh diverifikasi sebelum validasi isian")
	}
	rec = e.do("POST", "/api/v1/auth/register", body("tanpa.token@example.com", ""))
	if rec.Code != 400 || problemCode(t, rec) != "TURNSTILE_FAILED" {
		t.Fatalf("tanpa token: %d %s", rec.Code, rec.Body.String())
	}
	mustStatus(t, e.do("POST", "/api/v1/auth/register", body("token.palsu@example.com", "palsu")), 400, "token palsu")
	// Temuan review: satu host di Wi-Fi yang sama (192.0.2.0/24) mengirim sampah. Isian
	// kosong dan token palsu tidak menghabiskan kuota bersama jaringan itu.
	for i := 0; i < 60; i++ {
		mustStatus(t, e.do("POST", "/api/v1/auth/register", map[string]any{}, fromIP("192.0.2.200:1")), 422, "register sampah")
	}
	for i := 0; i < 10; i++ {
		mustStatus(t, e.do("POST", "/api/v1/auth/register", body(fmt.Sprintf("palsu%d@example.com", i), "palsu"), fromIP("192.0.2.201:1")), 400, "token palsu berulang")
	}
	// Empat pendaftaran sah dari jaringan yang sama tetap diterima (batas 4).
	for i, email := range []string{"lulus@example.com", "sah2@example.com", "sah3@example.com", "sah4@example.com"} {
		mustStatus(t, e.do("POST", "/api/v1/auth/register", body(email, "lulus")), 202, fmt.Sprintf("register sah ke-%d", i+1))
	}
	if e.count(`SELECT count(*) FROM users WHERE email IN ('tanpa.token@example.com', 'token.palsu@example.com') OR email LIKE 'palsu%'`) != 0 ||
		e.count(`SELECT count(*) FROM users WHERE email IN ('lulus@example.com', 'sah2@example.com', 'sah3@example.com', 'sah4@example.com')`) != 4 {
		t.Fatal("hanya register dengan token sah yang membuat akun")
	}
	// Permintaan sah ke-5 dari jaringan yang sama ditolak tanpa memakai token (tidak terbuang).
	calls := ts.calls.Load()
	rec = e.do("POST", "/api/v1/auth/register", body("kelima@example.com", "lulus"))
	if rec.Code != 429 || problemCode(t, rec) != "RATE_LIMITED" || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("register ke-5: %d %s", rec.Code, rec.Body.String())
	}
	if ts.calls.Load() != calls {
		t.Fatal("token tidak boleh diverifikasi bila kuota jaringan sudah habis")
	}
	// Jaringan lain tetap bisa mendaftar.
	mustStatus(t, e.do("POST", "/api/v1/auth/register", body("jaringan.lain@example.com", "lulus"), fromIP("198.51.100.7:4000")), 202, "jaringan lain")
	// Temuan review: egress Worker lintas zona (CF-Connecting-IP 2a06:98c0:3600::103)
	// dibatasi seperti jaringan lain, bukan dilewati.
	for i := 1; i <= 5; i++ {
		want := 202
		if i == 5 {
			want = 429
		}
		mustStatus(t, e.do("POST", "/api/v1/auth/register", body(fmt.Sprintf("worker%d@example.com", i), "lulus"), fromIP("[2a06:98c0:3600::103]:443")),
			want, fmt.Sprintf("register lewat Worker ke-%d", i))
	}
	// Cloudflare tidak terjangkau: gagal-terbuka (batas per IP tetap berlaku).
	ts.down.Store(true)
	mustStatus(t, e.do("POST", "/api/v1/auth/register", body("cf.down@example.com", "apa-saja"), fromIP("203.0.113.40:4000")), 202, "Turnstile down")
	ts.down.Store(false)
	if e.count(`SELECT count(*) FROM users WHERE email = 'cf.down@example.com'`) != 1 {
		t.Fatal("akun saat Turnstile down harus dibuat")
	}

	// Lupa sandi: Turnstile wajib, 2 per jam per jaringan; token gagal tidak dihitung.
	forgot := func(token, ip string) *httptest.ResponseRecorder {
		b := map[string]any{"email": "lulus@example.com"}
		if token != "" {
			b["turnstile_token"] = token
		}
		return e.do("POST", "/api/v1/auth/forgot-password", b, fromIP(ip))
	}
	mustStatus(t, forgot("", "203.0.113.50:1"), 400, "forgot tanpa token")
	mustStatus(t, forgot("palsu", "203.0.113.50:1"), 400, "forgot token palsu")
	mustStatus(t, forgot("lulus", "203.0.113.50:1"), 202, "forgot token sah")
	mustStatus(t, forgot("lulus", "203.0.113.51:1"), 202, "forgot sah ke-2")
	mustStatus(t, forgot("lulus", "203.0.113.52:1"), 429, "forgot ke-3 jaringan sama")

	// Kirim ulang: tanpa Turnstile, 2 per jam per jaringan; isian rusak tidak dihitung;
	// IP privat (gateway) tidak dibatasi.
	resend := func(ip string) int {
		return e.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": "lulus@example.com"}, fromIP(ip)).Code
	}
	for i := 0; i < 5; i++ {
		mustStatus(t, e.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": "bukan-email"}, fromIP("203.0.113.60:1")), 422, "resend rusak")
	}
	if a, b, c := resend("203.0.113.60:1"), resend("203.0.113.61:1"), resend("203.0.113.62:1"); a != 202 || b != 202 || c != 429 {
		t.Fatalf("resend = %d %d %d, mau 202 202 429", a, b, c)
	}
	for i := 0; i < 5; i++ {
		if c := resend("172.30.17.2:1"); c != 202 {
			t.Fatalf("resend dari IP privat ke-%d = %d (IP tidak tepercaya tidak boleh dibatasi)", i+1, c)
		}
	}

	// Turnstile nonaktif: GET /auth/config tanpa site key, register tanpa token diterima.
	e.cfg.TurnstileSiteKey, e.cfg.TurnstileSecret = "", ""
	e.mount(false)
	rec = e.do("GET", "/api/v1/auth/config", nil)
	cfg = map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	if v, ok := cfg["turnstile_site_key"]; !ok || v != nil {
		t.Fatalf("site key saat nonaktif = %v", cfg)
	}
	mustStatus(t, e.do("POST", "/api/v1/auth/register", registerBody("tanpa.turnstile@example.com"), fromIP("198.51.100.90:1")), 202, "Turnstile nonaktif")
}

// BL-79: kegagalan dari jaringan penyerang tidak mengunci pemilik akun; rem
// global per akun tetap ada; reset sandi membersihkan hitungan.
func TestLoginThrottlePerAccountAndIP(t *testing.T) {
	e := setup(t, nil)
	const victim = "panitia.korban@example.com"
	e.verifiedUser(victim)
	uid := e.userID(victim)
	fail := func(ip string) int {
		return e.do("POST", "/api/v1/auth/login", map[string]any{"email": victim, "password": "tebakan-yang-salah"}, fromIP(ip)).Code
	}
	login := func(ip string) *httptest.ResponseRecorder {
		return e.do("POST", "/api/v1/auth/login", map[string]any{"email": victim, "password": password}, fromIP(ip))
	}
	const attacker = "203.0.113.66:5555"
	for i := 0; i < 10; i++ {
		if c := fail(attacker); c != 401 {
			t.Fatalf("gagal ke-%d = %d", i+1, c)
		}
	}
	rec := login(attacker)
	if rec.Code != 429 || problemCode(t, rec) != "LOGIN_THROTTLED" {
		t.Fatalf("jaringan penyerang dengan sandi benar = %d %s", rec.Code, rec.Body.String())
	}
	if ra, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || ra < 1 || ra > 900 {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	// Pemilik akun dari jaringan lain tetap bisa masuk.
	mustStatus(t, login("198.51.100.20:1000"), 200, "pemilik dari jaringan lain")
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.login.throttled' AND details->>'scope' = 'account_ip'`) != 1 {
		t.Fatal("audit throttle account_ip tidak ada")
	}
	// IP tidak disimpan mentah: hanya HMAC 32 byte.
	if e.count(`SELECT count(*) FROM login_throttle WHERE user_id = $1::uuid AND length(ip_key) = 32 AND last_success_at IS NULL`, uid.String()) != 1 {
		t.Fatal("baris throttle jaringan penyerang harus tetap ada (32 byte HMAC)")
	}
	// Jaringan yang berhasil masuk (jaringan bawaan tes saat verifiedUser dan
	// jaringan pemilik di atas) tercatat sebagai jaringan dikenal.
	if e.count(`SELECT count(*) FROM login_throttle WHERE user_id = $1::uuid AND failures = 0 AND last_success_at IS NOT NULL`, uid.String()) != 2 {
		t.Fatal("jaringan pemilik harus tercatat sebagai jaringan dikenal")
	}

	// Rem global: 50 kegagalan dari 5 jaringan lain mengunci akun di jaringan
	// yang belum pernah berhasil masuk...
	for n := 0; n < 5; n++ {
		ip := fmt.Sprintf("203.0.%d.9:1", 120+n)
		for i := 0; i < 10; i++ {
			if c := fail(ip); c != 401 {
				t.Fatalf("jaringan %d gagal ke-%d = %d", n, i+1, c)
			}
		}
	}
	rec = login("203.0.130.77:1000")
	if rec.Code != 429 || problemCode(t, rec) != "LOGIN_THROTTLED" {
		t.Fatalf("rem global = %d %s", rec.Code, rec.Body.String())
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.login.throttled' AND details->>'scope' = 'account'`) != 1 {
		t.Fatal("audit throttle account tidak ada")
	}
	// ...tetapi tidak mengunci pemilik di jaringan dikenalnya.
	mustStatus(t, login("198.51.100.20:1000"), 200, "pemilik dari jaringan dikenal saat rem global")
	// Jaringan dikenal tetap dibatasi per (akun, jaringan).
	for i := 0; i < 10; i++ {
		if c := fail("198.51.100.20:1000"); c != 401 {
			t.Fatalf("jaringan dikenal gagal ke-%d = %d", i+1, c)
		}
	}
	if rec := login("198.51.100.20:1000"); rec.Code != 429 {
		t.Fatalf("jaringan dikenal setelah 10 gagal = %d", rec.Code)
	}
	e.clock.Advance(16 * time.Minute)
	mustStatus(t, login("203.0.130.77:1000"), 200, "setelah jendela 15 menit")
	mustStatus(t, login("198.51.100.20:1000"), 200, "jaringan dikenal setelah jendela 15 menit")

	// Reset sandi membersihkan seluruh hitungan per jaringan.
	for i := 0; i < 3; i++ {
		fail("203.0.113.77:1")
	}
	if e.count(`SELECT count(*) FROM login_throttle WHERE user_id = $1::uuid`, uid.String()) == 0 {
		t.Fatal("hitungan gagal harus tercatat")
	}
	mustStatus(t, e.do("POST", "/api/v1/auth/forgot-password", map[string]any{"email": victim}), 202, "forgot")
	mustStatus(t, e.do("POST", "/api/v1/auth/reset-password", map[string]any{"email": victim, "code": e.latestCode(victim, "reset"),
		"new_password": "sandi-baru-panitia-123"}), 200, "reset") // gitleaks:allow (sandi palsu khusus tes)
	if n := e.count(`SELECT count(*) FROM login_throttle WHERE user_id = $1::uuid`, uid.String()); n != 0 {
		t.Fatalf("reset sandi harus menghapus hitungan throttle, tersisa %d", n)
	}
	// Pembersihan berkala menghapus hitungan lama.
	e.verifiedUser("lain.throttle@example.com")
	for i := 0; i < 2; i++ {
		e.do("POST", "/api/v1/auth/login", map[string]any{"email": "lain.throttle@example.com", "password": "salah-salah-salah"})
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE login_throttle SET window_start = now() - interval '2 days'`); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Cleanup(context.Background(), e.db, e.clock.Now()); err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM login_throttle WHERE last_success_at IS NULL`) != 0 {
		t.Fatal("cleanup harus menghapus hitungan throttle lama")
	}
	// Penanda jaringan dikenal (login verifiedUser akun lain) bertahan selama
	// LoginKnownNetworkTTL, lalu ikut dihapus.
	if e.count(`SELECT count(*) FROM login_throttle WHERE last_success_at IS NOT NULL`) != 1 {
		t.Fatal("cleanup tidak boleh menghapus jaringan dikenal yang masih berlaku")
	}
	if _, err := auth.Cleanup(context.Background(), e.db, e.clock.Now().Add(31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM login_throttle`) != 0 {
		t.Fatal("cleanup harus menghapus jaringan dikenal yang kedaluwarsa")
	}
}

// BL-79: sesi akun ADMIN_EMAILS berumur ADMIN_REFRESH_TTL sejak login (tidak
// bergeser), dan ADMIN_REQUIRE_GOOGLE membatasi peran admin ke sesi Google.
func TestAdminSessionTTLAndRequireGoogle(t *testing.T) {
	const googleAdmin = "admin.google@gmail.com"
	e := setup(t, []string{adminEmail, googleAdmin})
	ctx := context.Background()
	start := e.clock.Now()
	adminTok, adminRT := e.verifiedUser(adminEmail)
	_, userRT := e.verifiedUser("peserta.biasa@example.com")
	expiry := func(rt string) (time.Time, string) {
		t.Helper()
		var exp time.Time
		var method *string
		if err := e.pool.QueryRow(ctx, `SELECT expires_at, auth_method FROM refresh_tokens WHERE hash = $1`, authn.HashRefreshToken(rt)).
			Scan(&exp, &method); err != nil {
			t.Fatal(err)
		}
		m := ""
		if method != nil {
			m = *method
		}
		return exp, m
	}
	adminExp, method := expiry(adminRT)
	if d := adminExp.Sub(start); d < 12*time.Hour-time.Minute || d > 12*time.Hour+time.Minute || method != "password" {
		t.Fatalf("sesi admin = %v (%s), mau 12 jam password", d, method)
	}
	userExp, _ := expiry(userRT)
	if d := userExp.Sub(start); d < 14*24*time.Hour-time.Minute {
		t.Fatalf("sesi peserta = %v, mau 14 hari", d)
	}
	// Rotasi: admin tidak bergeser, peserta bergeser.
	e.clock.Advance(2 * time.Hour)
	refresh := func(rt string) (*httptest.ResponseRecorder, string) {
		rec := e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt))
		next, _ := setCookie(rec, refreshName)
		return rec, next
	}
	rec, adminRT2 := refresh(adminRT)
	mustStatus(t, rec, 200, "refresh admin")
	if exp2, _ := expiry(adminRT2); !exp2.Equal(adminExp) {
		t.Fatalf("refresh admin menggeser sesi: %v -> %v", adminExp, exp2)
	}
	rec, userRT2 := refresh(userRT)
	mustStatus(t, rec, 200, "refresh peserta")
	if exp2, _ := expiry(userRT2); !exp2.After(userExp) {
		t.Fatal("refresh peserta harus menggeser sesi")
	}
	e.clock.Advance(10*time.Hour + time.Minute)
	rec, _ = refresh(adminRT2)
	mustStatus(t, rec, 401, "sesi admin lewat 12 jam")
	mustStatus(t, e.do("GET", "/api/v1/admin/users", nil, bearer(adminTok)), 401, "access token lama kedaluwarsa")

	// ADMIN_REQUIRE_GOOGLE=true: sesi sandi = peserta, sesi Google = admin.
	e.cfg.AdminRequireGoogle = true
	e.mount(false)
	rec = e.do("POST", "/api/v1/auth/login", map[string]any{"email": adminEmail, "password": password})
	mustStatus(t, rec, 200, "login sandi admin")
	var tr struct {
		AccessToken string `json:"access_token"`
		User        struct {
			IsAdmin             bool   `json:"is_admin"`
			Role                string `json:"role"`
			AdminRequiresGoogle bool   `json:"admin_requires_google"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	if tr.User.IsAdmin || tr.User.Role != "participant" || !tr.User.AdminRequiresGoogle {
		t.Fatalf("login sandi admin dengan ADMIN_REQUIRE_GOOGLE = %s", rec.Body.String())
	}
	mustStatus(t, e.do("GET", "/api/v1/admin/users", nil, bearer(tr.AccessToken)), 403, "admin sesi sandi")
	rec = e.googleLogin(map[string]any{"sub": "g-admin", "email": googleAdmin, "email_verified": true, "name": "Admin Google"})
	gRT, ok := setCookie(rec, refreshName)
	if !ok {
		t.Fatalf("login Google admin: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if _, m := expiry(gRT); m != "google" {
		t.Fatalf("auth_method sesi Google = %q", m)
	}
	rec, _ = refresh(gRT)
	mustStatus(t, rec, 200, "refresh sesi Google")
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	if !tr.User.IsAdmin || tr.User.AdminRequiresGoogle {
		t.Fatalf("admin sesi Google = %s", rec.Body.String())
	}
	mustStatus(t, e.do("GET", "/api/v1/admin/users", nil, bearer(tr.AccessToken)), 200, "admin sesi Google")
	me := e.do("GET", "/api/v1/me", nil, bearer(tr.AccessToken))
	var meBody map[string]any
	_ = json.Unmarshal(me.Body.Bytes(), &meBody)
	if meBody["is_admin"] != true || meBody["role"] != "admin" {
		t.Fatalf("/me sesi Google = %v", meBody)
	}
	res, err := audit.Verify(ctx, e.pool, e.keys)
	if err != nil || res.FirstBrokenSeq != 0 {
		t.Fatalf("rantai audit rusak: %+v %v", res, err)
	}
}

// BL-80: akun dari login Google pertama diminta persetujuan privasi dan
// konfirmasi usia lewat /me; pendaftaran event tetap mewajibkan persetujuan.
func TestGoogleFirstLoginConsent(t *testing.T) {
	e := setup(t, nil)
	ctx := context.Background()
	// Notice uji (noticeVer) dibuat dengan effective_at = now() DB; majukan jam aplikasi
	// agar versi aktif menurut aplikasi sama dengan aturan pendaftaran event.
	e.clock.Advance(time.Minute)
	rec := e.googleLogin(map[string]any{"sub": "g-pertama", "email": "pertama@gmail.com", "email_verified": true, "name": "Pengguna Pertama"})
	rt, ok := setCookie(rec, refreshName)
	if !ok {
		t.Fatalf("login Google pertama: %d", rec.Code)
	}
	rec = e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt))
	mustStatus(t, rec, 200, "refresh")
	var tr struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	tok := tr.AccessToken
	getMe := func() map[string]any {
		t.Helper()
		rec := e.do("GET", "/api/v1/me", nil, bearer(tok))
		mustStatus(t, rec, 200, "GET /me")
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	me := getMe()
	if me["privacy_consent_required"] != true || me["adult_confirmation_required"] != true || me["active_privacy_notice_version"] != noticeVer {
		t.Fatalf("/me akun Google baru = %v", me)
	}
	uid := e.userID("pertama@gmail.com")
	if e.count(`SELECT count(*) FROM consents WHERE user_id = $1::uuid`, uid.String()) != 0 {
		t.Fatal("akun Google baru belum punya consent")
	}
	grant := func(body map[string]any) *httptest.ResponseRecorder {
		return e.do("POST", "/api/v1/me/consents", body, bearer(tok))
	}
	for _, c := range []struct {
		body map[string]any
		code string
	}{
		{map[string]any{"privacy_notice_version": ""}, "CONSENT_REQUIRED"},
		{map[string]any{"privacy_notice_version": noticeVer}, "ADULT_CONFIRMATION_REQUIRED"},
		{map[string]any{"privacy_notice_version": "1.0", "adult_confirmed": true}, "NOTICE_OUTDATED"},
	} {
		rec := grant(c.body)
		if rec.Code != 422 || problemCode(t, rec) != c.code {
			t.Fatalf("grant %v = %d %s, mau 422 %s", c.body, rec.Code, rec.Body.String(), c.code)
		}
	}
	mustStatus(t, e.do("POST", "/api/v1/me/consents", map[string]any{"privacy_notice_version": noticeVer}), 401, "tanpa login")
	rec = grant(map[string]any{"privacy_notice_version": noticeVer, "adult_confirmed": true, "promotion_consent": true})
	mustStatus(t, rec, 200, "grant")
	var after map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &after)
	if after["privacy_consent_required"] != false || after["adult_confirmation_required"] != false {
		t.Fatalf("Me setelah grant = %v", after)
	}
	wantRows := func(n int) {
		t.Helper()
		if got := e.count(`SELECT count(*) FROM consents WHERE user_id = $1::uuid AND granted AND notice_version = $2
			AND purpose IN ('privacy_notice', 'adult_confirmation', 'promotion')`, uid.String(), noticeVer); got != n {
			t.Fatalf("consent = %d, mau %d", got, n)
		}
	}
	wantRows(3)
	if e.count(`SELECT count(*) FROM users WHERE id = $1::uuid AND adult_confirmed_at IS NOT NULL`, uid.String()) != 1 {
		t.Fatal("adult_confirmed_at harus terisi")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'consent.granted' AND subject_user_id = $1::uuid AND entity_type = 'consent'`, uid.String()) != 3 {
		t.Fatal("audit consent.granted per purpose tidak lengkap")
	}
	// Idempoten.
	mustStatus(t, grant(map[string]any{"privacy_notice_version": noticeVer, "adult_confirmed": true, "promotion_consent": true}), 200, "grant ulang")
	wantRows(3)

	// Pendaftaran event tetap mewajibkan persetujuan per event.
	var eventID string
	if err := e.pool.QueryRow(ctx, `INSERT INTO events (org_id, slug, title, status, starts_at, ends_at, capacity, price_idr, published_at)
		VALUES ($1, 'seminar-consent-google', 'Seminar Consent Google', 'published', now() + interval '2 days', now() + interval '2 days 3 hours', 20, 0, now())
		RETURNING id::text`, e.bemID.String()).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	rec = e.do("POST", "/api/v1/events/"+eventID+"/registrations", map[string]any{"adult_confirmed": true}, bearer(tok))
	if rec.Code != 422 || problemCode(t, rec) != "CONSENT_REQUIRED" {
		t.Fatalf("daftar event tanpa persetujuan = %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do("POST", "/api/v1/events/"+eventID+"/registrations", map[string]any{"adult_confirmed": true, "privacy_notice_version": noticeVer}, bearer(tok))
	mustStatus(t, rec, 201, "daftar event dengan persetujuan")

	// Menarik persetujuan privasi membuat /me meminta persetujuan lagi (jam dimajukan
	// agar baris tarik tidak bertimestamp sama dengan baris setuju dari jam palsu).
	e.clock.Advance(time.Second)
	mustStatus(t, e.do("POST", "/api/v1/me/consents/privacy_notice/withdraw", nil, bearer(tok)), 200, "tarik persetujuan")
	if me := getMe(); me["privacy_consent_required"] != true || me["adult_confirmation_required"] != false {
		t.Fatalf("/me setelah tarik = %v", me)
	}

	// Ambil alih akun belum terverifikasi: konfirmasi usia pendaftar lama tidak berlaku.
	mustStatus(t, e.do("POST", "/api/v1/auth/register", registerBody("korban.usia@gmail.com")), 202, "register calon korban")
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-korban-usia", "email": "korban.usia@gmail.com", "email_verified": true}),
		"http://localhost:3017/app/tiket")
	if e.count(`SELECT count(*) FROM users WHERE email = 'korban.usia@gmail.com' AND adult_confirmed_at IS NULL`) != 1 {
		t.Fatal("ambil alih harus mengosongkan adult_confirmed_at")
	}
}
