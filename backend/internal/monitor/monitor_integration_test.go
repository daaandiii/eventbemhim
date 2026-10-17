//go:build integration

package monitor

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// TestMonitorSQL memeriksa SQL monitor di skema hasil migrasi dengan role app
// (least privilege seperti produksi): stage DB, email_problem, dan rantai audit.
func TestMonitorSQL(t *testing.T) {
	pg := testutil.Start(t)
	ctx := t.Context()

	for stage, n := range CheckDB(ctx, pg.App) {
		if n != 0 {
			t.Errorf("%s = %d (mau 0 di DB kosong; -1 berarti SQL salah atau hak kurang)", stage, n)
		}
	}
	sandbox := emailProblemReasons(envMap(nil))
	if n := countEmailProblems(ctx, pg.App, sandbox); n != 0 {
		t.Fatalf("email_problem di DB kosong = %d", n)
	}

	ins := func(status, reason string, age time.Duration) {
		t.Helper()
		_, err := pg.App.Exec(ctx, `INSERT INTO email_log (id, template, to_masked, to_hash, status, suppress_reason, created_at)
			VALUES ($1::uuid, 'uji', 'a***@kampus.ac.id', 'hash', $2, nullif($3, ''), now() - make_interval(secs => $4))`,
			uuid.NewV7().String(), status, reason, age.Seconds())
		if err != nil {
			t.Fatalf("insert email_log: %v", err)
		}
	}
	ins("failed", "", 10*time.Minute)                // dihitung: gagal dan belum pulih 5 menit
	ins("failed", "", time.Minute)                   // belum dihitung: masih jendela retry biasa
	ins("failed", "", 40*time.Minute)                // di luar jendela 30 menit
	ins("suppressed", "not_allowlisted", 0)          // dihitung
	ins("suppressed", "global_quota", 2*time.Minute) // dihitung
	ins("suppressed", "reserved_domain", 0)          // bukan masalah sistem
	ins("suppressed", "throttled", 0)                // bukan masalah sistem
	ins("suppressed", "delivery_log", 0)             // masalah hanya di mode produksi
	ins("sent", "", 0)
	ins("queued", "", 0)
	if n := countEmailProblems(ctx, pg.App, sandbox); n != 3 {
		t.Fatalf("email_problem sandbox = %d, mau 3", n)
	}
	prod := emailProblemReasons(envMap(map[string]string{"TRIPAY_BASE_URL": "https://tripay.co.id/api"}))
	if n := countEmailProblems(ctx, pg.App, prod); n != 4 {
		t.Fatalf("email_problem produksi = %d, mau 4", n)
	}

	keys, err := audit.ParseKeys("k1:" + strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(keys, nil), nil)}
	if err := d.DB.WriteAuditStandalone(ctx, audit.Entry{ActorType: "system", SourceSystem: "worker:monitor", Action: "uji.monitor"}); err != nil {
		t.Fatalf("tulis audit: %v", err)
	}
	c := newChecker(d, envMap(nil), time.Minute)
	if v, ok := c.auditStage(ctx, time.Now()); !ok || v != 0 {
		t.Fatalf("verifikasi rantai utuh = %d ok=%v", v, ok)
	}
	snap := c.round(ctx)
	if snap.Stages[StageAuditChain] != 0 {
		t.Fatalf("rantai audit utuh harus 0, dapat %d", snap.Stages[StageAuditChain])
	}
	if snap.Stages[StageEmailProblem] != 3 {
		t.Fatalf("snapshot email_problem = %d", snap.Stages[StageEmailProblem])
	}

	other, err := audit.ParseKeys("k1:" + strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	wrong := newChecker(deps.Deps{DB: db.New(pg.App, audit.NewChain(other, nil), nil)}, envMap(nil), time.Minute)
	now := time.Now()
	if _, ok := wrong.auditStage(ctx, now); ok {
		t.Fatal("rusak pertama belum boleh dilaporkan (menunggu konfirmasi)")
	}
	if v, _ := wrong.auditStage(ctx, now.Add(auditRetry)); v != 1 {
		t.Fatalf("kunci berbeda = rantai tidak terverifikasi (1), dapat %d", v)
	}
}

// TestAuditVerifyConcurrentWrites: verifikasi berjalan bersamaan dengan Append
// dan checkpoint. Dengan snapshot REPEATABLE READ hasilnya selalu utuh; tanpa
// snapshot (Verify langsung di pool) head, baris, dan checkpoint bisa berasal
// dari saat berbeda sehingga rantai utuh tampak rusak.
func TestAuditVerifyConcurrentWrites(t *testing.T) {
	pg := testutil.Start(t)
	ctx := t.Context()
	keys, err := audit.ParseKeys("k1:" + strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	chain := audit.NewChain(keys, nil)
	d := deps.Deps{DB: db.New(pg.App, chain, nil)}

	// Isi awal agar membaca audit_log cukup lama untuk membuka celah balapan.
	for b := 0; b < 10; b++ {
		tx, err := pg.App.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		items := make([]audit.Pending, 300)
		for i := range items {
			items[i] = audit.Capture(ctx, audit.Entry{ActorType: "system", SourceSystem: "worker:monitor",
				Action: "uji.isi", Details: map[string]any{"pad": strings.Repeat("x", 512)}})
		}
		if _, err := chain.Append(ctx, tx, items); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	stop := make(chan struct{})
	writerDone := make(chan error, 1)
	go func() {
		defer close(writerDone)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if err := d.DB.WriteAuditStandalone(ctx, audit.Entry{ActorType: "system", SourceSystem: "worker:monitor", Action: "uji.bersamaan"}); err != nil {
				writerDone <- err
				return
			}
			if i%5 == 0 {
				if _, err := audit.Checkpoint(ctx, pg.App); err != nil {
					writerDone <- err
					return
				}
			}
		}
	}()

	raw := 0
	for i := 0; i < 15; i++ {
		ok, err := verifySnapshot(ctx, pg.App, keys)
		if err != nil {
			close(stop)
			t.Fatalf("verifikasi snapshot ke-%d: %v", i, err)
		}
		if !ok {
			close(stop)
			t.Fatalf("verifikasi snapshot ke-%d: rantai utuh dilaporkan rusak", i)
		}
		if res, err := audit.Verify(ctx, pg.App, keys); err == nil && !res.Valid() {
			raw++
		}
	}
	close(stop)
	if err := <-writerDone; err != nil {
		t.Fatalf("penulis audit: %v", err)
	}
	t.Logf("verifikasi tanpa snapshot keliru %d dari 15 kali (informasi; tidak dijamin terjadi)", raw)
	if ok, err := verifySnapshot(ctx, pg.App, keys); err != nil || !ok {
		t.Fatalf("verifikasi akhir: ok=%v err=%v", ok, err)
	}
}
