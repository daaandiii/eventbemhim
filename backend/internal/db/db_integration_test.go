//go:build integration

package db_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

const testKey = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

var errBoom = errors.New("rollback disengaja")

func jakartaPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "Asia/Jakarta"
	cfg.MaxConns = 10
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func TestAuditChainConcurrentTwoPools(t *testing.T) {
	jkt, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	oldLocal := time.Local
	time.Local = jkt // round-trip di TZ=Asia/Jakarta
	t.Cleanup(func() { time.Local = oldLocal })

	pg := testutil.Start(t)
	ctx := context.Background()
	kr, err := audit.ParseKeys(testKey)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	chain := audit.NewChain(kr, log)
	pool2 := jakartaPool(t, pg.AppDSN)
	dbs := []*db.DB{db.New(pg.App, chain, log), db.New(pool2, chain, log)}

	var committed atomic.Int64
	var wg sync.WaitGroup
	for p := range 2 {
		for g := range 50 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rctx := reqctx.WithClientIP(reqctx.WithRequestID(ctx, "req-"+uuid.NewV7().String()), "203.0.113.9")
				sub := uuid.NewV7()
				n := 1 + g%2 // 1 atau 2 entri per tx
				fail := g%10 == 3
				err := dbs[p].InTx(rctx, func(tx *db.Tx) error {
					for i := range n {
						tx.Audit(audit.Entry{ActorType: "user", ActorID: sub.String(), SourceSystem: "core",
							Action: "test.append", EntityType: "test", EntityID: sub.String(), SubjectUserID: &sub,
							Details: map[string]any{"pool": p, "g": g, "i": i}})
					}
					if err := tx.Emit(outbox.Event{Type: outbox.TicketRequested, AggregateType: "registration",
						AggregateID: sub.String(), Payload: map[string]any{"registration_id": sub.String()}}); err != nil {
						return err
					}
					if fail {
						return errBoom
					}
					return nil
				})
				switch {
				case fail && !errors.Is(err, errBoom):
					t.Errorf("tx gagal harus mengembalikan errBoom: %v", err)
				case !fail && err != nil:
					t.Errorf("tx: %v", err)
				case !fail:
					committed.Add(int64(n))
				}
			}()
		}
	}
	wg.Wait()

	// Tanpa celah, tanpa fork: count = max(seq) = head.seq = jumlah entri yang commit.
	var cnt, maxSeq int64
	if err := pg.App.QueryRow(ctx, `SELECT count(*), coalesce(max(seq),0) FROM audit_log`).Scan(&cnt, &maxSeq); err != nil {
		t.Fatal(err)
	}
	if cnt != committed.Load() || maxSeq != cnt {
		t.Fatalf("celah/fork: count=%d max=%d committed=%d", cnt, maxSeq, committed.Load())
	}
	var outboxCnt int64
	_ = pg.App.QueryRow(ctx, `SELECT count(*) FROM outbox`).Scan(&outboxCnt)
	if outboxCnt != 90 { // 10 dari 100 tx di-rollback
		t.Fatalf("outbox = %d, want 90", outboxCnt)
	}
	for _, q := range []*pgxpool.Pool{pg.App, pool2} {
		res, err := audit.Verify(ctx, q, kr)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Valid() || res.ValidUntilSeq != cnt || res.Head.Seq != cnt {
			t.Fatalf("verify: %+v", res)
		}
	}

	// Role app tidak boleh UPDATE/DELETE/TRUNCATE (42501).
	for _, stmt := range []string{`UPDATE audit_log SET action = 'x' WHERE seq = 1`, `DELETE FROM audit_log WHERE seq = 1`, `TRUNCATE audit_log`} {
		_, err := pg.App.Exec(ctx, stmt)
		if testutil.PgCode(err) != testutil.CodeInsufficientPrivilege {
			t.Fatalf("%s: want 42501, got %v", stmt, err)
		}
	}

	// Checkpoint lalu: superuser DISABLE TRIGGER + UPDATE terdeteksi tepat.
	if _, err := audit.Checkpoint(ctx, pg.App); err != nil {
		t.Fatal(err)
	}
	super, err := pgx.Connect(ctx, strings.Replace(pg.SuperDSN, "/postgres?", "/eventbem?", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer super.Close(ctx)
	if _, err := super.Exec(ctx, `UPDATE audit_log SET action = 'x' WHERE seq = 5`); testutil.PgCode(err) != testutil.CodeRaiseException {
		t.Fatalf("trigger harus menolak UPDATE: %v", err)
	}
	mustExec(t, super, `ALTER TABLE audit_log DISABLE TRIGGER USER`)
	mustExec(t, super, `UPDATE audit_log SET details_text = '{"tampered":true}' WHERE seq = 5`)
	res, err := audit.Verify(ctx, pg.App, kr)
	if err != nil {
		t.Fatal(err)
	}
	if res.FirstBrokenSeq != 5 || res.ValidUntilSeq != 4 {
		t.Fatalf("UPDATE seq 5 tidak terdeteksi tepat: %+v", res)
	}
	mustExec(t, super, `ALTER TABLE audit_log ENABLE TRIGGER USER`)
}

func TestAuditTruncatedTailAndRollback(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := db.New(pg.App, audit.NewChain(kr, log), log)
	entry := audit.Entry{ActorType: "system", SourceSystem: "core", Action: "test.tail"}
	for range 10 {
		if err := d.InTx(ctx, func(tx *db.Tx) error { tx.Audit(entry); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	// Rollback tidak meninggalkan celah.
	_ = d.InTx(ctx, func(tx *db.Tx) error { tx.Audit(entry); return errBoom })
	if err := d.WriteAuditStandalone(ctx, audit.Entry{ActorType: "anon", SourceSystem: "core", Action: "auth.login_failed"}); err != nil {
		t.Fatal(err)
	}
	res, err := audit.Verify(ctx, pg.App, kr)
	if err != nil || !res.Valid() || res.Head.Seq != 11 {
		t.Fatalf("setelah rollback: %+v %v", res, err)
	}
	if _, err := audit.Checkpoint(ctx, pg.App); err != nil {
		t.Fatal(err)
	}
	// Potong ekor + turunkan head: checkpoint yang mendeteksi.
	super, err := pgx.Connect(ctx, strings.Replace(pg.SuperDSN, "/postgres?", "/eventbem?", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer super.Close(ctx)
	mustExec(t, super, `ALTER TABLE audit_log DISABLE TRIGGER USER`)
	mustExec(t, super, `DELETE FROM audit_log WHERE seq > 8`)
	mustExec(t, super, `UPDATE audit_head SET seq = 8, last_mac = (SELECT mac FROM audit_log WHERE seq = 8)`)
	mustExec(t, super, `ALTER TABLE audit_log ENABLE TRIGGER USER`)
	res, err = audit.Verify(ctx, pg.App, kr)
	if err != nil {
		t.Fatal(err)
	}
	if res.CheckpointOK || res.FirstBrokenSeq != 9 {
		t.Fatalf("ekor terpotong tidak terdeteksi: %+v", res)
	}
}

func TestMarkProcessedAndAdvisoryLock(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	d := db.New(pg.App, nil, nil)
	for i, want := range []bool{true, false} {
		var first bool
		if err := d.InTx(ctx, func(tx *db.Tx) error {
			var err error
			first, err = tx.MarkProcessed("ticketing", "msg-1")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if first != want {
			t.Fatalf("panggilan %d: firstTime=%v", i, first)
		}
	}
	// Audit tanpa chain ditolak (tidak diam-diam hilang).
	err := d.InTx(ctx, func(tx *db.Tx) error {
		tx.Audit(audit.Entry{ActorType: "system", SourceSystem: "core", Action: "x"})
		return nil
	})
	if !errors.Is(err, audit.ErrNoChain) {
		t.Fatalf("tanpa chain: %v", err)
	}
	inner := make(chan error, 1)
	err = d.WithAdvisoryLock(ctx, 42, func(ctx context.Context) error {
		inner <- d.WithAdvisoryLock(ctx, 42, func(context.Context) error { return nil })
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-inner; !errors.Is(err, db.ErrLockNotAcquired) {
		t.Fatalf("lock kedua harus gagal: %v", err)
	}
	if err := d.WithAdvisoryLock(ctx, 42, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("lock harus lepas: %v", err)
	}
}

func mustExec(t *testing.T, c *pgx.Conn, sql string) {
	t.Helper()
	if _, err := c.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
