//go:build integration

package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
	"uuid"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
)

const rabbitImage = "rabbitmq:4.3.6-management-alpine@sha256:3505b6096cdbc083bcc363e74366f575ecd0c1a55be4dadcbc60fa08e34647e1"

func TestDLQPeekAndRequeue(t *testing.T) {
	if os.Getenv("TESTCONTAINERS_RYUK_DISABLED") == "" {
		_ = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: rabbitImage, ExposedPorts: []string{"5672/tcp"},
			Env:        map[string]string{"RABBITMQ_DEFAULT_USER": "test", "RABBITMQ_DEFAULT_PASS": "test", "RABBITMQ_DEFAULT_VHOST": "eventbem"},
			WaitingFor: wait.ForLog("Server startup complete").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if c != nil {
		t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	}
	if err != nil {
		t.Fatal(err)
	}
	hp, _ := c.PortEndpoint(ctx, "5672/tcp", "")
	url := fmt.Sprintf("amqp://test:test@%s/eventbem", hp)

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, _ := conn.Channel()
	if err := mq.Declare(ch, mq.BuildTopology(mq.DefaultRetryTiers(), nil)); err != nil {
		t.Fatal(err)
	}
	tid := uuid.New().String()
	for i, id := range []string{"dead-1", "dead-2"} {
		if err := ch.PublishWithContext(ctx, mq.ExchangeDLX, mq.QueueTicketing, false, false, amqp.Publishing{
			MessageId: id, Type: "ticket.requested", CorrelationId: "reg",
			Headers: amqp.Table{mq.HeaderAttempt: int32(3), mq.HeaderOriginQueue: mq.QueueTicketing, mq.HeaderLastError: "galat ke budi@gmail.com"},
			Body:    []byte(fmt.Sprintf(`{"registration_id":"%s","email_enc":"rahasia","n":%d}`, tid, i)),
		}); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(300 * time.Millisecond)

	s := NewService(deps.Deps{}, env(nil))
	s.AMQPURL = url
	r := newRouter(s)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/queues/ticketing/dlq?limit=5", nil))
	if rec.Code != 200 {
		t.Fatalf("peek %d %s", rec.Code, rec.Body.String())
	}
	var peek struct{ Messages []DLQMessage }
	_ = json.Unmarshal(rec.Body.Bytes(), &peek)
	if len(peek.Messages) != 2 || peek.Messages[0].Payload["registration_id"] != tid || peek.Messages[0].Payload["email_enc"] != "***" ||
		peek.Messages[0].Attempt != 3 || bytes.Contains(rec.Body.Bytes(), []byte("budi@")) {
		t.Fatalf("peek = %s", rec.Body.String())
	}
	// Peek tidak mengubah isi DLQ. Nack(requeue) dari peek bersifat asinkron, jadi
	// jumlah pesan ditunggu (polling) alih-alih dibaca sekali tepat setelah peek.
	if n, err := waitDLQCount(conn, mq.DLQName(mq.QueueTicketing), 2, 5*time.Second); err != nil || n != 2 {
		t.Fatalf("DLQ setelah peek: %d err %v", n, err)
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/queues/ticketing/requeue",
		bytes.NewBufferString(`{"message_ids":["dead-2"]}`)))
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"requeued":1`)) {
		t.Fatalf("requeue %d %s", rec.Code, rec.Body.String())
	}
	time.Sleep(300 * time.Millisecond)
	d, ok, err := ch.Get(mq.QueueTicketing, true)
	if err != nil || !ok || d.MessageId != "dead-2" || d.Headers[mq.HeaderAttempt] != int32(0) {
		t.Fatalf("antrean asal: ok=%v err=%v id=%s h=%v", ok, err, d.MessageId, d.Headers)
	}
	if _, has := d.Headers[mq.HeaderLastError]; has {
		t.Error("eb-last-error harus dihapus saat requeue manual")
	}
	if n, err := waitDLQCount(conn, mq.DLQName(mq.QueueTicketing), 1, 5*time.Second); err != nil || n != 1 {
		t.Fatalf("DLQ setelah requeue: %d err %v", n, err)
	}
}

// waitDLQCount menunggu sampai jumlah pesan siap di antrean sama dengan want atau batas waktu habis,
// lalu mengembalikan jumlah terakhir yang terbaca. Tiap percobaan memakai channel baru karena
// QueueDeclarePassive yang gagal menutup channel.
func waitDLQCount(conn *amqp.Connection, queue string, want int, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	last, lastErr := -1, error(nil)
	for {
		ch, err := conn.Channel()
		if err != nil {
			return last, err
		}
		q, err := ch.QueueDeclarePassive(queue, true, false, false, false, amqp.Table{"x-queue-type": "quorum"})
		_ = ch.Close()
		if err == nil {
			last, lastErr = q.Messages, nil
			if last == want {
				return last, nil
			}
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			return last, lastErr
		}
		time.Sleep(100 * time.Millisecond)
	}
}
