//go:build integration

package mq_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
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
