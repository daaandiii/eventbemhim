package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// RelayLockKey adalah kunci pg_try_advisory_lock leader relay ("EBHRELAY").
// Tidak bentrok dengan goose (4097083626).
const RelayLockKey int64 = 0x45424852454C4159

// Record adalah satu baris outbox yang siap dipublish.
type Record struct {
	ID            string
	Type          string
	AggregateType string
	AggregateID   string
	CorrelationID string
	RequestID     string
	Payload       []byte
	CreatedAt     time.Time
}

// Publisher mem-publish satu record dan menunggu confirm broker.
type Publisher interface {
	PublishOutbox(ctx context.Context, r Record) error
	Blocked() bool
}

// Metrik relay (didaftarkan worker lewat Collectors).
var (
	pendingGauge = prometheus.NewGauge(prometheus.GaugeOpts{Name: "outbox_pending", Help: "Jumlah baris outbox yang belum dipublish."})
	lagGauge     = prometheus.NewGauge(prometheus.GaugeOpts{Name: "outbox_lag_seconds", Help: "Umur baris outbox tertua yang belum dipublish (detik)."})
)

// Collectors mengembalikan metrik paket outbox.
func Collectors() []prometheus.Collector { return []prometheus.Collector{pendingGauge, lagGauge} }

// Relay memindahkan outbox ke broker. Hanya satu leader (advisory lock).
type Relay struct {
	Pool      *pgxpool.Pool
	Pub       Publisher
	Log       *slog.Logger
	Interval  time.Duration // default 1 dtk
	Batch     int           // default 100
	Retention time.Duration // default 7 hari
	LockRetry time.Duration // default 5 dtk
}

// RunRelay menjalankan relay outbox sampai ctx selesai. pub nil = relay
// nonaktif (AMQP belum dikonfigurasi): hanya menunggu ctx.
func RunRelay(ctx context.Context, pool *pgxpool.Pool, pub Publisher, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	if pub == nil {
		log.Warn("relay outbox nonaktif: broker belum dikonfigurasi")
		<-ctx.Done()
		return nil
	}
	return (&Relay{Pool: pool, Pub: pub, Log: log}).Run(ctx)
}

func (r *Relay) defaults() {
	if r.Interval <= 0 {
		r.Interval = time.Second
	}
	if r.Batch <= 0 {
		r.Batch = 100
	}
	if r.Retention <= 0 {
		r.Retention = 7 * 24 * time.Hour
	}
	if r.LockRetry <= 0 {
		r.LockRetry = 5 * time.Second
	}
	if r.Log == nil {
		r.Log = slog.Default()
	}
}

// Run: coba jadi leader; bila berhasil, publish tiap Interval.
func (r *Relay) Run(ctx context.Context) error {
	r.defaults()
	for ctx.Err() == nil {
		led, err := r.lead(ctx)
		if err != nil && ctx.Err() == nil {
			r.Log.Warn("relay outbox: sesi leader berakhir", slog.String("error", err.Error()))
		}
		if led && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(r.LockRetry):
		}
	}
	return nil
}

// lead memegang advisory lock di koneksi khusus selama menjadi leader.
func (r *Relay) lead(ctx context.Context) (bool, error) {
	conn, err := r.Pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Release()
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, RelayLockKey).Scan(&ok); err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	r.Log.Info("relay outbox menjadi leader")
	defer func() {
		if _, err := conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, RelayLockKey); err != nil {
			_ = conn.Conn().Close(context.WithoutCancel(ctx))
		}
	}()
	ticker := time.NewTicker(r.Interval)
	defer ticker.Stop()
	lastClean, lastStats := time.Time{}, time.Time{}
	for {
		select {
		case <-ctx.Done():
			return true, nil
		case <-ticker.C:
		}
		// Koneksi lock mati = lock lepas: berhenti jadi leader.
		if err := conn.Ping(ctx); err != nil {
			_ = conn.Conn().Close(context.WithoutCancel(ctx))
			return true, fmt.Errorf("koneksi lock terputus: %w", err)
		}
		if time.Since(lastStats) >= 10*time.Second {
			r.stats(ctx)
			lastStats = time.Now()
		}
		if time.Since(lastClean) >= time.Hour {
			r.cleanup(ctx)
			lastClean = time.Now()
		}
		for ctx.Err() == nil && !r.Pub.Blocked() {
			n, err := r.RelayOnce(ctx)
			if err != nil {
				r.Log.Warn("relay outbox: publish gagal", slog.String("error", err.Error()))
				break
			}
			if n < r.Batch {
				break
			}
		}
	}
}

// RelayOnce mempublish satu batch (FOR UPDATE SKIP LOCKED) dan menandai
// baris yang sukses. Berhenti pada kegagalan pertama agar urutan terjaga.
func (r *Relay) RelayOnce(ctx context.Context) (int, error) {
	r.defaults()
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	rows, err := tx.Query(ctx, `SELECT id::text, event_type, coalesce(aggregate_type, ''), coalesce(aggregate_id, ''),
		coalesce(correlation_id, ''), coalesce(request_id, ''), payload::text, created_at
		FROM outbox WHERE published_at IS NULL
		ORDER BY created_at, id LIMIT $1 FOR UPDATE SKIP LOCKED`, r.Batch)
	if err != nil {
		return 0, err
	}
	var recs []Record
	for rows.Next() {
		var rec Record
		var payload string
		if err := rows.Scan(&rec.ID, &rec.Type, &rec.AggregateType, &rec.AggregateID, &rec.CorrelationID,
			&rec.RequestID, &payload, &rec.CreatedAt); err != nil {
			rows.Close()
			return 0, err
		}
		rec.Payload = []byte(payload)
		recs = append(recs, rec)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(recs) == 0 {
		return 0, nil
	}
	var done []string
	var pubErr error
	for _, rec := range recs {
		// Batas waktu per pesan agar tx outbox tidak tertahan saat broker hilang.
		pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := r.Pub.PublishOutbox(pctx, rec)
		cancel()
		if err != nil {
			pubErr = fmt.Errorf("event %s (%s): %w", rec.ID, rec.Type, err)
			msg := err.Error()
			if len(msg) > 500 {
				msg = msg[:500]
			}
			if _, uerr := tx.Exec(ctx, `UPDATE outbox SET attempts = attempts + 1, last_error = $2 WHERE id = $1::uuid`,
				rec.ID, msg); uerr != nil {
				return 0, errors.Join(pubErr, uerr)
			}
			break
		}
		done = append(done, rec.ID)
	}
	if len(done) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at = now(), attempts = attempts + 1, last_error = NULL
			WHERE id = ANY($1::uuid[])`, "{"+strings.Join(done, ",")+"}"); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	if pubErr != nil {
		return len(done), pubErr
	}
	return len(done), nil
}

func (r *Relay) stats(ctx context.Context) {
	var n int64
	var lag float64
	if err := r.Pool.QueryRow(ctx, `SELECT count(*), coalesce(extract(epoch FROM now() - min(created_at)), 0)::float8
		FROM outbox WHERE published_at IS NULL`).Scan(&n, &lag); err != nil {
		return
	}
	pendingGauge.Set(float64(n))
	lagGauge.Set(lag)
}

func (r *Relay) cleanup(ctx context.Context) {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM outbox WHERE published_at IS NOT NULL AND published_at < now() - $1::interval`,
		fmt.Sprintf("%d seconds", int64(r.Retention/time.Second)))
	if err != nil {
		r.Log.Warn("relay outbox: pembersihan gagal", slog.String("error", err.Error()))
		return
	}
	if n := tag.RowsAffected(); n > 0 {
		r.Log.Info("relay outbox: baris lama dibersihkan", slog.Int64("rows", n))
	}
}
