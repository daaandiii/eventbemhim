//go:build integration

package registration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

const testKey = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

type membership struct{ pool *pgxpool.Pool }

func (m membership) IsMember(ctx context.Context, orgID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM org_members WHERE org_id = $1::uuid AND user_id = $2::uuid)`,
		orgID.String(), userID.String()).Scan(&ok)
	return ok, err
}

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router http.Handler
	owner  string // DSN eventbem_owner, untuk tes migrasi ulang
}

func setup(t *testing.T) *env {
	t.Helper()
	t.Setenv("AUTH_CODE_KEY", "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	pg := testutil.Start(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	kr, err := audit.ParseKeys(testKey)
	if err != nil {
		t.Fatal(err)
	}
	base, _ := platform.ParseBaseURL("http://127.0.0.1:3017")
	d := deps.Deps{Cfg: platform.Config{PublicBaseURL: base}, Log: log, DB: db.New(pg.App, audit.NewChain(kr, log), log), Clock: deps.SystemClock{}}
	root := chi.NewRouter()
	// Principal tes dari header (menggantikan Authenticate + PrincipalLoader).
	root.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s := r.Header.Get("X-Test-User"); s != "" {
				uid := uuid.MustParse(s)
				p := &authn.Principal{UserID: uid, Role: "participant", Verified: r.Header.Get("X-Test-Unverified") == ""}
				r = r.WithContext(authn.WithPrincipal(r.Context(), p))
			}
			next.ServeHTTP(w, r)
		})
	})
	reg := httpx.NewRegistrar(root, authn.Guards(membership{pg.App}))
	events.Register(reg, d)
	registration.Register(reg, d)
	if err := reg.CheckPolicies(); err != nil {
		t.Fatal(err)
	}
	return &env{t: t, pool: pg.App, router: root, owner: pg.OwnerDSN}
}

func (e *env) do(method, path string, user uuid.UUID, body any, hdr ...string) (int, map[string]any, http.Header) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if user != uuid.Nil() {
		req.Header.Set("X-Test-User", user.String())
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Header()
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

func (e *env) user(email string, password string) uuid.UUID {
	e.t.Helper()
	id := uuid.NewV7()
	var hash any
	if password != "" {
		h, err := authn.HashPassword(password)
		if err != nil {
			e.t.Fatal(err)
		}
		hash = h
	}
	e.exec(`INSERT INTO users (id, email, full_name, email_verified_at, password_hash) VALUES ($1::uuid, $2, $3, now(), $4)`,
		id.String(), email, "Peserta "+strings.Split(email, "@")[0], hash)
	return id
}

func (e *env) org(slug, code string, members ...uuid.UUID) uuid.UUID {
	e.t.Helper()
	id := uuid.NewV7()
	e.exec(`INSERT INTO organizations (id, slug, name, short_code) VALUES ($1::uuid, $2, $3, $4)`, id.String(), slug, "Org "+slug, code)
	for _, m := range members {
		e.exec(`INSERT INTO org_members (org_id, user_id, role) VALUES ($1::uuid, $2::uuid, 'ketua')`, id.String(), m.String())
	}
	return id
}

func str(m map[string]any, keys ...string) string {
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

// createPublished membuat event via API panitia lalu menerbitkannya.
func (e *env) createPublished(org, panitia uuid.UUID, slug string, capacity int, price int64) string {
	e.t.Helper()
	starts := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	code, body, _ := e.do("POST", "/orgs/"+org.String()+"/events", panitia, map[string]any{
		"slug": slug, "title": "Seminar " + slug, "starts_at": starts, "ends_at": starts.Add(3 * time.Hour),
		"capacity": capacity, "price_idr": price, "cert_signatories": []map[string]string{{"name": "Ketua BEM", "title": "Ketua"}},
	})
	if code != http.StatusCreated || str(body, "status") != "draft" {
		e.t.Fatalf("create event: %d %v", code, body)
	}
	id := str(body, "id")
	code, body, _ = e.do("PATCH", "/orgs/"+org.String()+"/events/"+id, panitia, map[string]any{"status": "published", "version": 1})
	if code != http.StatusOK || str(body, "status") != "published" {
		e.t.Fatalf("publish: %d %v", code, body)
	}
	return id
}

func TestRegistrationFlowIntegration(t *testing.T) {
	e := setup(t)
	e.exec(`INSERT INTO privacy_notices (version, sha256) VALUES ('2026-10', $1)`, strings.Repeat("a", 64))
	panitia := e.user("panitia@bem.test", "")
	panitiaHima := e.user("panitia@hima.test", "")
	alice := e.user("alice.peserta@example.com", "kata-sandi-alice-123")
	bob := e.user("bob@example.com", "")
	orgBEM := e.org("bem-test", "BEM", panitia)
	orgHIMA := e.org("hima-test", "HIMA", panitiaHima)
	consent := map[string]any{"adult_confirmed": true, "privacy_notice_version": "2026-10"}

	freeID := e.createPublished(orgBEM, panitia, "seminar-gratis", 10, 0)
	paidID := e.createPublished(orgBEM, panitia, "workshop-berbayar", 1, 25000)

	t.Run("publik dan isolasi org", func(t *testing.T) {
		code, body, _ := e.do("GET", "/events?when=upcoming", uuid.Nil(), nil)
		if code != 200 || len(body["items"].([]any)) != 2 {
			t.Fatalf("list publik: %d %v", code, body)
		}
		if code, _, _ := e.do("GET", "/events/"+freeID, uuid.Nil(), nil); code != 200 {
			t.Fatalf("detail publik: %d", code)
		}
		if code, _, _ := e.do("GET", "/orgs/"+orgBEM.String()+"/events/"+freeID, panitiaHima, nil); code != 404 {
			t.Fatalf("panitia org lain harus 404, dapat %d", code)
		}
		if code, _, _ := e.do("GET", "/orgs/"+orgHIMA.String()+"/events/"+freeID, panitiaHima, nil); code != 404 {
			t.Fatalf("event org lain lewat org sendiri harus 404, dapat %d", code)
		}
		code, body, _ = e.do("PATCH", "/orgs/"+orgBEM.String()+"/events/"+freeID, panitia, map[string]any{"title": "Baru", "version": 1})
		if code != 409 || str(body, "code") != "VERSION_CONFLICT" {
			t.Fatalf("versi usang harus 409: %d %v", code, body)
		}
	})

	var freeReg string
	t.Run("daftar gratis idempoten + outbox", func(t *testing.T) {
		code, body, _ := e.do("POST", "/events/"+freeID+"/registrations", alice, map[string]any{
			"adult_confirmed": true, "privacy_notice_version": "2026-10", "certificate_name": "  Alice   Wijaya "})
		if code != 201 || str(body, "status") != "confirmed" || str(body, "journey", "code") != "ticket_pending" {
			t.Fatalf("daftar gratis: %d %v", code, body)
		}
		freeReg = str(body, "id")
		if str(body, "certificate_name") != "Alice Wijaya" {
			t.Fatalf("certificate_name tidak dinormalkan: %v", body["certificate_name"])
		}
		code, body, _ = e.do("POST", "/events/"+freeID+"/registrations", alice, consent)
		if code != 200 || str(body, "id") != freeReg {
			t.Fatalf("POST ulang harus 200 registrasi sama: %d %v", code, body)
		}
		if n := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'ticket.requested' AND payload->>'registration_id' = $1`, freeReg); n != 1 {
			t.Fatalf("outbox ticket.requested = %d", n)
		}
		if n := e.count(`SELECT count(*) FROM consents WHERE user_id = $1::uuid AND purpose = 'privacy_notice'`, alice.String()); n != 1 {
			t.Fatalf("consent = %d", n)
		}
		if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'registration.created' AND entity_id = $1`, freeReg); n != 1 {
			t.Fatalf("audit registration.created = %d", n)
		}
	})

	t.Run("validasi daftar", func(t *testing.T) {
		code, body, _ := e.do("POST", "/events/"+paidID+"/registrations", bob, consent, "X-Test-Unverified", "1")
		if code != 403 || str(body, "code") != "EMAIL_NOT_VERIFIED" {
			t.Fatalf("belum verifikasi: %d %v", code, body)
		}
		code, body, _ = e.do("POST", "/events/"+paidID+"/registrations", bob, map[string]any{"adult_confirmed": true, "privacy_notice_version": "lama"})
		if code != 422 || str(body, "code") != "NOTICE_OUTDATED" {
			t.Fatalf("versi notice: %d %v", code, body)
		}
		code, body, _ = e.do("POST", "/events/"+paidID+"/registrations", bob, map[string]any{"adult_confirmed": false, "privacy_notice_version": "2026-10"})
		if code != 422 || str(body, "code") != "ADULT_CONFIRMATION_REQUIRED" {
			t.Fatalf("usia: %d %v", code, body)
		}
	})

	var paidReg string
	t.Run("berbayar hold + kuota penuh + batal + daftar lagi", func(t *testing.T) {
		code, body, _ := e.do("POST", "/events/"+paidID+"/registrations", bob, consent)
		if code != 201 || str(body, "status") != "pending_payment" || str(body, "journey", "code") != "awaiting_payment" ||
			str(body, "journey", "next_action", "kind") != "pay" || body["hold_until"] == nil {
			t.Fatalf("daftar berbayar: %d %v", code, body)
		}
		paidReg = str(body, "id")
		code, body, _ = e.do("POST", "/events/"+paidID+"/registrations", alice, consent)
		if code != 409 || str(body, "code") != "EVENT_FULL" {
			t.Fatalf("kuota penuh: %d %v", code, body)
		}
		code, body, _ = e.do("POST", "/registrations/"+paidReg+"/cancel", alice, nil)
		if code != 404 {
			t.Fatalf("batal milik orang lain harus 404: %d", code)
		}
		code, body, _ = e.do("POST", "/registrations/"+paidReg+"/cancel", bob, nil)
		if code != 200 || str(body, "status") != "cancelled" || str(body, "journey", "reason") != "user_cancelled" {
			t.Fatalf("batal: %d %v", code, body)
		}
		code, body, _ = e.do("POST", "/events/"+paidID+"/registrations", bob, consent)
		if code != 201 || str(body, "id") == paidReg {
			t.Fatalf("daftar lagi: %d %v", code, body)
		}
		paidReg = str(body, "id")
	})

	t.Run("maks 2 pending", func(t *testing.T) {
		p2 := e.createPublished(orgBEM, panitia, "pelatihan-dua", 5, 10000)
		p3 := e.createPublished(orgBEM, panitia, "pelatihan-tiga", 5, 10000)
		if code, body, _ := e.do("POST", "/events/"+p2+"/registrations", bob, consent); code != 201 {
			t.Fatalf("pending ke-2: %d %v", code, body)
		}
		code, body, _ := e.do("POST", "/events/"+p3+"/registrations", bob, consent)
		if code != 409 || str(body, "code") != "TOO_MANY_PENDING" {
			t.Fatalf("pending ke-3: %d %v", code, body)
		}
	})

	t.Run("nama sertifikat", func(t *testing.T) {
		code, body, _ := e.do("PATCH", "/me/registrations/"+freeReg, alice, map[string]any{"certificate_name": "José Alice"})
		if code != 200 || str(body, "certificate_name") != "José Alice" {
			t.Fatalf("patch nama: %d %v", code, body)
		}
		if code, _, _ := e.do("PATCH", "/me/registrations/"+freeReg, alice, map[string]any{"certificate_name": "Al"}); code != 422 {
			t.Fatalf("nama pendek harus 422: %d", code)
		}
		if code, _, _ := e.do("PATCH", "/me/registrations/"+freeReg, bob, map[string]any{"certificate_name": "Bukan Pemilik"}); code != 404 {
			t.Fatalf("bukan pemilik harus 404: %d", code)
		}
	})

	var ticketID string
	t.Run("tiket dan QR pemilik saja", func(t *testing.T) {
		ticketID = uuid.NewV7().String()
		e.exec(`INSERT INTO tickets (id, registration_id, event_id, org_id, user_id, code, short_code, version, absensi_synced_version)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, 1, 1)`,
			ticketID, freeReg, freeID, orgBEM.String(), alice.String(), strings.Repeat("A", 32), "ABCDEFGH")
		code, body, _ := e.do("GET", "/me/registrations/"+freeReg, alice, nil)
		if code != 200 || str(body, "journey", "code") != "ticket_issued" {
			t.Fatalf("journey tiket: %d %v", code, body)
		}
		if _, has := body["ticket"].(map[string]any)["code"]; has {
			t.Fatal("tiket di registrasi tidak boleh memuat code")
		}
		code, body, hdr := e.do("GET", "/tickets/"+ticketID+"/qr", alice, nil)
		if code != 200 || str(body, "code") != strings.Repeat("A", 32) || str(body, "short_code") != "ABCDEFGH" || hdr.Get("Cache-Control") != "no-store" {
			t.Fatalf("qr: %d %v", code, body)
		}
		if code, _, _ := e.do("GET", "/tickets/"+ticketID+"/qr", bob, nil); code != 404 {
			t.Fatalf("qr orang lain harus 404: %d", code)
		}
		code, body, _ = e.do("GET", "/me/tickets", alice, nil)
		if code != 200 || len(body["items"].([]any)) != 1 {
			t.Fatalf("me/tickets: %d %v", code, body)
		}
	})

	t.Run("panel peserta, 360, dashboard", func(t *testing.T) {
		code, body, _ := e.do("GET", "/orgs/"+orgBEM.String()+"/events/"+freeID+"/participants", panitia, nil)
		if code != 200 {
			t.Fatalf("participants: %d %v", code, body)
		}
		items := body["items"].([]any)
		if len(items) != 1 || str(items[0].(map[string]any), "email_masked") != "al***@example.com" {
			t.Fatalf("participants isi: %v", items)
		}
		if code, _, _ := e.do("GET", "/orgs/"+orgBEM.String()+"/events/"+freeID+"/participants", panitiaHima, nil); code != 404 {
			t.Fatalf("participants org lain harus 404: %d", code)
		}
		code, body, _ = e.do("GET", "/orgs/"+orgBEM.String()+"/participants/"+alice.String()+"/360", panitia, nil)
		if code != 200 || len(body["timeline"].([]any)) == 0 || str(body, "user", "email_masked") != "al***@example.com" {
			t.Fatalf("360: %d %v", code, body)
		}
		if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'participant360.viewed' AND subject_user_id = $1::uuid`, alice.String()); n != 1 {
			t.Fatalf("audit 360 = %d", n)
		}
		if code, _, _ := e.do("GET", "/orgs/"+orgHIMA.String()+"/participants/"+alice.String()+"/360", panitiaHima, nil); code != 404 {
			t.Fatalf("360 org tanpa registrasi harus 404: %d", code)
		}
		code, body, _ = e.do("GET", "/orgs/"+orgBEM.String()+"/dashboard", panitia, nil)
		if code != 200 {
			t.Fatalf("dashboard: %d %v", code, body)
		}
		funnel := body["funnel"].([]any)
		if len(funnel) != 5 || funnel[0].(map[string]any)["count"].(float64) < 1 || funnel[2].(map[string]any)["count"].(float64) != 1 {
			t.Fatalf("funnel: %v", funnel)
		}
		code, body, _ = e.do("GET", "/me/activity", alice, nil)
		if code != 200 || len(body["items"].([]any)) == 0 {
			t.Fatalf("activity: %d %v", code, body)
		}
		for _, it := range body["items"].([]any) {
			if str(it.(map[string]any), "action") == "participant360.viewed" {
				t.Fatal("feed peserta tidak boleh memuat participant360.viewed")
			}
		}
	})

	t.Run("pembatalan event", func(t *testing.T) {
		code, body, _ := e.do("GET", "/orgs/"+orgBEM.String()+"/events/"+freeID, panitia, nil)
		v := body["version"].(float64)
		code, body, _ = e.do("PATCH", "/orgs/"+orgBEM.String()+"/events/"+freeID, panitia, map[string]any{"status": "cancelled", "version": v})
		if code != 409 || str(body, "code") != "EVENT_HAS_CONFIRMED" {
			t.Fatalf("batal event dengan confirmed: %d %v", code, body)
		}
		_, body, _ = e.do("GET", "/orgs/"+orgBEM.String()+"/events/"+paidID, panitia, nil)
		v = body["version"].(float64)
		code, body, _ = e.do("PATCH", "/orgs/"+orgBEM.String()+"/events/"+paidID, panitia, map[string]any{"status": "cancelled", "version": v})
		if code != 200 || str(body, "status") != "cancelled" {
			t.Fatalf("batal event pending saja: %d %v", code, body)
		}
		if n := e.count(`SELECT count(*) FROM registrations WHERE id = $1::uuid AND status = 'cancelled' AND cancel_reason = 'event_cancelled'`, paidReg); n != 1 {
			t.Fatal("registrasi pending harus ikut dibatalkan")
		}
	})

	t.Run("ekspor dan hapus akun", func(t *testing.T) {
		code, body, hdr := e.do("GET", "/me/export", alice, nil)
		if code != 200 || !strings.Contains(hdr.Get("Content-Disposition"), "attachment") || len(body["registrations"].([]any)) != 1 ||
			len(body["activity"].([]any)) == 0 || str(body, "user", "email") != "alice.peserta@example.com" {
			t.Fatalf("export: %d %v", code, body)
		}
		code, body, _ = e.do("POST", "/me/erase", alice, map[string]any{"confirm": "HAPUS"})
		if code != 422 || str(body, "code") != "REAUTH_REQUIRED" {
			t.Fatalf("erase tanpa re-auth: %d %v", code, body)
		}
		code, body, _ = e.do("POST", "/me/erase", alice, map[string]any{"confirm": "HAPUS", "password": "salah"})
		if code != 422 || str(body, "code") != "INVALID_PASSWORD" {
			t.Fatalf("erase sandi salah: %d %v", code, body)
		}
		code, body, _ = e.do("POST", "/me/erase", alice, map[string]any{"confirm": "HAPUS", "password": "kata-sandi-alice-123"})
		if code != 202 || str(body, "status") != "completed" {
			t.Fatalf("erase: %d %v", code, body)
		}
		if n := e.count(`SELECT count(*) FROM users WHERE id = $1::uuid AND erased_at IS NOT NULL AND email LIKE 'erased-%' AND password_hash IS NULL`, alice.String()); n != 1 {
			t.Fatal("user belum dianonimkan")
		}
		if n := e.count(`SELECT count(*) FROM tickets WHERE id = $1::uuid AND code IS NULL AND status = 'void' AND version = 2`, ticketID); n != 1 {
			t.Fatal("kode tiket belum dikosongkan")
		}
		if n := e.count(`SELECT count(*) FROM registrations WHERE user_id = $1::uuid AND certificate_name IS NOT NULL`, alice.String()); n != 0 {
			t.Fatal("certificate_name belum dihapus")
		}
		if n := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'user.erased' AND payload->>'user_id' = $1
			AND payload->>'email_enc' IS NOT NULL AND payload::text NOT LIKE '%alice%'`, alice.String()); n != 1 {
			t.Fatal("outbox user.erased tidak sesuai")
		}
		if n := e.count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%alice.peserta%'`); n != 0 {
			t.Fatal("audit memuat PII")
		}
		if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'user.erase_reauth_failed'`); n != 2 {
			t.Fatalf("audit re-auth gagal = %d", n)
		}
	})

	t.Run("viewer di detail event", func(t *testing.T) {
		code, body, _ := e.do("GET", "/events/"+freeID, bob, nil)
		if code != 200 || body["viewer"] == nil || body["viewer"].(map[string]any)["registration_id"] != nil {
			t.Fatalf("viewer tanpa registrasi: %d %v", code, body["viewer"])
		}
		code, body, _ = e.do("GET", "/events/"+freeID, uuid.Nil(), nil)
		if code != 200 || body["viewer"] != nil {
			t.Fatalf("anonim viewer harus null: %d %v", code, body["viewer"])
		}
	})

	t.Run("kursi paralel tidak melebihi kapasitas", func(t *testing.T) {
		evID := e.createPublished(orgBEM, panitia, "kuota-paralel", 3, 0)
		const n = 12
		users := make([]uuid.UUID, n)
		for i := range users {
			users[i] = e.user("paralel"+strings.Repeat("x", i)+"@example.com", "")
		}
		codes := make(chan int, n*2)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			for k := 0; k < 2; k++ { // tiap user double-click
				wg.Add(1)
				go func(u uuid.UUID) {
					defer wg.Done()
					code, _, _ := e.do("POST", "/events/"+evID+"/registrations", u, consent)
					codes <- code
				}(users[i])
			}
		}
		wg.Wait()
		close(codes)
		got := map[int]int{}
		for c := range codes {
			got[c]++
		}
		if got[http.StatusCreated] != 3 || got[http.StatusCreated]+got[http.StatusOK]+got[http.StatusConflict] != n*2 {
			t.Fatalf("hasil paralel: %v", got)
		}
		if c := e.count(`SELECT count(*) FROM registrations WHERE event_id = $1::uuid AND status IN ('pending_payment', 'confirmed')`, evID); c != 3 {
			t.Fatalf("kursi terpakai = %d, mau 3", c)
		}
	})

	kr, _ := audit.ParseKeys(testKey)
	res, err := audit.Verify(context.Background(), e.pool, kr)
	if err != nil || res.FirstBrokenSeq != 0 {
		t.Fatalf("rantai audit rusak: %+v %v", res, err)
	}
}
