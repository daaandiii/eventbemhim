//go:build integration

package mq_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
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

type counter struct {
	mu    sync.Mutex
	calls map[string][]int // message id -> attempt per panggilan
}

func (c *counter) add(id string, attempt int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls[id] = append(c.calls[id], attempt)
	return len(c.calls[id])
}

func (c *counter) get(id string) []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]int(nil), c.calls[id]...)
}

func TestRunnerRetryAndDLQ(t *testing.T) {
	url := startRabbit(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	tiers := []mq.RetryTier{{Name: "10s", TTL: 300 * time.Millisecond}, {Name: "1m", TTL: 300 * time.Millisecond}, {Name: "10m", TTL: 300 * time.Millisecond}}
	cnt := &counter{calls: map[string][]int{}}
	consumers := []mq.Consumer{{Queue: mq.QueueTicketing, Prefetch: 10, Handle: func(ctx context.Context, m mq.Message) error {
		n := cnt.add(m.ID, m.Attempt)
		switch m.PayloadString("mode") {
		case "flaky":
			if n < 3 {
				return fmt.Errorf("sementara gagal untuk budi@gmail.com")
			}
		case "always":
			return fmt.Errorf("selalu gagal")
		case "perm":
			return mq.Permanent(fmt.Errorf("data rusak"))
		}
		return nil
	}}}
	b := mq.OpenBroker(ctx, url, tiers, consumers, log)
	b.BreakerThreshold = 100 // breaker diuji terpisah
	go func() { _ = b.RunConsumers(ctx, consumers) }()

	pub := mq.OutboxPublisher{P: b.Publisher}
	for _, mode := range []string{"ok", "flaky", "always", "perm"} {
		rec := outbox.Record{ID: "msg-" + mode, Type: outbox.TicketRequested, CorrelationID: "reg-" + mode,
			RequestID: "req-" + mode, Payload: []byte(`{"mode":"` + mode + `"}`), CreatedAt: time.Now()}
		pctx, pcancel := context.WithTimeout(ctx, 30*time.Second)
		err := pub.PublishOutbox(pctx, rec)
		pcancel()
		if err != nil {
			t.Fatalf("publish %s: %v", mode, err)
		}
	}
	// Event tanpa binding diterima broker lewat alternate-exchange (tidak di-return).
	if err := pub.PublishOutbox(ctx, outbox.Record{ID: "msg-x", Type: "tidak.dikenal", Payload: []byte(`{}`), CreatedAt: time.Now()}); err != nil {
		t.Fatalf("publish unroutable: %v", err)
	}

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if len(cnt.get("msg-always")) >= 4 && len(cnt.get("msg-flaky")) >= 3 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)
	if got := cnt.get("msg-ok"); len(got) != 1 {
		t.Errorf("ok dipanggil %v", got)
	}
	if got := cnt.get("msg-flaky"); len(got) != 3 || got[2] != 2 {
		t.Errorf("flaky attempts = %v", got)
	}
	if got := cnt.get("msg-always"); len(got) != 4 || got[3] != 3 {
		t.Errorf("always attempts = %v (mau 0,1,2,3)", got)
	}
	if got := cnt.get("msg-perm"); len(got) != 1 {
		t.Errorf("perm dipanggil %v", got)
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
	dead := map[string]amqp.Delivery{}
	for range 10 {
		d, ok, err := ch.Get(mq.DLQName(mq.QueueTicketing), true)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		dead[d.MessageId] = d
	}
	if len(dead) != 2 {
		t.Fatalf("DLQ berisi %d pesan, mau 2", len(dead))
	}
	a := dead["msg-always"]
	if a.Headers[mq.HeaderOriginQueue] != mq.QueueTicketing || a.Headers[mq.HeaderAttempt] != int32(3) || a.CorrelationId != "reg-always" {
		t.Errorf("header DLQ always = %v corr=%s", a.Headers, a.CorrelationId)
	}
	if _, ok := a.Headers["x-death"]; ok {
		t.Error("x-death tidak boleh ikut")
	}
	if a.Headers[mq.HeaderRequestID] != "req-always" || a.Type != outbox.TicketRequested {
		t.Errorf("request id/type hilang: %v %s", a.Headers, a.Type)
	}
	if _, ok := dead["msg-perm"]; !ok {
		t.Error("perm tidak masuk DLQ")
	}
	u, ok, err := ch.Get(mq.QueueUnroutable, true)
	if err != nil || !ok || u.MessageId != "msg-x" {
		t.Errorf("unroutable: ok=%v err=%v id=%s", ok, err, u.MessageId)
	}
}

// BL-16: (1) broker lama dengan auth.* di notifications: deklarasi baru memindahkan auth.*
// ke notifications-auth tanpa mengubah argumen antrean lama (tanpa PRECONDITION_FAILED),
// melepas binding lama, dan idempoten bila diulang; (2) Defer tidak menaikkan eb-attempt;
// (3) pesan yang ditunda melewati MaxDeferAge masuk DLQ.
func TestDeferAndAuthQueueMigration(t *testing.T) {
	url := startRabbit(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	// Topologi versi lama: notifications (argumen sama) dengan binding auth.*.
	old := mq.BuildTopology(mq.DefaultRetryTiers(), nil)
	var notif mq.QueueDecl
	for _, q := range old.Queues {
		if q.Name == mq.QueueNotifications {
			notif = q
		}
	}
	for _, e := range old.Exchanges {
		if err := ch.ExchangeDeclare(e.Name, e.Kind, true, false, false, false, e.Args); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ch.QueueDeclare(notif.Name, true, false, false, false, notif.Args); err != nil {
		t.Fatal(err)
	}
	if err := ch.QueueBind(mq.QueueNotifications, "auth.*", mq.ExchangeEvents, false, nil); err != nil {
		t.Fatal(err)
	}

	tiers := []mq.RetryTier{{Name: "10s", TTL: 100 * time.Millisecond}, {Name: "1m", TTL: 100 * time.Millisecond}, {Name: "10m", TTL: 100 * time.Millisecond}}
	deferTiers := []mq.RetryTier{{Name: "15m", TTL: 150 * time.Millisecond}, {Name: "1h", TTL: 200 * time.Millisecond}}
	cnt := &counter{calls: map[string][]int{}}
	consumers := []mq.Consumer{{Queue: mq.QueueCertificates, Prefetch: 5, Handle: func(ctx context.Context, m mq.Message) error {
		n := cnt.add(m.ID, m.Attempt)
		if m.PayloadString("mode") == "forever" || n < 3 {
			return mq.Defer(fmt.Errorf("kuota email habis"), 15*time.Minute)
		}
		return nil
	}}}
	b := mq.OpenBrokerWith(ctx, url, tiers, deferTiers, consumers, log)
	b.MaxDeferAge = 1500 * time.Millisecond
	pub := mq.OutboxPublisher{P: b.Publisher}
	// Publish pertama menunggu koneksi publish tersambung = topologi baru sudah dideklarasikan.
	if err := pub.PublishOutbox(ctx, outbox.Record{ID: "auth-1", Type: outbox.AuthVerificationReqd, Payload: []byte(`{}`), CreatedAt: time.Now()}); err != nil {
		t.Fatalf("publish auth: %v", err)
	}
	depth := func(q string) int {
		c, err := conn.Channel()
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		info, err := c.QueueDeclarePassive(q, true, false, false, false, amqp.Table{"x-queue-type": "quorum"})
		if err != nil {
			t.Fatalf("passive %s: %v", q, err)
		}
		return info.Messages
	}
	time.Sleep(300 * time.Millisecond)
	if depth(mq.QueueNotificationsAuth) != 1 || depth(mq.QueueNotifications) != 0 || depth(mq.QueueUnroutable) != 0 {
		t.Fatalf("auth.* harus hanya ke notifications-auth: auth=%d notif=%d unroutable=%d",
			depth(mq.QueueNotificationsAuth), depth(mq.QueueNotifications), depth(mq.QueueUnroutable))
	}
	// Deklarasi ulang (reconnect) idempoten: melepas binding yang sudah tidak ada = no-op.
	again, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err := mq.Declare(again, b.Topology); err != nil {
		t.Fatalf("deklarasi ulang: %v", err)
	}
	_ = again.Close()

	go func() { _ = b.RunConsumers(ctx, consumers) }()
	for _, mode := range []string{"twice", "forever"} {
		if err := pub.PublishOutbox(ctx, outbox.Record{ID: "defer-" + mode, Type: outbox.CertificateRequested,
			Payload: []byte(`{"mode":"` + mode + `"}`), CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(30 * time.Second)
	var dead amqp.Delivery
	for time.Now().Before(deadline) {
		d, ok, err := ch.Get(mq.DLQName(mq.QueueCertificates), true)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			dead = d
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := cnt.get("defer-twice"); len(got) != 3 || got[0] != 0 || got[1] != 0 || got[2] != 0 {
		t.Fatalf("defer-twice dipanggil %v, mau [0 0 0] (penundaan tidak menaikkan eb-attempt)", got)
	}
	if dead.MessageId != "defer-forever" {
		t.Fatalf("pesan yang terus ditunda harus masuk DLQ setelah MaxDeferAge, dapat %q", dead.MessageId)
	}
	if dead.Headers[mq.HeaderAttempt] != int32(0) || dead.Headers[mq.HeaderOriginQueue] != mq.QueueCertificates {
		t.Errorf("header DLQ = %v", dead.Headers)
	}
	if n, _ := dead.Headers[mq.HeaderDeferCount].(int32); n < 2 {
		t.Errorf("eb-defer-count = %v", dead.Headers[mq.HeaderDeferCount])
	}
	if last, _ := dead.Headers[mq.HeaderLastError].(string); !strings.Contains(last, "ditunda lebih dari") {
		t.Errorf("eb-last-error = %q", last)
	}
	for _, got := range cnt.get("defer-forever") {
		if got != 0 {
			t.Fatalf("eb-attempt naik saat ditunda: %v", cnt.get("defer-forever"))
		}
	}
}

func TestRunnerBreakerPausesConsumer(t *testing.T) {
	url := startRabbit(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	tiers := []mq.RetryTier{{Name: "10s", TTL: time.Hour}, {Name: "1m", TTL: time.Hour}, {Name: "10m", TTL: time.Hour}}
	cnt := &counter{calls: map[string][]int{}}
	consumers := []mq.Consumer{{Queue: mq.QueueAbsensiSync, Prefetch: 5, Handle: func(ctx context.Context, m mq.Message) error {
		cnt.add("all", m.Attempt)
		return fmt.Errorf("absensi mati")
	}}}
	b := mq.OpenBroker(ctx, url, tiers, consumers, log)
	b.BreakerThreshold, b.BreakerCooldown = 2, 1500*time.Millisecond
	pub := mq.OutboxPublisher{P: b.Publisher}
	for i := range 4 {
		if err := pub.PublishOutbox(ctx, outbox.Record{ID: fmt.Sprintf("b-%d", i), Type: outbox.TicketIssued,
			Payload: []byte(`{}`), CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	go func() { _ = b.RunConsumers(ctx, consumers) }()
	time.Sleep(800 * time.Millisecond)
	if got := len(cnt.get("all")); got != 2 {
		t.Fatalf("selama breaker terbuka handler dipanggil %d kali, mau 2", got)
	}
	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, _ := conn.Channel()
	q, err := ch.QueueDeclarePassive(mq.QueueAbsensiSync, true, false, false, false, amqp.Table{"x-queue-type": "quorum"})
	if err != nil || q.Messages != 2 {
		t.Fatalf("pesan prefetch harus kembali ke antrean: %d err %v", q.Messages, err)
	}
	time.Sleep(1500 * time.Millisecond)
	if got := len(cnt.get("all")); got != 3 {
		t.Fatalf("setelah jeda harus ada tepat satu probe, handler dipanggil %d kali", got)
	}
}

// BL-74: consumer dengan LongRetries mendapat percobaan tambahan lewat antrean
// tunda terpanjang (eventbem.retry.1h, TTL dipendekkan di tes) setelah 3 retry
// singkat, lalu DLQ dengan eb-attempt = MaxAttempts + LongRetries; galat
// permanen tetap langsung ke DLQ tanpa retry.
func TestRunnerLongRetries(t *testing.T) {
	url := startRabbit(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	short := 200 * time.Millisecond
	tiers := []mq.RetryTier{{Name: "10s", TTL: short}, {Name: "1m", TTL: short}, {Name: "10m", TTL: short}}
	deferTiers := []mq.RetryTier{{Name: "15m", TTL: short}, {Name: "1h", TTL: 600 * time.Millisecond}}
	cnt := &counter{calls: map[string][]int{}}
	times := map[string][]time.Time{}
	var mu sync.Mutex
	consumers := []mq.Consumer{{Queue: mq.QueueNotifications, Prefetch: 5, LongRetries: 2, Handle: func(ctx context.Context, m mq.Message) error {
		cnt.add(m.ID, m.Attempt)
		mu.Lock()
		times[m.ID] = append(times[m.ID], time.Now())
		mu.Unlock()
		if m.PayloadString("mode") == "perm" {
			return mq.Permanent(fmt.Errorf("smtp 554 ditolak"))
		}
		return fmt.Errorf("smtp 421 sementara")
	}}}
	b := mq.OpenBrokerWith(ctx, url, tiers, deferTiers, consumers, log)
	b.BreakerThreshold = 100
	go func() { _ = b.RunConsumers(ctx, consumers) }()
	pub := mq.OutboxPublisher{P: b.Publisher}
	for _, mode := range []string{"temp", "perm"} {
		if err := pub.PublishOutbox(ctx, outbox.Record{ID: "lr-" + mode, Type: outbox.PassRegistered,
			Payload: []byte(`{"mode":"` + mode + `"}`), CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) && len(cnt.get("lr-temp")) < 6 {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(800 * time.Millisecond)
	if got := cnt.get("lr-temp"); len(got) != 6 || got[5] != 5 {
		t.Fatalf("attempt = %v, mau 0..5 (3 singkat + 2 panjang)", got)
	}
	mu.Lock()
	tt := times["lr-temp"]
	mu.Unlock()
	// Dua percobaan terakhir lewat antrean tunda 1h (TTL tes 600 ms), lebih lama dari tier singkat.
	if gap := tt[4].Sub(tt[3]); gap < 500*time.Millisecond {
		t.Fatalf("percobaan panjang harus lewat antrean tunda terpanjang, jeda %v", gap)
	}
	if got := cnt.get("lr-perm"); len(got) != 1 {
		t.Fatalf("galat permanen dipanggil %v, mau sekali", got)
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
	dead := map[string]amqp.Delivery{}
	for range 5 {
		d, ok, err := ch.Get(mq.DLQName(mq.QueueNotifications), true)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		dead[d.MessageId] = d
	}
	if len(dead) != 2 || dead["lr-temp"].Headers[mq.HeaderAttempt] != int32(5) || dead["lr-perm"].Headers[mq.HeaderAttempt] != int32(0) {
		t.Fatalf("DLQ = %v", dead)
	}
}
