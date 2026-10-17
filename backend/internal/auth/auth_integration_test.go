//go:build integration

package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/admin"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/org"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

const (
	auditKey    = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	jwtKeys     = "j1:1f1e1d1c1b1a191817161514131211100f0e0d0c0b0a09080706050403020100"
	adminEmail  = "admin@example.com"
	password    = "rahasia-sangat-panjang"
	clientID    = "test-client"
	noticeVer   = "v1"
	refreshName = "ebh_rt"
	oauthName   = "ebh_oauth"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// fakeOIDC adalah provider OIDC palsu yang menerbitkan id_token RS256.
type fakeOIDC struct {
	srv    *httptest.Server
	key    *rsa.PrivateKey
	mu     sync.Mutex
	grants map[string]grant
}

type grant struct {
	claims    map[string]any
	challenge string
	nonce     string
}

func newFakeOIDC(t *testing.T) *fakeOIDC {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOIDC{key: key, grants: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/auth", "token_endpoint": f.srv.URL + "/token",
			"jwks_uri": f.srv.URL + "/jwks", "response_types_supported": []string{"code"},
			"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		b64 := base64.RawURLEncoding
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": "fk1", "use": "sig", "alg": "RS256",
			"n": b64.EncodeToString(key.N.Bytes()), "e": b64.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		id, _, basic := r.BasicAuth()
		if !basic {
			id = r.Form.Get("client_id")
		}
		f.mu.Lock()
		g, ok := f.grants[r.Form.Get("code")]
		delete(f.grants, r.Form.Get("code"))
		f.mu.Unlock()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if !ok || id != clientID || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		now := time.Now()
		claims := jwt.MapClaims{"iss": f.srv.URL, "aud": clientID, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "nonce": g.nonce}
		for k, v := range g.claims {
			claims[k] = v
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		tok.Header["kid"] = "fk1"
		signed, err := tok.SignedString(key)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 300, "id_token": signed})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	db     *db.DB
	keys   *audit.Keyring
	clock  *fakeClock
	router http.Handler
	codeK  []byte
	oidc   *fakeOIDC
	bemID  uuid.UUID
	himaID uuid.UUID
	iss    *authn.Issuer
	cfg    auth.Config
	dp     deps.Deps
}

func setup(t *testing.T, admins []string) *env {
	t.Helper()
	pg := testutil.Start(t)
	ctx := context.Background()
	kr, err := audit.ParseKeys(auditKey)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := db.New(pg.App, audit.NewChain(kr, log), log)
	clock := &fakeClock{t: time.Now().UTC().Truncate(time.Second)}
	base, _ := platform.ParseBaseURL("http://localhost:3017")
	iss, err := authn.NewIssuer(jwtKeys, base.String(), base.String(), clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	fo := newFakeOIDC(t)
	codeKey := []byte("0123456789abcdef0123456789abcdef")
	cfg := auth.Config{BaseURL: base, AdminEmails: admins, AuthCodeKey: codeKey,
		OAuthCookieKey: []byte("fedcba9876543210fedcba9876543210"), GoogleClientID: clientID,
		GoogleClientSecret: "secret", GoogleIssuer: fo.srv.URL}
	dp := deps.Deps{Cfg: platform.Config{PublicBaseURL: base, AdminEmails: admins}, Log: log, DB: d, JWT: iss,
		Clock: clock, HTTP: &http.Client{Timeout: 10 * time.Second}}
	e := &env{t: t, pool: pg.App, db: d, keys: kr, clock: clock, codeK: codeKey, oidc: fo, iss: iss, cfg: cfg, dp: dp}
	e.mount(false)
	if _, err := pg.App.Exec(ctx, `INSERT INTO privacy_notices (version, sha256) VALUES ($1, $2)`, noticeVer, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	var bem, hima string
	if err := pg.App.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ('bem', 'BEM', 'BEM') RETURNING id::text`).Scan(&bem); err != nil {
		t.Fatal(err)
	}
	if err := pg.App.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ('hima-ti', 'HIMA TI', 'HIMATI') RETURNING id::text`).Scan(&hima); err != nil {
		t.Fatal(err)
	}
	e.bemID, e.himaID = uuid.MustParse(bem), uuid.MustParse(hima)
	return e
}

// mount (ulang) membangun router di atas DB yang sama dengan DEMO_MODE tertentu
// (seperti api di-restart dengan konfigurasi baru).
func (e *env) mount(demoMode bool) {
	e.t.Helper()
	cfg, dp := e.cfg, e.dp
	cfg.DemoMode, dp.Cfg.DemoMode = demoMode, demoMode
	svc, err := auth.New(dp, cfg)
	if err != nil {
		e.t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Use(authn.Authenticate(e.iss, auth.NewLoader(e.pool, cfg.AdminEmails).AllowDemo(demoMode).RequireGoogleForAdmin(cfg.AdminRequireGoogle)))
	reg := httpx.NewRegistrar(r, authn.Guards(org.NewMembership(e.db)))
	svc.Mount(reg)
	admin.Register(reg, dp)
	registration.Register(reg, dp)
	reg.HandleOrg(http.MethodGet, "/orgs/{orgID}/ping", httpx.AllRoles, func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	if err := reg.CheckPolicies(); err != nil {
		e.t.Fatal(err)
	}
	e.router = r
}

type reqOpt func(*http.Request)

func bearer(tok string) reqOpt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
}

func cookie(name, val string) reqOpt {
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: name, Value: val}) }
}

// fromIP mengganti alamat pengirim (default httptest 192.0.2.1:1234).
func fromIP(addr string) reqOpt {
	return func(r *http.Request) { r.RemoteAddr = addr }
}

func (e *env) do(method, path string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func setCookie(rec *httptest.ResponseRecorder, name string) (string, bool) {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c.Value, true
		}
	}
	return "", false
}

func mustStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: status %d, mau %d; body=%s", what, rec.Code, want, rec.Body.String())
	}
}

func (e *env) userID(email string) uuid.UUID {
	e.t.Helper()
	var id string
	if err := e.pool.QueryRow(context.Background(), `SELECT id::text FROM users WHERE email = $1`, email).Scan(&id); err != nil {
		e.t.Fatalf("user %s: %v", email, err)
	}
	return uuid.MustParse(id)
}

// latestCode membuka OTP terbaru lewat code_enc (seperti worker email).
func (e *env) latestCode(email, purpose string) string {
	e.t.Helper()
	var id string
	var enc []byte
	err := e.pool.QueryRow(context.Background(), `SELECT c.id::text, c.code_enc FROM auth_codes c JOIN users u ON u.id = c.user_id
		WHERE u.email = $1 AND c.purpose = $2 AND c.used_at IS NULL ORDER BY c.created_at DESC LIMIT 1`, email, purpose).Scan(&id, &enc)
	if err != nil {
		e.t.Fatalf("auth code %s/%s: %v", email, purpose, err)
	}
	code, err := authn.OpenCode(e.codeK, uuid.MustParse(id), enc)
	if err != nil {
		e.t.Fatal(err)
	}
	return code
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

func registerBody(email string) map[string]any {
	return map[string]any{"email": email, "password": password, "full_name": "Budi Santoso",
		"adult_confirmed": true, "privacy_notice_version": noticeVer, "promotion_consent": true}
}

// verifiedUser mendaftar + memverifikasi email lalu login; mengembalikan access token dan refresh cookie.
func (e *env) verifiedUser(email string) (string, string) {
	e.t.Helper()
	mustStatus(e.t, e.do("POST", "/api/v1/auth/register", registerBody(email)), 202, "register")
	mustStatus(e.t, e.do("POST", "/api/v1/auth/verify-email", map[string]any{"email": email, "code": e.latestCode(email, "verify")}), 200, "verify")
	return e.login(email, password)
}

func (e *env) login(email, pw string) (string, string) {
	e.t.Helper()
	rec := e.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": pw})
	mustStatus(e.t, rec, 200, "login "+email)
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		User        struct {
			Email   string `json:"email"`
			IsAdmin bool   `json:"is_admin"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil || tr.AccessToken == "" || tr.ExpiresIn != 900 {
		e.t.Fatalf("token response: %v %s", err, rec.Body.String())
	}
	rt, ok := setCookie(rec, refreshName)
	if !ok {
		e.t.Fatal("cookie refresh tidak disetel")
	}
	return tr.AccessToken, rt
}

func TestPasswordFlowAndRefreshRotation(t *testing.T) {
	e := setup(t, []string{adminEmail})
	ctx := context.Background()
	email := "budi@example.com"

	mustStatus(t, e.do("POST", "/api/v1/auth/register", registerBody(email)), 202, "register")
	if n := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'auth.verification_requested'`); n != 1 {
		t.Fatalf("outbox verification_requested = %d", n)
	}
	var hashBefore string
	_ = e.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE email = $1`, email).Scan(&hashBefore)

	// Email terdaftar: tetap 202, akun tidak diubah, event account_exists.
	again := registerBody(email)
	again["password"], again["full_name"] = "kata-sandi-lain-sekali", "Penyusup"
	mustStatus(t, e.do("POST", "/api/v1/auth/register", again), 202, "register ulang")
	var hashAfter, name string
	_ = e.pool.QueryRow(ctx, `SELECT password_hash, full_name FROM users WHERE email = $1`, email).Scan(&hashAfter, &name)
	if hashAfter != hashBefore || name != "Budi Santoso" || e.count(`SELECT count(*) FROM users`) != 1 {
		t.Fatal("akun yang sudah ada tidak boleh diubah oleh register")
	}
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'auth.account_exists'`) != 1 {
		t.Fatal("event auth.account_exists tidak ditulis")
	}

	// Belum terverifikasi: login ditolak setelah sandi benar.
	mustStatus(t, e.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password}), 403, "login belum verifikasi")
	// Kode salah 422, kode benar 200; kode tidak bisa dipakai ulang.
	code := e.latestCode(email, "verify")
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	mustStatus(t, e.do("POST", "/api/v1/auth/verify-email", map[string]any{"email": email, "code": wrong}), 422, "kode salah")
	mustStatus(t, e.do("POST", "/api/v1/auth/verify-email", map[string]any{"email": email, "code": code}), 200, "kode benar")
	mustStatus(t, e.do("POST", "/api/v1/auth/verify-email", map[string]any{"email": email, "code": code}), 422, "kode dipakai ulang")

	// Login gagal: pesan generik sama untuk akun tidak ada dan sandi salah.
	r1 := e.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "salah-salah-salah"})
	r2 := e.do("POST", "/api/v1/auth/login", map[string]any{"email": "tidakada@example.com", "password": "salah-salah-salah"})
	mustStatus(t, r1, 401, "sandi salah")
	mustStatus(t, r2, 401, "akun tidak ada")
	var p1, p2 map[string]any
	_ = json.Unmarshal(r1.Body.Bytes(), &p1)
	_ = json.Unmarshal(r2.Body.Bytes(), &p2)
	if p1["detail"] != p2["detail"] || p1["code"] != p2["code"] {
		t.Fatal("pesan login gagal harus generik")
	}

	access, rt1 := e.login(email, password)
	me := e.do("GET", "/api/v1/me", nil, bearer(access))
	mustStatus(t, me, 200, "GET /me")
	var meBody struct {
		Email    string `json:"email"`
		Role     string `json:"role"`
		IsAdmin  bool   `json:"is_admin"`
		Consents []struct {
			Purpose, Status string
		} `json:"consents"`
	}
	_ = json.Unmarshal(me.Body.Bytes(), &meBody)
	if meBody.Email != email || meBody.IsAdmin || meBody.Role != "participant" || len(meBody.Consents) != 2 {
		t.Fatalf("me = %s", me.Body.String())
	}

	// Rotasi: token lama dipakai lagi dalam 20 dtk = refresh paralel (200 tanpa cookie baru).
	rec := e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt1))
	mustStatus(t, rec, 200, "refresh")
	rt2, ok := setCookie(rec, refreshName)
	if !ok || rt2 == rt1 {
		t.Fatal("refresh harus memberi cookie baru")
	}
	rec = e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt1))
	mustStatus(t, rec, 200, "refresh paralel dalam jendela")
	if _, ok := setCookie(rec, refreshName); ok {
		t.Fatal("refresh dalam jendela reuse tidak boleh mengganti cookie")
	}
	// Refresh paralel sungguhan pada token aktif: semua 200, hanya satu rotasi.
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt2)).Code
		}()
	}
	wg.Wait()
	for i, c := range codes {
		if c != 200 {
			t.Fatalf("refresh paralel #%d = %d", i, c)
		}
	}
	if n := e.count(`SELECT count(*) FROM refresh_tokens WHERE replaced_by IS NOT NULL AND hash = $1`, authn.HashRefreshToken(rt2)); n != 1 {
		t.Fatalf("rotasi rt2 = %d", n)
	}
	// Reuse di luar 20 dtk: seluruh family dicabut.
	e.clock.Advance(21 * time.Second)
	mustStatus(t, e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt1)), 401, "reuse")
	if n := e.count(`SELECT count(*) FROM refresh_tokens WHERE user_id = $1::uuid AND revoked_at IS NULL`, e.userID(email).String()); n != 0 {
		t.Fatalf("family harus dicabut, tersisa %d", n)
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.refresh.reuse_detected'`) != 1 {
		t.Fatal("audit reuse tidak ada")
	}

	// logout-all menaikkan tv: access token lama langsung 401.
	access2, rt3 := e.login(email, password)
	mustStatus(t, e.do("POST", "/api/v1/auth/logout-all", nil, bearer(access2)), 204, "logout-all")
	mustStatus(t, e.do("GET", "/api/v1/me", nil, bearer(access2)), 401, "token lama setelah logout-all")
	mustStatus(t, e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt3)), 401, "refresh setelah logout-all")

	// logout mencabut family cookie.
	_, rt4 := e.login(email, password)
	mustStatus(t, e.do("POST", "/api/v1/auth/logout", nil, cookie(refreshName, rt4)), 204, "logout")
	mustStatus(t, e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt4)), 401, "refresh setelah logout")

	// PATCH /me + tarik consent promosi (409 bila diulang).
	access5, _ := e.login(email, password)
	mustStatus(t, e.do("PATCH", "/api/v1/me", map[string]any{"full_name": "Budi S", "npm": "2101"}, bearer(access5)), 200, "patch me")
	mustStatus(t, e.do("PATCH", "/api/v1/me", map[string]any{"role": "admin"}, bearer(access5)), 400, "mass assignment ditolak")
	mustStatus(t, e.do("POST", "/api/v1/me/consents/promotion/withdraw", nil, bearer(access5)), 200, "withdraw")
	mustStatus(t, e.do("POST", "/api/v1/me/consents/promotion/withdraw", nil, bearer(access5)), 409, "withdraw ulang")
	mustStatus(t, e.do("POST", "/api/v1/me/consents/marketing_x/withdraw", nil, bearer(access5)), 404, "purpose asing")

	res, err := audit.Verify(ctx, e.pool, e.keys)
	if err != nil || res.FirstBrokenSeq != 0 {
		t.Fatalf("rantai audit rusak: %+v %v", res, err)
	}
}

func TestOTPLimitsAndLoginThrottle(t *testing.T) {
	e := setup(t, nil)
	email := "siti@example.com"
	mustStatus(t, e.do("POST", "/api/v1/auth/register", registerBody(email)), 202, "register")
	// Kirim ulang dibatasi 3/jam/alamat (register menghitung 1).
	for i := 0; i < 4; i++ {
		mustStatus(t, e.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": email}), 202, "resend")
	}
	if n := e.count(`SELECT count(*) FROM auth_codes c JOIN users u ON u.id = c.user_id WHERE u.email = $1`, email); n != 3 {
		t.Fatalf("jumlah OTP = %d, mau 3", n)
	}
	mustStatus(t, e.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": "tidakada@example.com"}), 202, "resend akun tidak ada")
	// 5 percobaan salah mengunci kode (kode benar pun ditolak).
	code := e.latestCode(email, "verify")
	wrong := "000000"
	if code == wrong {
		wrong = "999999"
	}
	for i := 1; i <= 5; i++ {
		rec := e.do("POST", "/api/v1/auth/verify-email", map[string]any{"email": email, "code": wrong})
		if (i < 5 && rec.Code != 422) || (i == 5 && rec.Code != 429) {
			t.Fatalf("percobaan %d = %d", i, rec.Code)
		}
	}
	mustStatus(t, e.do("POST", "/api/v1/auth/verify-email", map[string]any{"email": email, "code": code}), 429, "kode terkunci")
	// OTP kedaluwarsa setelah 10 menit.
	e.clock.Advance(61 * time.Minute)
	mustStatus(t, e.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": email}), 202, "resend setelah jendela")
	code = e.latestCode(email, "verify")
	e.clock.Advance(11 * time.Minute)
	mustStatus(t, e.do("POST", "/api/v1/auth/verify-email", map[string]any{"email": email, "code": code}), 422, "kode kedaluwarsa")

	// Throttle login: 10 gagal / 15 mnt, lalu sandi benar pun 429.
	other := "andi@example.com"
	e.verifiedUser(other)
	for i := 0; i < 10; i++ {
		mustStatus(t, e.do("POST", "/api/v1/auth/login", map[string]any{"email": other, "password": "salah-salah-salah"}), 401, "gagal")
	}
	mustStatus(t, e.do("POST", "/api/v1/auth/login", map[string]any{"email": other, "password": password}), 429, "throttle")
	e.clock.Advance(16 * time.Minute)
	e.login(other, password)

	// Reset sandi via OTP: semua sesi dicabut + tv naik; sandi lama tidak berlaku.
	access, rt := e.login(other, password)
	mustStatus(t, e.do("POST", "/api/v1/auth/forgot-password", map[string]any{"email": other}), 202, "forgot")
	mustStatus(t, e.do("POST", "/api/v1/auth/forgot-password", map[string]any{"email": "tidakada@example.com"}), 202, "forgot akun tidak ada")
	newPw := "sandi-baru-yang-panjang"
	mustStatus(t, e.do("POST", "/api/v1/auth/reset-password", map[string]any{"email": other, "code": e.latestCode(other, "reset"), "new_password": newPw}), 200, "reset")
	mustStatus(t, e.do("GET", "/api/v1/me", nil, bearer(access)), 401, "access lama setelah reset")
	mustStatus(t, e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt)), 401, "refresh lama setelah reset")
	mustStatus(t, e.do("POST", "/api/v1/auth/login", map[string]any{"email": other, "password": password}), 401, "sandi lama")
	e.login(other, newPw)
}

// googleLogin menjalankan alur login Google lengkap terhadap provider palsu.
func (e *env) googleLogin(claims map[string]any, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	start := e.do("GET", "/api/v1/auth/google/login?return_to=/app/tiket", nil)
	mustStatus(e.t, start, 302, "google login")
	loc, err := url.Parse(start.Header().Get("Location"))
	if err != nil {
		e.t.Fatal(err)
	}
	q := loc.Query()
	if q.Get("prompt") != "select_account" || q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("state") == "" {
		e.t.Fatalf("URL otorisasi tidak lengkap: %s", loc)
	}
	oc, ok := setCookie(start, oauthName)
	if !ok {
		e.t.Fatal("cookie OAuth tidak disetel")
	}
	code := "code-" + uuid.NewV7().String()
	nonce := q.Get("nonce")
	if v, ok := claims["nonce"].(string); ok {
		nonce = v
	}
	e.oidc.mu.Lock()
	e.oidc.grants[code] = grant{claims: claims, challenge: q.Get("code_challenge"), nonce: nonce}
	e.oidc.mu.Unlock()
	state := q.Get("state")
	if v, ok := claims["_state"].(string); ok {
		state = v
		delete(claims, "_state")
	}
	opts = append([]reqOpt{cookie(oauthName, oc)}, opts...)
	return e.do("GET", "/api/v1/auth/google/callback?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state), nil, opts...)
}

func expectRedirect(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if rec.Code != 302 || rec.Header().Get("Location") != want {
		t.Fatalf("redirect = %d %q, mau %q; body=%s", rec.Code, rec.Header().Get("Location"), want, rec.Body.String())
	}
}

func TestGoogleLinkingPolicy(t *testing.T) {
	e := setup(t, nil)
	okURL := "http://localhost:3017/app/tiket"
	errURL := func(c string) string { return "http://localhost:3017/login?error=" + c }

	// return_to tidak aman ditolak.
	for _, bad := range []string{"//evil.com", "/app\\x", "https://evil.com", "/admin"} {
		mustStatus(t, e.do("GET", "/api/v1/auth/google/login?return_to="+url.QueryEscape(bad), nil), 400, "return_to "+bad)
	}

	// 1. Email baru + terverifikasi: user dibuat, sesi dibuat.
	rec := e.googleLogin(map[string]any{"sub": "g-new", "email": "baru@gmail.com", "email_verified": true, "name": "Baru"})
	expectRedirect(t, rec, okURL)
	if _, ok := setCookie(rec, refreshName); !ok {
		t.Fatal("login Google harus menyetel cookie refresh")
	}
	if e.count(`SELECT count(*) FROM users WHERE email = 'baru@gmail.com' AND created_via = 'google' AND email_verified_at IS NOT NULL AND password_hash IS NULL`) != 1 {
		t.Fatal("user Google tidak dibuat")
	}
	// 2. sub sudah tertaut: login (email klaim berubah pun tetap user sama).
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-new", "email": "baru@gmail.com", "email_verified": true}), okURL)
	if e.count(`SELECT count(*) FROM users`) != 1 {
		t.Fatal("login ulang tidak boleh membuat user baru")
	}
	// 3. email_verified=false ditolak.
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-unv", "email": "unv@gmail.com", "email_verified": false}), errURL("google_email_unverified"))

	// 4. Akun berpassword terverifikasi: wajib login password dulu, baru ditautkan.
	_, rt := e.verifiedUser("rani@gmail.com")
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-rani", "email": "rani@gmail.com", "email_verified": true}), errURL("google_link_requires_password"))
	rec = e.googleLogin(map[string]any{"sub": "g-rani", "email": "rani@gmail.com", "email_verified": true}, cookie(refreshName, rt))
	expectRedirect(t, rec, okURL)
	if e.count(`SELECT count(*) FROM identities i JOIN users u ON u.id = i.user_id WHERE u.email = 'rani@gmail.com' AND i.subject = 'g-rani'`) != 1 {
		t.Fatal("identitas Google tidak ditautkan")
	}
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'auth.google_linked'`) != 1 {
		t.Fatal("event auth.google_linked tidak ditulis")
	}
	// Sesi milik orang lain tidak bisa dipakai untuk menautkan.
	_, rtOther := e.verifiedUser("lain@example.com")
	e.verifiedUser("dewi@gmail.com")
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-dewi", "email": "dewi@gmail.com", "email_verified": true}, cookie(refreshName, rtOther)), errURL("google_link_requires_password"))

	// 5. Akun belum terverifikasi + Google otoritatif: diambil alih.
	mustStatus(t, e.do("POST", "/api/v1/auth/register", registerBody("korban@gmail.com")), 202, "register korban")
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-korban", "email": "korban@gmail.com", "email_verified": true}), okURL)
	if e.count(`SELECT count(*) FROM users WHERE email = 'korban@gmail.com' AND password_hash IS NULL AND email_verified_at IS NOT NULL`) != 1 {
		t.Fatal("ambil alih harus menghapus sandi dan memverifikasi email")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.google.takeover'`) != 1 {
		t.Fatal("audit takeover tidak ada")
	}
	// Consent dari pendaftar yang belum terbukti pemilik email ditarik (append-only).
	if e.count(`SELECT count(*) FROM consents c JOIN users u ON u.id = c.user_id
		WHERE u.email = 'korban@gmail.com' AND c.granted = false`) != 2 {
		t.Fatal("consent pendaftar sebelumnya harus ditarik saat ambil alih")
	}
	// 6. Akun belum terverifikasi + Google tidak otoritatif (non-gmail tanpa hd): ditolak.
	mustStatus(t, e.do("POST", "/api/v1/auth/register", registerBody("x@yahoo.com")), 202, "register yahoo")
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-yahoo", "email": "x@yahoo.com", "email_verified": true}), errURL("google_not_authoritative"))
	// Workspace dengan hd = domain email dianggap otoritatif.
	mustStatus(t, e.do("POST", "/api/v1/auth/register", registerBody("mhs@unipi.ac.id")), 202, "register unipi")
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-unipi", "email": "mhs@unipi.ac.id", "email_verified": true, "hd": "unipi.ac.id"}), okURL)
	// 7. Akun sudah tertaut ke akun Google lain.
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-rani-2", "email": "rani@gmail.com", "email_verified": true}), errURL("google_other_account"))
	// 8. state tidak cocok dan nonce tidak cocok.
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-s", "email": "s@gmail.com", "email_verified": true, "_state": "palsu"}), errURL("google_state"))
	expectRedirect(t, e.googleLogin(map[string]any{"sub": "g-n", "email": "n@gmail.com", "email_verified": true, "nonce": "palsu"}), errURL("google_failed"))
	// Callback tanpa cookie OAuth.
	expectRedirect(t, e.do("GET", "/api/v1/auth/google/callback?code=x&state=y", nil), errURL("google_state"))

	// Unlink: hanya bila akun punya kata sandi.
	raniTok, _ := e.login("rani@gmail.com", password)
	mustStatus(t, e.do("POST", "/api/v1/auth/google/unlink", nil, bearer(raniTok)), 204, "unlink")
	mustStatus(t, e.do("POST", "/api/v1/auth/google/unlink", nil, bearer(raniTok)), 409, "unlink ulang")
	rec = e.googleLogin(map[string]any{"sub": "g-new", "email": "baru@gmail.com", "email_verified": true})
	gRT, _ := setCookie(rec, refreshName)
	rec = e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, gRT))
	mustStatus(t, rec, 200, "refresh sesi Google")
	var tr struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	mustStatus(t, e.do("POST", "/api/v1/auth/google/unlink", nil, bearer(tr.AccessToken)), 409, "unlink akun tanpa sandi")
	if e.count(`SELECT count(*) FROM users WHERE email IN ('s@gmail.com', 'n@gmail.com')`) != 0 {
		t.Fatal("state/nonce salah tidak boleh membuat user")
	}
}

func TestAuthzMatrixAdminAndOrg(t *testing.T) {
	e := setup(t, []string{adminEmail})
	adminTok, _ := e.verifiedUser(adminEmail)
	bemTok, _ := e.verifiedUser("panitia.bem@example.com")
	himaTok, _ := e.verifiedUser("panitia.hima@example.com")
	userTok, _ := e.verifiedUser("peserta@example.com")
	bemPing := "/api/v1/orgs/" + e.bemID.String() + "/ping"
	himaPing := "/api/v1/orgs/" + e.himaID.String() + "/ping"

	// BFLA: rute admin.
	mustStatus(t, e.do("GET", "/api/v1/admin/users", nil), 401, "anon admin")
	mustStatus(t, e.do("GET", "/api/v1/admin/users", nil, bearer(userTok)), 403, "peserta admin")
	mustStatus(t, e.do("POST", "/api/v1/admin/orgs", map[string]any{"slug": "ukm", "name": "UKM", "short_code": "UKM"}, bearer(bemTok)), 403, "panitia buat org")
	rec := e.do("GET", "/api/v1/admin/users?limit=2", nil, bearer(adminTok))
	mustStatus(t, rec, 200, "admin users")
	var page struct {
		Items      []map[string]any `json:"items"`
		Pagination struct {
			NextCursor *string `json:"next_cursor"`
		} `json:"pagination"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if len(page.Items) != 2 || page.Pagination.NextCursor == nil {
		t.Fatalf("halaman pertama: %s", rec.Body.String())
	}
	rec = e.do("GET", "/api/v1/admin/users?limit=2&cursor="+*page.Pagination.NextCursor, nil, bearer(adminTok))
	mustStatus(t, rec, 200, "admin users halaman 2")
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if len(page.Items) != 2 || page.Pagination.NextCursor != nil {
		t.Fatalf("halaman kedua: %s", rec.Body.String())
	}
	rec = e.do("GET", "/api/v1/admin/users?role=admin", nil, bearer(adminTok))
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if len(page.Items) != 1 || page.Items[0]["email"] != adminEmail {
		t.Fatalf("filter role admin: %s", rec.Body.String())
	}
	mustStatus(t, e.do("GET", "/api/v1/admin/users?cursor=rusak!!", nil, bearer(adminTok)), 400, "cursor rusak")

	// Tambah anggota org (diaudit), lalu matriks akses org.
	mustStatus(t, e.do("POST", "/api/v1/admin/orgs/"+e.bemID.String()+"/members", map[string]any{"email": "panitia.bem@example.com"}, bearer(adminTok)), 201, "tambah anggota BEM")
	mustStatus(t, e.do("POST", "/api/v1/admin/orgs/"+e.bemID.String()+"/members", map[string]any{"email": "panitia.bem@example.com"}, bearer(adminTok)), 409, "anggota ganda")
	mustStatus(t, e.do("POST", "/api/v1/admin/orgs/"+e.himaID.String()+"/members", map[string]any{"email": "panitia.hima@example.com"}, bearer(adminTok)), 201, "tambah anggota HIMA")
	mustStatus(t, e.do("POST", "/api/v1/admin/orgs/"+e.himaID.String()+"/members", map[string]any{"email": "belum.ada@example.com"}, bearer(adminTok)), 422, "anggota tidak terdaftar")
	mustStatus(t, e.do("POST", "/api/v1/admin/orgs/"+uuid.NewV7().String()+"/members", map[string]any{"email": "peserta@example.com"}, bearer(adminTok)), 404, "org tidak ada")

	mustStatus(t, e.do("GET", bemPing, nil), 401, "anon org")
	mustStatus(t, e.do("GET", bemPing, nil, bearer(bemTok)), 200, "panitia BEM ke BEM")
	mustStatus(t, e.do("GET", himaPing, nil, bearer(bemTok)), 404, "panitia BEM ke HIMA (lintas org)")
	mustStatus(t, e.do("GET", bemPing, nil, bearer(himaTok)), 404, "panitia HIMA ke BEM (lintas org)")
	mustStatus(t, e.do("GET", bemPing, nil, bearer(userTok)), 404, "peserta ke org")
	mustStatus(t, e.do("GET", "/api/v1/orgs/bukan-uuid/ping", nil, bearer(bemTok)), 404, "org id rusak")
	// Admin efektif boleh lintas org (org harus ada) dan setiap aksesnya diaudit.
	mustStatus(t, e.do("GET", bemPing, nil, bearer(adminTok)), 200, "admin lintas org")
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'admin.cross_org_access' AND org_id = $1::uuid`, e.bemID.String()) != 1 {
		t.Fatal("akses admin lintas org harus diaudit")
	}
	mustStatus(t, e.do("GET", "/api/v1/orgs/"+uuid.NewV7().String()+"/ping", nil, bearer(adminTok)), 404, "admin ke org tidak ada")
	// BOLA: objek org lain lewat rute admin tetap dicek kepemilikannya.
	mustStatus(t, e.do("DELETE", "/api/v1/admin/orgs/"+e.himaID.String()+"/members/"+e.userID("panitia.bem@example.com").String(), nil, bearer(adminTok)), 404, "hapus anggota BEM lewat org HIMA")

	// GET /me memuat keanggotaan.
	rec = e.do("GET", "/api/v1/me", nil, bearer(bemTok))
	if !strings.Contains(rec.Body.String(), `"org_slug":"bem"`) {
		t.Fatalf("membership tidak muncul di /me: %s", rec.Body.String())
	}
	// Pencabutan anggota langsung berlaku.
	mustStatus(t, e.do("DELETE", "/api/v1/admin/orgs/"+e.bemID.String()+"/members/"+e.userID("panitia.bem@example.com").String(), nil, bearer(adminTok)), 204, "keluarkan anggota")
	mustStatus(t, e.do("GET", bemPing, nil, bearer(bemTok)), 404, "setelah dikeluarkan")
	mustStatus(t, e.do("DELETE", "/api/v1/admin/orgs/"+e.bemID.String()+"/members/"+e.userID("panitia.bem@example.com").String(), nil, bearer(adminTok)), 404, "keluarkan ulang")

	// Admin buat org + daftar anggota diaudit.
	mustStatus(t, e.do("POST", "/api/v1/admin/orgs", map[string]any{"slug": "ukm-seni", "name": "UKM Seni", "short_code": "SENI"}, bearer(adminTok)), 201, "buat org")
	mustStatus(t, e.do("POST", "/api/v1/admin/orgs", map[string]any{"slug": "ukm-seni", "name": "UKM Seni 2", "short_code": "SENI2"}, bearer(adminTok)), 409, "slug ganda")
	mustStatus(t, e.do("GET", "/api/v1/admin/orgs", nil, bearer(adminTok)), 200, "daftar org")
	mustStatus(t, e.do("GET", "/api/v1/admin/orgs/"+e.himaID.String()+"/members", nil, bearer(adminTok)), 200, "daftar anggota")
	for _, a := range []string{"admin.users.listed", "admin.org_member.added", "admin.org_member.removed", "admin.org.created", "admin.orgs.listed", "admin.org_members.listed"} {
		if e.count(`SELECT count(*) FROM audit_log WHERE action = $1 AND actor_type = 'admin'`, a) == 0 {
			t.Fatalf("audit %s tidak ada", a)
		}
	}

	// Admin dicabut dari ADMIN_EMAILS: loader baru (konfigurasi baru) langsung menolak.
	loader := auth.NewLoader(e.pool, nil)
	p, err := loader.LoadPrincipal(context.Background(), e.userID(adminEmail), 0)
	if err != nil || p.IsAdmin {
		t.Fatalf("admin yang dicabut masih admin: %+v %v", p, err)
	}
	p, err = auth.NewLoader(e.pool, []string{adminEmail}).LoadPrincipal(context.Background(), e.userID(adminEmail), 0)
	if err != nil || !p.IsAdmin || p.Role != "admin" {
		t.Fatalf("admin efektif: %+v %v", p, err)
	}
	if _, err := loader.LoadPrincipal(context.Background(), e.userID(adminEmail), 7); err != authn.ErrInvalidToken {
		t.Fatalf("tv salah harus ErrInvalidToken, dapat %v", err)
	}
}

func TestCleanupUnverified(t *testing.T) {
	e := setup(t, nil)
	ctx := context.Background()
	now := e.clock.Now()
	for _, u := range []struct {
		email    string
		age      time.Duration
		verified bool
	}{
		{"lama@example.com", 8 * 24 * time.Hour, false},
		{"baru@example.com", 6 * 24 * time.Hour, false},
		{"aktif@example.com", 30 * 24 * time.Hour, true},
	} {
		var verifiedAt any
		if u.verified {
			verifiedAt = now
		}
		if _, err := e.pool.Exec(ctx, `INSERT INTO users (email, full_name, password_hash, created_at, email_verified_at)
			VALUES ($1, 'Uji', 'x', $2, $3)`, u.email, now.Add(-u.age), verifiedAt); err != nil {
			t.Fatal(err)
		}
	}
	n, err := auth.Cleanup(ctx, e.db, now)
	if err != nil || n != 1 {
		t.Fatalf("Cleanup = %d %v", n, err)
	}
	if e.count(`SELECT count(*) FROM users WHERE email = 'lama@example.com'`) != 0 || e.count(`SELECT count(*) FROM users`) != 2 {
		t.Fatal("hanya akun belum terverifikasi > 7 hari yang dihapus")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.unverified_purged'`) != 1 {
		t.Fatal("audit purge tidak ada")
	}
}
