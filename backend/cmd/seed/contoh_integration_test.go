//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

type contohMembership struct{ pool *pgxpool.Pool }

func (m contohMembership) IsMember(ctx context.Context, orgID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM org_members WHERE org_id = $1::uuid AND user_id = $2::uuid)`,
		orgID.String(), userID.String()).Scan(&ok)
	return ok, err
}

// contohRouter: rute publik events + registrasi asli, principal tes dari header.
func contohRouter(t *testing.T, pool *pgxpool.Pool, key string) http.Handler {
	t.Helper()
	t.Setenv("AUTH_CODE_KEY", strings.Repeat("0f", 32))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	kr, err := audit.ParseKeys(key)
	if err != nil {
		t.Fatal(err)
	}
	base, _ := platform.ParseBaseURL("http://127.0.0.1:3017")
	d := deps.Deps{Cfg: platform.Config{PublicBaseURL: base}, Log: log, DB: db.New(pool, audit.NewChain(kr, log), log), Clock: deps.SystemClock{}}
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
	reg := httpx.NewRegistrar(root, authn.Guards(contohMembership{pool}))
	events.Register(reg, d)
	registration.Register(reg, d)
	if err := reg.CheckPolicies(); err != nil {
		t.Fatal(err)
	}
	return root
}

func doJSON(t *testing.T, h http.Handler, method, path, user string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestSeedContohProductionSafe(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	key := "k1:" + strings.Repeat("ef", 32)
	// Org yang sudah ada (nama berbeda, kontak kosong): nama tidak diubah, kontak dilengkapi.
	if _, err := pg.App.Exec(ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ('bem-unipi', 'BEM Universitas Indonesia Timur Raya', 'BEM')`); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"PUBLIC_BASE_URL":   "https://bemhim.dandi.biz.id",
		"DATABASE_URL":      pg.AppDSN,
		"AUDIT_HMAC_KEY":    key,
		"PDP_CONTACT_EMAIL": "privasi@dandi.biz.id",
		"DEMO_MODE":         "false",
	}
	get := func(k string) string { return env[k] }
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Pagar: tanpa / dengan CONTOH_CONFIRM yang salah ditolak tanpa menulis apa pun.
	for _, c := range []string{"", "localhost", "dandi.biz.id"} {
		env["CONTOH_CONFIRM"] = c
		if err := runContoh(ctx, get, log, io.Discard); err == nil || !strings.Contains(err.Error(), "ditolak") {
			t.Fatalf("CONTOH_CONFIRM=%q harus ditolak, err = %v", c, err)
		}
	}
	var n int
	if err := pg.App.QueryRow(ctx, `SELECT count(*) FROM events`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("pagar gagal: events=%d err=%v", n, err)
	}
	env["CONTOH_CONFIRM"] = "bemhim.dandi.biz.id"

	take := func() map[string]int64 {
		s := map[string]int64{}
		q := map[string]string{
			"orgs":           `SELECT count(*) FROM organizations`,
			"events":         `SELECT count(*) FROM events`,
			"free":           `SELECT count(*) FROM events WHERE price_idr = 0`,
			"free_ok":        `SELECT count(*) FROM events WHERE price_idr = 0 AND status = 'published' AND starts_at > now() AND registration_opens_at <= now() AND registration_closes_at > now()`,
			"paid_closed":    `SELECT count(*) FROM events WHERE price_idr > 0 AND status = 'published' AND starts_at > now() AND registration_closes_at < now()`,
			"future_pub":     `SELECT count(*) FROM events WHERE status = 'published' AND starts_at > now() + interval '2 days' AND starts_at < now() + interval '43 days'`,
			"marker":         `SELECT count(*) FROM events WHERE description LIKE '` + contohMarker + ` %' AND summary LIKE '` + contohMarker + ` %'`,
			"demo_owner":     `SELECT count(*) FROM events e JOIN users u ON u.id = e.created_by WHERE u.is_demo AND u.password_hash IS NULL`,
			"contact_ex":     `SELECT count(*) FROM events WHERE contact_email LIKE '%@example.com'`,
			"payments":       `SELECT count(*) FROM payments`,
			"ledger":         `SELECT count(*) FROM ledger_entries`,
			"refunds":        `SELECT count(*) FROM refunds`,
			"certs":          `SELECT count(*) FROM certificates`,
			"manual_pay":     `SELECT count(*) FROM manual_payments`,
			"members":        `SELECT count(*) FROM org_members`,
			"login_capable":  `SELECT count(*) FROM users WHERE password_hash IS NOT NULL OR NOT is_demo OR email NOT LIKE '%@example.com'`,
			"users":          `SELECT count(*) FROM users`,
			"regs":           `SELECT count(*) FROM registrations`,
			"regs_bad":       `SELECT count(*) FROM registrations r JOIN events e ON e.id = r.event_id WHERE r.status <> 'confirmed' OR r.amount_idr <> 0 OR e.price_idr <> 0 OR r.confirmed_payment_id IS NOT NULL`,
			"regs_paid_ev":   `SELECT count(*) FROM registrations r JOIN events e ON e.id = r.event_id WHERE e.price_idr > 0`,
			"over_cap":       `SELECT count(*) FROM events e WHERE (SELECT count(*) FROM registrations r WHERE r.event_id = e.id) > e.capacity * 0.6 OR (e.price_idr = 0 AND (SELECT count(*) FROM registrations r WHERE r.event_id = e.id) < e.capacity * 0.1)`,
			"reg_consents":   `SELECT count(*) FROM consents c JOIN registrations r ON r.user_id = c.user_id AND r.event_id = c.event_id WHERE c.purpose = 'privacy_notice' AND c.granted`,
			"ticket_req":     `SELECT count(*) FROM outbox WHERE event_type = 'ticket.requested'`,
			"tickets_direct": `SELECT count(*) FROM tickets`,
			"other_outbox":   `SELECT count(*) FROM outbox WHERE event_type <> 'ticket.requested'`,
			"audit_non_seed": `SELECT count(*) FROM audit_log WHERE source_system <> 'seed' OR actor_type <> 'system'`,
			"org_name_kept":  `SELECT count(*) FROM organizations WHERE slug = 'bem-unipi' AND name = 'BEM Universitas Indonesia Timur Raya' AND contact_email = 'privasi@dandi.biz.id'`,
			"hima_created":   `SELECT count(*) FROM organizations WHERE slug = 'hima-ti' AND name = 'HIMA Teknologi Informasi' AND contact_email = 'privasi@dandi.biz.id'`,
		}
		for k, sql := range q {
			var v int64
			if err := pg.App.QueryRow(ctx, sql).Scan(&v); err != nil {
				t.Fatalf("%s: %v", k, err)
			}
			s[k] = v
		}
		return s
	}
	var out bytes.Buffer
	if err := runContoh(ctx, get, log, &out); err != nil {
		t.Fatalf("contoh pertama: %v", err)
	}
	if !strings.Contains(out.String(), "Ringkasan seed contoh") {
		t.Errorf("ringkasan tidak dicetak: %q", out.String())
	}
	first := take()
	var target int64
	for _, e := range contohEvents {
		target += int64(contohTarget(e))
	}
	want := map[string]int64{
		"orgs": 2, "events": 7, "free": 6, "free_ok": 6, "paid_closed": 1, "future_pub": 7, "marker": 7, "demo_owner": 7,
		"contact_ex": 7, "payments": 0, "ledger": 0, "refunds": 0, "certs": 0, "manual_pay": 0, "members": 0, "login_capable": 0,
		"users": int64(contohPoolSize()) + 1, "regs": target, "regs_bad": 0, "regs_paid_ev": 0, "over_cap": 0,
		"reg_consents": target, "ticket_req": target, "tickets_direct": 0, "other_outbox": 0, "audit_non_seed": 0,
		"org_name_kept": 1, "hima_created": 1,
	}
	for k, v := range want {
		if first[k] != v {
			t.Errorf("%s = %d, mau %d", k, first[k], v)
		}
	}
	if err := runContoh(ctx, get, log, io.Discard); err != nil {
		t.Fatalf("contoh kedua: %v", err)
	}
	second := take()
	for k, v := range first {
		if second[k] != v {
			t.Errorf("tidak idempoten: %s %d -> %d", k, v, second[k])
		}
	}

	// API publik: event contoh tampil, is_demo=true (chip "Data contoh"), dan event berbayar
	// menolak pendaftaran (REGISTRATION_CLOSED) tanpa membuat payment.
	h := contohRouter(t, pg.App, key)
	code, body := doJSON(t, h, "GET", "/events?when=upcoming", "", nil)
	items, _ := body["items"].([]any)
	if code != 200 || len(items) != 7 {
		t.Fatalf("list publik: %d, %d item", code, len(items))
	}
	for _, it := range items {
		m := it.(map[string]any)
		if m["is_demo"] != true {
			t.Errorf("event %v harus is_demo=true", m["slug"])
		}
	}
	const paidSlug = "seminar-nasional-inovasi-kampus-bem"
	var paidID string
	if err := pg.App.QueryRow(ctx, `SELECT id::text FROM events WHERE slug = $1`, paidSlug).Scan(&paidID); err != nil {
		t.Fatal(err)
	}
	code, ev := doJSON(t, h, "GET", "/events/"+paidID, "", nil)
	if code != 200 || ev["price_idr"].(float64) != 25000 || ev["is_free"] != false {
		t.Fatalf("detail event berbayar: %d %v", code, ev)
	}
	real := uuid.NewV7()
	if _, err := pg.App.Exec(ctx, `INSERT INTO users (id, email, full_name, email_verified_at) VALUES ($1::uuid, 'nyata@kampus.ac.id', 'Peserta Nyata', now())`,
		real.String()); err != nil {
		t.Fatal(err)
	}
	code, body = doJSON(t, h, "POST", "/events/"+paidID+"/registrations", real.String(),
		map[string]any{"adult_confirmed": true, "privacy_notice_version": notice.Version})
	if code != http.StatusConflict || body["code"] != "REGISTRATION_CLOSED" {
		t.Fatalf("POST registrasi event berbayar contoh harus ditolak REGISTRATION_CLOSED: %d %v", code, body)
	}
	for _, sql := range []string{`SELECT count(*) FROM payments`, `SELECT count(*) FROM registrations r JOIN events e ON e.id = r.event_id WHERE e.price_idr > 0`} {
		if err := pg.App.QueryRow(ctx, sql).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s = %d (err %v), mau 0", sql, n, err)
		}
	}
	// Event gratis contoh tetap bisa didaftari orang sungguhan lewat jalur normal.
	var freeID string
	if err := pg.App.QueryRow(ctx, `SELECT id::text FROM events WHERE slug = 'workshop-desain-ui-figma-hima'`).Scan(&freeID); err != nil {
		t.Fatal(err)
	}
	code, body = doJSON(t, h, "POST", "/events/"+freeID+"/registrations", real.String(),
		map[string]any{"adult_confirmed": true, "privacy_notice_version": notice.Version})
	if code != http.StatusCreated || body["status"] != "confirmed" {
		t.Fatalf("daftar event gratis contoh: %d %v", code, body)
	}
}
