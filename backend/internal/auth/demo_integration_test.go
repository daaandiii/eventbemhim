//go:build integration

package auth_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Kill-switch akun demo (BL-13): dengan DEMO_MODE=false akun is_demo (sandi demo
// bersama) tidak bisa masuk lewat sandi maupun Google, tidak bisa refresh, dan access
// token yang masih beredar langsung ditolak. Pesan sama dengan kredensial salah.
func TestDemoAccountKillSwitch(t *testing.T) {
	e := setup(t, nil)
	ctx := context.Background()
	const demoEmail = "panitia.demo@example.com"
	hash, err := authn.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	var demoID string
	if err := e.pool.QueryRow(ctx, `INSERT INTO users (email, full_name, email_verified_at, password_hash, created_via, is_demo)
		VALUES ($1, 'Panitia Demo', now(), $2, 'seed', true) RETURNING id::text`, demoEmail, hash).Scan(&demoID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO identities (user_id, provider, subject, email) VALUES ($1::uuid, 'google', 'g-demo', $2)`,
		demoID, demoEmail); err != nil {
		t.Fatal(err)
	}

	// DEMO_MODE=true (stack demo): akun demo berfungsi normal.
	e.mount(true)
	access, rt := e.login(demoEmail, password)
	mustStatus(t, e.do("GET", "/api/v1/me", nil, bearer(access)), 200, "me akun demo saat DEMO_MODE=true")

	// DEMO_MODE=false: semua jalur ditolak.
	e.mount(false)
	mustStatus(t, e.do("GET", "/api/v1/me", nil, bearer(access)), 401, "access token demo yang masih beredar")
	rec := e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, rt))
	mustStatus(t, rec, 401, "refresh akun demo")
	if v, ok := setCookie(rec, refreshName); !ok || v != "" {
		t.Fatal("refresh yang ditolak harus menghapus cookie refresh")
	}
	r1 := e.do("POST", "/api/v1/auth/login", map[string]any{"email": demoEmail, "password": password})
	r2 := e.do("POST", "/api/v1/auth/login", map[string]any{"email": "tidakada@example.com", "password": password})
	mustStatus(t, r1, 401, "login akun demo")
	mustStatus(t, r2, 401, "login akun tidak ada")
	var p1, p2 map[string]any
	_ = json.Unmarshal(r1.Body.Bytes(), &p1)
	_ = json.Unmarshal(r2.Body.Bytes(), &p2)
	if p1["code"] != p2["code"] || p1["detail"] != p2["detail"] {
		t.Fatalf("penolakan akun demo harus generik: %v vs %v", p1, p2)
	}
	if _, ok := setCookie(r1, refreshName); ok {
		t.Fatal("login demo yang ditolak tidak boleh menyetel cookie refresh")
	}
	g := e.googleLogin(map[string]any{"sub": "g-demo", "email": demoEmail, "email_verified": true, "name": "Panitia Demo"})
	expectRedirect(t, g, "http://localhost:3017/login?error=account_unavailable")
	if _, ok := setCookie(g, refreshName); ok {
		t.Fatal("login Google akun demo yang ditolak tidak boleh menyetel cookie refresh")
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.login.failed' AND details->>'reason' = 'demo_disabled'`); n != 1 {
		t.Fatalf("audit login demo ditolak = %d, mau 1", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.google.rejected' AND details->>'reason' = 'demo_disabled'`); n != 1 {
		t.Fatalf("audit Google demo ditolak = %d, mau 1", n)
	}
	if n := e.count(`SELECT failed_login_count FROM users WHERE email = $1`, demoEmail); n != 0 {
		t.Fatalf("penolakan demo tidak boleh menambah hitungan gagal login: %d", n)
	}

	// Akun biasa tidak terpengaruh DEMO_MODE=false.
	tok, _ := e.verifiedUser("biasa@example.com")
	mustStatus(t, e.do("GET", "/api/v1/me", nil, bearer(tok)), 200, "akun biasa saat DEMO_MODE=false")

	// Kembali ke DEMO_MODE=true: akun demo bisa masuk lagi (data tidak diubah).
	e.mount(true)
	e.login(demoEmail, password)
}

// Temuan review BL-13: seed memberi akun ADMIN_EMAILS sandi demo bersama
// (DEMO_PASSWORD) dengan is_demo=false. Di instans non-demo sandi bersama itu
// ditolak seperti sandi salah untuk akun mana pun; login Google dan sandi
// pribadi hasil atur ulang sandi tetap berfungsi.
func TestSharedDemoPasswordKillSwitch(t *testing.T) {
	const seedAdmin = "admin.nyata@kampus.example"
	const demoPW = "sandi-demo-bersama-12345"
	const ownPW = "sandi-pribadi-admin-12345"
	e := setup(t, []string{seedAdmin})
	ctx := context.Background()
	hash, err := authn.HashPassword(demoPW)
	if err != nil {
		t.Fatal(err)
	}
	var adminID string
	if err := e.pool.QueryRow(ctx, `INSERT INTO users (email, full_name, role, email_verified_at, password_hash, created_via, is_demo, adult_confirmed_at)
		VALUES ($1, 'Admin 1', 'admin', now(), $2, 'seed', false, now()) RETURNING id::text`, seedAdmin, hash).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO identities (user_id, provider, subject, email) VALUES ($1::uuid, 'google', 'g-admin-seed', $2)`,
		adminID, seedAdmin); err != nil {
		t.Fatal(err)
	}
	e.cfg.DemoPassword = platform.Secret(demoPW)

	// DEMO_MODE=true (stack demo): admin buatan seed masuk dengan sandi demo.
	e.mount(true)
	tok, _ := e.login(seedAdmin, demoPW)
	mustStatus(t, e.do("GET", "/api/v1/admin/users", nil, bearer(tok)), 200, "admin seed saat DEMO_MODE=true")

	// DEMO_MODE=false: sandi demo bersama = sandi salah (pesan, kode, dan hitungan gagal sama).
	e.mount(false)
	r1 := e.do("POST", "/api/v1/auth/login", map[string]any{"email": seedAdmin, "password": demoPW})
	r2 := e.do("POST", "/api/v1/auth/login", map[string]any{"email": seedAdmin, "password": "tebakan-yang-salah-123"}) // gitleaks:allow (sandi palsu khusus tes)
	mustStatus(t, r1, 401, "login admin seed dengan sandi demo")
	mustStatus(t, r2, 401, "login admin seed dengan sandi salah")
	var p1, p2 map[string]any
	_ = json.Unmarshal(r1.Body.Bytes(), &p1)
	_ = json.Unmarshal(r2.Body.Bytes(), &p2)
	if p1["code"] != p2["code"] || p1["detail"] != p2["detail"] {
		t.Fatalf("penolakan sandi demo harus sama dengan sandi salah: %v vs %v", p1, p2)
	}
	if _, ok := setCookie(r1, refreshName); ok {
		t.Fatal("login sandi demo yang ditolak tidak boleh menyetel cookie refresh")
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.login.failed' AND details->>'reason' = 'demo_password'`); n != 1 {
		t.Fatalf("audit sandi demo ditolak = %d, mau 1", n)
	}
	if n := e.count(`SELECT failed_login_count FROM users WHERE email = $1`, seedAdmin); n != 2 {
		t.Fatalf("hitungan gagal = %d, mau 2 (sandi demo dihitung seperti sandi salah)", n)
	}

	// Login Google akun yang sama tetap bisa: bukan sandi bersama.
	g := e.googleLogin(map[string]any{"sub": "g-admin-seed", "email": seedAdmin, "email_verified": true, "name": "Admin 1"})
	gRT, ok := setCookie(g, refreshName)
	if !ok {
		t.Fatalf("login Google admin seed: %d %s", g.Code, g.Header().Get("Location"))
	}
	rec := e.do("POST", "/api/v1/auth/refresh", nil, cookie(refreshName, gRT))
	mustStatus(t, rec, 200, "refresh sesi Google admin seed")
	var tr struct {
		AccessToken string `json:"access_token"`
		User        struct {
			IsAdmin bool `json:"is_admin"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	if !tr.User.IsAdmin {
		t.Fatalf("sesi Google admin seed harus admin: %s", rec.Body.String())
	}
	mustStatus(t, e.do("GET", "/api/v1/admin/users", nil, bearer(tr.AccessToken)), 200, "admin seed lewat Google")

	// Atur ulang sandi lewat OTP: sandi pribadi bisa dipakai di instans non-demo.
	mustStatus(t, e.do("POST", "/api/v1/auth/forgot-password", map[string]any{"email": seedAdmin}), 202, "forgot admin seed")
	mustStatus(t, e.do("POST", "/api/v1/auth/reset-password", map[string]any{"email": seedAdmin, "code": e.latestCode(seedAdmin, "reset"),
		"new_password": ownPW}), 200, "reset admin seed")
	own, _ := e.login(seedAdmin, ownPW)
	mustStatus(t, e.do("GET", "/api/v1/admin/users", nil, bearer(own)), 200, "admin seed dengan sandi pribadi")
	mustStatus(t, e.do("POST", "/api/v1/auth/login", map[string]any{"email": seedAdmin, "password": demoPW}), 401, "sandi demo lama")

	// Akun lain dengan sandi berbeda tidak terpengaruh.
	other, _ := e.verifiedUser("peserta.biasa@example.com")
	mustStatus(t, e.do("GET", "/api/v1/me", nil, bearer(other)), 200, "akun biasa saat DEMO_MODE=false")
}
