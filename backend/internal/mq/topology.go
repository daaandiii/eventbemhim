package mq

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Exchange dan antrean (plan §4h). Semua di vhost eventbem.
const (
	ExchangeEvents     = "eventbem.events"     // topic, alternate-exchange eventbem.unroutable
	ExchangeUnroutable = "eventbem.unroutable" // fanout
	ExchangeRetry      = "eventbem.retry"      // topic, rk <tier>.<q>
	ExchangeRequeue    = "eventbem.requeue"    // topic, rk *.<q>
	ExchangeDLX        = "eventbem.dlx"        // direct, rk <q>
	QueueUnroutable    = "eventbem.unroutable"

	QueueTicketing     = "ticketing"
	QueueAbsensiSync   = "absensi-sync"
	QueueCertificates  = "certificates"
	QueueNotifications = "notifications"
	// QueueNotificationsAuth: email akun (auth.*: OTP verifikasi/reset, akun
	// sudah ada, Google ditautkan) dipisah dari email massal agar OTP tidak
	// antre di belakang ratusan email sertifikat.
	QueueNotificationsAuth = "notifications-auth"
)

// Header AMQP milik aplikasi.
const (
	HeaderAttempt     = "eb-attempt"
	HeaderOriginQueue = "eb-origin-queue"
	HeaderLastError   = "eb-last-error"
	HeaderRequestID   = "eb-request-id"
	// Penundaan (Defer) tidak menaikkan eb-attempt: eb-defer-count menghitung
	// penundaan, eb-defer-since = unix detik penundaan pertama.
	HeaderDeferCount = "eb-defer-count"
	HeaderDeferSince = "eb-defer-since"
)

// MaxAttempts: galat transien dengan eb-attempt < MaxAttempts dikirim ke tier
// retry; selebihnya ke DLX.
const MaxAttempts = 3

// MaxDeferAge: pesan yang sudah ditunda lebih lama dari ini dipindah ke DLQ
// (terlihat di panel; requeue manual memulai jatah tunda baru).
const MaxDeferAge = 24 * time.Hour

// QueueSpec adalah satu quorum queue utama beserta binding default-nya.
type QueueSpec struct {
	Name            string
	Bindings        []string // routing key di eventbem.events
	ConsumerTimeout time.Duration
}

// MainQueues adalah antrean utama (plan §4h). notifications juga menerima
// user.erased untuk email "data dihapus" (keputusan A2-async); auth.* pindah
// ke notifications-auth (BL-16). Binding notifikasi siap produksi (pembayaran,
// refund.*, perubahan event, fan-out notify.*) hanya menambah routing key.
var MainQueues = []QueueSpec{
	{Name: QueueTicketing, Bindings: []string{"ticket.requested"}, ConsumerTimeout: 5 * time.Minute},
	{Name: QueueAbsensiSync, Bindings: []string{"ticket.issued", "ticket.revoked", "registration.cancelled", "user.erased"}, ConsumerTimeout: 5 * time.Minute},
	{Name: QueueCertificates, Bindings: []string{"event.closed", "certificate.requested", "attendance.recorded"}, ConsumerTimeout: 10 * time.Minute},
	{Name: QueueNotifications, Bindings: NotificationBindings, ConsumerTimeout: 5 * time.Minute},
	{Name: QueueNotificationsAuth, Bindings: []string{"auth.*"}, ConsumerTimeout: 5 * time.Minute},
}

// NotificationBindings adalah routing key antrean notifications. refund.*
// sengaja wildcard: keputusan refund apa pun (selesai atau tidak dikembalikan)
// dibaca ulang dari DB oleh consumer.
var NotificationBindings = []string{
	"pass.registered", "certificate.issued", "certificate.reissued", "payment.expired", "user.erased",
	"payment.pending", "payment.received", "payment.reminder_due", "refund.*",
	"event.cancelled", "event.rescheduled", "event.venue_changed",
	"notify.event_changed", "notify.event_cancelled", "notify.ticket_resend",
	// Jalur B (BL-58): email admin untuk pembayaran perlu ditinjau dan selisih rekonsiliasi.
	"payment.needs_review", "payment.reconcile_differences",
	// Jalur C gelombang 3: pengingat event (BL-43) dan pengumuman panitia (BL-59,
	// fan-out lalu satu pesan per penerima).
	"notify.event_reminder", "notify.announcement", "notify.announcement_email",
}

// RemovedBindings adalah binding versi lama yang dilepas pada setiap deklarasi,
// SETELAH binding baru terpasang (tidak ada jeda tanpa rute): auth.* tidak
// lagi masuk notifications. Pesan auth.* yang sudah terlanjur ada di
// notifications tetap diproses consumer-nya.
var RemovedBindings = []BindingDecl{
	{Queue: QueueNotifications, Exchange: ExchangeEvents, Key: "auth.*"},
}

// IsMainQueue melaporkan apakah q antrean utama yang dikenal.
func IsMainQueue(q string) bool {
	return slices.ContainsFunc(MainQueues, func(s QueueSpec) bool { return s.Name == q })
}

// DLQName mengembalikan nama DLQ untuk antrean q.
func DLQName(q string) string { return "eventbem." + q + ".dlq" }

// RetryTier adalah satu tingkat retry tertunda (TTL lalu kembali lewat eventbem.requeue).
type RetryTier struct {
	Name string // 10s | 1m | 10m (nama tetap, dipakai di routing key)
	TTL  time.Duration
}

// Queue mengembalikan nama antrean tier.
func (t RetryTier) Queue() string { return "eventbem.retry." + t.Name }

// DefaultRetryTiers sesuai plan §4h.
func DefaultRetryTiers() []RetryTier {
	return []RetryTier{{"10s", 10 * time.Second}, {"1m", time.Minute}, {"10m", 10 * time.Minute}}
}

// DefaultDeferTiers adalah antrean tunda tambahan untuk pesan Defer (kuota
// email: global_quota sampai sejam, max_sends menunggu operator). Antrean
// tunda memakai exchange eventbem.retry yang sama (rk <tier>.<q>); nama tidak
// boleh sama dengan tier retry.
func DefaultDeferTiers() []RetryTier {
	return []RetryTier{{"15m", 15 * time.Minute}, {"1h", time.Hour}}
}

// RetryTiersFromEnv membaca MQ_RETRY_TTLS="10s,1m,10m" (durasi Go, tepat tiga
// nilai) untuk mempercepat tes. Nama tier tetap; hanya TTL yang berubah.
// Nilai tidak valid diabaikan (pakai default).
func RetryTiersFromEnv(get func(string) string) []RetryTier {
	tiers := DefaultRetryTiers()
	if get == nil {
		return tiers
	}
	raw := strings.TrimSpace(get("MQ_RETRY_TTLS"))
	if raw == "" {
		return tiers
	}
	parts := strings.Split(raw, ",")
	if len(parts) != len(tiers) {
		return tiers
	}
	out := make([]RetryTier, len(tiers))
	for i, p := range parts {
		d, err := time.ParseDuration(strings.TrimSpace(p))
		if err != nil || d <= 0 {
			return DefaultRetryTiers()
		}
		out[i] = RetryTier{Name: tiers[i].Name, TTL: d}
	}
	return out
}

// DelayLines menggabungkan tier retry dan tier tunda (urut TTL naik, nama
// ganda dibuang): semuanya antrean TTL yang bisa dipakai untuk menunda.
func DelayLines(retry, deferTiers []RetryTier) []RetryTier {
	out := make([]RetryTier, 0, len(retry)+len(deferTiers))
	for _, t := range append(slices.Clone(retry), deferTiers...) {
		if !slices.ContainsFunc(out, func(o RetryTier) bool { return o.Name == t.Name }) {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b RetryTier) int { return cmp.Compare(a.TTL, b.TTL) })
	return out
}

// DelayFor memilih antrean tunda pertama dengan TTL >= wait (lines urut naik);
// bila tidak ada, yang terlama. lines kosong menghasilkan tier kosong (publish
// salinan gagal sebagai unroutable, bukan panic).
func DelayFor(lines []RetryTier, wait time.Duration) RetryTier {
	for _, l := range lines {
		if l.TTL >= wait {
			return l
		}
	}
	if len(lines) == 0 {
		return RetryTier{}
	}
	return lines[len(lines)-1]
}

// TierFor mengembalikan tier untuk percobaan ke-attempt (0-based: attempt =
// nilai eb-attempt sebelum dinaikkan).
func TierFor(tiers []RetryTier, attempt int) RetryTier {
	if attempt < 0 {
		attempt = 0
	}
	if attempt >= len(tiers) {
		attempt = len(tiers) - 1
	}
	return tiers[attempt]
}

// QueueDecl adalah deklarasi satu antrean (dipakai Declare dan tes).
type QueueDecl struct {
	Name string
	Args amqp.Table
}

// BindingDecl adalah satu binding antrean ke exchange.
type BindingDecl struct {
	Queue, Exchange, Key string
}

// ExchangeDecl adalah satu deklarasi exchange.
type ExchangeDecl struct {
	Name, Kind string
	Args       amqp.Table
}

// Topology adalah seluruh deklarasi RabbitMQ (murni, bisa dites tanpa broker).
type Topology struct {
	Exchanges  []ExchangeDecl
	Queues     []QueueDecl
	Bindings   []BindingDecl
	Unbindings []BindingDecl // binding lama yang dilepas setelah Bindings terpasang
}

func quorumArgs() amqp.Table {
	return amqp.Table{"x-queue-type": "quorum"}
}

// BuildTopology menyusun topologi dari antrean utama, binding tambahan milik
// consumer, tier retry, dan tier tunda default.
func BuildTopology(tiers []RetryTier, consumers []Consumer) Topology {
	return BuildTopologyWith(tiers, DefaultDeferTiers(), consumers)
}

// BuildTopologyWith sama dengan BuildTopology dengan tier tunda eksplisit
// (tes memakai TTL pendek). Argumen antrean lama tidak berubah; tier tunda
// dan notifications-auth adalah antrean baru.
func BuildTopologyWith(tiers, deferTiers []RetryTier, consumers []Consumer) Topology {
	t := Topology{
		Exchanges: []ExchangeDecl{
			{Name: ExchangeUnroutable, Kind: amqp.ExchangeFanout},
			{Name: ExchangeEvents, Kind: amqp.ExchangeTopic, Args: amqp.Table{"alternate-exchange": ExchangeUnroutable}},
			{Name: ExchangeRetry, Kind: amqp.ExchangeTopic},
			{Name: ExchangeRequeue, Kind: amqp.ExchangeTopic},
			{Name: ExchangeDLX, Kind: amqp.ExchangeDirect},
		},
	}
	t.Queues = append(t.Queues, QueueDecl{Name: QueueUnroutable, Args: quorumArgs()})
	t.Bindings = append(t.Bindings, BindingDecl{Queue: QueueUnroutable, Exchange: ExchangeUnroutable, Key: ""})

	extra := map[string][]string{}
	for _, c := range consumers {
		if c.Queue != "" {
			extra[c.Queue] = append(extra[c.Queue], c.Bindings...)
		}
	}
	for _, q := range MainQueues {
		args := quorumArgs()
		args["x-delivery-limit"] = int32(5)
		args["x-dead-letter-exchange"] = ExchangeDLX
		args["x-dead-letter-routing-key"] = q.Name
		args["x-dead-letter-strategy"] = "at-least-once"
		args["x-overflow"] = "reject-publish"
		args["x-max-length"] = int32(100000)
		args["x-consumer-timeout"] = int32(q.ConsumerTimeout / time.Millisecond)
		t.Queues = append(t.Queues, QueueDecl{Name: q.Name, Args: args})
		keys := slices.Clone(q.Bindings)
		for _, k := range extra[q.Name] {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
		for _, k := range keys {
			t.Bindings = append(t.Bindings, BindingDecl{Queue: q.Name, Exchange: ExchangeEvents, Key: k})
		}
		t.Bindings = append(t.Bindings, BindingDecl{Queue: q.Name, Exchange: ExchangeRequeue, Key: "*." + q.Name})
		t.Queues = append(t.Queues, QueueDecl{Name: DLQName(q.Name), Args: quorumArgs()})
		t.Bindings = append(t.Bindings, BindingDecl{Queue: DLQName(q.Name), Exchange: ExchangeDLX, Key: q.Name})
	}
	for _, tier := range DelayLines(tiers, deferTiers) {
		args := quorumArgs()
		args["x-message-ttl"] = int32(tier.TTL / time.Millisecond)
		args["x-dead-letter-exchange"] = ExchangeRequeue // tanpa rk: rk asli <tier>.<q> dipertahankan
		args["x-dead-letter-strategy"] = "at-least-once"
		args["x-overflow"] = "reject-publish"
		t.Queues = append(t.Queues, QueueDecl{Name: tier.Queue(), Args: args})
		t.Bindings = append(t.Bindings, BindingDecl{Queue: tier.Queue(), Exchange: ExchangeRetry, Key: tier.Name + ".*"})
	}
	for _, old := range RemovedBindings {
		if !slices.Contains(t.Bindings, old) {
			t.Unbindings = append(t.Unbindings, old)
		}
	}
	return t
}

// Declare menerapkan topologi ke broker (idempoten selama argumen tidak
// berubah). Binding lama dilepas paling akhir; melepas binding yang sudah
// tidak ada adalah no-op di RabbitMQ.
func Declare(ch *amqp.Channel, t Topology) error {
	for _, e := range t.Exchanges {
		if err := ch.ExchangeDeclare(e.Name, e.Kind, true, false, false, false, e.Args); err != nil {
			return fmt.Errorf("declare exchange %s: %w", e.Name, err)
		}
	}
	for _, q := range t.Queues {
		if _, err := ch.QueueDeclare(q.Name, true, false, false, false, q.Args); err != nil {
			return fmt.Errorf("declare queue %s: %w", q.Name, err)
		}
	}
	for _, b := range t.Bindings {
		if err := ch.QueueBind(b.Queue, b.Key, b.Exchange, false, nil); err != nil {
			return fmt.Errorf("bind %s<-%s(%s): %w", b.Queue, b.Exchange, b.Key, err)
		}
	}
	for _, b := range t.Unbindings {
		if err := ch.QueueUnbind(b.Queue, b.Key, b.Exchange, nil); err != nil {
			return fmt.Errorf("unbind %s<-%s(%s): %w", b.Queue, b.Exchange, b.Key, err)
		}
	}
	return nil
}
