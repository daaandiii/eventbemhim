//go:build integration

package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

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
		"DEMO_MODE":       "true",
		"PUBLIC_BASE_URL": "http://127.0.0.1:3017",
		"DATABASE_URL":    pg.AppDSN,
		"DEMO_PASSWORD":   "sandi-demo-panjang-sekali",
		"AUDIT_HMAC_KEY":  "k1:" + strings.Repeat("ab", 32),
		"ADMIN_EMAILS":    victim,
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

// Data demo lengkap (PLAN §10.7) dan idempotensi: seed dua kali, angka tetap.
func TestSeedDemoDataComplete(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	env := map[string]string{
		"DEMO_MODE":       "true",
		"PUBLIC_BASE_URL": "http://127.0.0.1:3017",
		"DATABASE_URL":    pg.AppDSN,
		"DEMO_PASSWORD":   "sandi-demo-panjang-sekali",
		"AUDIT_HMAC_KEY":  "k1:" + strings.Repeat("cd", 32),
		"ADMIN_EMAILS":    "admin@example.com",
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	type snapshot map[string]int64
	take := func() snapshot {
		s := snapshot{}
		q := map[string]string{
			"a_confirmed":    `SELECT count(*) FROM registrations r JOIN events e ON e.id = r.event_id WHERE e.slug = 'seminar-nasional-bem' AND r.status = 'confirmed'`,
			"a_pending":      `SELECT count(*) FROM registrations r JOIN events e ON e.id = r.event_id WHERE e.slug = 'seminar-nasional-bem' AND r.status = 'pending_payment' AND r.hold_until > now()`,
			"a_expired":      `SELECT count(*) FROM registrations r JOIN events e ON e.id = r.event_id WHERE e.slug = 'seminar-nasional-bem' AND r.status = 'expired'`,
			"a_attended":     `SELECT count(*) FROM attendances a JOIN events e ON e.id = a.event_id WHERE e.slug = 'seminar-nasional-bem'`,
			"a_tickets":      `SELECT count(*) FROM tickets t JOIN events e ON e.id = t.event_id WHERE e.slug = 'seminar-nasional-bem'`,
			"a_used":         `SELECT count(*) FROM tickets t JOIN events e ON e.id = t.event_id WHERE e.slug = 'seminar-nasional-bem' AND t.status = 'used'`,
			"a_paid":         `SELECT count(*) FROM payments p JOIN events e ON e.id = p.event_id WHERE e.slug = 'seminar-nasional-bem' AND p.status = 'PAID' AND p.provider = 'seed' AND p.simulated`,
			"a_payments":     `SELECT count(*) FROM payments p JOIN events e ON e.id = p.event_id WHERE e.slug = 'seminar-nasional-bem'`,
			"a_non_seed_pay": `SELECT count(*) FROM payments WHERE provider <> 'seed' OR NOT simulated`,
			"a_net":          `SELECT COALESCE(sum(CASE WHEN l.direction = 'in' THEN l.amount ELSE -l.amount END), 0) FROM ledger_entries l JOIN events e ON e.id = l.event_id WHERE e.slug = 'seminar-nasional-bem'`,
			"a_income":       `SELECT count(*) FROM ledger_entries l JOIN events e ON e.id = l.event_id WHERE e.slug = 'seminar-nasional-bem' AND l.kind = 'ticket_income'`,
			"a_sponsor":      `SELECT count(*) FROM ledger_entries l JOIN events e ON e.id = l.event_id WHERE e.slug = 'seminar-nasional-bem' AND l.kind = 'sponsor'`,
			"a_expense":      `SELECT count(*) FROM ledger_entries l JOIN events e ON e.id = l.event_id WHERE e.slug = 'seminar-nasional-bem' AND l.kind = 'expense' AND l.reverses_entry_id IS NULL`,
			"a_reversal":     `SELECT count(*) FROM ledger_entries l JOIN events e ON e.id = l.event_id WHERE e.slug = 'seminar-nasional-bem' AND l.reverses_entry_id IS NOT NULL`,
			"a_ongoing":      `SELECT count(*) FROM events WHERE slug = 'seminar-nasional-bem' AND starts_at < now() AND ends_at > now() + interval '7 hours'`,
			"c_seats":        `SELECT e.capacity - count(r.id) FILTER (WHERE r.status IN ('pending_payment','confirmed')) FROM events e LEFT JOIN registrations r ON r.event_id = e.id WHERE e.slug = 'talkshow-karier-bem' GROUP BY e.capacity`,
			"d_closed":       `SELECT count(*) FROM events WHERE slug = 'webinar-keamanan-siber-hima' AND status = 'closed' AND ends_at < now()`,
			"d_regs":         `SELECT count(*) FROM registrations r JOIN events e ON e.id = r.event_id WHERE e.slug = 'webinar-keamanan-siber-hima'`,
			"d_attended":     `SELECT count(*) FROM attendances a JOIN events e ON e.id = a.event_id WHERE e.slug = 'webinar-keamanan-siber-hima'`,
			"d_certs":        `SELECT count(*) FROM certificates c JOIN events e ON e.id = c.event_id WHERE e.slug = 'webinar-keamanan-siber-hima' AND c.revoked_at IS NULL`,
			"d_cert_files":   `SELECT count(*) FROM certificate_files f JOIN certificates c ON c.id = f.certificate_id WHERE f.pdf IS NOT NULL`,
			"d_demo_cert":    `SELECT count(*) FROM certificates c JOIN users u ON u.id = c.user_id WHERE u.email = 'peserta@example.com'`,
			"b_unsynced":     `SELECT count(*) FROM tickets t JOIN events e ON e.id = t.event_id WHERE e.slug = 'workshop-git-hima' AND t.absensi_synced_version < t.version AND t.last_sync_error IS NOT NULL`,
			"dlq_outbox":     `SELECT count(*) FROM outbox WHERE event_type = 'ticket.revoked' AND aggregate_type = 'seed'`,
			"audit_seed":     `SELECT count(*) FROM audit_log WHERE source_system = 'seed'`,
			"non_example":    `SELECT count(*) FROM users WHERE email NOT LIKE '%@example.com'`,
			"users":          `SELECT count(*) FROM users`,
			// Baris notice dari migrasi 00080 tidak berubah; consent demo merujuknya.
			"notices": `SELECT count(*) FROM privacy_notices`,
			"notice_v1": `SELECT count(*) FROM privacy_notices WHERE version = '` + notice.Version + `' AND sha256 = '` + notice.SHA256() +
				`' AND effective_at = '` + notice.EffectiveAt.Format(time.RFC3339) + `'`,
			"consents_v1": `SELECT count(*) FROM consents WHERE notice_version = '` + notice.Version + `'`,
			// Persetujuan tingkat akun untuk akun demo inti (GET /me tidak meminta persetujuan).
			"demo_account_consent": `SELECT count(*) FROM consents c JOIN users u ON u.id = c.user_id
				WHERE u.email = 'peserta@example.com' AND c.purpose = 'privacy_notice' AND c.event_id IS NULL AND c.granted`,
		}
		for k, sql := range q {
			var n int64
			if err := pg.App.QueryRow(ctx, sql).Scan(&n); err != nil {
				t.Fatalf("%s: %v", k, err)
			}
			s[k] = n
		}
		return s
	}
	if err := run(ctx, func(k string) string { return env[k] }, log); err != nil {
		t.Fatalf("seed pertama: %v", err)
	}
	first := take()
	want := map[string]int64{
		"a_confirmed": 95, "a_pending": 10, "a_expired": 15, "a_attended": 87, "a_tickets": 95, "a_used": 87,
		"a_paid": 95, "a_payments": 120, "a_non_seed_pay": 0, "a_net": expectedEventANet(25000), "a_income": 95,
		"a_sponsor": 2, "a_expense": 3, "a_reversal": 1, "a_ongoing": 1, "c_seats": 2,
		"d_closed": 1, "d_regs": 30, "d_attended": 26, "d_certs": 26, "d_cert_files": 26, "d_demo_cert": 1,
		"b_unsynced": 1, "dlq_outbox": 1, "non_example": 0, "notices": 1, "notice_v1": 1, "demo_account_consent": 1,
	}
	if first["consents_v1"] == 0 {
		t.Error("consent demo harus merujuk notice versi 1.0")
	}
	for k, v := range want {
		if first[k] != v {
			t.Errorf("%s = %d, mau %d", k, first[k], v)
		}
	}
	if first["audit_seed"] < 300 {
		t.Errorf("audit source_system=seed terlalu sedikit: %d", first["audit_seed"])
	}
	// Rantai audit tetap utuh setelah ratusan entri seed.
	if err := run(ctx, func(k string) string { return env[k] }, log); err != nil {
		t.Fatalf("seed kedua: %v", err)
	}
	second := take()
	for k, v := range first {
		if k == "audit_seed" {
			continue // seed ulang boleh menambah jejak audit org/user
		}
		if second[k] != v {
			t.Errorf("tidak idempoten: %s %d -> %d", k, v, second[k])
		}
	}
}
