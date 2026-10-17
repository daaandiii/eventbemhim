//go:build integration

package certificate

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// TestMyCertificatesKontrak: GET /me/certificates memuat bidang skema Certificate
// (registration_id, recipient_name, current_version, event{...}) selain bidang lama.
func TestMyCertificatesKontrak(t *testing.T) {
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
	ev := one(`INSERT INTO events (org_id, slug, title, status, starts_at, ends_at, capacity) VALUES ($1::uuid, 'seminar-uji', 'Seminar',
		'closed', now() - interval '3 hour', now() - interval '1 hour', 10) RETURNING id::text`, org)
	uid := one(`INSERT INTO users (email, full_name) VALUES ('u@x.id', 'Siti') RETURNING id::text`)
	reg := one(`INSERT INTO registrations (event_id, org_id, user_id, status) VALUES ($1::uuid, $2::uuid, $3::uuid, 'confirmed') RETURNING id::text`, ev, org, uid)
	one(`INSERT INTO certificates (registration_id, event_id, org_id, user_id, serial, verify_code, recipient_name)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'BEM-2026-0001', 'ABCDEFGHJKMNPQRSTVWXYZ0123', 'Siti Nurhaliza') RETURNING id::text`, reg, ev, org, uid)

	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	base, _ := platform.ParseBaseURL("https://bemhim.dandi.biz.id")
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log, Clock: deps.SystemClock{},
		Cfg: platform.Config{PublicBaseURL: base}}
	p := &authn.Principal{UserID: uuid.MustParse(uid), Role: "participant", Verified: true}
	inject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	r := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.OrgMember: httpx.KetuaGuard(inject), httpx.Participant: inject,
		httpx.Admin: inject, httpx.Internal: inject})
	Register(r, d)
	rec := httptest.NewRecorder()
	r.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/certificates", nil))
	if rec.Code != 200 {
		t.Fatalf("me/certificates: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Items) != 1 {
		t.Fatalf("items: %s", rec.Body.String())
	}
	c := out.Items[0]
	evRef, _ := c["event"].(map[string]any)
	if c["registration_id"] != reg || c["recipient_name"] != "Siti Nurhaliza" || c["current_version"] != float64(1) ||
		evRef == nil || evRef["slug"] != "seminar-uji" || evRef["status"] != "closed" || evRef["org_name"] != "BEM" {
		t.Fatalf("bidang kontrak: %v", c)
	}
}
