//go:build integration

package events

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

const testKey = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

// TestIsDemoDanBatalEvent: is_demo diturunkan dari users.is_demo pembuat, dan
// pembatalan event berjalan dengan urutan kunci registrations → payments → events.
func TestIsDemoDanBatalEvent(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	owner := testutil.Conn(t, pg.OwnerDSN)
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := owner.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return id
	}
	org := one(`INSERT INTO organizations (slug, name, short_code) VALUES ('bem', 'BEM', 'BEM') RETURNING id::text`)
	demo := one(`INSERT INTO users (email, full_name, is_demo) VALUES ('demo@example.com', 'Panitia Demo', true) RETURNING id::text`)
	real := one(`INSERT INTO users (email, full_name) VALUES ('asli@x.id', 'Panitia Asli') RETURNING id::text`)
	evDemo := one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, price_idr, created_by, published_at)
		VALUES ($1::uuid, 'Seminar Demo', 'published', now() + interval '1 day', now() + interval '2 day', 10, 25000, $2::uuid, now())
		RETURNING id::text`, org, demo)
	one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, created_by, published_at)
		VALUES ($1::uuid, 'Seminar Asli', 'published', now() + interval '1 day', now() + interval '2 day', 10, $2::uuid, now())
		RETURNING id::text`, org, real)
	peserta := one(`INSERT INTO users (email, full_name) VALUES ('p@x.id', 'Peserta') RETURNING id::text`)
	reg := one(`INSERT INTO registrations (event_id, org_id, user_id, status, amount_idr, hold_until)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'pending_payment', 25000, now() + interval '1 hour') RETURNING id::text`, evDemo, org, peserta)
	one(`INSERT INTO payments (registration_id, event_id, org_id, provider, method, merchant_ref, amount, status, expires_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'tripay', 'BRIVA', 'EBH-0123456789abcdef0123456789abcdef', 25000, 'UNPAID', now() + interval '1 hour')
		RETURNING id::text`, reg, evDemo, org)

	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log, Clock: deps.SystemClock{}}
	p := &authn.Principal{UserID: uuid.MustParse(demo), Role: "participant", Verified: true}
	inject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	reg2 := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.OrgMember: httpx.KetuaGuard(inject), httpx.Participant: inject,
		httpx.Admin: inject, httpx.Internal: inject})
	Register(reg2, d)
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, rd)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		reg2.Router().ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	code, out := call("GET", "/events", "")
	if code != 200 {
		t.Fatalf("daftar publik: %d %v", code, out)
	}
	seen := map[string]bool{}
	for _, it := range out["items"].([]any) {
		m := it.(map[string]any)
		seen[m["title"].(string)] = m["is_demo"].(bool)
	}
	if !seen["Seminar Demo"] || seen["Seminar Asli"] {
		t.Fatalf("is_demo salah: %v", seen)
	}

	path := "/orgs/" + org + "/events/" + evDemo
	code, out = call("GET", path, "")
	if code != 200 || out["is_demo"] != true {
		t.Fatalf("detail panel: %d %v", code, out)
	}
	ver := int(out["version"].(float64))
	code, out = call("PATCH", path, `{"status":"cancelled","version":`+strconv.Itoa(ver)+`}`)
	if code != 200 || out["status"] != "cancelled" {
		t.Fatalf("batal event: %d %v", code, out)
	}
	var regStatus string
	if err := owner.QueryRow(ctx, `SELECT status FROM registrations WHERE id = $1::uuid`, reg).Scan(&regStatus); err != nil || regStatus != "cancelled" {
		t.Fatalf("registrasi pending harus ikut batal: %q %v", regStatus, err)
	}
}
