package ops

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
)

// DLQMessage adalah pesan DLQ yang sudah dimasking (aman ditampilkan).
type DLQMessage struct {
	MessageID     string         `json:"message_id"`
	Type          string         `json:"type"`
	CorrelationID string         `json:"correlation_id,omitempty"`
	Attempt       int            `json:"attempt"`
	OriginQueue   string         `json:"origin_queue,omitempty"`
	LastError     string         `json:"last_error,omitempty"`
	DeathReason   string         `json:"death_reason,omitempty"`
	Timestamp     *time.Time     `json:"timestamp,omitempty"`
	Payload       map[string]any `json:"payload"`
}

// MaskPayload hanya mempertahankan nilai *_id yang berupa UUID; nilai lain "***".
func MaskPayload(p map[string]any) map[string]any {
	out := make(map[string]any, len(p))
	for k, v := range p {
		s, ok := v.(string)
		if ok && strings.HasSuffix(k, "_id") {
			if _, err := uuid.Parse(s); err == nil {
				out[k] = s
				continue
			}
		}
		out[k] = "***"
	}
	return out
}

func toDLQMessage(d amqp.Delivery) DLQMessage {
	m, _ := mq.MessageFromDelivery(d)
	out := DLQMessage{MessageID: d.MessageId, Type: m.Type, CorrelationID: d.CorrelationId, Attempt: m.Attempt,
		Payload: MaskPayload(m.Payload)}
	if s, ok := d.Headers[mq.HeaderOriginQueue].(string); ok {
		out.OriginQueue = s
	}
	if s, ok := d.Headers[mq.HeaderLastError].(string); ok {
		out.LastError = mq.SanitizeError(errors.New(s))
	}
	if s, ok := d.Headers["x-first-death-reason"].(string); ok {
		out.DeathReason = s
	}
	if !d.Timestamp.IsZero() {
		ts := d.Timestamp.UTC()
		out.Timestamp = &ts
	}
	return out
}

func (s *Service) channel(ctx context.Context) (*amqp.Connection, *amqp.Channel, error) {
	if s.AMQPURL == "" {
		return nil, nil, mq.ErrNotConfigured
	}
	conn, err := amqp.DialConfig(s.AMQPURL, amqp.Config{
		Heartbeat:  10 * time.Second,
		Properties: amqp.Table{"connection_name": "eventbemhim-api-ops"},
		Dial:       amqp.DefaultDial(3 * time.Second),
	})
	if err != nil {
		return nil, nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	return conn, ch, nil
}

func queueParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	q := chi.URLParam(r, "q")
	if !mq.IsMainQueue(q) {
		httpx.Problem(w, r, http.StatusNotFound, "queue_not_found", "Antrean tidak ditemukan.")
		return "", false
	}
	return q, true
}

func limitParam(r *http.Request, def, max int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 {
		return def
	}
	return min(n, max)
}

func (s *Service) brokerProblem(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.Warn("ops: akses DLQ gagal", slog.String("error", err.Error()))
	if errors.Is(err, mq.ErrNotConfigured) {
		httpx.Problem(w, r, http.StatusServiceUnavailable, "broker_unavailable", "RabbitMQ belum dikonfigurasi.")
		return
	}
	httpx.Problem(w, r, http.StatusBadGateway, "broker_unavailable", "RabbitMQ tidak bisa dihubungi. Coba lagi sebentar.")
}

// handleDLQPeek mengintip DLQ lewat basic.get tanpa ack, lalu mengembalikan
// semua pesan ke antrean (Nack requeue) sehingga isi DLQ tidak berubah.
func (s *Service) handleDLQPeek(w http.ResponseWriter, r *http.Request) {
	q, ok := queueParam(w, r)
	if !ok {
		return
	}
	limit := limitParam(r, 10, 50)
	conn, ch, err := s.channel(r.Context())
	if err != nil {
		s.brokerProblem(w, r, err)
		return
	}
	defer conn.Close()
	defer ch.Close()
	var msgs []DLQMessage
	var last uint64
	for range limit {
		d, ok, err := ch.Get(mq.DLQName(q), false)
		if err != nil {
			s.brokerProblem(w, r, err)
			return
		}
		if !ok {
			break
		}
		last = d.DeliveryTag
		msgs = append(msgs, toDLQMessage(d))
	}
	if last > 0 {
		if err := ch.Nack(last, true, true); err != nil {
			s.brokerProblem(w, r, err)
			return
		}
	}
	if msgs == nil {
		msgs = []DLQMessage{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"queue": q, "dlq": mq.DLQName(q), "messages": msgs})
}

type requeueRequest struct {
	MessageIDs []string `json:"message_ids"`
	Limit      int      `json:"limit"`
}

// handleRequeue memindahkan pesan DLQ kembali ke antrean asal: salinan ke
// eventbem.requeue rk manual.<q> (confirm, eb-attempt direset), lalu Ack di
// DLQ, lalu audit. Pesan yang tidak dipilih dikembalikan (Nack requeue).
func (s *Service) handleRequeue(w http.ResponseWriter, r *http.Request) {
	q, ok := queueParam(w, r)
	if !ok {
		return
	}
	var req requeueRequest
	if r.ContentLength != 0 && !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	scan := limit
	if len(req.MessageIDs) > 0 {
		scan = 200
	}
	conn, ch, err := s.channel(r.Context())
	if err != nil {
		s.brokerProblem(w, r, err)
		return
	}
	defer conn.Close()
	defer ch.Close()
	if err := ch.Confirm(false); err != nil {
		s.brokerProblem(w, r, err)
		return
	}
	var moved []string
	var skipped []uint64
	var opErr error
	for range scan {
		if len(req.MessageIDs) == 0 && len(moved) >= limit {
			break
		}
		d, ok, err := ch.Get(mq.DLQName(q), false)
		if err != nil {
			opErr = err
			break
		}
		if !ok {
			break
		}
		if len(req.MessageIDs) > 0 && !slices.Contains(req.MessageIDs, d.MessageId) {
			skipped = append(skipped, d.DeliveryTag)
			continue
		}
		typ := d.Type
		if typ == "" {
			typ = d.RoutingKey
		}
		pub := amqp.Publishing{ContentType: d.ContentType, DeliveryMode: amqp.Persistent, MessageId: d.MessageId,
			CorrelationId: d.CorrelationId, Type: typ, Timestamp: d.Timestamp, AppId: d.AppId,
			Headers: mq.CopyHeaders(d.Headers, 0, q, nil), Body: d.Body}
		cctx, cancel := context.WithTimeout(r.Context(), mq.ConfirmTimeout)
		dc, err := ch.PublishWithDeferredConfirmWithContext(cctx, mq.ExchangeRequeue, "manual."+q, true, false, pub)
		if err == nil {
			var acked bool
			acked, err = dc.WaitContext(cctx)
			if err == nil && !acked {
				err = mq.ErrNacked
			}
		}
		cancel()
		if err != nil {
			skipped = append(skipped, d.DeliveryTag)
			opErr = err
			break
		}
		if err := ch.Ack(d.DeliveryTag, false); err != nil {
			opErr = err
			break
		}
		moved = append(moved, d.MessageId)
	}
	for _, tag := range skipped {
		_ = ch.Nack(tag, false, true)
	}
	if len(moved) > 0 && s.DB != nil {
		actorType, actorID := "admin", ""
		if p, ok := authn.PrincipalFrom(r.Context()); ok {
			actorID = p.UserID.String()
		}
		if err := s.DB.InTx(r.Context(), func(tx *db.Tx) error {
			tx.Audit(audit.Entry{ActorType: actorType, ActorID: actorID, SourceSystem: "panel",
				Action: "ops.dlq.requeued", EntityType: "queue", EntityID: q,
				Details: map[string]any{"count": len(moved), "message_ids": moved}})
			return nil
		}); err != nil {
			s.Log.Error("ops: audit requeue gagal", slog.String("error", err.Error()))
		}
	}
	if opErr != nil && len(moved) == 0 {
		s.brokerProblem(w, r, opErr)
		return
	}
	if moved == nil {
		moved = []string{}
	}
	resp := map[string]any{"queue": q, "requeued": len(moved), "message_ids": moved}
	if opErr != nil {
		resp["warning"] = fmt.Sprintf("Sebagian pesan belum dipindahkan: %s", mq.SanitizeError(opErr))
	}
	httpx.JSON(w, http.StatusOK, resp)
}
