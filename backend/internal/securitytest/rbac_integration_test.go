//go:build integration

package securitytest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"
)

func addMemberRole(t *testing.T, org, user, role string) {
	t.Helper()
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO org_members (org_id, user_id, role) VALUES ($1::uuid, $2::uuid, $3)`, org, user, role); err != nil {
		t.Fatal(err)
	}
}

// adminActor memakai akun admin efektif bersama (dibuat sekali per suite).
func adminActor(t *testing.T) actor {
	t.Helper()
	id := one(t, `SELECT id::text FROM users WHERE email = $1`, adminEmailOrCreate(t))
	tok, _, err := s.iss.Sign(uuid.MustParse(id), 0)
	if err != nil {
		t.Fatal(err)
	}
	return actor{id: id, tok: tok}
}

func adminToken(t *testing.T) string { t.Helper(); return adminActor(t).tok }

// TestSecurity_RBACMatrix (BL-60): peran panitia per org untuk rute
// representatif tiap kelompok matriks. Diizinkan = lolos pemeriksaan peran
// (GET 200; tulis dengan body kosong boleh 4xx validasi, tetapi bukan
// 401/403/404); tidak diizinkan = 403 FORBIDDEN_ROLE; non-anggota = 404.
func TestSecurity_RBACMatrix(t *testing.T) {
	org := newOrg(t)
	ev := newEvent(t, org, true)
	toks := map[string]string{}
	ids := map[string]string{}
	for _, role := range []string{"ketua", "bendahara", "sekretaris", "gerbang", "anggota"} {
		u := newUser(t, "")
		addMemberRole(t, org, u.id, role)
		toks[role], ids[role] = u.tok, u.id
	}
	toks["bukan-anggota"] = newUser(t, "").tok
	toks["admin"] = adminToken(t)

	o := "/api/v1/orgs/" + org
	e := o + "/events/" + ev
	all := "ketua bendahara sekretaris gerbang anggota"
	routes := []struct {
		method, path string
		body         any
		allowed      string
	}{
		{"GET", o + "/dashboard", nil, all},
		{"GET", o + "/members", nil, all},
		{"GET", e + "/participants", nil, all},
		{"GET", o + "/ledger", nil, all},
		{"GET", o + "/ledger/export", nil, "ketua bendahara"},
		{"POST", o + "/ledger/payout", map[string]any{}, "ketua bendahara"},
		{"POST", o + "/refunds/" + uuid.NewV7().String() + "/decide", map[string]any{}, "ketua bendahara"},
		{"GET", o + "/payments/review", nil, "ketua bendahara"},
		{"GET", e + "/participants/export", nil, "ketua sekretaris"},
		{"POST", e + "/announcements", map[string]any{}, "ketua sekretaris"},
		{"PATCH", e, map[string]any{"capacity": -1}, "ketua sekretaris"},
		{"POST", e + "/attendances/manual", map[string]any{}, "ketua gerbang"},
		{"POST", e + "/gates", map[string]any{}, "ketua gerbang"},
		{"POST", e + "/walkins", map[string]any{}, "ketua bendahara gerbang"},
		{"POST", e + "/cancel", map[string]any{}, "ketua"},
		{"POST", e + "/close", map[string]any{"confirm": false}, "ketua"},
		{"GET", o + "/audit", nil, "ketua"},
		{"PATCH", o + "/members/" + ids["anggota"], map[string]any{"role": "anggota"}, "ketua"},
	}
	for _, rt := range routes {
		allowed := map[string]bool{"admin": true}
		for _, r := range splitFields(rt.allowed) {
			allowed[r] = true
		}
		for who, tok := range toks {
			rec := do(t, rt.method, rt.path, tok, rt.body)
			what := who + " " + rt.method + " " + rt.path
			switch {
			case who == "bukan-anggota":
				want(t, rec, http.StatusNotFound, what)
			case !allowed[who]:
				want(t, rec, http.StatusForbidden, what)
				var p struct{ Code string }
				_ = json.Unmarshal(rec.Body.Bytes(), &p)
				if p.Code != "FORBIDDEN_ROLE" || rec.Header().Get("Content-Type") != "application/problem+json" {
					t.Errorf("%s: problem %q %s", what, p.Code, rec.Header().Get("Content-Type"))
				}
			case rt.method == "GET":
				want(t, rec, http.StatusOK, what)
			default:
				// 404 hanya wajar untuk objek acak (refund yang tidak ada).
				if rec.Code == 401 || rec.Code == 403 || (rec.Code == 404 && !strings.Contains(rt.path, "/refunds/")) {
					t.Errorf("%s: status %d, mau lolos pemeriksaan peran; body=%.300s", what, rec.Code, rec.Body.String())
				}
			}
		}
	}
	// Admin non-anggota diaudit (perilaku lama tetap).
	if n := count(t, `SELECT count(*) FROM audit_log WHERE action = 'admin.cross_org_access' AND org_id = $1::uuid`, org); n == 0 {
		t.Error("akses admin lintas org harus diaudit")
	}
}

// TestSecurity_RBACCancelViaPatch (BL-60): PATCH status=cancelled tidak boleh
// menjadi jalan pintas pembatalan bagi sekretaris (POST .../cancel = ketua saja).
func TestSecurity_RBACCancelViaPatch(t *testing.T) {
	org := newOrg(t)
	ev := newEvent(t, org, true)
	sek, ket := newUser(t, ""), newUser(t, "")
	addMemberRole(t, org, sek.id, "sekretaris")
	addMemberRole(t, org, ket.id, "ketua")
	path := "/api/v1/orgs/" + org + "/events/" + ev
	ver := func() int { return count(t, `SELECT version FROM events WHERE id = $1::uuid`, ev) }
	rec := do(t, "PATCH", path, sek.tok, map[string]any{"status": "cancelled", "version": ver()})
	want(t, rec, http.StatusForbidden, "sekretaris PATCH status=cancelled")
	if n := count(t, `SELECT count(*) FROM events WHERE id = $1::uuid AND status = 'cancelled'`, ev); n != 0 {
		t.Fatal("event tidak boleh berubah jadi cancelled oleh sekretaris")
	}
	// Sekretaris tetap boleh mengedit field biasa.
	rec = do(t, "PATCH", path, sek.tok, map[string]any{"capacity": -1, "version": ver()})
	if rec.Code == http.StatusForbidden {
		t.Fatalf("sekretaris edit biasa tidak boleh 403: %s", rec.Body.String())
	}
	rec = do(t, "PATCH", path, ket.tok, map[string]any{"status": "cancelled", "version": ver()})
	if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnprocessableEntity {
		t.Fatalf("ketua PATCH status=cancelled tidak boleh 403: %s", rec.Body.String())
	}
}

func splitFields(s string) []string {
	var out []string
	cur := ""
	for _, c := range s + " " {
		if c == ' ' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
			continue
		}
		cur += string(c)
	}
	return out
}

// TestSecurity_OrgMembersAPI (BL-60): kelola anggota oleh ketua, invarian
// minimal satu ketua, audit, dan peran di /me.
func TestSecurity_OrgMembersAPI(t *testing.T) {
	org := newOrg(t)
	ketua := newUser(t, "")
	addMemberRole(t, org, ketua.id, "ketua")
	base := "/api/v1/orgs/" + org + "/members"

	calon := newUser(t, "calon-"+tag()+"@example.test")
	email := one(t, `SELECT email::text FROM users WHERE id = $1::uuid`, calon.id)
	unverified := "belum-" + tag() + "@example.test"
	one(t, `INSERT INTO users (email, full_name) VALUES ($1, 'Belum Verifikasi') RETURNING id::text`, unverified)

	want(t, do(t, "POST", base, ketua.tok, map[string]string{"email": unverified, "role": "anggota"}), 422, "email belum terverifikasi")
	want(t, do(t, "POST", base, ketua.tok, map[string]string{"email": email, "role": "bos"}), 422, "peran tidak valid")
	rec := do(t, "POST", base, ketua.tok, map[string]string{"email": email, "role": "sekretaris"})
	want(t, rec, http.StatusCreated, "tambah sekretaris")
	var m struct {
		UserID string `json:"user_id"`
		Role   string `json:"role"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if m.UserID != calon.id || m.Role != "sekretaris" {
		t.Fatalf("anggota baru: %+v", m)
	}
	want(t, do(t, "POST", base, ketua.tok, map[string]string{"email": email, "role": "anggota"}), 409, "duplikat")

	// Sekretaris tidak boleh mengelola anggota, tetapi boleh melihat.
	want(t, do(t, "GET", base, calon.tok, nil), 200, "sekretaris lihat anggota")
	want(t, do(t, "PATCH", base+"/"+calon.id, calon.tok, map[string]string{"role": "ketua"}), 403, "sekretaris naikkan diri")
	want(t, do(t, "DELETE", base+"/"+ketua.id, calon.tok, nil), 403, "sekretaris keluarkan ketua")

	// /me membawa peran per org.
	rec = do(t, "GET", "/api/v1/me", calon.tok, nil)
	want(t, rec, 200, "me")
	var me struct {
		Memberships []struct {
			OrgID string `json:"org_id"`
			Role  string `json:"role"`
		} `json:"memberships"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	var roleMe string
	for _, x := range me.Memberships {
		if x.OrgID == org {
			roleMe = x.Role
		}
	}
	if roleMe != "sekretaris" {
		t.Errorf("me.memberships role = %q; body=%.300s", roleMe, rec.Body.String())
	}

	// Ketua terakhir tidak bisa diturunkan atau dikeluarkan.
	for _, rec := range []*testRec{
		{do(t, "PATCH", base+"/"+ketua.id, ketua.tok, map[string]string{"role": "anggota"}), "turunkan ketua terakhir"},
		{do(t, "DELETE", base+"/"+ketua.id, ketua.tok, nil), "keluarkan ketua terakhir"},
	} {
		want(t, rec.r, http.StatusConflict, rec.what)
		var p struct{ Code string }
		_ = json.Unmarshal(rec.r.Body.Bytes(), &p)
		if p.Code != "LAST_KETUA" {
			t.Errorf("%s: code %q", rec.what, p.Code)
		}
	}
	// Naikkan sekretaris jadi ketua, lalu ketua lama boleh turun dan dikeluarkan.
	want(t, do(t, "PATCH", base+"/"+calon.id, ketua.tok, map[string]string{"role": "ketua"}), 200, "naikkan jadi ketua")
	want(t, do(t, "PATCH", base+"/"+ketua.id, ketua.tok, map[string]string{"role": "bendahara"}), 200, "ketua lama turun")
	want(t, do(t, "PATCH", base+"/"+ketua.id, ketua.tok, map[string]string{"role": "ketua"}), 403, "bendahara tak bisa naik sendiri")
	want(t, do(t, "DELETE", base+"/"+ketua.id, calon.tok, nil), 204, "ketua baru keluarkan bendahara")
	want(t, do(t, "DELETE", base+"/"+ketua.id, calon.tok, nil), 404, "keluarkan dua kali")
	want(t, do(t, "GET", base, ketua.tok, nil), 404, "mantan anggota tidak melihat org")

	for action, wantN := range map[string]int{"org.member_added": 1, "org.member_role_changed": 2, "org.member_removed": 1} {
		if n := count(t, `SELECT count(*) FROM audit_log WHERE action = $1 AND org_id = $2::uuid`, action, org); n != wantN {
			t.Errorf("audit %s = %d, mau %d", action, n, wantN)
		}
	}
	if n := count(t, `SELECT count(*) FROM org_members WHERE org_id = $1::uuid AND role = 'ketua'`, org); n != 1 {
		t.Errorf("ketua tersisa %d", n)
	}

	// Admin: tambah tanpa peran ke org kosong menjadi ketua.
	org2 := newOrg(t)
	u := newUser(t, "")
	em := one(t, `SELECT email::text FROM users WHERE id = $1::uuid`, u.id)
	rec = do(t, "POST", "/api/v1/admin/orgs/"+org2+"/members", adminToken(t), map[string]string{"email": em})
	want(t, rec, http.StatusCreated, "admin tambah anggota pertama")
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if m.Role != "ketua" {
		t.Errorf("anggota pertama dari admin harus ketua, dapat %q", m.Role)
	}
}

type testRec struct {
	r    *httptest.ResponseRecorder
	what string
}
