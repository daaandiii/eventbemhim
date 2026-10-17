//go:build integration

package retention

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// TestRetentionSQL menjalankan job di skema hasil migrasi dengan role app
// (least privilege seperti produksi): batas umur per tabel, batch, audit per
// batch, SKIP LOCKED, dan advisory lock.
func TestRetentionSQL(t *testing.T) {
	pg := testutil.Start(t)
	ctx := t.Context()
	keys, err := audit.ParseKeys("k1:" + strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	d := db.New(pg.App, audit.NewChain(keys, nil), nil)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pg.App.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	ago := func(days float64) float64 { return days * 24 * 3600 }
	email := func(status string, ageDays float64) string {
		id := uuid.NewV7().String()
		exec(`INSERT INTO email_log (id, dedupe_key, template, to_masked, to_hash, status, created_at)
			VALUES ($1::uuid, $2, 'uji', 'a***@kampus.ac.id', 'hash', $3, now() - make_interval(secs => $4))`,
			id, "uji:"+id, status, ago(ageDays))
		return id
	}
	// email_log: 4 baris > 90 hari (berbagai status), 2 baris lebih baru.
	oldEmails := []string{email("sent", 120), email("failed", 95), email("deferred", 91), email("suppressed", 400)}
	keepEmails := []string{email("sent", 89), email("queued", 1)}
	for i := range 5 {
		exec(`INSERT INTO processed_messages (consumer, message_id, processed_at)
			VALUES ('uji', $1, now() - make_interval(secs => $2))`, fmt.Sprintf("lama-%d", i), ago(31))
	}
	exec(`INSERT INTO processed_messages (consumer, message_id, processed_at) VALUES ('uji', 'baru', now() - interval '29 days')`)
	exec(`INSERT INTO inbound_webhooks (source, webhook_id, received_at) VALUES
		('absensi', 'lama-1', now() - interval '45 days'), ('absensi', 'lama-2', now() - interval '31 days'),
		('absensi', 'baru', now() - interval '2 days')`)

	// Satu baris lama sedang dikunci transaksi lain: dilewati (SKIP LOCKED), bukan ditunggu.
	lockTx, err := pg.App.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockTx.Exec(ctx, `SELECT id FROM email_log WHERE id = $1::uuid FOR UPDATE`, oldEmails[0]); err != nil {
		t.Fatal(err)
	}

	j := &Job{
		DB:         d,
		Log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		BatchSize:  2,
		MaxBatches: 10,
		Pause:      -1,
	}
	rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	res, err := j.Round(rctx)
	cancel()
	if err != nil {
		t.Fatalf("putaran 1: %v", err)
	}
	want := map[string]int64{"email_log": 3, "processed_messages": 5, "inbound_webhooks": 2}
	for table, n := range want {
		if res.Deleted[table] != n {
			t.Errorf("putaran 1 %s terhapus = %d, mau %d", table, res.Deleted[table], n)
		}
	}
	if err := lockTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pg.App.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM email_log WHERE id = ANY($1::uuid[])`, keepEmails); n != 2 {
		t.Fatalf("email_log < 90 hari ikut terhapus: tersisa %d dari 2", n)
	}
	if n := count(`SELECT count(*) FROM processed_messages WHERE message_id = 'baru'`); n != 1 {
		t.Fatal("processed_messages < 30 hari ikut terhapus")
	}
	if n := count(`SELECT count(*) FROM inbound_webhooks WHERE webhook_id = 'baru'`); n != 1 {
		t.Fatal("inbound_webhooks < 30 hari ikut terhapus")
	}

	// Putaran 2: baris yang tadi terkunci kini terhapus; tabel lain kosong.
	res, err = j.Round(ctx)
	if err != nil {
		t.Fatalf("putaran 2: %v", err)
	}
	if res.Deleted["email_log"] != 1 || res.Deleted["processed_messages"] != 0 || res.Deleted["inbound_webhooks"] != 0 {
		t.Fatalf("putaran 2: %+v", res.Deleted)
	}
	if n := count(`SELECT count(*) FROM email_log`); n != 2 {
		t.Fatalf("email_log tersisa %d, mau 2", n)
	}

	// Audit: satu entri per batch yang menghapus baris (batch 2): email_log 2+1, lalu 1;
	// processed_messages 2+2+1; inbound_webhooks 2. Details tanpa PII.
	rows, err := pg.App.Query(ctx, `SELECT entity_id, details_text FROM audit_log
		WHERE action = 'retention.purged' AND actor_type = 'system' AND source_system = 'worker:retention' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	sum := map[string]int64{}
	entries := 0
	for rows.Next() {
		var table, details string
		if err := rows.Scan(&table, &details); err != nil {
			t.Fatal(err)
		}
		var dm map[string]any
		if err := json.Unmarshal([]byte(details), &dm); err != nil {
			t.Fatal(err)
		}
		if len(dm) != 3 || dm["max_age_days"] == nil || dm["cutoff"] == nil || strings.Contains(details, "@") {
			t.Fatalf("details audit tidak sesuai: %s", details)
		}
		sum[table] += int64(dm["rows"].(float64))
		entries++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if entries != 7 || sum["email_log"] != 4 || sum["processed_messages"] != 5 || sum["inbound_webhooks"] != 2 {
		t.Fatalf("audit retensi: %d entri, jumlah %v", entries, sum)
	}
	vr, err := audit.Verify(ctx, pg.App, keys)
	if err != nil || vr.FirstBrokenSeq != 0 {
		t.Fatalf("rantai audit harus utuh: %+v %v", vr, err)
	}

	// Advisory lock dipegang proses lain: putaran dilewati tanpa menghapus apa pun.
	email("sent", 100)
	lockConn := testutil.Conn(t, pg.AppDSN)
	if _, err := lockConn.Exec(ctx, `SELECT pg_advisory_lock($1)`, LockKey); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Round(ctx); !errors.Is(err, db.ErrLockNotAcquired) {
		t.Fatalf("Round saat lock dipegang = %v, mau ErrLockNotAcquired", err)
	}
	if n := count(`SELECT count(*) FROM email_log`); n != 3 {
		t.Fatalf("tidak boleh ada yang terhapus saat lock dipegang: tersisa %d", n)
	}
	if _, err := lockConn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, LockKey); err != nil {
		t.Fatal(err)
	}
	if res, err := j.Round(ctx); err != nil || res.Deleted["email_log"] != 1 {
		t.Fatalf("setelah lock dilepas: %+v %v", res, err)
	}

	// Tanpa kunci audit: batch batal seluruhnya (gagal-tertutup), baris tetap ada.
	email("sent", 100)
	noAudit := &Job{DB: db.New(pg.App, nil, nil), Log: j.Log, BatchSize: 2, MaxBatches: 10, Pause: -1}
	if _, err := noAudit.RunOnce(ctx); !errors.Is(err, audit.ErrNoChain) {
		t.Fatalf("tanpa kunci audit = %v, mau ErrNoChain", err)
	}
	if n := count(`SELECT count(*) FROM email_log WHERE created_at < now() - interval '90 days'`); n != 1 {
		t.Fatalf("baris lama harus tetap ada bila audit gagal: %d", n)
	}
}
