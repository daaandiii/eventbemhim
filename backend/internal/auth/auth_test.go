package auth

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

func TestNormalizeEmail(t *testing.T) {
	cases := map[string]bool{
		"Budi@Example.com":                 true,
		"  budi@example.com ":              true,
		"budi@localhost":                   false,
		"Budi <budi@example.com>":          false,
		"":                                 false,
		"bukan-email":                      false,
		strings.Repeat("a", 250) + "@x.id": false,
	}
	for in, want := range cases {
		got, ok := NormalizeEmail(in)
		if ok != want {
			t.Errorf("NormalizeEmail(%q) ok=%v, mau %v", in, ok, want)
		}
		if ok && got != strings.ToLower(strings.TrimSpace(in)) {
			t.Errorf("NormalizeEmail(%q)=%q", in, got)
		}
	}
}

func TestValidators(t *testing.T) {
	if ValidPassword("pendek") || !ValidPassword("cukup-panjang-123") || ValidPassword(strings.Repeat("x", 129)) {
		t.Fatal("ValidPassword salah")
	}
	if !ValidCode("012345") || ValidCode("12345") || ValidCode("12345a") || ValidCode("1234567") {
		t.Fatal("ValidCode salah")
	}
	if n, ok := CleanName("  Budi   Santoso "); !ok || n != "Budi Santoso" {
		t.Fatalf("CleanName = %q %v", n, ok)
	}
	if _, ok := CleanName("B"); ok {
		t.Fatal("nama 1 huruf harus ditolak")
	}
	if _, ok := CleanName("Budi\x00"); ok {
		t.Fatal("karakter kontrol harus ditolak")
	}
	if _, ok := CleanNPM(strings.Repeat("1", 21)); ok {
		t.Fatal("NPM > 20 harus ditolak")
	}
}

func TestSafeReturnTo(t *testing.T) {
	ok := []string{"", "/app", "/app/tiket", "/panel/bem/events?x=1", "/events#a", "/events/seminar-ai"}
	bad := []string{"//evil.com", "/app//evil", "https://evil.com", "/app\\evil", "/apple", "/admin", "app",
		"/app\x0d\x0aSet-Cookie:x", "/app/" + strings.Repeat("a", 600), "/eventsx", "/panelx/a"}
	for _, in := range ok {
		if _, valid := SafeReturnTo(in); !valid {
			t.Errorf("SafeReturnTo(%q) harus diterima", in)
		}
	}
	for _, in := range bad {
		if _, valid := SafeReturnTo(in); valid {
			t.Errorf("SafeReturnTo(%q) harus ditolak", in)
		}
	}
	if got, _ := SafeReturnTo(""); got != DefaultReturnTo {
		t.Fatalf("default = %q", got)
	}
}

func TestIsAdminEmail(t *testing.T) {
	admins := []string{"admin@example.com", " Ketua@Example.com "}
	if !IsAdminEmail(admins, "ADMIN@example.com", true) {
		t.Fatal("admin terverifikasi harus admin")
	}
	if IsAdminEmail(admins, "admin@example.com", false) {
		t.Fatal("admin belum terverifikasi bukan admin efektif")
	}
	if !IsAdminEmail(admins, "ketua@example.com", true) {
		t.Fatal("pencocokan tanpa beda huruf/spasi")
	}
	if IsAdminEmail(nil, "admin@example.com", true) || IsAdminEmail(admins, "lain@example.com", true) {
		t.Fatal("email di luar ADMIN_EMAILS bukan admin")
	}
}

func TestGoogleAuthoritative(t *testing.T) {
	cases := []struct {
		email    string
		verified bool
		hd       string
		want     bool
	}{
		{"a@gmail.com", true, "", true},
		{"a@gmail.com", false, "", false},
		{"a@unipi.ac.id", true, "unipi.ac.id", true},
		{"a@unipi.ac.id", true, "", false},
		{"a@unipi.ac.id", false, "unipi.ac.id", false},
		{"a@yahoo.com", true, "", false},
		{"a@evil.com", true, "unipi.ac.id", false},
	}
	for _, c := range cases {
		if got := GoogleAuthoritative(c.email, c.verified, c.hd); got != c.want {
			t.Errorf("GoogleAuthoritative(%q,%v,%q)=%v, mau %v", c.email, c.verified, c.hd, got, c.want)
		}
	}
}

func TestDecideLink(t *testing.T) {
	owner := uuid.NewV7()
	other := uuid.NewV7()
	user := func(verified, pw, google, erased bool) *LinkUser {
		return &LinkUser{ID: owner, Verified: verified, HasPassword: pw, HasGoogle: google, Erased: erased}
	}
	cases := []struct {
		name string
		in   LinkInput
		want LinkAction
	}{
		{"email belum terverifikasi ditolak", LinkInput{EmailVerified: false, SubLinked: true}, ActRejectEmailUnverified},
		{"sub tertaut -> login", LinkInput{EmailVerified: true, SubLinked: true, Existing: user(true, true, true, false)}, ActLogin},
		{"email baru -> buat", LinkInput{EmailVerified: true}, ActCreate},
		{"email baru non-otoritatif tetap dibuat", LinkInput{EmailVerified: true, Authoritative: false}, ActCreate},
		{"akun dihapus", LinkInput{EmailVerified: true, Authoritative: true, Existing: user(true, true, false, true)}, ActRejectErased},
		{"sudah tertaut Google lain", LinkInput{EmailVerified: true, Authoritative: true, Existing: user(true, false, true, false)}, ActRejectOtherGoogle},
		{"belum terverifikasi + otoritatif -> ambil alih", LinkInput{EmailVerified: true, Authoritative: true, Existing: user(false, true, false, false)}, ActTakeover},
		{"belum terverifikasi + non-otoritatif", LinkInput{EmailVerified: true, Existing: user(false, true, false, false)}, ActRejectNotAuthoritative},
		{"berpassword tanpa sesi", LinkInput{EmailVerified: true, Authoritative: true, Existing: user(true, true, false, false)}, ActRejectNeedPassword},
		{"berpassword, sesi milik orang lain", LinkInput{EmailVerified: true, Authoritative: true, Existing: user(true, true, false, false), SessionUser: &other}, ActRejectNeedPassword},
		{"berpassword, sudah login password -> tautkan", LinkInput{EmailVerified: true, Existing: user(true, true, false, false), SessionUser: &owner}, ActLink},
		{"tanpa password + otoritatif -> tautkan", LinkInput{EmailVerified: true, Authoritative: true, Existing: user(true, false, false, false)}, ActLink},
		{"tanpa password + non-otoritatif", LinkInput{EmailVerified: true, Existing: user(true, false, false, false)}, ActRejectNotAuthoritative},
	}
	for _, c := range cases {
		if got := DecideLink(c.in); got != c.want {
			t.Errorf("%s: DecideLink=%v, mau %v", c.name, got, c.want)
		}
		if c.want >= ActRejectEmailUnverified && rejectCode(c.want) == "google_failed" {
			t.Errorf("%s: kode tolak tidak spesifik", c.name)
		}
	}
}

func TestFoldConsents(t *testing.T) {
	t0 := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	rows := []ConsentRow{
		{Purpose: PurposePrivacyNotice, Granted: true, Version: "v1", At: t0},
		{Purpose: PurposePromotion, Granted: true, Version: "v1", At: t0},
		{Purpose: "lainnya", Granted: true, Version: "v1", At: t0},
		{Purpose: PurposePromotion, Granted: false, Version: "v1", At: t0.Add(time.Hour)},
	}
	got := FoldConsents(rows)
	if len(got) != 2 || got[0].Purpose != PurposePrivacyNotice || got[1].Purpose != PurposePromotion {
		t.Fatalf("FoldConsents = %+v", got)
	}
	if got[0].Status != "granted" || got[0].WithdrawnAt != nil {
		t.Fatalf("privacy_notice = %+v", got[0])
	}
	if got[1].Status != "withdrawn" || got[1].WithdrawnAt == nil || !got[1].GrantedAt.Equal(t0) {
		t.Fatalf("promotion = %+v", got[1])
	}
}

func TestOptString(t *testing.T) {
	var a, b, c meUpdate
	for in, dst := range map[string]*meUpdate{`{}`: &a, `{"npm":null}`: &b, `{"npm":"123"}`: &c} {
		if err := json.Unmarshal([]byte(in), dst); err != nil {
			t.Fatal(err)
		}
	}
	if a.NPM.Set || !b.NPM.Set || !b.NPM.Null || !c.NPM.Set || c.NPM.Null || c.NPM.Value != "123" {
		t.Fatalf("optString salah: %+v %+v %+v", a.NPM, b.NPM, c.NPM)
	}
}

// Tanpa DB/JWT (mis. tes router cmd/api), semua rute tetap terdaftar dengan
// policy yang benar dan menjawab 503, bukan panic.
func TestRegisterWithoutDepsFailsClosed(t *testing.T) {
	r := chi.NewRouter()
	reg := httpx.NewRegistrar(r, authn.Guards(nil))
	Register(reg, deps.Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err := reg.CheckPolicies(); err != nil {
		t.Fatal(err)
	}
	for _, rt := range routes() {
		p, ok := reg.PolicyOf(rt.method, httpx.Prefix+rt.pattern)
		if !ok || p != rt.policy {
			t.Fatalf("rute %s %s policy=%v ok=%v", rt.method, rt.pattern, p, ok)
		}
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{}`)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, mau 503", rec.Code)
	}
	// Rute participant tanpa principal tetap 401 (guard lebih dulu).
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /me tanpa token = %d, mau 401", rec.Code)
	}
}

func TestConfigFromEnv(t *testing.T) {
	env := map[string]string{"AUTH_CODE_KEY": strings.Repeat("ab", 32)}
	get := func(k string) string { return env[k] }
	c, err := ConfigFromEnv(configStub(), get)
	if err != nil {
		t.Fatal(err)
	}
	if c.GoogleIssuer != DefaultGoogleIssuer || c.GoogleEnabled() || len(c.AuthCodeKey) != 32 {
		t.Fatalf("config = %+v", c.GoogleIssuer)
	}
	// DEMO_MODE mengikuti platform.Config; bawaan false (akun demo ditolak).
	if c.DemoMode {
		t.Fatal("DemoMode bawaan harus false")
	}
	demoCfg := configStub()
	demoCfg.DemoMode = true
	if c, err := ConfigFromEnv(demoCfg, get); err != nil || !c.DemoMode {
		t.Fatalf("DemoMode dari platform.Config tidak diteruskan: %v", err)
	}
	env["GOOGLE_CLIENT_ID"], env["GOOGLE_CLIENT_SECRET"], env["OAUTH_COOKIE_KEY"] = "cid", "secret", strings.Repeat("cd", 32)
	env["GOOGLE_ISSUER"] = "http://127.0.0.1:9999"
	if c, err = ConfigFromEnv(configStub(), get); err != nil || !c.GoogleEnabled() || c.GoogleIssuer != "http://127.0.0.1:9999" {
		t.Fatalf("google config: %v enabled=%v", err, c.GoogleEnabled())
	}
	env["AUTH_CODE_KEY"] = "pendek"
	if _, err := ConfigFromEnv(configStub(), get); err == nil {
		t.Fatal("AUTH_CODE_KEY pendek harus ditolak")
	}
}

func configStub() platform.Config {
	b, _ := platform.ParseBaseURL("http://localhost:3017")
	return platform.Config{PublicBaseURL: b}
}

// NoticeV1 tidak boleh berubah: consent yang sudah ada merujuk versi 1.0 dengan hash ini.
func TestNoticeV1(t *testing.T) {
	n := NoticeV1
	if n.Version != "1.0" || n.SHA256() != "e52c572b4eacefced9a214938c160caf120b4db6283f6403ef0e303097c04c69" {
		t.Fatalf("NoticeV1 = %s %s", n.Version, n.SHA256())
	}
	wib := n.EffectiveAt.In(time.FixedZone("WIB", 7*3600))
	if wib.Format("2006-01-02 15:04") != "2026-10-17 00:00" || n.EffectiveAt.Location() != time.UTC {
		t.Fatalf("EffectiveAt = %s, mau 17 Oktober 2026 00.00 WIB (disimpan UTC)", n.EffectiveAt)
	}
}

func TestGoogleTarget(t *testing.T) {
	for a, want := range map[LinkAction]string{ActLogin: "linked", ActLink: "email", ActTakeover: "email", ActCreate: "",
		ActRejectErased: "", ActRejectOtherGoogle: "", ActRejectNeedPassword: ""} {
		if got := googleTarget(a, "linked", "email"); got != want {
			t.Errorf("googleTarget(%s) = %q, mau %q", linkActionNames[a], got, want)
		}
	}
}
