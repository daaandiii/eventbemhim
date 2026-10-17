// Package retention menjalankan job pembersihan data operasional sesuai jadwal
// retensi (docs/pdp/RETENSI.md, BL-78): email_log 90 hari, serta penanda
// idempotensi processed_messages dan inbound_webhooks 30 hari.
//
// Penghapusan berjalan per batch kecil; tiap batch satu transaksi singkat
// dengan FOR UPDATE SKIP LOCKED, sehingga baris yang sedang dipakai proses lain
// dilewati, bukan ditunggu. Hanya satu worker yang membersihkan pada satu waktu
// (advisory lock). Setiap batch yang menghapus baris dicatat ke audit di
// transaksi yang sama (nama tabel dan jumlah baris saja, tanpa PII); bila audit
// gagal ditulis, batch itu batal (gagal-tertutup).
package retention

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
)

// LockKey adalah kunci pg_try_advisory_lock job retensi ("EBHRETN1").
const LockKey int64 = 0x4542485245544E31

const day = 24 * time.Hour

// Masa simpan per kelompok data (docs/pdp/RETENSI.md).
const (
	// EmailLogMaxAge: catatan notifikasi email (alamat dimasking + hash).
	EmailLogMaxAge = 90 * day
	// IdempotencyMaxAge: penanda pesan/webhook yang sudah diproses (hanya ID).
	IdempotencyMaxAge = 30 * day
)

// Bawaan Job (lihat Job.defaults).
const (
	DefaultInterval   = 6 * time.Hour
	DefaultFirstDelay = 5 * time.Minute
	DefaultRetryDelay = 15 * time.Minute
	DefaultBatchSize  = 500
	DefaultMaxBatches = 200
	DefaultPause      = 100 * time.Millisecond
	batchTimeout      = 30 * time.Second
)

// Policy adalah aturan retensi satu tabel.
type Policy struct {
	Table  string
	MaxAge time.Duration
	// purge menghapus paling banyak $2 baris yang lebih tua dari $1.
	purge string
}

// policies dijalankan berurutan tiap putaran. Nama tabel konstanta, bukan
// masukan. processed_messages dan inbound_webhooks tidak punya indeks waktu:
// subkueri memindai tabel sampai LIMIT terpenuhi, cukup murah pada skala
// sekarang (puluhan ribu baris, baris tertua di awal heap).
var policies = []Policy{
	{Table: "email_log", MaxAge: EmailLogMaxAge, purge: `DELETE FROM email_log WHERE id IN (
		SELECT id FROM email_log WHERE created_at < $1
		ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)`},
	{Table: "processed_messages", MaxAge: IdempotencyMaxAge, purge: `DELETE FROM processed_messages
		WHERE (consumer, message_id) IN (
		SELECT consumer, message_id FROM processed_messages WHERE processed_at < $1
		LIMIT $2 FOR UPDATE SKIP LOCKED)`},
	{Table: "inbound_webhooks", MaxAge: IdempotencyMaxAge, purge: `DELETE FROM inbound_webhooks
		WHERE (source, webhook_id) IN (
		SELECT source, webhook_id FROM inbound_webhooks WHERE received_at < $1
		LIMIT $2 FOR UPDATE SKIP LOCKED)`},
}

// Metrik job retensi, per tabel.
var (
	deletedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "retention_deleted_rows_total",
		Help: "Jumlah baris yang dihapus job retensi.",
	}, []string{"table"})
	errorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "retention_errors_total",
		Help: "Jumlah putaran retensi yang gagal.",
	}, []string{"table"})
	lastSuccess = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "retention_last_success_timestamp_seconds",
		Help: "Waktu Unix putaran retensi terakhir yang tuntas tanpa galat.",
	}, []string{"table"})
)

func init() {
	for _, p := range policies {
		deletedTotal.WithLabelValues(p.Table)
		errorsTotal.WithLabelValues(p.Table)
	}
}

// Collectors mengembalikan metrik paket retention. Worker mendaftarkannya
// lewat monitor.Collectors(); jangan didaftarkan ulang di registry yang sama
// (MustRegister panik bila ganda).
func Collectors() []prometheus.Collector {
	return []prometheus.Collector{deletedTotal, errorsTotal, lastSuccess}
}

// Result adalah hasil satu putaran.
type Result struct {
	Deleted map[string]int64 // baris terhapus per tabel
	More    bool             // batas batch tercapai; sisanya dilanjutkan putaran berikutnya
}

// Job adalah job retensi. Field bernilai nol memakai bawaan Default*.
type Job struct {
	DB         *db.DB
	Log        *slog.Logger
	Now        func() time.Time
	Interval   time.Duration // jeda antar putaran
	FirstDelay time.Duration // jeda sebelum putaran pertama setelah start
	RetryDelay time.Duration // jeda setelah putaran gagal atau masih bersisa
	BatchSize  int           // baris per batch (per transaksi)
	MaxBatches int           // batas batch per tabel per putaran
	Pause      time.Duration // jeda antar batch; negatif = tanpa jeda

	policies []Policy
	// exec menjalankan satu batch; nil = deleteBatch. Diganti di tes unit.
	exec func(ctx context.Context, p Policy, cutoff time.Time, limit int) (int64, error)
	// round menjalankan satu putaran terkunci; nil = Round. Diganti di tes unit.
	round func(ctx context.Context) (Result, error)
}

// Run adalah job worker: putaran pertama DefaultFirstDelay setelah start, lalu
// tiap DefaultInterval. Galat dicatat dan dicoba lagi; job tidak pernah
// menghentikan worker. Berhenti saat ctx selesai.
func Run(ctx context.Context, d deps.Deps) error {
	if d.DB == nil {
		<-ctx.Done()
		return nil
	}
	j := &Job{DB: d.DB, Log: d.Log}
	if d.Clock != nil {
		j.Now = d.Clock.Now
	}
	return j.Run(ctx)
}

func (j *Job) defaults() {
	if j.Log == nil {
		j.Log = slog.Default()
	}
	if j.Now == nil {
		j.Now = time.Now
	}
	if j.Interval <= 0 {
		j.Interval = DefaultInterval
	}
	if j.FirstDelay <= 0 {
		j.FirstDelay = DefaultFirstDelay
	}
	if j.RetryDelay <= 0 {
		j.RetryDelay = DefaultRetryDelay
	}
	if j.BatchSize <= 0 {
		j.BatchSize = DefaultBatchSize
	}
	if j.MaxBatches <= 0 {
		j.MaxBatches = DefaultMaxBatches
	}
	if j.Pause == 0 {
		j.Pause = DefaultPause // negatif = tanpa jeda (tes)
	}
	if j.policies == nil {
		j.policies = policies
	}
	if j.exec == nil {
		j.exec = j.deleteBatch
	}
	if j.round == nil {
		j.round = j.Round
	}
}

// Run menjalankan putaran sampai ctx selesai (lihat fungsi Run paket).
func (j *Job) Run(ctx context.Context) error {
	j.defaults()
	wait := j.FirstDelay
	for {
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
		res, err := j.round(ctx)
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, db.ErrLockNotAcquired):
			j.Log.Debug("retensi: dilewati, worker lain sedang membersihkan")
			wait = j.Interval
		case err != nil:
			j.Log.Error("retensi: putaran gagal", slog.String("error", err.Error()))
			wait = j.RetryDelay
		case res.More:
			wait = j.RetryDelay
		default:
			wait = j.Interval
		}
	}
}

// Round menjalankan satu putaran di bawah advisory lock. Mengembalikan
// db.ErrLockNotAcquired bila worker lain sedang membersihkan.
func (j *Job) Round(ctx context.Context) (Result, error) {
	j.defaults()
	var res Result
	err := j.DB.WithAdvisoryLock(ctx, LockKey, func(ctx context.Context) error {
		var err error
		res, err = j.RunOnce(ctx)
		return err
	})
	return res, err
}

// RunOnce menjalankan satu putaran untuk semua tabel tanpa advisory lock.
// Galat satu tabel tidak menghentikan tabel lain; semua galat digabung.
func (j *Job) RunOnce(ctx context.Context) (Result, error) {
	j.defaults()
	res := Result{Deleted: make(map[string]int64, len(j.policies))}
	now := j.Now()
	var errs []error
	for _, p := range j.policies {
		n, more, err := j.purge(ctx, p, now.Add(-p.MaxAge))
		res.Deleted[p.Table] = n
		res.More = res.More || more
		if n > 0 {
			j.Log.Info("retensi: baris lama dihapus", slog.String("table", p.Table), slog.Int64("rows", n),
				slog.Int("max_age_days", days(p.MaxAge)), slog.Bool("has_more", more))
		}
		if err != nil {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			errorsTotal.WithLabelValues(p.Table).Inc()
			errs = append(errs, fmt.Errorf("%s: %w", p.Table, err))
			continue
		}
		lastSuccess.WithLabelValues(p.Table).Set(float64(j.Now().Unix()))
	}
	return res, errors.Join(errs...)
}

// purge menghapus baris p yang lebih tua dari cutoff, paling banyak
// MaxBatches batch. more = batas batch tercapai sebelum baris lama habis.
func (j *Job) purge(ctx context.Context, p Policy, cutoff time.Time) (total int64, more bool, err error) {
	for i := range j.MaxBatches {
		if i > 0 && j.Pause > 0 {
			if err := sleep(ctx, j.Pause); err != nil {
				return total, false, err
			}
		}
		n, err := j.exec(ctx, p, cutoff, j.BatchSize)
		if n > 0 {
			total += n
			deletedTotal.WithLabelValues(p.Table).Add(float64(n))
		}
		if err != nil {
			return total, false, err
		}
		if n < int64(j.BatchSize) {
			return total, false, nil
		}
	}
	return total, true, nil
}

// deleteBatch menghapus satu batch dan mencatat audit di transaksi yang sama.
func (j *Job) deleteBatch(ctx context.Context, p Policy, cutoff time.Time, limit int) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, batchTimeout)
	defer cancel()
	var n int64
	err := j.DB.InTx(ctx, func(tx *db.Tx) error {
		tag, err := tx.Exec(ctx, p.purge, cutoff, limit)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		if n > 0 {
			tx.Audit(audit.Entry{
				ActorType: "system", ActorID: "retention", SourceSystem: "worker:retention",
				Action: "retention.purged", EntityType: "table", EntityID: p.Table,
				Details: map[string]any{
					"rows":         n,
					"max_age_days": days(p.MaxAge),
					"cutoff":       cutoff.UTC().Format(time.RFC3339),
				},
			})
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

func days(d time.Duration) int { return int(d / day) }

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
