//go:build integration

package registration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// Pendaftaran di tempat (walk-in, BL-47, jalur B). Harness sendiri (awalan wk)
// agar tidak bergantung pada helper tes milik jalur lain di paket yang sama.

const wkAuditKey = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

type wkMembership struct{ pool *pgxpool.Pool }

func (m wkMembership) IsMember(ctx context.Context, orgID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM org_members WHERE org_id = $1::uuid AND user_id = $2::uuid)`,
		orgID.String(), userID.String()).Scan(&ok)
	return ok, err
}

type wkEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	db     *db.DB
	keys   *audit.Keyring
	router http.Handler
}

func wkSetup(t *testing.T) *wkEnv {
	t.Helper()
	pg := testutil.Start(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	kr, err := audit.ParseKeys(wkAuditKey)
	if err != nil {
		t.Fatal(err)
	}
	base, _ := platform.ParseBaseURL("http://127.0.0.1:3017")
	dbx := db.New(pg.App, audit.NewChain(kr, log), log)
	d := deps.Deps{Cfg: platform.Config{PublicBaseURL: base}, Log: log, DB: dbx, Clock: deps.SystemClock{}}
	root := chi.NewRouter()
	root.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s := r.Header.Get("X-Test-User"); s != "" {
				p := &authn.Principal{UserID: uuid.MustParse(s), Role: "participant", Verified: true}
				r = r.WithContext(authn.WithPrincipal(r.Context(), p))
			}
			next.ServeHTTP(w, r)
		})
	})
	reg := httpx.NewRegistrar(root, authn.Guards(wkMembership{pg.App}))
	registration.RegisterWalkins(reg, d)
	if err := reg.CheckPolicies(); err != nil {
		t.Fatal(err)
	}
	return &wkEnv{t: t, pool: pg.App, db: dbx, keys: kr, router: root}
}

func (e *wkEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (e *wkEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

func (e *wkEnv) str(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
	return s
}

// user membuat akun; verified false = akun daftar mandiri yang belum diverifikasi.
func (e *wkEnv) user(email, npm string, verified bool) string {
	e.t.Helper()
	var id string
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO users (email, full_name, npm, email_verified_at, created_via)
		VALUES ($1, $2, NULLIF($3, ''), CASE WHEN $4 THEN now() END, 'password') RETURNING id::text`,
		email, "Peserta "+strings.Split(email, "@")[0], npm, verified).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *wkEnv) org(slug, code string, members ...string) string {
	e.t.Helper()
	var id string
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO organizations (slug, name, short_code) VALUES ($1, $2, $3) RETURNING id::text`,
		slug, "Org "+slug, code).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	for _, m := range members {
		e.exec(`INSERT INTO org_members (org_id, user_id, role) VALUES ($1::uuid, $2::uuid, 'ketua')`, id, m)
	}
	return id
}

// event menerbitkan event (jendela daftar online sudah tutup: walk-in tetap boleh).
func (e *wkEnv) event(org string, capacity int, price int64, requiresNPM bool) string {
	e.t.Helper()
	var id string
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, price_idr,
			requires_npm, registration_closes_at, published_at)
		VALUES ($1::uuid, 'Seminar Walk-in', 'published', now() - interval '1 hour', now() + interval '3 hours', $2, $3, $4,
			now() - interval '2 hours', now()) RETURNING id::text`, org, capacity, price, requiresNPM).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *wkEnv) walkin(org, event, actor string, body map[string]any) (int, map[string]any) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orgs/"+org+"/events/"+event+"/walkins", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", actor)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func wkS(m map[string]any, keys ...string) string {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = mm[k]
	}
	s, _ := cur.(string)
	return s
}

func TestWalkinIntegration(t *testing.T) {
	e := wkSetup(t)
	ctx := context.Background()
	// Versi pemberitahuan privasi yang berlaku sekarang (00080 berlaku mulai 17 Oktober WIB).
	e.exec(`INSERT INTO privacy_notices (version, sha256) VALUES ('wk-1', $1)`, strings.Repeat("b", 64))
	panitia := e.user("panitia@bem.test", "", true)
	panitiaHima := e.user("panitia@hima.test", "", true)
	bem := e.org("bem-wk", "BEMWK", panitia)
	hima := e.org("hima-wk", "HIMAWK", panitiaHima)
	free := e.event(bem, 10, 0, false)
	paid := e.event(bem, 3, 25000, false)
	himaEvent := e.event(hima, 10, 0, false)
	consent := func(m map[string]any) map[string]any {
		m["privacy_notice_version"] = "wk-1"
		m["adult_confirmed"] = true
		return m
	}
	cash := map[string]any{"method": "cash", "proof": "KW-0101", "note": "Tunai di meja registrasi"}

	t.Run("tamu baru di event gratis", func(t *testing.T) {
		code, body := e.walkin(bem, free, panitia, consent(map[string]any{"email": "Tamu.Satu@Example.com", "full_name": "Tamu Satu"}))
		if code != http.StatusCreated || wkS(body, "account") != "guest_created" || wkS(body, "registration", "status") != "confirmed" ||
			wkS(body, "email_masked") != "ta***@example.com" || body["payment"] != nil {
			t.Fatalf("walk-in tamu: %d %v", code, body)
		}
		uid := wkS(body, "user_id")
		if e.str(`SELECT created_via || '|' || (email_verified_at IS NULL)::text || '|' || (password_hash IS NULL)::text || '|' || email::text
			FROM users WHERE id = $1::uuid`, uid) != "walkin|true|true|tamu.satu@example.com" {
			t.Fatal("akun tamu: walkin, belum terverifikasi, tanpa sandi")
		}
		reg := wkS(body, "registration_id")
		if e.count(`SELECT count(*) FROM consents WHERE user_id = $1::uuid AND purpose = 'privacy_notice' AND notice_version = 'wk-1'
			AND event_id = $2::uuid`, uid, free) != 1 ||
			e.count(`SELECT count(*) FROM outbox WHERE event_type = 'ticket.requested' AND aggregate_id = $1`, reg) != 1 {
			t.Fatal("consent privasi + outbox ticket.requested")
		}
		if e.count(`SELECT count(*) FROM audit_log WHERE action = 'registration.created' AND entity_id = $1 AND details->>'via' = 'walkin'
			AND actor_id = $2`, reg, panitia) != 1 || e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.register'
			AND entity_id = $1 AND details->>'created_via' = 'walkin'`, uid) != 1 {
			t.Fatal("audit walk-in")
		}
		// Peserta yang sama tidak bisa didaftarkan dua kali.
		code, body = e.walkin(bem, free, panitia, consent(map[string]any{"email": "tamu.satu@example.com"}))
		if code != http.StatusConflict || wkS(body, "code") != "ALREADY_REGISTERED" {
			t.Fatalf("daftar ulang: %d %v", code, body)
		}
		// Pembersih akun belum terverifikasi tidak menghapus akun tamu.
		if _, err := auth.Cleanup(ctx, e.db, time.Now().Add(30*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if e.count(`SELECT count(*) FROM users WHERE id = $1::uuid`, uid) != 1 {
			t.Fatal("akun tamu tidak boleh dihapus pembersih")
		}
	})

	t.Run("event berbayar wajib pembayaran manual", func(t *testing.T) {
		code, body := e.walkin(bem, paid, panitia, consent(map[string]any{"email": "tamu.satu@example.com"}))
		if code != http.StatusUnprocessableEntity || wkS(body, "code") != "PAYMENT_REQUIRED" {
			t.Fatalf("tanpa pembayaran: %d %v", code, body)
		}
		code, body = e.walkin(bem, free, panitia, consent(map[string]any{"email": "baru@example.com", "full_name": "Baru", "payment": cash}))
		if code != http.StatusUnprocessableEntity || wkS(body, "code") != "PAYMENT_NOT_ALLOWED" {
			t.Fatalf("gratis dengan pembayaran: %d %v", code, body)
		}
		bad := map[string]any{"method": "cash", "proof": "x", "note": "n"}
		code, body = e.walkin(bem, paid, panitia, consent(map[string]any{"email": "tamu.satu@example.com", "payment": bad}))
		if code != http.StatusUnprocessableEntity || wkS(body, "code") != "PROOF_REQUIRED" {
			t.Fatalf("bukti wajib: %d %v", code, body)
		}
		// Akun tamu yang sama dipakai lagi; pembayaran tunai mengonfirmasi registrasi.
		code, body = e.walkin(bem, paid, panitia, consent(map[string]any{"email": "tamu.satu@example.com", "payment": cash, "terms_version": "1.0"}))
		if code != http.StatusCreated || wkS(body, "account") != "guest_existing" || wkS(body, "payment", "method") != "MANUAL_CASH" ||
			wkS(body, "registration", "status") != "confirmed" {
			t.Fatalf("walk-in berbayar: %d %v", code, body)
		}
		reg := wkS(body, "registration_id")
		pay := wkS(body, "payment", "payment_id")
		if e.str(`SELECT r.status || '|' || p.provider || '|' || p.status || '|' || p.amount::text FROM registrations r
			JOIN payments p ON p.id = r.confirmed_payment_id WHERE r.id = $1::uuid`, reg) != "confirmed|manual|PAID|25000" ||
			e.count(`SELECT count(*) FROM ledger_entries WHERE kind = 'ticket_income' AND source_id = $1`, pay) != 1 ||
			e.count(`SELECT count(*) FROM consents WHERE purpose = 'terms' AND registration_id = $1::uuid AND document_version = '1.0'`, reg) != 1 {
			t.Fatal("pembayaran manual, ledger, dan consent S&K")
		}
	})

	t.Run("akun terverifikasi lewat NPM dan galat akun", func(t *testing.T) {
		// Akun terverifikasi tanpa pendaftaran aktif tidak bisa didaftarkan panitia
		// (tanpa bukti pemilik hadir): NPM sama dengan NPM tak dikenal, email 409
		// tanpa nama; tidak ada registrasi atau consent yang ditulis.
		alice := e.user("alice@example.com", "2210631170001", true)
		code, body := e.walkin(bem, free, panitia, consent(map[string]any{"npm": "2210631170001"}))
		_, unknownBody := e.walkin(bem, free, panitia, consent(map[string]any{"npm": "0000000001"}))
		if code != http.StatusUnprocessableEntity || wkS(body, "code") != "ACCOUNT_NOT_FOUND" ||
			wkS(body, "detail") != wkS(unknownBody, "detail") || wkS(unknownBody, "code") != "ACCOUNT_NOT_FOUND" {
			t.Fatalf("NPM tanpa pendaftaran aktif harus sama dengan NPM tak dikenal: %d %v | %v", code, body, unknownBody)
		}
		code, body = e.walkin(bem, free, panitia, consent(map[string]any{"email": "alice@example.com", "full_name": "Nama Lain"}))
		if code != http.StatusConflict || wkS(body, "code") != "ACCOUNT_SELF_SERVICE" || body["participant_name"] != nil ||
			body["user_id"] != nil || strings.Contains(fmt.Sprint(body), "Peserta alice") {
			t.Fatalf("akun terverifikasi lewat email: %d %v", code, body)
		}
		if e.count(`SELECT count(*) FROM registrations WHERE user_id = $1::uuid`, alice) != 0 ||
			e.count(`SELECT count(*) FROM consents WHERE user_id = $1::uuid`, alice) != 0 {
			t.Fatal("akun terverifikasi tidak boleh didaftarkan atau diberi consent oleh panitia")
		}
		// Dengan pendaftaran online aktif milik peserta sendiri, NPM menemukannya.
		e.exec(`INSERT INTO registrations (event_id, org_id, user_id, status, hold_until, amount_idr)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'pending_payment', now() + interval '15 minutes', 25000)`, paid, bem, alice)
		if code, body := e.walkin(bem, paid, panitia, consent(map[string]any{"npm": "2210631170001"})); code != http.StatusConflict ||
			wkS(body, "code") != "REGISTRATION_PENDING" {
			t.Fatalf("NPM dengan pendaftaran aktif: %d %v", code, body)
		}
		// Pendaftaran aktif itu tidak membuka akun di event lain.
		if code, body := e.walkin(bem, free, panitia, consent(map[string]any{"npm": "2210631170001"})); code != http.StatusUnprocessableEntity ||
			wkS(body, "code") != "ACCOUNT_NOT_FOUND" {
			t.Fatalf("NPM di event lain: %d %v", code, body)
		}
		e.exec(`DELETE FROM registrations WHERE user_id = $1::uuid`, alice)
		k1 := e.user("kembar1@example.com", "2210631179999", true)
		k2 := e.user("kembar2@example.com", "2210631179999", true)
		for _, u := range []string{k1, k2} {
			e.exec(`INSERT INTO registrations (event_id, org_id, user_id, status, hold_until, amount_idr)
				VALUES ($1::uuid, $2::uuid, $3::uuid, 'pending_payment', now() + interval '15 minutes', 25000)`, paid, bem, u)
		}
		if code, body := e.walkin(bem, paid, panitia, consent(map[string]any{"npm": "2210631179999"})); code != http.StatusConflict ||
			wkS(body, "code") != "NPM_AMBIGUOUS" {
			t.Fatalf("NPM ganda: %d %v", code, body)
		}
		e.exec(`DELETE FROM registrations WHERE user_id = ANY($1::uuid[])`, []string{k1, k2})
		e.user("belum@example.com", "", false)
		if code, body := e.walkin(bem, free, panitia, consent(map[string]any{"email": "belum@example.com", "full_name": "Belum"})); code != http.StatusConflict ||
			wkS(body, "code") != "ACCOUNT_UNVERIFIED" {
			t.Fatalf("akun belum terverifikasi: %d %v", code, body)
		}
		if code, body := e.walkin(bem, free, panitia, consent(map[string]any{"email": "tanpa.nama@example.com"})); code != http.StatusUnprocessableEntity ||
			wkS(body, "code") != "FULL_NAME_REQUIRED" {
			t.Fatalf("akun tamu tanpa nama: %d %v", code, body)
		}
		if code, body := e.walkin(bem, free, panitia, map[string]any{"email": "x@example.com", "privacy_notice_version": "1.0"}); code != http.StatusUnprocessableEntity ||
			wkS(body, "code") != "NOTICE_OUTDATED" {
			t.Fatalf("versi privasi usang: %d %v", code, body)
		}
	})

	t.Run("pendaftaran online pending dikonfirmasi", func(t *testing.T) {
		bob := e.user("bob@example.com", "", true)
		var reg string
		if err := e.pool.QueryRow(ctx, `INSERT INTO registrations (event_id, org_id, user_id, status, hold_until, amount_idr)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'pending_payment', now() + interval '15 minutes', 25000) RETURNING id::text`,
			paid, bem, bob).Scan(&reg); err != nil {
			t.Fatal(err)
		}
		if code, body := e.walkin(bem, paid, panitia, consent(map[string]any{"email": "bob@example.com"})); code != http.StatusConflict ||
			wkS(body, "code") != "REGISTRATION_PENDING" {
			t.Fatalf("pending tanpa pembayaran: %d %v", code, body)
		}
		code, body := e.walkin(bem, paid, panitia, consent(map[string]any{"email": "bob@example.com",
			"payment": map[string]any{"method": "transfer", "proof": "TRF-55", "note": "Transfer ke bendahara"}}))
		if code != http.StatusOK || wkS(body, "registration_id") != reg || wkS(body, "registration", "status") != "confirmed" ||
			wkS(body, "payment", "method") != "MANUAL_TRANSFER" {
			t.Fatalf("pending dikonfirmasi: %d %v", code, body)
		}
	})

	t.Run("kuota, isolasi org, dan event selesai", func(t *testing.T) {
		// Kuota event berbayar 3: tamu.satu + bob terkonfirmasi, satu kursi tersisa.
		code, body := e.walkin(bem, paid, panitia, consent(map[string]any{"email": "carol@example.com", "full_name": "Carol", "payment": cash}))
		if code != http.StatusCreated {
			t.Fatalf("kursi terakhir: %d %v", code, body)
		}
		if code, body := e.walkin(bem, paid, panitia, consent(map[string]any{"email": "dina@example.com", "full_name": "Dina", "payment": cash})); code != http.StatusConflict ||
			wkS(body, "code") != "EVENT_FULL" {
			t.Fatalf("kuota penuh: %d %v", code, body)
		}
		if e.count(`SELECT count(*) FROM users WHERE email = 'dina@example.com'`) != 0 {
			t.Fatal("akun tamu ikut rollback bila pendaftaran gagal")
		}
		if code, _ := e.walkin(bem, free, panitiaHima, consent(map[string]any{"email": "eko@example.com", "full_name": "Eko"})); code != http.StatusNotFound {
			t.Fatalf("panitia org lain harus 404: %d", code)
		}
		if code, _ := e.walkin(bem, himaEvent, panitia, consent(map[string]any{"email": "eko@example.com", "full_name": "Eko"})); code != http.StatusNotFound {
			t.Fatalf("event org lain lewat org sendiri harus 404: %d", code)
		}
		e.exec(`UPDATE events SET starts_at = now() - interval '5 hours', ends_at = now() - interval '1 minute' WHERE id = $1::uuid`, free)
		if code, body := e.walkin(bem, free, panitia, consent(map[string]any{"email": "eko@example.com", "full_name": "Eko"})); code != http.StatusConflict ||
			wkS(body, "code") != "EVENT_ENDED" {
			t.Fatalf("event selesai: %d %v", code, body)
		}
	})

	res, err := audit.Verify(ctx, e.pool, e.keys)
	if err != nil || res.FirstBrokenSeq != 0 {
		t.Fatalf("rantai audit: %+v %v", res, err)
	}
}
