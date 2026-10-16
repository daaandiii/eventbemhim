// Package monitor memeriksa invarian alur secara berkala (docs/PLAN.md §4h)
// dan mengekspos gauge registrations_stuck{stage} untuk Prometheus dan panel.
package monitor

import (
	"context"
	"log/slog"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
)

// Nama stage (label registrations_stuck{stage}).
const (
	StageConfirmedNoTicket  = "confirmed_no_ticket" // confirmed tanpa tiket > 2 mnt
	StageTicketUnsynced     = "ticket_unsynced"     // tiket belum tersinkron ke gerbang > 5 mnt
	StagePaymentCreating    = "payment_creating"    // pembayaran CREATING > 5 mnt
	StageUnpaidOverdue      = "unpaid_overdue"      // UNPAID melewati expires_at + grace
	StageCertificateMissing = "certificate_missing" // event closed, hadir, tanpa sertifikat > 10 mnt
	StageOutboxPending      = "outbox_pending"      // outbox belum terkirim > 1 mnt
	StageDLQ                = "dlq"                 // pesan di DLQ
	StageWebhookFailed      = "webhook_failed"      // webhook mitra berstatus failed
)

// UnpaidGrace adalah toleransi setelah expires_at sebelum UNPAID dianggap macet.
const UnpaidGrace = 5 * time.Minute

// Stuck adalah gauge registrations_stuck{stage}.
var Stuck = prometheus.NewGaugeVec(prometheus.GaugeOpts{
	Name: "registrations_stuck",
	Help: "Jumlah item yang melanggar invarian alur per stage (0 = sehat; -1 = tidak bisa diperiksa).",
}, []string{"stage"})

// Collectors mengembalikan metrik paket monitor (didaftarkan cmd/worker).
func Collectors() []prometheus.Collector { return []prometheus.Collector{Stuck} }

// SQL per stage (hitungan dari DB core).
var dbChecks = map[string]string{
	StageConfirmedNoTicket: `SELECT count(*) FROM registrations r WHERE r.status = 'confirmed'
		AND coalesce(r.confirmed_at, r.updated_at) < now() - interval '2 minutes'
		AND NOT EXISTS (SELECT 1 FROM tickets t WHERE t.registration_id = r.id)`,
	StageTicketUnsynced: `SELECT count(*) FROM tickets t WHERE t.status <> 'void'
		AND t.absensi_synced_version < t.version AND t.updated_at < now() - interval '5 minutes'`,
	StagePaymentCreating: `SELECT count(*) FROM payments p WHERE p.status = 'CREATING'
		AND p.created_at < now() - interval '5 minutes'`,
	StageUnpaidOverdue: `SELECT count(*) FROM payments p WHERE p.status = 'UNPAID'
		AND p.expires_at IS NOT NULL AND p.expires_at < now() - interval '5 minutes'`,
	StageCertificateMissing: `SELECT count(*) FROM registrations r JOIN events e ON e.id = r.event_id
		WHERE e.status = 'closed' AND e.closed_at < now() - interval '10 minutes' AND r.status = 'confirmed'
		AND EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id)
		AND NOT EXISTS (SELECT 1 FROM certificates c WHERE c.registration_id = r.id)`,
	StageOutboxPending: `SELECT count(*) FROM outbox WHERE published_at IS NULL AND created_at < now() - interval '1 minute'`,
}

// Querier adalah subset pgxpool.Pool.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Snapshot adalah hasil satu putaran pemeriksaan.
type Snapshot struct {
	CheckedAt time.Time        `json:"checked_at"`
	Stages    map[string]int64 `json:"stages"` // -1 = tidak bisa diperiksa
}

// Healthy bernilai true bila semua stage 0.
func (s Snapshot) Healthy() bool {
	for _, n := range s.Stages {
		if n != 0 {
			return false
		}
	}
	return true
}

var (
	lastMu sync.RWMutex
	last   Snapshot
)

// Last mengembalikan snapshot terakhir (untuk panel; kosong sebelum putaran pertama).
func Last() Snapshot {
	lastMu.RLock()
	defer lastMu.RUnlock()
	return last
}

// CheckDB menghitung stage berbasis DB.
func CheckDB(ctx context.Context, q Querier) map[string]int64 {
	out := make(map[string]int64, len(dbChecks))
	names := make([]string, 0, len(dbChecks))
	for k := range dbChecks {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, stage := range names {
		var n int64
		if err := q.QueryRow(ctx, dbChecks[stage]).Scan(&n); err != nil {
			n = -1
		}
		out[stage] = n
	}
	return out
}

// countDLQ menghitung pesan di semua DLQ lewat QueueDeclarePassive (-1 bila gagal).
func countDLQ(ctx context.Context, amqpURL string) int64 {
	if amqpURL == "" {
		return -1
	}
	conn, err := amqp.DialConfig(amqpURL, amqp.Config{Dial: amqp.DefaultDial(5 * time.Second)})
	if err != nil {
		return -1
	}
	defer conn.Close()
	var total int64
	for _, q := range mq.MainQueues {
		if ctx.Err() != nil {
			return -1
		}
		ch, err := conn.Channel()
		if err != nil {
			return -1
		}
		info, err := ch.QueueDeclarePassive(mq.DLQName(q.Name), true, false, false, false, nil)
		if err == nil {
			total += int64(info.Messages)
		}
		_ = ch.Close()
	}
	return total
}

// RunOnce menjalankan satu putaran pemeriksaan dan memperbarui gauge.
func RunOnce(ctx context.Context, d deps.Deps) Snapshot {
	snap := Snapshot{CheckedAt: time.Now().UTC(), Stages: map[string]int64{}}
	if d.DB != nil {
		for k, v := range CheckDB(ctx, d.DB.Pool) {
			snap.Stages[k] = v
		}
	}
	snap.Stages[StageDLQ] = countDLQ(ctx, d.Cfg.AMQPURL.Reveal())
	snap.Stages[StageWebhookFailed] = -1
	if d.Absensi != nil {
		sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if st, err := d.Absensi.Status(sctx); err == nil {
			snap.Stages[StageWebhookFailed] = int64(st.Webhook.Failed)
		}
		cancel()
	}
	for stage, n := range snap.Stages {
		Stuck.WithLabelValues(stage).Set(float64(n))
	}
	lastMu.Lock()
	last = snap
	lastMu.Unlock()
	return snap
}

// Run memeriksa invarian tiap MONITOR_INTERVAL (default 30 dtk) sampai ctx selesai.
func Run(ctx context.Context, d deps.Deps) error {
	interval := 30 * time.Second
	if v, err := time.ParseDuration(os.Getenv("MONITOR_INTERVAL")); err == nil && v >= time.Second {
		interval = v
	}
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		snap := RunOnce(ctx, d)
		if !snap.Healthy() {
			attrs := []any{}
			for k, v := range snap.Stages {
				if v != 0 {
					attrs = append(attrs, slog.Int64(k, v))
				}
			}
			log.Warn("monitor invarian: ada yang macet", attrs...)
		}
	}
}
