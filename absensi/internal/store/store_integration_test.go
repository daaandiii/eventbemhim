//go:build integration

package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/daaandiii/eventbemhim/absensi/internal/testpg"
)

// Jalankan: go test -tags integration ./internal/store/ (testcontainers), atau
// ABSENSI_TEST_DATABASE_URL='postgres://...' untuk DB kosong yang sudah ada
// (tes membuat dan menghapus skema lewat migrasi).
func TestMigrateAndConstraints(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	dsn, stop, err := testpg.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Dua kali: migrasi harus idempoten.
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, dsn, logger); err != nil {
			t.Fatalf("Migrate #%d: %v", i+1, err)
		}
	}
	pool, err := OpenPool(ctx, dsn, logger)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	h := func(s string) []byte { b := sha256.Sum256([]byte(s)); return b[:] }

	var deviceID string
	err = pool.QueryRow(ctx, `INSERT INTO devices (event_ref, label, valid_from, valid_until)
		VALUES ('evt-1', 'Gerbang A', now() - interval '1 hour', now() + interval '1 hour') RETURNING id`).Scan(&deviceID)
	if err != nil {
		t.Fatalf("insert device: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO passes (ticket_ref, event_ref, code_hash, short_code, status, version, valid_from, valid_until)
		VALUES ('tkt-1', 'evt-1', $1, 'AB12CD34', 'active', 1, now() - interval '1 hour', now() + interval '1 hour')`, h("kode-1"))
	if err != nil {
		t.Fatalf("insert pass: %v", err)
	}

	// short_code di luar alfabet Crockford (huruf U) ditolak.
	_, err = pool.Exec(ctx, `INSERT INTO passes (ticket_ref, event_ref, code_hash, short_code, status, version, valid_from, valid_until)
		VALUES ('tkt-2', 'evt-1', $1, 'UUUUUUUU', 'active', 1, now(), now() + interval '1 hour')`, h("kode-2"))
	assertPgCode(t, err, "23514")

	insertScan := `INSERT INTO scans (device_id, client_scan_id, pass_id, event_ref, result, entry_method, scanned_at)
		VALUES ($1, gen_random_uuid(), 'tkt-1', 'evt-1', $2, 'qr', now())`
	if _, err := pool.Exec(ctx, insertScan, deviceID, "valid"); err != nil {
		t.Fatalf("scan valid pertama: %v", err)
	}
	// Unik parsial: scan 'valid' kedua untuk pass yang sama ditolak.
	_, err = pool.Exec(ctx, insertScan, deviceID, "valid")
	assertPgCode(t, err, "23505")
	// Hasil selain 'valid' boleh berulang.
	if _, err := pool.Exec(ctx, insertScan, deviceID, "duplikat"); err != nil {
		t.Fatalf("scan duplikat: %v", err)
	}

	// Migrasi 00002: entry_method mengikuti kontrak (qr|short_code|manual),
	// device_id NULL hanya untuk check-in manual panel.
	_, err = pool.Exec(ctx, `INSERT INTO scans (device_id, client_scan_id, event_ref, result, entry_method, scanned_at)
		VALUES ($1, gen_random_uuid(), 'evt-1', 'tidak_dikenal', 'camera', now())`, deviceID)
	assertPgCode(t, err, "23514")
	_, err = pool.Exec(ctx, `INSERT INTO scans (device_id, client_scan_id, event_ref, result, entry_method, scanned_at)
		VALUES (NULL, gen_random_uuid(), 'evt-1', 'tidak_dikenal', 'qr', now())`)
	assertPgCode(t, err, "23514")
	if _, err := pool.Exec(ctx, `INSERT INTO scans (device_id, client_scan_id, event_ref, result, entry_method, scanned_at, device_label)
		VALUES (NULL, gen_random_uuid(), 'evt-1', 'tidak_dikenal', 'manual', now(), 'Panel panitia')`); err != nil {
		t.Fatalf("scan manual panel: %v", err)
	}

	// Idempotensi (device_id, client_scan_id).
	const csid = "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a11"
	insertReplay := `INSERT INTO scans (device_id, client_scan_id, event_ref, result, entry_method, scanned_at)
		VALUES ($1, $2, 'evt-1', 'tidak_dikenal', 'manual', now())`
	if _, err := pool.Exec(ctx, insertReplay, deviceID, csid); err != nil {
		t.Fatalf("scan replay pertama: %v", err)
	}
	_, err = pool.Exec(ctx, insertReplay, deviceID, csid)
	assertPgCode(t, err, "23505")

	// Erased wajib tanpa kode.
	_, err = pool.Exec(ctx, `UPDATE passes SET status = 'erased' WHERE ticket_ref = 'tkt-1'`)
	assertPgCode(t, err, "23514")
	if _, err := pool.Exec(ctx, `UPDATE passes SET status = 'erased', code_hash = NULL, short_code = NULL WHERE ticket_ref = 'tkt-1'`); err != nil {
		t.Fatalf("erase: %v", err)
	}

	// Bersihkan agar tes bisa diulang di DB yang sama.
	for _, q := range []string{
		`DROP TABLE IF EXISTS webhook_deliveries, scans, passes, enroll_tokens, devices, clients CASCADE`,
		`DROP TABLE IF EXISTS goose_db_version`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("cleanup: %v", err)
		}
	}
}

func assertPgCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("galat = %v, want SQLSTATE %s", err, code)
	}
}
