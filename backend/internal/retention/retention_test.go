package retention

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
)

// metricValue membaca nilai counter/gauge berlabel table=... lewat registry baru.
func metricValue(t *testing.T, c prometheus.Collector, table string) float64 {
	t.Helper()
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(c)
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		for _, m := range mf.GetMetric() {
			for _, lp := range m.GetLabel() {
				if lp.GetName() != "table" || lp.GetValue() != table {
					continue
				}
				if c := m.GetCounter(); c != nil {
					return c.GetValue()
				}
				return m.GetGauge().GetValue()
			}
		}
	}
	return 0
}

// fakeTables mensimulasikan baris lama per tabel; exec menghapus min(sisa, limit).
type fakeTables struct {
	remaining map[string]int64
	fail      map[string]error
	calls     map[string]int
	cutoffs   map[string]time.Time
	onCall    func()
}

func (f *fakeTables) exec(_ context.Context, p Policy, cutoff time.Time, limit int) (int64, error) {
	if f.calls == nil {
		f.calls, f.cutoffs = map[string]int{}, map[string]time.Time{}
	}
	f.calls[p.Table]++
	f.cutoffs[p.Table] = cutoff
	if f.onCall != nil {
		f.onCall()
	}
	if err := f.fail[p.Table]; err != nil {
		return 0, err
	}
	n := min(f.remaining[p.Table], int64(limit))
	f.remaining[p.Table] -= n
	return n, nil
}

func newJob(f *fakeTables, now time.Time) *Job {
	return &Job{
		Log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:        func() time.Time { return now },
		BatchSize:  2,
		MaxBatches: 10,
		Pause:      -1,
		exec:       f.exec,
	}
}

func TestPolicies(t *testing.T) {
	want := map[string]time.Duration{
		"email_log":          90 * 24 * time.Hour,
		"processed_messages": 30 * 24 * time.Hour,
		"inbound_webhooks":   30 * 24 * time.Hour,
	}
	if len(policies) != len(want) {
		t.Fatalf("jumlah kebijakan = %d, mau %d", len(policies), len(want))
	}
	for _, p := range policies {
		if want[p.Table] != p.MaxAge {
			t.Errorf("%s: MaxAge = %v, mau %v", p.Table, p.MaxAge, want[p.Table])
		}
		// Pagar: setiap DELETE dibatasi batch, hanya baris lebih tua dari cutoff, tanpa menunggu kunci.
		for _, frag := range []string{"DELETE FROM " + p.Table, "< $1", "LIMIT $2 FOR UPDATE SKIP LOCKED"} {
			if !strings.Contains(p.purge, frag) {
				t.Errorf("%s: SQL tidak memuat %q", p.Table, frag)
			}
		}
	}
}

func TestRunOnceDeletesInBatches(t *testing.T) {
	now := time.Date(2026, 10, 17, 3, 0, 0, 0, time.UTC)
	f := &fakeTables{remaining: map[string]int64{"email_log": 5, "processed_messages": 4}}
	before := metricValue(t, deletedTotal, "email_log")

	res, err := newJob(f, now).RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.More {
		t.Fatal("More harus false: semua baris lama habis")
	}
	wantDeleted := map[string]int64{"email_log": 5, "processed_messages": 4, "inbound_webhooks": 0}
	wantCalls := map[string]int{"email_log": 3, "processed_messages": 3, "inbound_webhooks": 1}
	for table, n := range wantDeleted {
		if res.Deleted[table] != n {
			t.Errorf("%s terhapus = %d, mau %d", table, res.Deleted[table], n)
		}
		if f.calls[table] != wantCalls[table] {
			t.Errorf("%s batch = %d, mau %d", table, f.calls[table], wantCalls[table])
		}
	}
	if got := f.cutoffs["email_log"]; !got.Equal(now.Add(-90 * 24 * time.Hour)) {
		t.Errorf("cutoff email_log = %v", got)
	}
	if got := f.cutoffs["inbound_webhooks"]; !got.Equal(now.Add(-30 * 24 * time.Hour)) {
		t.Errorf("cutoff inbound_webhooks = %v", got)
	}
	if d := metricValue(t, deletedTotal, "email_log") - before; d != 5 {
		t.Errorf("retention_deleted_rows_total{email_log} bertambah %v, mau 5", d)
	}
	if got := metricValue(t, lastSuccess, "inbound_webhooks"); got != float64(now.Unix()) {
		t.Errorf("last_success inbound_webhooks = %v", got)
	}
}

func TestRunOnceStopsAtMaxBatches(t *testing.T) {
	f := &fakeTables{remaining: map[string]int64{"email_log": 5}}
	j := newJob(f, time.Now())
	j.MaxBatches = 2

	res, err := j.RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !res.More || res.Deleted["email_log"] != 4 {
		t.Fatalf("putaran 1: %+v, mau 4 terhapus dan More", res)
	}
	res, err = j.RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.More || res.Deleted["email_log"] != 1 {
		t.Fatalf("putaran 2: %+v, mau sisa 1 terhapus tanpa More", res)
	}
}

func TestRunOnceIsolatesTableErrors(t *testing.T) {
	boom := errors.New("tabel terkunci")
	f := &fakeTables{
		remaining: map[string]int64{"email_log": 1, "inbound_webhooks": 3},
		fail:      map[string]error{"processed_messages": boom},
	}
	errBefore := metricValue(t, errorsTotal, "processed_messages")
	okBefore := metricValue(t, lastSuccess, "processed_messages")

	res, err := newJob(f, time.Now()).RunOnce(t.Context())
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "processed_messages") {
		t.Fatalf("galat = %v, mau memuat processed_messages", err)
	}
	if res.Deleted["email_log"] != 1 || res.Deleted["inbound_webhooks"] != 3 {
		t.Fatalf("tabel lain tetap dibersihkan: %+v", res.Deleted)
	}
	if d := metricValue(t, errorsTotal, "processed_messages") - errBefore; d != 1 {
		t.Errorf("retention_errors_total bertambah %v, mau 1", d)
	}
	if got := metricValue(t, lastSuccess, "processed_messages"); got != okBefore {
		t.Errorf("last_success tabel gagal tidak boleh berubah: %v -> %v", okBefore, got)
	}
}

func TestRunOnceHonoursContextDuringPause(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	f := &fakeTables{remaining: map[string]int64{"email_log": 10}, onCall: cancel}
	j := newJob(f, time.Now())
	j.Pause = time.Hour

	if _, err := j.RunOnce(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("galat = %v, mau context.Canceled", err)
	}
	if f.calls["email_log"] != 1 || f.calls["processed_messages"] != 0 {
		t.Fatalf("berhenti setelah batch pertama: %v", f.calls)
	}
}

func TestRunStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Run(ctx, deps.Deps{}); err != nil {
		t.Fatalf("Run tanpa DB = %v", err)
	}
	f := &fakeTables{}
	j := newJob(f, time.Now())
	j.FirstDelay = time.Hour
	done := make(chan error, 1)
	ctx2, cancel2 := context.WithCancel(t.Context())
	go func() { done <- j.Run(ctx2) }()
	cancel2()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run tidak berhenti saat ctx dibatalkan")
	}
	if len(f.calls) != 0 {
		t.Fatalf("tidak boleh ada batch sebelum FirstDelay: %v", f.calls)
	}
}

// Jadwal: bersisa atau galat = coba lagi setelah RetryDelay; lock dipegang worker
// lain atau putaran tuntas = tunggu Interval.
func TestRunSchedule(t *testing.T) {
	results := []struct {
		res Result
		err error
	}{
		{Result{More: true}, nil},
		{Result{}, errors.New("db mati")},
		{Result{}, db.ErrLockNotAcquired},
		{Result{}, nil},
	}
	calls := make(chan int, 10)
	n := 0
	j := newJob(&fakeTables{}, time.Now())
	j.FirstDelay, j.RetryDelay, j.Interval = time.Millisecond, time.Millisecond, time.Hour
	j.round = func(context.Context) (Result, error) {
		r := results[min(n, len(results)-1)]
		n++
		calls <- n
		return r.res, r.err
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- j.Run(ctx) }()
	for want := 1; want <= 3; want++ {
		select {
		case got := <-calls:
			if got != want {
				t.Fatalf("putaran ke-%d, mau %d", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("putaran ke-%d tidak terjadi: More dan galat harus dicoba lagi setelah RetryDelay", want)
		}
	}
	select {
	case got := <-calls:
		t.Fatalf("putaran ke-%d terjadi sebelum Interval: lock dipegang worker lain harus menunggu Interval", got)
	case <-time.After(200 * time.Millisecond):
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run = %v", err)
	}
}

func TestDefaults(t *testing.T) {
	j := &Job{}
	j.defaults()
	if j.Interval != DefaultInterval || j.FirstDelay != DefaultFirstDelay || j.RetryDelay != DefaultRetryDelay ||
		j.BatchSize != DefaultBatchSize || j.MaxBatches != DefaultMaxBatches || j.Pause != DefaultPause {
		t.Fatalf("bawaan salah: %+v", j)
	}
	neg := &Job{Pause: -1}
	neg.defaults()
	neg.defaults()
	if neg.Pause >= 0 {
		t.Fatalf("Pause negatif harus tetap tanpa jeda, dapat %v", neg.Pause)
	}
	if len(Collectors()) != 3 {
		t.Fatalf("Collectors = %d", len(Collectors()))
	}
}
