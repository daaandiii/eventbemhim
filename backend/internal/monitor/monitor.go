// Package monitor memeriksa invarian alur secara berkala (docs/PLAN.md §4h),
// mengekspos gauge registrations_stuck{stage} untuk Prometheus dan panel, dan
// mengirim alert ke ALERT_WEBHOOK_URL dan email admin (alert.go, notify.go).
// Waktu putaran terakhir (gauge monitor_last_run_timestamp_seconds) dibaca
// /api/readyz lewat /metrics internal worker (lastrun.go).
package monitor

import (
	"context"
	"log/slog"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/retention"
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
	StageEmailProblem       = "email_problem"       // email gagal/tertahan konfigurasi atau kuota, 30 mnt terakhir
	StageAuditChain         = "audit_chain_invalid" // 1 bila rantai audit rusak pada verifikasi terakhir
)

// UnpaidGrace adalah toleransi setelah expires_at sebelum UNPAID dianggap macet.
const UnpaidGrace = 5 * time.Minute

// DefaultAuditInterval adalah jeda bawaan verifikasi rantai audit (membaca
// seluruh audit_log, jadi tidak tiap putaran). MONITOR_AUDIT_INTERVAL=0 mematikan.
const DefaultAuditInterval = 10 * time.Minute

// roundTimeout membatasi satu putaran agar kueri yang menggantung tidak
// menghentikan monitor (umur snapshot dipantau /api/readyz).
const roundTimeout = 25 * time.Second

// LastRunMetric adalah nama gauge waktu putaran terakhir (dibaca /api/readyz).
const LastRunMetric = "monitor_last_run_timestamp_seconds"

// Stuck adalah gauge registrations_stuck{stage}.
var Stuck = prometheus.NewGaugeVec(prometheus.GaugeOpts{
	Name: "registrations_stuck",
	Help: "Jumlah item yang melanggar invarian alur per stage (0 = sehat; -1 = tidak bisa diperiksa).",
}, []string{"stage"})

// LastRun adalah gauge LastRunMetric (detik Unix; 0 sebelum putaran pertama).
var LastRun = prometheus.NewGauge(prometheus.GaugeOpts{
	Name: LastRunMetric,
	Help: "Waktu (detik Unix) putaran monitor invarian terakhir selesai.",
})

// Collectors mengembalikan metrik paket monitor (didaftarkan cmd/worker),
// termasuk metrik job retensi (paket retention) agar ikut tampil di /metrics
// internal worker tanpa mengubah cmd/worker. Jangan daftarkan
// retention.Collectors() lagi di registry yang sama: MustRegister panik bila ganda.
func Collectors() []prometheus.Collector {
	return append([]prometheus.Collector{Stuck, LastRun}, retention.Collectors()...)
}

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

// emailProblemSQL menghitung email bermasalah 30 menit terakhir: gagal dan belum
// pulih minimal 5 menit (retry biasa tidak ikut terhitung), atau ditahan karena
// konfigurasi/kuota ($1 = daftar suppress_reason, lihat emailProblemReasons).
// Ditambah jalur C (BL-41): email berstatus deferred (penundaan kuota, BL-16)
// yang menunggu MAIL_SMTP_MAX_SENDS dibuka (perlu tindakan operator) atau sudah
// tertunda lebih dari 1 jam (indeks parsial migrasi 00101). Batas atas 26 jam:
// baris deferred ditutup mailer.ExpireDeferred setelah 25 jam (pesan sudah di
// DLQ), jadi baris yang tertinggal karena job itu gagal tidak memicu alarm
// berulang sampai retensi 90 hari; invarian ops email_deferred_1h tetap
// menampilkannya.
const emailProblemSQL = `SELECT count(*) FROM email_log WHERE (created_at > now() - interval '30 minutes'
	AND ((status = 'failed' AND created_at < now() - interval '5 minutes')
		OR (status = 'suppressed' AND suppress_reason = ANY($1))))
	OR (status = 'deferred' AND created_at > now() - interval '26 hours'
		AND (suppress_reason = 'max_sends' OR created_at < now() - interval '1 hour'))`

// emailProblemReasons: alasan suppress yang berarti email peserta tidak sampai
// karena konfigurasi atau kuota. Domain cadangan, alamat tidak valid, dan throttle
// per penerima bukan masalah sistem. Mode log hanya dihitung saat pembayaran
// berjalan di mode production (platform.PaymentMode), karena di demo dan sandbox
// mode log memang disengaja.
func emailProblemReasons(get platform.Getenv) []string {
	out := []string{mailer.ReasonNotAllowlisted, mailer.ReasonMaxSends, mailer.ReasonGlobalQuota, mailer.ReasonNotConfigured}
	if platform.PaymentMode(get("TRIPAY_BASE_URL")) == platform.PaymentModeProduction {
		out = append(out, mailer.ReasonDeliveryLog)
	}
	return out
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

// countEmailProblems menghitung stage email_problem (-1 bila kueri gagal).
func countEmailProblems(ctx context.Context, q Querier, reasons []string) int64 {
	var n int64
	if err := q.QueryRow(ctx, emailProblemSQL, reasons).Scan(&n); err != nil {
		return -1
	}
	return n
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

// checker menjalankan putaran pemeriksaan. Verifikasi rantai audit membaca
// seluruh audit_log, jadi dijalankan di goroutine sendiri (auditLoop) dengan
// tenggat sendiri tiap auditEvery; putaran hanya membaca hasil terakhirnya
// sehingga verifikasi yang lambat tidak menghabiskan tenggat putaran (DLQ dan
// status absensi tetap terperiksa).
type checker struct {
	d            deps.Deps
	emailReasons []string
	auditEvery   time.Duration                           // 0 = rantai audit tidak diverifikasi
	verifyAudit  func(ctx context.Context) (bool, error) // nil = tidak ada kunci audit

	auditMu      sync.Mutex
	auditNext    time.Time // verifikasi berikutnya
	auditVal     int64
	auditHave    bool // sudah ada hasil yang boleh dilaporkan
	auditFails   int  // galat berturut-turut (dasar backoff)
	auditSuspect bool // satu hasil rusak menunggu konfirmasi verifikasi ulang
}

// auditRetry adalah jeda dasar verifikasi ulang setelah galat (berlipat dua
// tiap galat berturut-turut sampai auditEvery) dan jeda konfirmasi hasil rusak.
const auditRetry = time.Minute

// auditTimeout membatasi satu verifikasi rantai audit (terpisah dari roundTimeout).
const auditTimeout = 2 * time.Minute

// auditTick adalah jeda pemeriksaan jadwal di auditLoop (murah; verifikasi
// sebenarnya hanya berjalan bila auditNext sudah lewat).
const auditTick = 15 * time.Second

// verifySnapshot memverifikasi rantai audit di satu transaksi REPEATABLE READ
// READ ONLY, sehingga audit_head, audit_log, dan audit_checkpoints dibaca dari
// snapshot yang sama. Tanpa itu, entri yang ter-COMMIT di antara pembacaan head
// dan pembacaan baris (atau checkpoint yang lebih baru dari baris yang terbaca)
// membuat rantai utuh tampak rusak.
func verifySnapshot(ctx context.Context, pool *pgxpool.Pool, keys *audit.Keyring) (bool, error) {
	var res audit.Result
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error {
			var err error
			res, err = audit.Verify(ctx, tx, keys)
			return err
		})
	if err != nil {
		return false, err
	}
	return res.Valid(), nil
}

func newChecker(d deps.Deps, get platform.Getenv, auditEvery time.Duration) *checker {
	c := &checker{d: d, emailReasons: emailProblemReasons(get), auditEvery: auditEvery}
	if d.DB != nil && d.DB.Pool != nil && d.DB.Audit != nil && d.DB.Audit.Keys != nil {
		pool, keys := d.DB.Pool, d.DB.Audit.Keys
		c.verifyAudit = func(ctx context.Context) (bool, error) {
			return verifySnapshot(ctx, pool, keys)
		}
	}
	return c
}

// auditEnabled melaporkan apakah rantai audit diverifikasi.
func (c *checker) auditEnabled() bool { return c.auditEvery > 0 && c.verifyAudit != nil }

// auditBackoff mengembalikan jeda setelah fails galat berturut-turut.
func (c *checker) auditBackoff(fails int) time.Duration {
	d := auditRetry
	for i := 1; i < fails && d < c.auditEvery; i++ {
		d *= 2
	}
	if d > c.auditEvery {
		d = c.auditEvery
	}
	if d < auditRetry {
		d = auditRetry
	}
	return d
}

// auditStage menjalankan verifikasi bila jadwalnya tiba lalu mengembalikan nilai
// stage audit (0 utuh, 1 rusak, -1 gagal diperiksa) dan apakah nilai itu boleh
// dilaporkan. Hasil sukses dipakai sampai auditEvery lewat; galat diulang dengan
// backoff. Hasil rusak baru dilaporkan setelah verifikasi ulang (auditRetry
// kemudian) juga rusak, agar satu pembacaan janggal tidak memicu alarm
// pemalsuan. Dipanggil dari satu goroutine saja (auditLoop atau tes).
func (c *checker) auditStage(ctx context.Context, now time.Time) (int64, bool) {
	if !c.auditEnabled() {
		return 0, false
	}
	c.auditMu.Lock()
	if now.Before(c.auditNext) {
		v, ok := c.auditVal, c.auditHave
		c.auditMu.Unlock()
		return v, ok
	}
	c.auditMu.Unlock()

	vctx, cancel := context.WithTimeout(ctx, auditTimeout)
	valid, err := c.verifyAudit(vctx)
	cancel()

	c.auditMu.Lock()
	defer c.auditMu.Unlock()
	switch {
	case err != nil:
		c.auditFails++
		c.auditSuspect = false
		c.auditVal, c.auditHave = -1, true
		c.auditNext = now.Add(c.auditBackoff(c.auditFails))
		return c.auditVal, c.auditHave
	case valid:
		c.auditVal, c.auditHave = 0, true
		c.auditSuspect = false
	case c.auditSuspect || (c.auditHave && c.auditVal == 1):
		c.auditVal, c.auditHave = 1, true
		c.auditSuspect = false
	default:
		// Rusak pertama kali: nilai lama tetap, konfirmasi sebentar lagi.
		c.auditFails = 0
		c.auditSuspect = true
		c.auditNext = now.Add(auditRetry)
		return c.auditVal, c.auditHave
	}
	c.auditFails = 0
	c.auditNext = now.Add(c.auditEvery)
	return c.auditVal, c.auditHave
}

// auditCurrent mengembalikan hasil verifikasi terakhir tanpa memverifikasi.
func (c *checker) auditCurrent() (int64, bool) {
	if !c.auditEnabled() {
		return 0, false
	}
	c.auditMu.Lock()
	defer c.auditMu.Unlock()
	return c.auditVal, c.auditHave
}

// auditLoop memverifikasi rantai audit sesuai jadwal sampai ctx selesai.
func (c *checker) auditLoop(ctx context.Context, tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		c.auditStage(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// round menjalankan satu putaran lalu memperbarui gauge dan snapshot terakhir.
func (c *checker) round(ctx context.Context) Snapshot {
	d := c.d
	snap := Snapshot{CheckedAt: time.Now().UTC(), Stages: map[string]int64{}}
	if d.DB != nil {
		for k, v := range CheckDB(ctx, d.DB.Pool) {
			snap.Stages[k] = v
		}
		snap.Stages[StageEmailProblem] = countEmailProblems(ctx, d.DB.Pool, c.emailReasons)
	}
	if v, ok := c.auditCurrent(); ok {
		snap.Stages[StageAuditChain] = v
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
	LastRun.Set(float64(time.Now().UnixNano()) / 1e9)
	lastMu.Lock()
	last = snap
	lastMu.Unlock()
	return snap
}

// RunOnce menjalankan satu putaran pemeriksaan (tanpa verifikasi rantai audit)
// dan memperbarui gauge.
func RunOnce(ctx context.Context, d deps.Deps) Snapshot {
	return newChecker(d, os.Getenv, 0).round(ctx)
}

// auditIntervalFromEnv membaca MONITOR_AUDIT_INTERVAL (durasi Go; "0"/"off" = mati).
func auditIntervalFromEnv(get platform.Getenv) time.Duration {
	v := strings.ToLower(strings.TrimSpace(get("MONITOR_AUDIT_INTERVAL")))
	switch v {
	case "":
		return DefaultAuditInterval
	case "0", "off":
		return 0
	}
	if d, err := time.ParseDuration(v); err == nil && d >= time.Minute {
		return d
	}
	return DefaultAuditInterval
}

// Run memeriksa invarian segera saat start lalu tiap MONITOR_INTERVAL (default
// 30 dtk) sampai ctx selesai, dan meneruskan setiap snapshot ke pengirim alert.
func Run(ctx context.Context, d deps.Deps) error {
	interval := 30 * time.Second
	if v, err := time.ParseDuration(os.Getenv("MONITOR_INTERVAL")); err == nil && v >= time.Second {
		interval = v
	}
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	c := newChecker(d, os.Getenv, auditIntervalFromEnv(os.Getenv))
	if c.auditEnabled() {
		actx, stop := context.WithCancel(ctx)
		auditDone := make(chan struct{})
		go func() { defer close(auditDone); c.auditLoop(actx, auditTick) }()
		defer func() { stop(); <-auditDone }()
	}
	al := AlerterFromEnv(d, os.Getenv, log)
	defer func() {
		// Pengiriman yang sedang berjalan sudah dibatalkan ctx; jangan menahan shutdown lama.
		done := make(chan struct{})
		go func() { al.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		rctx, cancel := context.WithTimeout(ctx, roundTimeout)
		snap := c.round(rctx)
		cancel()
		if !snap.Healthy() {
			attrs := []any{}
			for k, v := range snap.Stages {
				if v != 0 {
					attrs = append(attrs, slog.Int64(k, v))
				}
			}
			log.Warn("monitor invarian: ada yang macet", attrs...)
		}
		al.Process(ctx, snap)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}
