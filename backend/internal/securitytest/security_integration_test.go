//go:build integration

package securitytest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/app"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
	"github.com/daaandiii/eventbemhim/backend/internal/webhooks"
)

// Kunci khusus tes sekali pakai (bukan rahasia deploy).
const (
	auditKey      = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	jwtKeys       = "j1:1f1e1d1c1b1a191817161514131211100f0e0d0c0b0a09080706050403020100"
	adminEmail    = "admin.keamanan@example.test"
	webhookSecret = "whsec_tes_keamanan_sekali_pakai_0123456789abcdef" // gitleaks:allow secret dummy khusus tes
)

// suite dipakai bersama semua TestSecurity_* (satu kontainer Postgres per paket).
type suite struct {
	pool     *pgxpool.Pool
	superDSN string // superuser ke DB eventbem (hanya untuk simulasi penyerang DBA)
	db       *db.DB
	keys     *audit.Keyring
	iss      *authn.Issuer
	h        http.Handler
	fake     *tripaytest.Server
}

var s *suite

// mainTB memenuhi testing.TB untuk harness di TestMain (metode yang dipakai testutil.Start
// diimplementasikan; sisanya tidak pernah dipanggil).
type mainTB struct {
	testing.TB
	cleanups []func()
}

func (m *mainTB) Helper()                        {}
func (m *mainTB) Cleanup(f func())               { m.cleanups = append(m.cleanups, f) }
func (m *mainTB) Fatalf(format string, a ...any) { panic(fmt.Sprintf(format, a...)) }
func (m *mainTB) Fatal(a ...any)                 { panic(fmt.Sprint(a...)) }
func (m *mainTB) Logf(format string, a ...any)   { fmt.Fprintf(os.Stderr, format+"\n", a...) }
func (m *mainTB) Errorf(format string, a ...any) { panic(fmt.Sprintf(format, a...)) }
func (m *mainTB) Name() string                   { return "securitytest" }
func (m *mainTB) Skipf(format string, a ...any)  { panic(fmt.Sprintf(format, a...)) }
func (m *mainTB) Setenv(key, value string)       { _ = os.Setenv(key, value) }
func (m *mainTB) TempDir() string                { d, _ := os.MkdirTemp("", "securitytest"); return d }
func (m *mainTB) Context() context.Context       { return context.Background() }
func (m *mainTB) Failed() bool                   { return false }
func (m *mainTB) Log(a ...any)                   { fmt.Fprintln(os.Stderr, a...) }
func (m *mainTB) Error(a ...any)                 { panic(fmt.Sprint(a...)) }

func TestMain(m *testing.M) {
	tb := &mainTB{}
	code := 1
	func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintln(os.Stderr, "securitytest: setup gagal:", r)
				code = 1
			}
		}()
		s = setupSuite(tb)
		code = m.Run()
	}()
	for i := len(tb.cleanups) - 1; i >= 0; i-- {
		tb.cleanups[i]()
	}
	os.Exit(code)
}

func setupSuite(tb *mainTB) *suite {
	pg := testutil.Start(tb)
	fake := tripaytest.New()
	tb.Cleanup(fake.Close)
	// Register tiap paket membaca konfigurasi dari env (seperti cmd/api).
	for k, v := range map[string]string{
		"TRIPAY_BASE_URL":            fake.URL,
		"TRIPAY_MERCHANT_CODE":       tripaytest.MerchantCode,
		"TRIPAY_API_KEY":             tripaytest.APIKey,
		"TRIPAY_PRIVATE_KEY":         tripaytest.PrivateKey,
		"PAYMENT_CHANNELS_ALLOWLIST": "QRIS,BRIVA",
		"ABSENSI_WEBHOOK_SECRET":     webhookSecret,
		"AUTH_CODE_KEY":              "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		"OAUTH_COOKIE_KEY":           "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
	} {
		_ = os.Setenv(k, v)
	}
	for _, k := range []string{"ABSENSI_WEBHOOK_SECRET_PREVIOUS", "TRIPAY_CALLBACK_IP_ALLOWLIST", "TRIPAY_CALLBACK_VERIFY",
		"ABSENSI_BASE_URL", "ABSENSI_API_KEY"} {
		_ = os.Unsetenv(k)
	}
	kr, err := audit.ParseKeys(auditKey)
	if err != nil {
		tb.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := db.New(pg.App, audit.NewChain(kr, log), log)
	base, _ := platform.ParseBaseURL("http://localhost:3017")
	iss, err := authn.NewIssuer(jwtKeys, base.String(), base.String(), nil)
	if err != nil {
		tb.Fatal(err)
	}
	dp := deps.Deps{Cfg: platform.Config{PublicBaseURL: base, AdminEmails: []string{adminEmail}}, Log: log, DB: d,
		JWT: iss, Clock: deps.SystemClock{}, HTTP: &http.Client{Timeout: 10 * time.Second}}
	loader, membership := auth.Hooks(dp)
	r := chi.NewRouter()
	r.Use(authn.Authenticate(iss, loader))
	reg := httpx.NewRegistrar(r, authn.Guards(membership))
	app.Routes(reg, dp)
	if err := reg.CheckPolicies(); err != nil {
		tb.Fatal(err)
	}
	return &suite{pool: pg.App, superDSN: strings.Replace(pg.SuperDSN, "/postgres?", "/eventbem?", 1), db: d,
		keys: kr, iss: iss, h: r, fake: fake}
}

// ---------- helper ----------

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func randCode(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = crockford[int(b[i])%len(crockford)]
	}
	return string(b)
}

func tag() string { return strings.ReplaceAll(uuid.NewV7().String(), "-", "")[20:] }

func one(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var v string
	if err := s.pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("seed %q: %v", sql, err)
	}
	return v
}

func count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

type actor struct {
	id  string
	tok string
}

func newUser(t *testing.T, email string) actor {
	t.Helper()
	if email == "" {
		email = "u-" + tag() + "@example.test"
	}
	id := one(t, `INSERT INTO users (email, full_name, email_verified_at) VALUES ($1, 'Pengguna Uji', now()) RETURNING id::text`, email)
	tok, _, err := s.iss.Sign(uuid.MustParse(id), 0)
	if err != nil {
		t.Fatal(err)
	}
	return actor{id: id, tok: tok}
}

func newOrg(t *testing.T) string {
	t.Helper()
	tg := tag()
	return one(t, `INSERT INTO organizations (slug, name, short_code) VALUES ($1, $2, $3) RETURNING id::text`,
		"org-"+tg, "Org "+tg, "T"+strings.ToUpper(tg[:6]))
}

func addMember(t *testing.T, org, user string) {
	t.Helper()
	if _, err := s.pool.Exec(context.Background(), `INSERT INTO org_members (org_id, user_id, role) VALUES ($1::uuid, $2::uuid, 'ketua')`, org, user); err != nil {
		t.Fatal(err)
	}
}

// newEvent: event published; aktif = sedang berlangsung (jendela gerbang terbuka).
func newEvent(t *testing.T, org string, active bool) string {
	t.Helper()
	starts, ends := "now() + interval '2 days'", "now() + interval '2 days 3 hours'"
	if active {
		starts, ends = "now() - interval '30 minutes'", "now() + interval '3 hours'"
	}
	return one(t, `INSERT INTO events (org_id, slug, title, status, starts_at, ends_at, capacity, price_idr, published_at)
		VALUES ($1::uuid, $2, 'Seminar Keamanan', 'published', `+starts+`, `+ends+`, 50, 25000, now()) RETURNING id::text`,
		org, "seminar-"+tag())
}

func newReg(t *testing.T, org, event, user, status string) string {
	t.Helper()
	return one(t, `INSERT INTO registrations (event_id, org_id, user_id, status, hold_until, amount_idr)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, now() + interval '15 minutes', 25000) RETURNING id::text`, event, org, user, status)
}

func newTicket(t *testing.T, org, event, user, reg string) string {
	t.Helper()
	return one(t, `INSERT INTO tickets (registration_id, event_id, org_id, user_id, code, short_code)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6) RETURNING id::text`, reg, event, org, user, randCode(32), randCode(8))
}

func newCert(t *testing.T, org, event, user, reg string) string {
	t.Helper()
	return one(t, `INSERT INTO certificates (registration_id, event_id, org_id, user_id, serial, verify_code, recipient_name)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, 'Pengguna Uji') RETURNING id::text`,
		reg, event, org, user, "SEC-2026-"+randCode(6), randCode(26))
}

func do(t *testing.T, method, path, tok string, body any, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	return rec
}

func want(t *testing.T, rec *httptest.ResponseRecorder, code int, what string) {
	t.Helper()
	if rec.Code != code {
		t.Errorf("%s: status %d, mau %d; body=%.300s", what, rec.Code, code, rec.Body.String())
	}
}

// ---------- API1 BOLA/IDOR lintas user ----------

func TestSecurity_BOLA_IDORLintasUser(t *testing.T) {
	org := newOrg(t)
	ev := newEvent(t, org, false)
	alice, bob := newUser(t, ""), newUser(t, "")
	regB := newReg(t, org, ev, bob.id, "confirmed")
	ticketB := newTicket(t, org, ev, bob.id, regB)
	certB := newCert(t, org, ev, bob.id, regB)

	// Pembayaran milik Bob dibuat lewat API (fake Tripay) pada pendaftaran pending kedua.
	ev2 := newEvent(t, org, false)
	regB2 := newReg(t, org, ev2, bob.id, "pending_payment")
	rec := do(t, "POST", "/api/v1/registrations/"+regB2+"/payments", bob.tok, map[string]string{"method": "BRIVA"},
		"Idempotency-Key", uuid.NewV7().String())
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK && rec.Code != http.StatusAccepted {
		t.Fatalf("buat pembayaran Bob: %d %s", rec.Code, rec.Body.String())
	}
	var pay payment.View
	_ = json.Unmarshal(rec.Body.Bytes(), &pay)
	if pay.ID == "" {
		t.Fatalf("id pembayaran kosong: %s", rec.Body.String())
	}

	cases := []struct {
		method, path string
		body         any
		hdr          []string
	}{
		{"GET", "/api/v1/me/registrations/" + regB, nil, nil},
		{"PATCH", "/api/v1/me/registrations/" + regB, map[string]string{"certificate_name": "Nama Penyerang"}, nil},
		{"POST", "/api/v1/registrations/" + regB + "/cancel", map[string]string{}, nil},
		{"GET", "/api/v1/tickets/" + ticketB + "/qr", nil, nil},
		{"GET", "/api/v1/certificates/" + certB + "/pdf", nil, nil},
		{"GET", "/api/v1/payments/" + pay.ID, nil, nil},
		{"POST", "/api/v1/payments/" + pay.ID + "/check", nil, nil},
		{"POST", "/api/v1/registrations/" + regB2 + "/payments", map[string]string{"method": "BRIVA"}, []string{"Idempotency-Key", uuid.NewV7().String()}},
	}
	for _, c := range cases {
		want(t, do(t, c.method, c.path, "", c.body, c.hdr...), http.StatusUnauthorized, "anonim "+c.method+" "+c.path)
		want(t, do(t, c.method, c.path, alice.tok, c.body, c.hdr...), http.StatusNotFound, "Alice ke objek Bob "+c.method+" "+c.path)
	}
	// Tidak ada efek samping pada objek Bob.
	if st := one(t, `SELECT status || '|' || coalesce(certificate_name, '') FROM registrations WHERE id = $1::uuid`, regB); st != "confirmed|" {
		t.Errorf("pendaftaran Bob berubah: %s", st)
	}
	// Daftar milik Alice tidak memuat objek Bob.
	for _, p := range []string{"/api/v1/me/registrations", "/api/v1/me/tickets", "/api/v1/me/certificates"} {
		rec := do(t, "GET", p, alice.tok, nil)
		want(t, rec, http.StatusOK, "daftar milik Alice "+p)
		for _, id := range []string{regB, regB2, ticketB, certB} {
			if strings.Contains(rec.Body.String(), id) {
				t.Errorf("%s bocor objek Bob %s", p, id)
			}
		}
	}
	// Kontrol positif: Bob sendiri boleh.
	want(t, do(t, "GET", "/api/v1/me/registrations/"+regB, bob.tok, nil), http.StatusOK, "Bob ke pendaftarannya")
	want(t, do(t, "GET", "/api/v1/payments/"+pay.ID, bob.tok, nil), http.StatusOK, "Bob ke pembayarannya")
}

// ---------- API1/API5 panel lintas org: 404 ----------

func TestSecurity_PanelLintasOrg404(t *testing.T) {
	orgA, orgB := newOrg(t), newOrg(t)
	panA, panB, peserta := newUser(t, ""), newUser(t, ""), newUser(t, "")
	addMember(t, orgA, panA.id)
	addMember(t, orgB, panB.id)
	evB := newEvent(t, orgB, false)
	regB := newReg(t, orgB, evB, peserta.id, "confirmed")
	certB := newCert(t, orgB, evB, peserta.id, regB)

	want(t, do(t, "GET", "/api/v1/orgs/"+orgA+"/events", panA.tok, nil), http.StatusOK, "kontrol: panitia A ke org A")
	want(t, do(t, "GET", "/api/v1/orgs/"+orgB+"/events/"+evB, panB.tok, nil), http.StatusOK, "kontrol: panitia B ke event B")

	// Org B lewat path org B (bukan anggota) dan objek org B lewat path org A sendiri.
	paths := []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/v1/orgs/" + orgB + "/events", nil},
		{"GET", "/api/v1/orgs/" + orgB + "/events/" + evB, nil},
		{"GET", "/api/v1/orgs/" + orgB + "/dashboard", nil},
		{"GET", "/api/v1/orgs/" + orgB + "/audit", nil},
		{"GET", "/api/v1/orgs/" + orgB + "/ledger", nil},
		{"GET", "/api/v1/orgs/" + orgB + "/ledger/export", nil},
		{"GET", "/api/v1/orgs/" + orgB + "/refunds", nil},
		{"GET", "/api/v1/orgs/" + orgB + "/participants/" + peserta.id + "/360", nil},
		{"GET", "/api/v1/orgs/" + orgA + "/events/" + evB, nil},
		{"PATCH", "/api/v1/orgs/" + orgA + "/events/" + evB, map[string]any{"title": "Diambil alih", "version": 1}},
		{"GET", "/api/v1/orgs/" + orgA + "/events/" + evB + "/participants", nil},
		{"GET", "/api/v1/orgs/" + orgA + "/events/" + evB + "/close", nil},
		{"GET", "/api/v1/orgs/" + orgA + "/events/" + evB + "/gates", nil},
		{"GET", "/api/v1/orgs/" + orgA + "/events/" + evB + "/attendance-summary", nil},
		{"POST", "/api/v1/orgs/" + orgA + "/events/" + evB + "/certificate/preview", map[string]string{}},
		{"GET", "/api/v1/orgs/" + orgA + "/participants/" + peserta.id + "/360", nil},
		{"POST", "/api/v1/orgs/" + orgA + "/certificates/" + certB + "/reissue", map[string]string{"reason_code": "salah_nama"}},
	}
	for _, p := range paths {
		want(t, do(t, p.method, p.path, panA.tok, p.body), http.StatusNotFound, "panitia A: "+p.method+" "+p.path)
		want(t, do(t, p.method, p.path, peserta.tok, p.body), http.StatusNotFound, "peserta: "+p.method+" "+p.path)
	}
	if title := one(t, `SELECT title FROM events WHERE id = $1::uuid`, evB); title != "Seminar Keamanan" {
		t.Errorf("event org B berubah lewat org A: %q", title)
	}
}

// ---------- API5 BFLA: fungsi admin ----------

func TestSecurity_BFLAAdmin(t *testing.T) {
	org := newOrg(t)
	admin, pan, peserta := adminActor(t), newUser(t, ""), newUser(t, "")
	addMember(t, org, pan.id)
	routes := []struct{ method, path string }{
		{"GET", "/api/v1/admin/users"},
		{"GET", "/api/v1/admin/orgs"},
		{"POST", "/api/v1/admin/orgs"},
		{"GET", "/api/v1/admin/orgs/" + org + "/members"},
		{"POST", "/api/v1/admin/orgs/" + org + "/members"},
		{"DELETE", "/api/v1/admin/orgs/" + org + "/members/" + pan.id},
		{"GET", "/api/v1/admin/audit"},
		{"GET", "/api/v1/admin/audit/verify"},
		{"GET", "/api/v1/admin/integrations/flows"},
		{"GET", "/api/v1/admin/queues"},
		{"GET", "/api/v1/admin/queues/ticket.issue/dlq"},
		{"POST", "/api/v1/admin/queues/ticket.issue/requeue"},
		{"GET", "/api/v1/admin/system/health"},
	}
	for _, r := range routes {
		var body any
		if r.method == "POST" {
			body = map[string]string{"email": peserta.id + "@x.test", "slug": "jahat", "name": "Jahat", "short_code": "JHT"}
		}
		want(t, do(t, r.method, r.path, "", body), http.StatusUnauthorized, "anonim "+r.method+" "+r.path)
		want(t, do(t, r.method, r.path, peserta.tok, body), http.StatusForbidden, "peserta "+r.method+" "+r.path)
		want(t, do(t, r.method, r.path, pan.tok, body), http.StatusForbidden, "panitia "+r.method+" "+r.path)
	}
	if n := count(t, `SELECT count(*) FROM org_members WHERE org_id = $1::uuid AND user_id = $2::uuid`, org, pan.id); n != 1 {
		t.Errorf("anggota org terhapus oleh non-admin")
	}
	if n := count(t, `SELECT count(*) FROM organizations WHERE slug = 'jahat'`); n != 0 {
		t.Errorf("org dibuat oleh non-admin")
	}
	want(t, do(t, "GET", "/api/v1/admin/users", admin.tok, nil), http.StatusOK, "kontrol: admin efektif")
}

// ---------- API3 mass assignment (DisallowUnknownFields) ----------

func TestSecurity_MassAssignmentDitolak(t *testing.T) {
	org := newOrg(t)
	other := newOrg(t)
	pan := newUser(t, "")
	addMember(t, org, pan.id)
	want(t, do(t, "PATCH", "/api/v1/me", pan.tok, map[string]any{"full_name": "Nama Baru", "role": "admin", "is_admin": true}),
		http.StatusBadRequest, "PATCH /me dengan role")
	if role := one(t, `SELECT role FROM users WHERE id = $1::uuid`, pan.id); role != "participant" {
		t.Errorf("role berubah lewat mass assignment: %s", role)
	}
	rec := do(t, "POST", "/api/v1/orgs/"+org+"/events", pan.tok, map[string]any{"title": "Event", "org_id": other,
		"starts_at": time.Now().Add(48 * time.Hour).Format(time.RFC3339), "ends_at": time.Now().Add(50 * time.Hour).Format(time.RFC3339)})
	want(t, rec, http.StatusBadRequest, "POST event dengan org_id lain")
	if n := count(t, `SELECT count(*) FROM events WHERE org_id = $1::uuid`, other); n != 0 {
		t.Errorf("event tercipta di org lain")
	}
}

// ---------- Callback Tripay: signature salah 401, replay 1 efek ----------

func TestSecurity_TripayCallbackSignatureDanReplay(t *testing.T) {
	org := newOrg(t)
	ev := newEvent(t, org, false)
	u := newUser(t, "")
	reg := newReg(t, org, ev, u.id, "pending_payment")
	rec := do(t, "POST", "/api/v1/registrations/"+reg+"/payments", u.tok, map[string]string{"method": "BRIVA"},
		"Idempotency-Key", uuid.NewV7().String())
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK && rec.Code != http.StatusAccepted {
		t.Fatalf("buat pembayaran: %d %s", rec.Code, rec.Body.String())
	}
	var v payment.View
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	tx, ok := s.fake.ByMerchantRef(v.MerchantRef)
	if !ok {
		t.Fatalf("transaksi %q tidak ada di fake", v.MerchantRef)
	}
	cb := func(body []byte, sig string) *httptest.ResponseRecorder {
		return do(t, "POST", "/api/v1/payments/callback/tripay", "", body, "X-Callback-Event", "payment_status", "X-Callback-Signature", sig)
	}
	// Signature dari kunci lain, signature kosong, dan body diubah setelah ditandatangani.
	badBody, badSig := tripaytest.BuildCallback(tx, "PAID", 0, "kunci-privat-penyerang")
	want(t, cb(badBody, badSig), http.StatusUnauthorized, "signature kunci lain")
	want(t, cb(badBody, ""), http.StatusUnauthorized, "tanpa signature")
	goodBody, goodSig := tripaytest.BuildCallback(tx, "PAID", 0, tripaytest.PrivateKey)
	tampered := bytes.Replace(goodBody, []byte(`"status":"PAID"`), []byte(`"status":"PAID" `), 1)
	tampered = bytes.Replace(tampered, []byte(`"total_amount":`), []byte(`"total_amount":1`), 1)
	want(t, cb(tampered, goodSig), http.StatusUnauthorized, "body diubah")
	if st := one(t, `SELECT status FROM registrations WHERE id = $1::uuid`, reg); st != "pending_payment" {
		t.Fatalf("callback ditolak tetapi status berubah: %s", st)
	}
	if n := count(t, `SELECT count(*) FROM audit_log WHERE action = 'payment.paid' AND entity_id = $1`, v.ID); n != 0 {
		t.Fatalf("callback ditolak tetapi payment.paid diaudit")
	}
	// Tiap penolakan tetap tercatat di payment_callbacks, tetapi audit berantai disampel
	// (maks 1 per menit) agar banjir callback palsu tidak membebani rantai audit.
	if n := count(t, `SELECT count(*) FROM payment_callbacks WHERE signature_valid = false AND outcome = 'rejected'`); n != 3 {
		t.Errorf("payment_callbacks ditolak: %d, mau 3", n)
	}
	if n := count(t, `SELECT count(*) FROM audit_log WHERE action = 'payment.callback_rejected'`); n != 1 {
		t.Errorf("audit payment.callback_rejected: %d, mau 1 (disampel)", n)
	}
	// Callback sah dikirim 3x: tepat satu efek.
	for i := range 3 {
		rec := cb(goodBody, goodSig)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"success":true`) {
			t.Fatalf("callback sah #%d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	if st := one(t, `SELECT status FROM registrations WHERE id = $1::uuid`, reg); st != "confirmed" {
		t.Errorf("status pendaftaran: %s", st)
	}
	if st := one(t, `SELECT status FROM payments WHERE id = $1::uuid`, v.ID); st != payment.StatusPaid {
		t.Errorf("status pembayaran: %s", st)
	}
	for name, q := range map[string]string{
		"ledger ticket_income": `SELECT count(*) FROM ledger_entries WHERE source_id = $1 AND kind = 'ticket_income'`,
		"audit payment.paid":   `SELECT count(*) FROM audit_log WHERE action = 'payment.paid' AND entity_id = $1`,
	} {
		if n := count(t, q, v.ID); n != 1 {
			t.Errorf("%s: %d, mau 1", name, n)
		}
	}
	if n := count(t, `SELECT count(*) FROM outbox WHERE event_type = 'ticket.requested' AND aggregate_id = $1`, reg); n != 1 {
		t.Errorf("outbox ticket.requested: %d, mau 1", n)
	}
}

// ---------- Webhook absensi: signature, timestamp, replay ----------

func TestSecurity_WebhookAbsensiSignatureTimestampReplay(t *testing.T) {
	org := newOrg(t)
	ev := newEvent(t, org, true)
	u := newUser(t, "")
	reg := newReg(t, org, ev, u.id, "confirmed")
	ticket := newTicket(t, org, ev, u.id, reg)
	now := time.Now().UTC()
	scanID := "scan-" + tag()
	body, _ := json.Marshal(map[string]any{"type": webhooks.EventScanAccepted, "timestamp": now.Format(time.RFC3339),
		"data": map[string]any{"ticket_ref": ticket, "scan_id": scanID, "client_scan_id": uuid.NewV7().String(), "event_ref": ev,
			"scanned_at": now.Format(time.RFC3339), "received_at": now.Format(time.RFC3339), "device_label": "Gerbang 1",
			"entry_method": "camera", "result": "VALID"}})
	send := func(id string, ts int64, sig string) *httptest.ResponseRecorder {
		h := []string{webhooks.HeaderID, id, webhooks.HeaderTimestamp, strconv.FormatInt(ts, 10)}
		if sig != "" {
			h = append(h, webhooks.HeaderSignature, sig)
		}
		return do(t, "POST", "/api/v1/webhooks/absensi", "", body, h...)
	}
	secret := []byte(webhookSecret)
	id1 := "msg_" + tag()
	ts := now.Unix()
	want(t, send(id1, ts, webhooks.Sign([]byte("whsec_rahasia_penyerang_salah_0123456789"), id1, ts, body)), http.StatusUnauthorized, "secret salah")
	want(t, send(id1, ts, ""), http.StatusUnauthorized, "tanpa signature")
	old := now.Add(-10 * time.Minute).Unix()
	want(t, send(id1, old, webhooks.Sign(secret, id1, old, body)), http.StatusUnauthorized, "timestamp lama (replay di luar toleransi)")
	future := now.Add(10 * time.Minute).Unix()
	want(t, send(id1, future, webhooks.Sign(secret, id1, future, body)), http.StatusUnauthorized, "timestamp masa depan")
	want(t, send(id1, ts, webhooks.Sign(secret, "msg_lain", ts, body)), http.StatusUnauthorized, "signature untuk webhook-id lain")
	if n := count(t, `SELECT count(*) FROM inbound_webhooks WHERE webhook_id = $1`, id1); n != 0 {
		t.Fatalf("webhook ditolak tetapi tercatat di inbound_webhooks")
	}
	if n := count(t, `SELECT count(*) FROM attendances WHERE ticket_id = $1::uuid`, ticket); n != 0 {
		t.Fatalf("webhook ditolak tetapi kehadiran tercatat")
	}
	if n := count(t, `SELECT count(*) FROM audit_log WHERE action = 'webhook.signature_invalid' AND entity_id = $1`, id1); n < 4 {
		t.Errorf("penolakan signature harus diaudit: %d", n)
	}
	// Sah: tercatat sekali; replay webhook-id sama dan scan sama lewat id lain tidak menambah efek.
	rec := send(id1, ts, webhooks.Sign(secret, id1, ts, body))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"recorded"`) {
		t.Fatalf("webhook sah: %d %s", rec.Code, rec.Body.String())
	}
	rec = send(id1, ts, webhooks.Sign(secret, id1, ts, body))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"duplicate"`) {
		t.Fatalf("replay webhook-id sama: %d %s", rec.Code, rec.Body.String())
	}
	id2 := "msg_" + tag()
	rec = send(id2, ts, webhooks.Sign(secret, id2, ts, body))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"duplicate"`) {
		t.Fatalf("scan sama lewat webhook-id lain: %d %s", rec.Code, rec.Body.String())
	}
	if n := count(t, `SELECT count(*) FROM attendances WHERE ticket_id = $1::uuid`, ticket); n != 1 {
		t.Errorf("kehadiran: %d, mau 1", n)
	}
	if n := count(t, `SELECT count(*) FROM audit_log WHERE action = 'attendance.recorded' AND event_id = $1::uuid`, ev); n != 1 {
		t.Errorf("audit attendance.recorded: %d, mau 1", n)
	}
}

// ---------- Least privilege: role app tidak bisa mengubah audit_log/ledger_entries ----------

func TestSecurity_RoleApp42501AuditDanLedger(t *testing.T) {
	ctx := context.Background()
	if err := s.db.WriteAuditStandalone(ctx, audit.Entry{ActorType: "system", ActorID: "securitytest", SourceSystem: "core",
		Action: "securitytest.seed", EntityType: "test", EntityID: tag()}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"audit_log", "ledger_entries"} {
		for _, stmt := range []string{
			"UPDATE " + table + " SET created_at = created_at",
			"DELETE FROM " + table,
			"TRUNCATE " + table,
		} {
			if table == "audit_log" {
				stmt = strings.Replace(stmt, "created_at = created_at", "action = action", 1)
			}
			_, err := s.pool.Exec(ctx, stmt)
			if code := testutil.PgCode(err); code != testutil.CodeInsufficientPrivilege {
				t.Errorf("%s sebagai role app: SQLSTATE %q (err=%v), mau 42501", stmt, code, err)
			}
		}
	}
	var super bool
	if err := s.pool.QueryRow(ctx, `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&super); err != nil || super {
		t.Errorf("role app tidak boleh superuser (super=%v err=%v)", super, err)
	}
}

// ---------- Rantai audit: perubahan oleh superuser terdeteksi ----------

func TestSecurity_RantaiAuditRusakTerdeteksi(t *testing.T) {
	ctx := context.Background()
	for i := range 3 {
		if err := s.db.WriteAuditStandalone(ctx, audit.Entry{ActorType: "system", ActorID: "securitytest", SourceSystem: "core",
			Action: "securitytest.chain", EntityType: "test", EntityID: strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := audit.Verify(ctx, s.pool, s.keys)
	if err != nil || res.FirstBrokenSeq != 0 {
		t.Fatalf("rantai awal harus utuh: %+v %v", res, err)
	}
	var target int64
	var origAction string
	if err := s.pool.QueryRow(ctx, `SELECT seq, action FROM audit_log WHERE action = 'securitytest.chain' ORDER BY seq LIMIT 1 OFFSET 1`).
		Scan(&target, &origAction); err != nil {
		t.Fatal(err)
	}
	// Penyerang dengan akses superuser mematikan trigger lalu mengubah satu baris.
	su, err := pgx.Connect(ctx, s.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer su.Close(ctx)
	tamper := func(action string) {
		t.Helper()
		if _, err := su.Exec(ctx, `SET session_replication_role = replica`); err != nil {
			t.Fatal(err)
		}
		if _, err := su.Exec(ctx, `UPDATE audit_log SET action = $2 WHERE seq = $1`, target, action); err != nil {
			t.Fatal(err)
		}
		if _, err := su.Exec(ctx, `SET session_replication_role = origin`); err != nil {
			t.Fatal(err)
		}
	}
	tamper("securitytest.dirusak")
	defer tamper(origAction) // pulihkan agar tes lain melihat rantai utuh

	res, err = audit.Verify(ctx, s.pool, s.keys)
	if err != nil {
		t.Fatal(err)
	}
	if res.FirstBrokenSeq != target || res.ValidUntilSeq != target-1 || res.Valid() {
		t.Fatalf("perubahan tidak terdeteksi: %+v (target %d)", res, target)
	}
	adm, _, err := s.iss.Sign(uuid.MustParse(one(t, `SELECT id::text FROM users WHERE email = $1`, adminEmailOrCreate(t))), 0)
	if err != nil {
		t.Fatal(err)
	}
	rec := do(t, "GET", "/api/v1/admin/audit/verify", adm, nil)
	want(t, rec, http.StatusOK, "admin audit verify")
	var body struct {
		Valid          bool   `json:"valid"`
		FirstBrokenSeq *int64 `json:"first_broken_seq"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Valid || body.FirstBrokenSeq == nil || *body.FirstBrokenSeq != target {
		t.Errorf("/admin/audit/verify tidak melaporkan baris rusak: %s", rec.Body.String())
	}
}

// adminEmailOrCreate memastikan akun admin efektif ada (TestSecurity_BFLAAdmin mungkin belum jalan).
func adminEmailOrCreate(t *testing.T) string {
	t.Helper()
	if count(t, `SELECT count(*) FROM users WHERE email = $1`, adminEmail) == 0 {
		newUser(t, adminEmail)
	}
	return adminEmail
}
