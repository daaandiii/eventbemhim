package mq

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// Galat publisher.
var (
	ErrBlocked     = errors.New("mq: broker sedang memblokir publish")
	ErrNacked      = errors.New("mq: broker menolak pesan (nack)")
	ErrUnroutable  = errors.New("mq: pesan tidak dapat dirutekan")
	ConfirmTimeout = 5 * time.Second
)

// Publisher mem-publish dengan publisher confirm (menunggu ack maks
// ConfirmTimeout). Satu channel confirm, diserialisasi mutex.
type Publisher struct {
	conn    *Conn
	mu      sync.Mutex
	ch      *amqp.Channel
	returns chan amqp.Return
}

// NewPublisher membuat publisher di atas koneksi c.
func NewPublisher(c *Conn) *Publisher { return &Publisher{conn: c} }

// Blocked melaporkan status connection.blocked.
func (p *Publisher) Blocked() bool { return p.conn.Blocked() }

func (p *Publisher) channel(ctx context.Context) (*amqp.Channel, error) {
	if p.ch != nil && !p.ch.IsClosed() {
		return p.ch, nil
	}
	conn, err := p.conn.Get(ctx)
	if err != nil {
		return nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("mq: buka channel: %w", err)
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("mq: confirm mode: %w", err)
	}
	p.returns = ch.NotifyReturn(make(chan amqp.Return, 16))
	p.ch = ch
	return ch, nil
}

func (p *Publisher) reset() {
	if p.ch != nil {
		_ = p.ch.Close()
	}
	p.ch = nil
}

// Publish mengirim msg dan menunggu confirm. mandatory=true membuat pesan
// tanpa rute dikembalikan broker (ErrUnroutable).
func (p *Publisher) Publish(ctx context.Context, exchange, key string, mandatory bool, msg amqp.Publishing) error {
	if p.conn.Blocked() {
		return ErrBlocked
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	ch, err := p.channel(ctx)
	if err != nil {
		return err
	}
	if msg.DeliveryMode == 0 {
		msg.DeliveryMode = amqp.Persistent
	}
	cctx, cancel := context.WithTimeout(ctx, ConfirmTimeout)
	defer cancel()
	dc, err := ch.PublishWithDeferredConfirmWithContext(cctx, exchange, key, mandatory, false, msg)
	if err != nil {
		p.reset()
		return fmt.Errorf("mq: publish %s/%s: %w", exchange, key, err)
	}
	acked, err := dc.WaitContext(cctx)
	if err != nil {
		p.reset()
		return fmt.Errorf("mq: menunggu confirm %s/%s: %w", exchange, key, err)
	}
	if !acked {
		return ErrNacked
	}
	// basic.return selalu datang sebelum basic.ack di channel yang sama.
	for {
		select {
		case r := <-p.returns:
			if r.MessageId == msg.MessageId {
				return fmt.Errorf("%w: %s/%s", ErrUnroutable, exchange, key)
			}
		default:
			return nil
		}
	}
}

// Close menutup channel publisher.
func (p *Publisher) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reset()
}

// OutboxPublisher mengadaptasi Publisher ke outbox.Publisher (relay).
type OutboxPublisher struct{ P *Publisher }

// Blocked bernilai true saat broker memblokir publish ATAU koneksi publish
// sedang terputus, agar relay tidak membuka tx outbox tanpa broker.
func (o OutboxPublisher) Blocked() bool { return o.P.Blocked() || !o.P.conn.Up() }

// PublishOutbox mem-publish satu baris outbox ke eventbem.events: mandatory,
// persistent, message_id = id event, rk = tipe event.
func (o OutboxPublisher) PublishOutbox(ctx context.Context, r outbox.Record) error {
	headers := amqp.Table{}
	if r.RequestID != "" {
		headers[HeaderRequestID] = r.RequestID
	}
	return o.P.Publish(ctx, ExchangeEvents, r.Type, true, amqp.Publishing{
		ContentType:   "application/json",
		DeliveryMode:  amqp.Persistent,
		MessageId:     r.ID,
		CorrelationId: r.CorrelationID,
		Type:          r.Type,
		Timestamp:     r.CreatedAt,
		AppId:         "eventbemhim",
		Headers:       headers,
		Body:          r.Payload,
	})
}
