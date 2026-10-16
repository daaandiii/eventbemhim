package mq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Outcome adalah keputusan setelah handler selesai.
type Outcome int

const (
	OutcomeAck   Outcome = iota // sukses (atau sudah diproses): Ack
	OutcomeRetry                // transien: salinan ke tier retry, lalu Ack
	OutcomeDead                 // permanen/habis percobaan: salinan ke DLX, lalu Ack
)

// Decide memetakan hasil handler ke Outcome. attempt = nilai eb-attempt pesan.
func Decide(err error, attempt int) Outcome {
	switch {
	case err == nil:
		return OutcomeAck
	case IsPermanent(err):
		return OutcomeDead
	case attempt < MaxAttempts:
		return OutcomeRetry
	default:
		return OutcomeDead
	}
}

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	digitRe = regexp.MustCompile(`\b\d{6}\b`)
)

// SanitizeError meringkas galat untuk header eb-last-error / kolom last_error:
// alamat email dan angka 6 digit (OTP) disamarkan, maksimal 200 karakter.
func SanitizeError(err error) string {
	if err == nil {
		return ""
	}
	s := emailRe.ReplaceAllString(err.Error(), "<email>")
	s = digitRe.ReplaceAllString(s, "<angka>")
	s = strings.ReplaceAll(s, "\n", " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

func headerInt(h amqp.Table, key string) int {
	switch v := h[key].(type) {
	case int:
		return v
	case int8:
		return int(v)
	case int16:
		return int(v)
	case int32:
		return int(v)
	case int64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

func headerString(h amqp.Table, key string) string {
	if s, ok := h[key].(string); ok {
		return s
	}
	return ""
}

// CopyHeaders menyalin header pesan untuk dipublish ulang: x-death dan
// header broker lain (x-*) dibuang, eb-attempt/eb-origin-queue/eb-last-error
// ditimpa.
func CopyHeaders(orig amqp.Table, attempt int, queue string, err error) amqp.Table {
	out := amqp.Table{}
	for k, v := range orig {
		if strings.HasPrefix(k, "x-") {
			continue
		}
		out[k] = v
	}
	out[HeaderAttempt] = int32(attempt)
	if queue != "" {
		out[HeaderOriginQueue] = queue
	}
	if err != nil {
		out[HeaderLastError] = SanitizeError(err)
	} else {
		delete(out, HeaderLastError)
	}
	return out
}

// MessageFromDelivery membangun Message dari delivery AMQP. Body harus objek JSON.
func MessageFromDelivery(d amqp.Delivery) (Message, error) {
	m := Message{
		ID:            d.MessageId,
		Type:          d.Type,
		CorrelationID: d.CorrelationId,
		RequestID:     headerString(d.Headers, HeaderRequestID),
		Attempt:       headerInt(d.Headers, HeaderAttempt),
	}
	if m.Type == "" {
		m.Type = d.RoutingKey
	}
	if m.ID == "" {
		return m, errors.New("pesan tanpa message_id")
	}
	if len(d.Body) > 0 {
		if err := json.Unmarshal(d.Body, &m.Payload); err != nil {
			return m, fmt.Errorf("payload bukan objek JSON: %w", err)
		}
	}
	if m.Payload == nil {
		m.Payload = map[string]any{}
	}
	return m, nil
}

// PayloadString mengambil nilai string dari payload.
func (m Message) PayloadString(key string) string {
	s, _ := m.Payload[key].(string)
	return s
}

// Runner menjalankan consumer: satu goroutine + satu channel per antrean.
type Runner struct {
	Consume *Conn
	Publish *Publisher // untuk salinan ke tier retry/DLX (dengan confirm)
	Tiers   []RetryTier
	Log     *slog.Logger
	// Circuit breaker per consumer: BreakerThreshold galat transien beruntun
	// menghentikan consume selama BreakerCooldown, lalu satu pesan menjadi
	// probe (gagal lagi = buka kembali). Default 5 dan 30 dtk.
	BreakerThreshold int
	BreakerCooldown  time.Duration
}

// errBreakerOpen menghentikan sesi consumer saat breaker terbuka.
var errBreakerOpen = errors.New("circuit breaker terbuka")

// Breaker menghitung galat transien beruntun satu consumer.
type Breaker struct {
	Threshold int
	failures  int
	halfOpen  bool
}

// Record mencatat hasil satu pesan; true berarti breaker harus dibuka.
func (b *Breaker) Record(transientFailure bool) bool {
	if !transientFailure {
		b.failures, b.halfOpen = 0, false
		return false
	}
	b.failures++
	if b.halfOpen || b.failures >= b.Threshold {
		b.failures, b.halfOpen = 0, true
		return true
	}
	return false
}

// Run menjalankan semua consumer yang punya Handle sampai ctx selesai.
func (r *Runner) Run(ctx context.Context, cs []Consumer) error {
	if r.Log == nil {
		r.Log = slog.Default()
	}
	if len(r.Tiers) == 0 {
		r.Tiers = DefaultRetryTiers()
	}
	var wg sync.WaitGroup
	for _, c := range cs {
		if c.Handle == nil || c.Queue == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.loop(ctx, c)
		}()
	}
	wg.Wait()
	return nil
}

func (r *Runner) loop(ctx context.Context, c Consumer) {
	backoff := time.Second
	threshold, cooldown := r.BreakerThreshold, r.BreakerCooldown
	if threshold <= 0 {
		threshold = 5
	}
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	br := &Breaker{Threshold: threshold}
	for ctx.Err() == nil {
		err := r.session(ctx, c, br)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errBreakerOpen) {
			r.Log.Warn("consumer dijeda (circuit breaker)", slog.String("queue", c.Queue), slog.Duration("probe_in", cooldown))
			select {
			case <-ctx.Done():
				return
			case <-time.After(cooldown):
			}
			backoff = time.Second
			continue
		}
		if err != nil {
			r.Log.Warn("sesi consumer berakhir", slog.String("queue", c.Queue), slog.String("error", err.Error()),
				slog.Duration("retry_in", backoff))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (r *Runner) session(ctx context.Context, c Consumer, br *Breaker) error {
	conn, err := r.Consume.Get(ctx)
	if err != nil {
		return err
	}
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close() // pesan yang belum di-Ack kembali ke antrean (shutdown)
	prefetch := c.Prefetch
	if prefetch <= 0 {
		prefetch = 1
	}
	if err := ch.Qos(prefetch, 0, false); err != nil {
		return err
	}
	tag := "eventbemhim-" + c.Queue + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	deliveries, err := ch.Consume(c.Queue, tag, false, false, false, false, nil)
	if err != nil {
		return err
	}
	r.Log.Info("consumer aktif", slog.String("queue", c.Queue), slog.Int("prefetch", prefetch))
	for {
		select {
		case <-ctx.Done():
			release(ch, tag, deliveries)
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("channel consumer ditutup")
			}
			transient, err := r.handle(ctx, c, d)
			if err != nil {
				return err
			}
			if br.Record(transient) {
				release(ch, tag, deliveries)
				return errBreakerOpen
			}
		}
	}
}

// release membatalkan consumer lalu mengembalikan pesan prefetch yang belum
// diproses dengan Nack(requeue): dipakai hanya saat shutdown atau breaker
// terbuka (bukan kegagalan pesan), agar delivery-count tidak ikut naik.
func release(ch *amqp.Channel, tag string, deliveries <-chan amqp.Delivery) {
	if err := ch.Cancel(tag, false); err != nil {
		return // channel bermasalah: Close akan mengembalikan pesan
	}
	timeout := time.After(2 * time.Second)
	for {
		select {
		case d, ok := <-deliveries:
			if !ok {
				return
			}
			_ = d.Nack(false, true)
		case <-timeout:
			return
		}
	}
}

func safeHandle(ctx context.Context, h Handler, m Message) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("panic di handler: %v", rec)
		}
	}()
	return h(ctx, m)
}

// handle memproses satu delivery. transient = handler gagal dengan galat
// transien (untuk breaker). Error yang dikembalikan menutup sesi (delivery
// belum di-Ack kembali ke antrean dan delivery-count naik).
func (r *Runner) handle(ctx context.Context, c Consumer, d amqp.Delivery) (transient bool, _ error) {
	m, perr := MessageFromDelivery(d)
	log := r.Log.With(slog.String("queue", c.Queue), slog.String("message_id", m.ID), slog.String("type", m.Type))
	var herr error
	if perr != nil {
		herr = Permanent(perr)
	} else {
		hctx := reqctx.WithRequestID(ctx, m.RequestID)
		hctx = reqctx.WithCorrelationID(hctx, m.CorrelationID)
		hctx = reqctx.WithActor(hctx, reqctx.Actor{Type: "worker:" + c.Queue})
		start := time.Now()
		herr = safeHandle(hctx, c.Handle, m)
		if herr != nil && ctx.Err() != nil {
			// Shutdown di tengah proses: satu-satunya tempat Nack(requeue).
			_ = d.Nack(false, true)
			return false, ctx.Err()
		}
		log = log.With(slog.Duration("took", time.Since(start)))
	}
	transient = herr != nil && !IsPermanent(herr)
	switch Decide(herr, m.Attempt) {
	case OutcomeAck:
		return false, d.Ack(false)
	case OutcomeRetry:
		tier := TierFor(r.Tiers, m.Attempt)
		pub := republish(d, CopyHeaders(d.Headers, m.Attempt+1, c.Queue, herr))
		if err := r.Publish.Publish(ctx, ExchangeRetry, tier.Name+"."+c.Queue, true, pub); err != nil {
			return transient, fmt.Errorf("publish ke tier retry %s: %w", tier.Name, err)
		}
		log.Warn("pesan dijadwalkan ulang", slog.String("tier", tier.Name), slog.Int("attempt", m.Attempt+1),
			slog.String("error", SanitizeError(herr)))
		return transient, d.Ack(false)
	default:
		pub := republish(d, CopyHeaders(d.Headers, m.Attempt, c.Queue, herr))
		if err := r.Publish.Publish(ctx, ExchangeDLX, c.Queue, true, pub); err != nil {
			return transient, fmt.Errorf("publish ke DLX: %w", err)
		}
		log.Error("pesan dipindah ke DLQ", slog.Int("attempt", m.Attempt), slog.String("error", SanitizeError(herr)))
		return transient, d.Ack(false)
	}
}

func republish(d amqp.Delivery, headers amqp.Table) amqp.Publishing {
	typ := d.Type
	if typ == "" {
		typ = d.RoutingKey
	}
	return amqp.Publishing{
		ContentType:   d.ContentType,
		DeliveryMode:  amqp.Persistent,
		MessageId:     d.MessageId,
		CorrelationId: d.CorrelationId,
		Type:          typ,
		Timestamp:     d.Timestamp,
		AppId:         d.AppId,
		Headers:       headers,
		Body:          d.Body,
	}
}
