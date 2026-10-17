package monitor

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
)

type fakeRow struct {
	n   int64
	err error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*int64)) = r.n
	return nil
}

type fakeQ struct{}

func (fakeQ) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "FROM outbox"):
		return fakeRow{n: 3}
	case strings.Contains(sql, "FROM payments"):
		return fakeRow{err: errors.New("db mati")}
	}
	return fakeRow{n: 0}
}

func TestCheckDB(t *testing.T) {
	got := CheckDB(context.Background(), fakeQ{})
	if len(got) != len(dbChecks) {
		t.Fatalf("jumlah stage %d, want %d", len(got), len(dbChecks))
	}
	if got[StageOutboxPending] != 3 || got[StagePaymentCreating] != -1 || got[StageUnpaidOverdue] != -1 || got[StageConfirmedNoTicket] != 0 {
		t.Fatalf("hasil: %v", got)
	}
	if (Snapshot{Stages: got}).Healthy() {
		t.Fatal("snapshot dengan outbox macet tidak sehat")
	}
	if !(Snapshot{Stages: map[string]int64{StageDLQ: 0}}).Healthy() {
		t.Fatal("semua nol harus sehat")
	}
}

func TestCountDLQWithoutURL(t *testing.T) {
	if n := countDLQ(context.Background(), ""); n != -1 {
		t.Fatalf("tanpa AMQP_URL harus -1, dapat %d", n)
	}
}

// argsQ mencatat argumen kueri email.
type argsQ struct {
	args []any
	err  error
}

func (q *argsQ) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	q.args = args
	return fakeRow{n: 4, err: q.err}
}

func TestEmailProblems(t *testing.T) {
	sandbox := emailProblemReasons(func(string) string { return "" })
	for _, r := range sandbox {
		if r == "delivery_log" {
			t.Fatal("mode log bukan masalah di sandbox/demo")
		}
	}
	prod := emailProblemReasons(func(k string) string {
		if k == "TRIPAY_BASE_URL" {
			return "https://tripay.co.id/api"
		}
		return ""
	})
	if len(prod) != len(sandbox)+1 || prod[len(prod)-1] != "delivery_log" {
		t.Fatalf("produksi + mode log = masalah: %v", prod)
	}
	q := &argsQ{}
	if n := countEmailProblems(context.Background(), q, sandbox); n != 4 || len(q.args) != 1 {
		t.Fatalf("n=%d args=%v", n, q.args)
	}
	if n := countEmailProblems(context.Background(), &argsQ{err: errors.New("x")}, sandbox); n != -1 {
		t.Fatalf("galat = -1, dapat %d", n)
	}
}

func TestAuditStageCaching(t *testing.T) {
	calls := 0
	valid, fail := true, false
	c := &checker{auditEvery: 10 * time.Minute, verifyAudit: func(context.Context) (bool, error) {
		calls++
		if fail {
			return false, errors.New("db mati")
		}
		return valid, nil
	}}
	at := time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC)
	step := func(off time.Duration, wantV int64, wantCalls int, msg string) {
		t.Helper()
		v, ok := c.auditStage(context.Background(), at.Add(off))
		if !ok || v != wantV || calls != wantCalls {
			t.Fatalf("%s: v=%d ok=%v calls=%d (mau v=%d calls=%d)", msg, v, ok, calls, wantV, wantCalls)
		}
		if cv, cok := c.auditCurrent(); cv != v || cok != ok {
			t.Fatalf("%s: auditCurrent=%d/%v beda dengan auditStage", msg, cv, cok)
		}
	}
	step(0, 0, 1, "utuh")
	valid = false
	step(5*time.Minute, 0, 1, "di dalam jeda, hasil lama dipakai")
	step(10*time.Minute, 0, 2, "rusak pertama belum dilaporkan (menunggu konfirmasi)")
	step(10*time.Minute+30*time.Second, 0, 2, "konfirmasi belum jatuh tempo")
	step(11*time.Minute, 1, 3, "rusak terkonfirmasi")
	step(15*time.Minute, 1, 3, "hasil rusak dipakai sampai auditEvery")
	step(21*time.Minute, 1, 4, "masih rusak langsung dilaporkan tanpa konfirmasi ulang")
	fail = true
	step(31*time.Minute, -1, 5, "galat")
	step(31*time.Minute+30*time.Second, -1, 5, "galat tidak diulang tiap putaran")
	step(32*time.Minute, -1, 6, "galat diulang setelah 1 menit")
	step(33*time.Minute, -1, 6, "galat kedua: jeda 2 menit")
	step(34*time.Minute, -1, 7, "galat diulang setelah 2 menit")
	step(37*time.Minute, -1, 7, "galat ketiga: jeda 4 menit")
	fail, valid = false, true
	step(38*time.Minute, 0, 8, "pulih setelah backoff")
	if _, ok := (&checker{}).auditStage(context.Background(), at); ok {
		t.Fatal("tanpa verifier, stage audit tidak dilaporkan")
	}
}

// TestAuditFirstInvalidUnreported: rusak pada verifikasi pertama belum
// dilaporkan; satu hasil janggal lalu utuh tidak pernah memicu alert.
func TestAuditFirstInvalidUnreported(t *testing.T) {
	results := []bool{false, true}
	c := &checker{auditEvery: 10 * time.Minute, verifyAudit: func(context.Context) (bool, error) {
		r := results[0]
		results = results[1:]
		return r, nil
	}}
	at := time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC)
	if _, ok := c.auditStage(context.Background(), at); ok {
		t.Fatal("rusak pertama tanpa hasil sebelumnya tidak boleh dilaporkan")
	}
	if v, ok := c.auditStage(context.Background(), at.Add(auditRetry)); !ok || v != 0 {
		t.Fatalf("konfirmasi utuh = 0, dapat %d ok=%v", v, ok)
	}
}

func TestAuditBackoff(t *testing.T) {
	c := &checker{auditEvery: 10 * time.Minute}
	for fails, want := range map[int]time.Duration{1: time.Minute, 2: 2 * time.Minute, 3: 4 * time.Minute, 4: 8 * time.Minute, 5: 10 * time.Minute, 50: 10 * time.Minute} {
		if got := c.auditBackoff(fails); got != want {
			t.Errorf("backoff(%d) = %v, mau %v", fails, got, want)
		}
	}
}

// TestRoundDoesNotVerifyAudit: putaran hanya membaca hasil terakhir dan tidak
// pernah menjalankan verifikasi (yang bisa menghabiskan roundTimeout).
func TestRoundDoesNotVerifyAudit(t *testing.T) {
	calls := 0
	c := &checker{auditEvery: time.Minute, verifyAudit: func(context.Context) (bool, error) { calls++; return true, nil }}
	snap := c.round(context.Background())
	if calls != 0 {
		t.Fatalf("round memanggil verifier %d kali", calls)
	}
	if _, ok := snap.Stages[StageAuditChain]; ok {
		t.Fatal("sebelum verifikasi pertama, stage audit belum dilaporkan")
	}
	c.auditStage(context.Background(), time.Now())
	if v, ok := c.round(context.Background()).Stages[StageAuditChain]; !ok || v != 0 || calls != 1 {
		t.Fatalf("setelah verifikasi: v=%d ok=%v calls=%d", v, ok, calls)
	}
}

// TestAuditLoopStops: auditLoop memverifikasi segera lalu berhenti saat ctx selesai.
func TestAuditLoopStops(t *testing.T) {
	ran := make(chan struct{}, 1)
	c := &checker{auditEvery: time.Minute, verifyAudit: func(context.Context) (bool, error) {
		select {
		case ran <- struct{}{}:
		default:
		}
		return true, nil
	}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); c.auditLoop(ctx, time.Millisecond) }()
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("auditLoop tidak memverifikasi")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("auditLoop tidak berhenti")
	}
}

func TestAuditIntervalFromEnv(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"": DefaultAuditInterval, "0": 0, "off": 0, "30m": 30 * time.Minute, "5s": DefaultAuditInterval, "x": DefaultAuditInterval,
	} {
		if got := auditIntervalFromEnv(func(string) string { return in }); got != want {
			t.Errorf("%q = %v, mau %v", in, got, want)
		}
	}
}

func TestRunOnceWithoutDepsUpdatesLastRun(t *testing.T) {
	before := time.Now()
	snap := RunOnce(context.Background(), deps.Deps{})
	if snap.Stages[StageDLQ] != -1 || snap.Stages[StageWebhookFailed] != -1 {
		t.Fatalf("tanpa broker/mitra = -1: %v", snap.Stages)
	}
	if _, ok := snap.Stages[StageEmailProblem]; ok {
		t.Fatal("tanpa DB, stage email tidak diperiksa")
	}
	reg := prometheus.NewRegistry()
	reg.MustRegister(LastRun)
	srv := httptest.NewServer(promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	defer srv.Close()
	got, err := FetchLastRun(context.Background(), srv.Client(), srv.URL)
	if err != nil || got.Before(before.Add(-time.Second)) {
		t.Fatalf("gauge waktu putaran tidak diperbarui: %v %v", got, err)
	}
	if Last().CheckedAt.IsZero() {
		t.Fatal("snapshot terakhir harus tersimpan")
	}
}

// Collectors ikut membawa metrik job retensi; registry worker memanggil
// MustRegister sekali, jadi daftar ini harus bisa didaftarkan tanpa panik.
func TestCollectorsIncludeRetention(t *testing.T) {
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(Collectors()...)
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, mf := range mfs {
		names[mf.GetName()] = true
	}
	for _, n := range []string{LastRunMetric, "retention_deleted_rows_total", "retention_errors_total"} {
		if !names[n] {
			t.Errorf("metrik %s tidak terdaftar (ada: %v)", n, names)
		}
	}
}
