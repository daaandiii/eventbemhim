package authn

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

var (
	keyA = "a:" + strings.Repeat("11", 32)
	keyB = "b:" + strings.Repeat("22", 32)
)

func issuer(t *testing.T, spec string, now func() time.Time) *Issuer {
	t.Helper()
	i, err := NewIssuer(spec, "https://ebh.test", "https://ebh.test", now)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func TestJWTRoundTripAndKid(t *testing.T) {
	iss := issuer(t, keyA+","+keyB, nil)
	uid := uuid.NewV7()
	tok, exp, err := iss.Sign(uid, 3)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(exp); d < 14*time.Minute || d > 15*time.Minute {
		t.Fatalf("exp tidak 15 menit: %v", d)
	}
	parsed, _, _ := jwt.NewParser().ParseUnverified(tok, &Claims{})
	if parsed.Header["kid"] != "a" {
		t.Fatalf("kid = %v", parsed.Header["kid"])
	}
	got, tv, err := iss.Parse(tok)
	if err != nil || got != uid || tv != 3 {
		t.Fatalf("parse: %v %v %v", got, tv, err)
	}
	// Rotasi: issuer baru menandatangani dengan b tapi tetap menerima a.
	rotated := issuer(t, keyB+","+keyA, nil)
	if _, _, err := rotated.Parse(tok); err != nil {
		t.Fatalf("token kid lama harus tetap diterima: %v", err)
	}
	// kid tidak dikenal ditolak.
	onlyB := issuer(t, keyB, nil)
	if _, _, err := onlyB.Parse(tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("kid tidak dikenal harus ditolak")
	}
}

func TestJWTRejects(t *testing.T) {
	now := time.Now()
	iss := issuer(t, keyA, func() time.Time { return now })
	uid := uuid.NewV7()
	key := bytes.Repeat([]byte{0x11}, 32)
	sign := func(m jwt.SigningMethod, c Claims, k any) string {
		tk := jwt.NewWithClaims(m, c)
		tk.Header["kid"] = "a"
		s, err := tk.SignedString(k)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	base := func() Claims {
		return Claims{TV: 1, RegisteredClaims: jwt.RegisteredClaims{
			Subject: uid.String(), Issuer: "https://ebh.test", Audience: jwt.ClaimStrings{"https://ebh.test"},
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		}}
	}
	cases := map[string]string{}
	c := base()
	c.Issuer = "https://evil.test"
	cases["issuer"] = sign(jwt.SigningMethodHS256, c, key)
	c = base()
	c.Audience = jwt.ClaimStrings{"other"}
	cases["audience"] = sign(jwt.SigningMethodHS256, c, key)
	c = base()
	c.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Minute))
	cases["expired"] = sign(jwt.SigningMethodHS256, c, key)
	c = base()
	c.ExpiresAt = nil
	cases["no-exp"] = sign(jwt.SigningMethodHS256, c, key)
	cases["hs512"] = sign(jwt.SigningMethodHS512, base(), key)
	cases["none"] = sign(jwt.SigningMethodNone, base(), jwt.UnsafeAllowNoneSignatureType)
	cases["wrong-key"] = sign(jwt.SigningMethodHS256, base(), bytes.Repeat([]byte{0x33}, 32))
	c = base()
	c.Subject = "bukan-uuid"
	cases["bad-sub"] = sign(jwt.SigningMethodHS256, c, key)
	for name, tok := range cases {
		if _, _, err := iss.Parse(tok); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: harus ditolak, err=%v", name, err)
		}
	}
	// Leeway 30 dtk: kedaluwarsa 10 dtk lalu masih diterima.
	c = base()
	c.ExpiresAt = jwt.NewNumericDate(now.Add(-10 * time.Second))
	if _, _, err := iss.Parse(sign(jwt.SigningMethodHS256, c, key)); err != nil {
		t.Errorf("leeway: %v", err)
	}
}

func TestSigningKeysValidation(t *testing.T) {
	for _, spec := range []string{"", "a:abcd", "a:" + strings.Repeat("11", 32) + ",a:" + strings.Repeat("22", 32)} {
		if _, err := NewIssuer(spec, "i", "a", nil); err == nil {
			t.Errorf("spec %q harus ditolak", spec)
		}
	}
}

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("rahasia-panjang-123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=1,p=2$") {
		t.Fatalf("format PHC: %s", h)
	}
	ok, err := VerifyPassword("rahasia-panjang-123", h)
	if err != nil || !ok {
		t.Fatalf("verify benar: %v %v", ok, err)
	}
	ok, err = VerifyPassword("salah", h)
	if err != nil || ok {
		t.Fatalf("verify salah: %v %v", ok, err)
	}
	h2, _ := HashPassword("rahasia-panjang-123")
	if h == h2 {
		t.Fatal("salt harus acak")
	}
	if _, err := VerifyPassword("x", "$bcrypt$xx"); !errors.Is(err, ErrBadHash) {
		t.Fatal("hash asing harus ErrBadHash")
	}
	DummyVerify("apa saja")
}

func TestOTP(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		c, err := NewCode()
		if err != nil || len(c) != 6 || strings.Trim(c, "0123456789") != "" {
			t.Fatalf("kode tidak valid: %q %v", c, err)
		}
		seen[c] = true
	}
	if len(seen) < 40 {
		t.Fatal("kode tidak acak")
	}
	key := bytes.Repeat([]byte{7}, 32)
	u := uuid.NewV7()
	mac := CodeMAC(key, u, "verify_email", "123456")
	if !CheckCode(key, u, "verify_email", "123456", mac) {
		t.Fatal("kode benar ditolak")
	}
	if CheckCode(key, u, "reset_password", "123456", mac) || CheckCode(key, uuid.NewV7(), "verify_email", "123456", mac) ||
		CheckCode(key, u, "verify_email", "123457", mac) || CheckCode(bytes.Repeat([]byte{8}, 32), u, "verify_email", "123456", mac) {
		t.Fatal("MAC harus terikat user, purpose, kode, dan kunci")
	}
}

func TestSealOpen(t *testing.T) {
	master := bytes.Repeat([]byte{5}, 32)
	id := uuid.NewV7()
	sealed, err := SealCode(master, id, "654321")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("654321")) {
		t.Fatal("plaintext bocor")
	}
	got, err := OpenCode(master, id, sealed)
	if err != nil || got != "654321" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := OpenCode(master, uuid.NewV7(), sealed); !errors.Is(err, ErrOpen) {
		t.Fatal("AAD lain harus gagal")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := OpenCode(master, id, sealed); !errors.Is(err, ErrOpen) {
		t.Fatal("ciphertext rusak harus gagal")
	}
	s, err := NewSealer(master)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Seal("ebh_oauth", map[string]string{"state": "abc"})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := s.Open("ebh_oauth", v, &out); err != nil || out["state"] != "abc" {
		t.Fatalf("sealer: %v %v", out, err)
	}
	if err := s.Open("cookie_lain", v, &out); err == nil {
		t.Fatal("nama cookie lain harus gagal")
	}
	if _, err := NewSealer([]byte("pendek")); err == nil {
		t.Fatal("kunci pendek harus ditolak")
	}
}

func TestRefreshToken(t *testing.T) {
	tok, h, err := NewRefreshToken()
	if err != nil || len(tok) < 43 || !bytes.Equal(h, HashRefreshToken(tok)) {
		t.Fatalf("refresh: %v", err)
	}
	tok2, _, _ := NewRefreshToken()
	if tok == tok2 {
		t.Fatal("token harus acak")
	}
}

func TestCookies(t *testing.T) {
	if (Cookies{Secure: true}).RefreshCookieName() != "__Host-ebh_rt" || (Cookies{}).RefreshCookieName() != "ebh_rt" {
		t.Fatal("nama cookie salah")
	}
	w := httptest.NewRecorder()
	Cookies{Secure: true}.SetRefresh(w, "tok", time.Now().Add(time.Hour))
	ck := w.Result().Cookies()[0]
	if !ck.HttpOnly || !ck.Secure || ck.Path != "/" || ck.SameSite != http.SameSiteLaxMode || ck.Domain != "" {
		t.Fatalf("atribut cookie: %+v", ck)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(ck)
	if (Cookies{Secure: true}).ReadRefresh(r) != "tok" {
		t.Fatal("read cookie")
	}
}

type fakeLoader struct {
	p   *Principal
	err error
}

func (f fakeLoader) LoadPrincipal(_ context.Context, id uuid.UUID, tv int) (*Principal, error) {
	if f.err != nil {
		return nil, f.err
	}
	if tv != 1 {
		return nil, ErrInvalidToken
	}
	p := *f.p
	p.UserID = id
	return &p, nil
}

func TestAuthenticateMiddleware(t *testing.T) {
	iss := issuer(t, keyA, nil)
	uid := uuid.NewV7()
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, has := PrincipalFrom(r.Context()); has {
			w.Header().Set("X-User", p.UserID.String())
		}
		w.WriteHeader(204)
	})
	h := Authenticate(iss, fakeLoader{p: &Principal{Email: "a@b.c"}})(RequireAuth(ok))
	do := func(auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/", nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := do(""); w.Code != 401 {
		t.Fatalf("tanpa token: %d", w.Code)
	}
	tok, _, _ := iss.Sign(uid, 1)
	if w := do("Bearer " + tok); w.Code != 204 || w.Header().Get("X-User") != uid.String() {
		t.Fatalf("token valid: %d", w.Code)
	}
	stale, _, _ := iss.Sign(uid, 0)
	if w := do("Bearer " + stale); w.Code != 401 {
		t.Fatalf("tv usang: %d", w.Code)
	}
	if w := do("Basic abc"); w.Code != 401 {
		t.Fatalf("skema lain: %d", w.Code)
	}
	admin := RequireAdmin(ok)
	r := httptest.NewRequest("GET", "/", nil).WithContext(WithPrincipal(context.Background(), &Principal{UserID: uid}))
	w := httptest.NewRecorder()
	admin.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("non-admin: %d", w.Code)
	}
}

func TestParseKey(t *testing.T) {
	k, err := ParseKey("AUTH_CODE_KEY", strings.Repeat("ab", 32))
	if err != nil || len(k) != 32 {
		t.Fatalf("hex 64 karakter: %v", err)
	}
	if _, err := ParseKey("AUTH_CODE_KEY", "pendek"); err == nil || strings.Contains(err.Error(), "pendek") {
		t.Fatal("kunci pendek harus ditolak tanpa membocorkan nilai")
	}
}
