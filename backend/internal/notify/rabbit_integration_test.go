//go:build integration

package notify_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

const rabbitImage = "rabbitmq:4.3.6-management-alpine@sha256:3505b6096cdbc083bcc363e74366f575ecd0c1a55be4dadcbc60fa08e34647e1"

func startRabbit(t *testing.T) string {
	t.Helper()
	if os.Getenv("TESTCONTAINERS_RYUK_DISABLED") == "" {
		_ = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        rabbitImage,
			ExposedPorts: []string{"5672/tcp"},
			Env:          map[string]string{"RABBITMQ_DEFAULT_USER": "test", "RABBITMQ_DEFAULT_PASS": "test", "RABBITMQ_DEFAULT_VHOST": "eventbem"},
			WaitingFor:   wait.ForLog("Server startup complete").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if c != nil {
		t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	}
	if err != nil {
		t.Fatalf("rabbitmq: %v", err)
	}
	hp, err := c.PortEndpoint(ctx, "5672/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("amqp://test:test@%s/eventbem", hp)
}

// E2E BL-16 lewat RabbitMQ sungguhan: 300 certificate.issued, kuota 100/jam (80 untuk
// email massal). Kelebihan ditunda ke antrean tunda (Defer), kembali lewat
// eventbem.requeue, dan akhirnya terkirim semua tanpa eb-attempt naik dan tanpa DLQ.
func TestQuotaDeferralThroughRabbitMQ(t *testing.T) {
	pg := testutil.Start(t)
	url := startRabbit(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	ids := seedCertificates(t, pg.App, 300)
	ns, tr, _ := quotaService(t, pg.App, 100)
	var maxAttempt, calls atomic.Int32
	handle := func(ctx context.Context, m mq.Message) error {
		calls.Add(1)
		if int32(m.Attempt) > maxAttempt.Load() {
			maxAttempt.Store(int32(m.Attempt))
		}
		return ns.Handle(ctx, m)
	}
	consumers := []mq.Consumer{{Queue: mq.QueueNotifications, Bindings: notify.Bindings, Prefetch: 10, Handle: handle}}
	tiers := []mq.RetryTier{{Name: "10s", TTL: 50 * time.Millisecond}, {Name: "1m", TTL: 100 * time.Millisecond}, {Name: "10m", TTL: 150 * time.Millisecond}}
	deferTiers := []mq.RetryTier{{Name: "15m", TTL: 200 * time.Millisecond}, {Name: "1h", TTL: 300 * time.Millisecond}}
	b := mq.OpenBrokerWith(ctx, url, tiers, deferTiers, consumers, log)
	b.BreakerThreshold = 1000
	go func() { _ = b.RunConsumers(ctx, consumers) }()

	pub := mq.OutboxPublisher{P: b.Publisher}
	for i, id := range ids {
		pctx, pcancel := context.WithTimeout(ctx, 30*time.Second)
		err := pub.PublishOutbox(pctx, outbox.Record{ID: fmt.Sprintf("cert-%d", i), Type: outbox.CertificateIssued,
			Payload: []byte(`{"certificate_id":"` + id + `"}`), CreatedAt: time.Now()})
		pcancel()
		if err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
	}
	sentCerts := func() int {
		return countP(t, pg.App, `SELECT count(*) FROM email_log WHERE template = 'certificate_issued' AND status = 'sent'`)
	}
	// Kuota penuh dulu (80 terkirim, sisanya ditunda) sebelum waktu "berjalan".
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) && countP(t, pg.App, `SELECT count(*) FROM email_log WHERE status = 'deferred'`) < 200 {
		time.Sleep(100 * time.Millisecond)
	}
	if n := sentCerts(); n != 80 {
		t.Fatalf("sebelum jam berganti terkirim %d, mau tepat 80 (kuota massal)", n)
	}
	deadline = time.Now().Add(120 * time.Second)
	for sentCerts() < 300 && time.Now().Before(deadline) {
		passHour(t, pg.App) // satu "jam" berlalu: jendela kuota kosong lagi
		time.Sleep(400 * time.Millisecond)
	}
	if n := sentCerts(); n != 300 {
		t.Fatalf("sertifikat terkirim %d dari 300", n)
	}
	time.Sleep(500 * time.Millisecond) // biarkan sisa salinan tunda (duplikat) kembali dan di-Ack
	if n := countP(t, pg.App, `SELECT count(DISTINCT to_hash) FROM email_log WHERE template = 'certificate_issued' AND status = 'sent'`); n != 300 {
		t.Fatalf("penerima unik %d", n)
	}
	if n := countP(t, pg.App, `SELECT count(*) FROM email_log WHERE status <> 'sent'`); n != 0 {
		t.Fatalf("%d email belum terkirim", n)
	}
	tr.mu.Lock()
	certs := 0
	for _, raw := range tr.sent {
		if strings.Contains(raw, "Seminar Massal") {
			certs++
		}
	}
	tr.mu.Unlock()
	if certs != 300 {
		t.Fatalf("transport mengirim %d email sertifikat, mau 300 (tanpa duplikat)", certs)
	}
	if maxAttempt.Load() != 0 || calls.Load() <= 300 {
		t.Fatalf("penundaan tidak boleh memakan eb-attempt: max attempt %d, panggilan %d", maxAttempt.Load(), calls.Load())
	}
	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := ch.Get(mq.DLQName(mq.QueueNotifications), true); err != nil || ok {
		t.Fatalf("DLQ harus kosong: ok=%v err=%v", ok, err)
	}
}

// Routing key notifikasi siap produksi (pembayaran, refund.*, perubahan event, fan-out
// notify.*) sampai ke antrean notifications lewat RabbitMQ sungguhan: tidak ada yang jatuh
// ke eventbem.unroutable dan tidak bocor ke antrean lain. Deklarasi ulang tetap idempoten.
func TestNotificationRoutingThroughRabbitMQ(t *testing.T) {
	url := startRabbit(t)
	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	top := mq.BuildTopology(mq.DefaultRetryTiers(), []mq.Consumer{notify.Consumer(deps.Deps{}), notify.AuthConsumer(deps.Deps{})})
	for range 2 {
		if err := mq.Declare(ch, top); err != nil {
			t.Fatalf("deklarasi topologi: %v", err)
		}
	}
	keys := []string{outbox.PaymentPending, outbox.PaymentReceived, outbox.PaymentReminderDue, outbox.RefundCreated,
		outbox.RefundCompleted, "refund.declined", outbox.EventCancelled, outbox.EventRescheduled, outbox.EventVenueChanged,
		outbox.NotifyEventChanged, outbox.NotifyEventCancelled, outbox.NotifyTicketResend}
	ctx := context.Background()
	for i, k := range keys {
		if err := ch.PublishWithContext(ctx, mq.ExchangeEvents, k, false, false, amqp.Publishing{
			MessageId: fmt.Sprintf("r-%d", i), Type: k, Body: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
	}
	depth := func(q string) int {
		t.Helper()
		info, err := ch.QueueDeclarePassive(q, true, false, false, false, nil)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return info.Messages
	}
	deadline := time.Now().Add(10 * time.Second)
	for depth(mq.QueueNotifications) < len(keys) && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if n := depth(mq.QueueNotifications); n != len(keys) {
		t.Fatalf("notifications menerima %d dari %d pesan", n, len(keys))
	}
	for _, q := range []string{mq.QueueUnroutable, mq.QueueCertificates, mq.QueueTicketing, mq.QueueAbsensiSync, mq.QueueNotificationsAuth} {
		if n := depth(q); n != 0 {
			t.Errorf("%s menerima %d pesan notifikasi", q, n)
		}
	}
}
