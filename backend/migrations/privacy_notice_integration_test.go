//go:build integration

package migrations_test

import (
	"context"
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

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/ops"
	"github.com/daaandiii/eventbemhim/backend/internal/org"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// DB baru yang hanya dimigrasi, tanpa seed demo (BL-01): notice 1.0 dari 00080 sudah
// cukup untuk register email (202) dan pendaftaran event (201); health privacy_notice
// ok, dan down bila tidak ada versi yang berlaku.
func TestFreshDBWithoutSeedAcceptsRegistrations(t *testing.T) {
	codeHex := "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	t.Setenv("AUTH_CODE_KEY", codeHex)
	pg := testutil.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	owner := testutil.Conn(t, pg.OwnerDSN)
	n := auth.NoticeV1

	// 1. Baris notice sama persis dengan auth.NoticeV1 (= baris lama dari seed).
	var rows int
	var version, sha string
	var eff time.Time
	if err := pg.App.QueryRow(ctx, `SELECT count(*) OVER (), version, sha256, effective_at FROM privacy_notices`).
		Scan(&rows, &version, &sha, &eff); err != nil {
		t.Fatalf("privacy_notices: %v", err)
	}
	if rows != 1 || version != n.Version || sha != n.SHA256() || !eff.Equal(n.EffectiveAt) {
		t.Fatalf("notice = %d baris (%s, %s, %s), mau 1 baris (%s, %s, %s)", rows, version, sha, eff.UTC(), n.Version, n.SHA256(), n.EffectiveAt)
	}

	// 2. Role app tidak bisa mengubah/menghapus notice yang dirujuk consent; INSERT tetap boleh.
	for _, q := range []string{`UPDATE privacy_notices SET sha256 = repeat('0', 64)`, `DELETE FROM privacy_notices`, `TRUNCATE privacy_notices`} {
		if _, err := pg.App.Exec(ctx, q); testutil.PgCode(err) != testutil.CodeInsufficientPrivilege {
			t.Errorf("%s: mau 42501, dapat %v", q, err)
		}
	}
	var canInsert bool
	if err := pg.App.QueryRow(ctx, `SELECT has_table_privilege('privacy_notices', 'INSERT')`).Scan(&canInsert); err != nil || !canInsert {
		t.Fatalf("role app harus tetap bisa INSERT versi baru: %v %v", canInsert, err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	kr, err := audit.ParseKeys("k1:" + strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	d := db.New(pg.App, audit.NewChain(kr, log), log)

	// 3. Health privacy_notice: ok dengan versi aktif; down bila belum ada yang berlaku.
	healthOf := func() ops.Check {
		svc := ops.NewService(deps.Deps{DB: d, Log: log}, func(k string) string {
			if k == "MAIL_DELIVERY" {
				return "log"
			}
			return ""
		})
		for _, c := range svc.Health(ctx).Checks {
			if c.Name == "privacy_notice" {
				return c
			}
		}
		t.Fatal("check privacy_notice tidak ada")
		return ops.Check{}
	}
	if c := healthOf(); c.Status != ops.StatusOK || !strings.Contains(c.Detail, n.Version) {
		t.Fatalf("health privacy_notice = %+v, mau ok versi %s", c, n.Version)
	}
	if _, err := owner.Exec(ctx, `UPDATE privacy_notices SET effective_at = now() + interval '1 day'`); err != nil {
		t.Fatal(err)
	}
	if c := healthOf(); c.Status != ops.StatusDown {
		t.Fatalf("health tanpa notice berlaku = %+v, mau down", c)
	}
	if _, err := owner.Exec(ctx, `UPDATE privacy_notices SET effective_at = $1 WHERE version = $2`, n.EffectiveAt, n.Version); err != nil {
		t.Fatal(err)
	}

	// 4. Alur nyata lewat HTTP: register 202, verifikasi, login, daftar event gratis 201.
	base, _ := platform.ParseBaseURL("http://localhost:3017")
	iss, err := authn.NewIssuer("j1:"+strings.Repeat("cd", 32), base.String(), base.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	codeKey, err := authn.ParseKey("AUTH_CODE_KEY", codeHex)
	if err != nil {
		t.Fatal(err)
	}
	dp := deps.Deps{Cfg: platform.Config{PublicBaseURL: base}, Log: log, DB: d, JWT: iss, Clock: deps.SystemClock{},
		HTTP: &http.Client{Timeout: 5 * time.Second}}
	svc, err := auth.New(dp, auth.Config{BaseURL: base, AuthCodeKey: codeKey})
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Use(authn.Authenticate(iss, auth.NewLoader(pg.App, nil)))
	reg := httpx.NewRegistrar(r, authn.Guards(org.NewMembership(d)))
	svc.Mount(reg)
	registration.Register(reg, dp)
	if err := reg.CheckPolicies(); err != nil {
		t.Fatal(err)
	}
	do := func(method, path, token string, body any) (int, map[string]any) {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	const email, pw = "peserta.nyata@example.org", "kata-sandi-peserta-nyata"
	if code, body := do("POST", "/auth/register", "", map[string]any{"email": email, "password": pw, "full_name": "Peserta Nyata",
		"adult_confirmed": true, "privacy_notice_version": n.Version}); code != http.StatusAccepted {
		t.Fatalf("register tanpa seed: %d %v", code, body)
	}
	var codeID string
	var enc []byte
	if err := pg.App.QueryRow(ctx, `SELECT c.id::text, c.code_enc FROM auth_codes c JOIN users u ON u.id = c.user_id
		WHERE u.email = $1 AND c.purpose = 'verify' AND c.used_at IS NULL ORDER BY c.created_at DESC LIMIT 1`, email).Scan(&codeID, &enc); err != nil {
		t.Fatalf("OTP verifikasi: %v", err)
	}
	otp, err := authn.OpenCode(codeKey, uuid.MustParse(codeID), enc)
	if err != nil {
		t.Fatal(err)
	}
	if code, body := do("POST", "/auth/verify-email", "", map[string]any{"email": email, "code": otp}); code != http.StatusOK {
		t.Fatalf("verifikasi email: %d %v", code, body)
	}
	code, body := do("POST", "/auth/login", "", map[string]any{"email": email, "password": pw})
	token, _ := body["access_token"].(string)
	if code != http.StatusOK || token == "" {
		t.Fatalf("login: %d %v", code, body)
	}

	var orgID, eventID string
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ('bem-nyata', 'BEM Nyata', 'BEMN') RETURNING id::text`).
		Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO events (org_id, slug, title, status, starts_at, ends_at, capacity, price_idr, published_at)
		VALUES ($1, 'seminar-tanpa-seed', 'Seminar Tanpa Seed', 'published', now() + interval '2 days', now() + interval '2 days 3 hours', 50, 0, now())
		RETURNING id::text`, orgID).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	if code, body := do("POST", "/events/"+eventID+"/registrations", token, map[string]any{"adult_confirmed": true,
		"privacy_notice_version": n.Version}); code != http.StatusCreated || body["status"] != "confirmed" {
		t.Fatalf("daftar event tanpa seed: %d %v", code, body)
	}
	var consents int
	if err := pg.App.QueryRow(ctx, `SELECT count(*) FROM consents c JOIN users u ON u.id = c.user_id
		WHERE u.email = $1 AND c.purpose = 'privacy_notice' AND c.notice_version = $2`, email, n.Version).Scan(&consents); err != nil {
		t.Fatal(err)
	}
	if consents != 2 {
		t.Fatalf("consent privacy_notice versi %s = %d, mau 2 (register + event)", n.Version, consents)
	}
}
