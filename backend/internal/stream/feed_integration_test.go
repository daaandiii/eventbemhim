//go:build integration

package stream

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

func TestFeedRoutesSignalsToOwnerAndOrg(t *testing.T) {
	pool, _ := testutil.StartPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "rabbitmq:4.3.6-management-alpine@sha256:3505b6096cdbc083bcc363e74366f575ecd0c1a55be4dadcbc60fa08e34647e1",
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
		t.Fatal(err)
	}
	hp, _ := c.PortEndpoint(ctx, "5672/tcp", "")
	url := fmt.Sprintf("amqp://test:test@%s/eventbem", hp)

	org, user, ev, reg := uuid.New().String(), uuid.New().String(), uuid.New().String(), uuid.New().String()
	for _, q := range []string{
		`INSERT INTO organizations (id, slug, name, short_code) VALUES ('` + org + `', 'bem-sse', 'BEM SSE', 'SSE')`,
		`INSERT INTO users (id, email, full_name) VALUES ('` + user + `', 'sse@kampus.ac.id', 'Peserta SSE')`,
		`INSERT INTO events (id, org_id, title, status, starts_at, ends_at, capacity) VALUES ('` + ev + `', '` + org +
			`', 'Event SSE', 'published', now() + interval '1 day', now() + interval '1 day 1 hour', 10)`,
		`INSERT INTO registrations (id, event_id, org_id, user_id, status) VALUES ('` + reg + `', '` + ev + `', '` + org + `', '` + user + `', 'confirmed')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	s := NewService(deps.Deps{DB: db.New(pool, nil, log), Log: log})
	go s.Feed(ctx, url)
	userCh, cu := s.Hub.Subscribe("user:" + user)
	defer cu()
	orgCh, co := s.Hub.Subscribe("org:" + org)
	defer co()

	pubConn := mq.Dial(ctx, url, "test-pub", log, nil)
	pub := mq.OutboxPublisher{P: mq.NewPublisher(pubConn)}
	deadline := time.Now().Add(30 * time.Second)
	var got Signal
	for got.ID == "" && time.Now().Before(deadline) {
		// Antrean SSE baru ada setelah Feed tersambung: kirim ulang sampai diterima.
		_ = pub.PublishOutbox(ctx, outbox.Record{ID: uuid.New().String(), Type: outbox.TicketRequested,
			Payload: []byte(`{"registration_id":"` + reg + `"}`), CreatedAt: time.Now()})
		select {
		case got = <-userCh:
		case <-time.After(300 * time.Millisecond):
		}
	}
	if got.Type != outbox.TicketRequested || got.ID != reg || got.V == 0 {
		t.Fatalf("sinyal user = %+v", got)
	}
	select {
	case o := <-orgCh:
		if o.ID != reg {
			t.Fatalf("sinyal org = %+v", o)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sinyal org tidak datang")
	}
}
