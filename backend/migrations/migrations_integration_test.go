//go:build integration

package migrations_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// Satu kontainer untuk semua subtes; up/down/up dijalankan terakhir karena menghapus data.
func TestSchemaIntegration(t *testing.T) {
	pg := testutil.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	owner := testutil.Conn(t, pg.OwnerDSN)

	var orgID string
	if err := owner.QueryRow(ctx,
		`INSERT INTO organizations (slug, name, short_code) VALUES ('bem-unipi', 'BEM UNIPI', 'BEM') RETURNING id`,
	).Scan(&orgID); err != nil {
		t.Fatalf("insert org: %v", err)
	}

	t.Run("audit_head_awal", func(t *testing.T) {
		var seq int64
		var mac []byte
		if err := pg.App.QueryRow(ctx, `SELECT seq, last_mac FROM audit_head WHERE id = 1`).Scan(&seq, &mac); err != nil {
			t.Fatal(err)
		}
		if seq != 0 || !bytes.Equal(mac, make([]byte, 32)) {
			t.Fatalf("audit_head awal = (%d, %x), mau (0, 32 byte nol)", seq, mac)
		}
		// App wajib bisa UPDATE audit_head (flush audit).
		tx, err := pg.App.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `UPDATE audit_head SET seq = seq + 1 WHERE id = 1`); err != nil {
			t.Fatalf("app UPDATE audit_head: %v", err)
		}
	})

	t.Run("app_insert_audit_dan_ledger", func(t *testing.T) {
		if _, err := pg.App.Exec(ctx, `INSERT INTO audit_log (seq, ts, kid, actor_type, source_system, action, details_text, prev_mac, mac)
			VALUES (1, now(), 'k1', 'system', 'core', 'test.insert', '{"a":1}', decode(repeat('00', 32), 'hex'), decode(repeat('11', 32), 'hex'))`); err != nil {
			t.Fatalf("app INSERT audit_log: %v", err)
		}
		var a string
		if err := pg.App.QueryRow(ctx, `SELECT details->>'a' FROM audit_log WHERE seq = 1`).Scan(&a); err != nil || a != "1" {
			t.Fatalf("kolom generated details = %q, err %v", a, err)
		}
		if _, err := pg.App.Exec(ctx, `INSERT INTO ledger_entries (org_id, amount, direction, kind, source_type, source_id)
			VALUES ($1, 25000, 'in', 'sponsor', 'manual', 'tes-1')`, orgID); err != nil {
			t.Fatalf("app INSERT ledger_entries: %v", err)
		}
		_, err := pg.App.Exec(ctx, `INSERT INTO ledger_entries (org_id, amount, direction, kind, source_type, source_id)
			VALUES ($1, 25000, 'in', 'sponsor', 'manual', 'tes-1')`, orgID)
		if testutil.PgCode(err) != testutil.CodeUniqueViolation {
			t.Fatalf("duplikat (kind, source_type, source_id): mau 23505, dapat %v", err)
		}
		_, err = pg.App.Exec(ctx, `INSERT INTO ledger_entries (org_id, amount, direction, kind, source_type, source_id)
			VALUES ($1, 0, 'in', 'sponsor', 'manual', 'tes-0')`, orgID)
		if testutil.PgCode(err) != testutil.CodeCheckViolation {
			t.Fatalf("amount 0: mau 23514, dapat %v", err)
		}
	})

	t.Run("app_ditolak_mutasi_append_only", func(t *testing.T) {
		for _, q := range []string{
			`UPDATE audit_log SET action = 'x'`,
			`DELETE FROM audit_log`,
			`TRUNCATE audit_log`,
			`UPDATE ledger_entries SET description = 'x'`,
			`DELETE FROM ledger_entries`,
			`TRUNCATE ledger_entries`,
		} {
			_, err := pg.App.Exec(ctx, q)
			if code := testutil.PgCode(err); code != testutil.CodeInsufficientPrivilege {
				t.Errorf("%s: mau 42501, dapat %q (%v)", q, code, err)
			}
		}
	})

	t.Run("trigger_menolak_owner", func(t *testing.T) {
		for _, q := range []string{
			`UPDATE audit_log SET action = 'x' WHERE seq = 1`,
			`DELETE FROM audit_log WHERE seq = 1`,
			`TRUNCATE audit_log`,
			`UPDATE ledger_entries SET description = 'x'`,
			`DELETE FROM ledger_entries`,
			`TRUNCATE ledger_entries`,
		} {
			_, err := owner.Exec(ctx, q)
			if code := testutil.PgCode(err); code != testutil.CodeRaiseException {
				t.Errorf("owner %s: mau P0001 dari trigger, dapat %q (%v)", q, code, err)
			}
		}
	})

	t.Run("constraint_inti_dan_view", func(t *testing.T) {
		var userID, eventID string
		if err := pg.App.QueryRow(ctx, `INSERT INTO users (email, full_name) VALUES ('Peserta@Example.com', 'Peserta') RETURNING id`).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		// citext: email unik tanpa membedakan huruf besar.
		if _, err := pg.App.Exec(ctx, `INSERT INTO users (email, full_name) VALUES ('peserta@example.com', 'X')`); testutil.PgCode(err) != testutil.CodeUniqueViolation {
			t.Fatalf("email citext unik: dapat %v", err)
		}
		if err := pg.App.QueryRow(ctx, `INSERT INTO events (org_id, title, starts_at, ends_at, capacity, price_idr, status)
			VALUES ($1, 'Seminar', now() + interval '1 day', now() + interval '1 day 3 hours', 100, 25000, 'published') RETURNING id`, orgID).Scan(&eventID); err != nil {
			t.Fatal(err)
		}
		var regID string
		if err := pg.App.QueryRow(ctx, `INSERT INTO registrations (event_id, org_id, user_id, amount_idr) VALUES ($1, $2, $3, 25000) RETURNING id`,
			eventID, orgID, userID).Scan(&regID); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.App.Exec(ctx, `INSERT INTO registrations (event_id, org_id, user_id) VALUES ($1, $2, $3)`, eventID, orgID, userID); testutil.PgCode(err) != testutil.CodeUniqueViolation {
			t.Fatalf("registrasi aktif ganda: dapat %v", err)
		}
		// org_id harus cocok dengan event (FK komposit).
		var otherOrg string
		if err := owner.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ('him-ti', 'HIM TI', 'HIMTI') RETURNING id`).Scan(&otherOrg); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.App.Exec(ctx, `INSERT INTO registrations (event_id, org_id, user_id, status) VALUES ($1, $2, $3, 'expired')`, eventID, otherOrg, userID); testutil.PgCode(err) != testutil.CodeForeignKeyViolation {
			t.Fatalf("org tidak cocok: dapat %v", err)
		}
		insPay := `INSERT INTO payments (registration_id, event_id, org_id, merchant_ref, method, amount) VALUES ($1, $2, $3, $4, 'QRIS', 25000) RETURNING id`
		var payID string
		if err := pg.App.QueryRow(ctx, insPay, regID, eventID, orgID, "EBH-0192f0a1b2c34d5e8f90a1b2c3d4e5f6").Scan(&payID); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.App.Exec(ctx, insPay, regID, eventID, orgID, "EBH-0192f0a1b2c34d5e8f90a1b2c3d4e5f7"); testutil.PgCode(err) != testutil.CodeUniqueViolation {
			t.Fatalf("attempt aktif ganda: dapat %v", err)
		}
		if _, err := pg.App.Exec(ctx, `UPDATE payments SET status = 'PAID', paid_at = now() WHERE id = $1`, payID); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.App.Exec(ctx, `UPDATE registrations SET status = 'confirmed', confirmed_payment_id = $2, confirmed_at = now() WHERE id = $1`, regID, payID); err != nil {
			t.Fatal(err)
		}
		insTicket := `INSERT INTO tickets (registration_id, event_id, org_id, user_id, code, short_code) VALUES ($1, $2, $3, $4, $5, $6)`
		if _, err := pg.App.Exec(ctx, insTicket, regID, eventID, orgID, userID, "0123456789ABCDEFGHJKMNPQRSTVWXYZ", "ILOU0000"); testutil.PgCode(err) != testutil.CodeCheckViolation {
			t.Fatalf("short_code non-Crockford: dapat %v", err)
		}
		if _, err := pg.App.Exec(ctx, insTicket, regID, eventID, orgID, userID, "0123456789ABCDEFGHJKMNPQRSTVWXYZ", "7K3M9P2Q"); err != nil {
			t.Fatal(err)
		}
		var stage string
		var synced bool
		if err := pg.App.QueryRow(ctx, `SELECT stage, pass_synced FROM v_registration_lifecycle WHERE registration_id = $1`, regID).Scan(&stage, &synced); err != nil {
			t.Fatal(err)
		}
		if stage != "ticket_issued" || synced {
			t.Fatalf("view: stage=%q pass_synced=%v, mau ticket_issued/false", stage, synced)
		}
		if _, err := pg.App.Exec(ctx, `UPDATE tickets SET absensi_synced_version = version WHERE registration_id = $1`, regID); err != nil {
			t.Fatal(err)
		}
		if err := pg.App.QueryRow(ctx, `SELECT stage FROM v_registration_lifecycle WHERE registration_id = $1`, regID).Scan(&stage); err != nil || stage != "pass_synced" {
			t.Fatalf("view setelah sinkron: %q, %v", stage, err)
		}
	})

	t.Run("up_down_up", func(t *testing.T) {
		if err := testutil.MigrateDownAll(ctx, pg.OwnerDSN); err != nil {
			t.Fatalf("down: %v", err)
		}
		var n int
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("setelah down masih ada %d tabel", n)
		}
		if err := testutil.MigrateUp(ctx, pg.OwnerDSN); err != nil {
			t.Fatalf("up ulang: %v", err)
		}
		var seq int64
		if err := pg.App.QueryRow(ctx, `SELECT seq FROM audit_head WHERE id = 1`).Scan(&seq); err != nil || seq != 0 {
			t.Fatalf("audit_head setelah up ulang: %d, %v", seq, err)
		}
		_, err := pg.App.Exec(ctx, `TRUNCATE audit_log`)
		if testutil.PgCode(err) != testutil.CodeInsufficientPrivilege {
			t.Fatalf("REVOKE harus berlaku lagi setelah up ulang: %v", err)
		}
	})
}
