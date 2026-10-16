//go:build integration

package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// Akun admin yang didaftarkan lebih dulu oleh pihak lain (belum terverifikasi) tidak boleh
// diverifikasi, dipromosikan, atau diganti sandinya oleh seed (SEC-SEED-ADMIN).
func TestSeedDoesNotHijackPreRegisteredAdmin(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	const victim = "admin-korban@example.org"
	const attackerHash = "$argon2id$v=19$m=65536,t=1,p=2$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g" // gitleaks:allow hash palsu tes
	if _, err := pg.App.Exec(ctx, `INSERT INTO users (email, full_name, role, password_hash, created_via)
		VALUES ($1, 'Penyerang', 'participant', $2, 'password')`, victim, attackerHash); err != nil {
		t.Fatalf("siapkan akun penyerang: %v", err)
	}
	env := map[string]string{
		"DATABASE_URL":   pg.AppDSN,
		"DEMO_PASSWORD":  "sandi-demo-panjang-sekali",
		"AUDIT_HMAC_KEY": "k1:" + strings.Repeat("ab", 32),
		"ADMIN_EMAILS":   victim,
	}
	err := run(ctx, func(k string) string { return env[k] }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil || !strings.Contains(err.Error(), "belum terverifikasi") {
		t.Fatalf("seed harus gagal keras untuk akun admin pra-ada yang belum terverifikasi, err = %v", err)
	}
	var verified bool
	var role, hash string
	if err := pg.App.QueryRow(ctx, `SELECT email_verified_at IS NOT NULL, role, password_hash FROM users WHERE email = $1`, victim).
		Scan(&verified, &role, &hash); err != nil {
		t.Fatal(err)
	}
	if verified || role == "admin" || hash != attackerHash {
		t.Fatalf("akun penyerang berubah: verified=%v role=%s hashSama=%v", verified, role, hash == attackerHash)
	}
	// Data demo lain tetap ter-seed (tx berhasil, galat dilaporkan setelahnya).
	var n int
	if err := pg.App.QueryRow(ctx, `SELECT count(*) FROM organizations`).Scan(&n); err != nil || n < 2 {
		t.Fatalf("organisasi demo tidak ter-seed: n=%d err=%v", n, err)
	}
}
