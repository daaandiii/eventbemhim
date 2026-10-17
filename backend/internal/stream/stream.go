package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// Whitelist event yang diteruskan sebagai sinyal SSE.
var Whitelist = []string{
	outbox.TicketRequested, outbox.TicketIssued, outbox.TicketRevoked, outbox.PassRegistered,
	outbox.RegistrationCancelled, outbox.PaymentExpired, outbox.AttendanceRecorded,
	outbox.CertificateIssued, outbox.CertificateReissued, outbox.EventClosed,
}

// Service menyajikan SSE.
type Service struct {
	Hub        *Hub
	Tickets    *Tickets
	Pool       *pgxpool.Pool
	Log        *slog.Logger
	Heartbeat  time.Duration
	MaxPerUser int

	mu      sync.Mutex
	streams map[string]int
}

// NewService membuat Service.
func NewService(d deps.Deps) *Service {
	s := &Service{Hub: NewHub(), Tickets: NewTickets(), Log: d.Log, Heartbeat: 20 * time.Second, MaxPerUser: 3,
		streams: map[string]int{}}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	if d.DB != nil {
		s.Pool = d.DB.Pool
	}
	return s
}

// Register mendaftarkan rute SSE dan memulai pengumpan AMQP (bila AMQP_URL terisi).
func Register(r *httpx.Registrar, d deps.Deps) {
	s := NewService(d)
	s.Routes(r)
	if url := d.Cfg.AMQPURL.Reveal(); url != "" && s.Pool != nil {
		go s.Feed(context.Background(), url)
	} else {
		s.Log.Warn("SSE tanpa pengumpan AMQP (AMQP_URL kosong); klien tetap memakai polling")
	}
}

// Routes mendaftarkan rute (terpisah agar bisa dites tanpa AMQP).
func (s *Service) Routes(r *httpx.Registrar) {
	r.Handle(http.MethodPost, "/stream/ticket", httpx.Participant, s.handleTicket)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/stream/ticket", httpx.AllRoles, s.handleOrgTicket)
	r.Handle(http.MethodGet, "/stream", httpx.Public, s.handleStream)
}

type ticketResponse struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
	URL       string    `json:"url"`
}

func (s *Service) issue(w http.ResponseWriter, r *http.Request, key string) {
	p, ok := authn.PrincipalFrom(r.Context())
	if !ok {
		httpx.Problem(w, r, http.StatusUnauthorized, "unauthorized", "Silakan masuk terlebih dahulu.")
		return
	}
	if key == "" {
		key = "user:" + p.UserID.String()
	}
	tok, exp, err := s.Tickets.Issue(p.UserID.String(), key)
	if err != nil {
		httpx.Problem(w, r, http.StatusInternalServerError, "internal", "Terjadi kesalahan. Coba lagi.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusCreated, ticketResponse{Ticket: tok, ExpiresAt: exp.UTC(), URL: httpx.Prefix + "/stream?ticket=" + tok})
}

func (s *Service) handleTicket(w http.ResponseWriter, r *http.Request) { s.issue(w, r, "") }

func (s *Service) handleOrgTicket(w http.ResponseWriter, r *http.Request) {
	s.issue(w, r, "org:"+chi.URLParam(r, authn.OrgParam))
}

func (s *Service) acquire(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.streams[userID] >= s.MaxPerUser {
		return false
	}
	s.streams[userID]++
	return true
}

func (s *Service) release(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.streams[userID]--; s.streams[userID] <= 0 {
		delete(s.streams, userID)
	}
}

func (s *Service) handleStream(w http.ResponseWriter, r *http.Request) {
	t, ok := s.Tickets.Redeem(r.URL.Query().Get("ticket"))
	if !ok {
		httpx.Problem(w, r, http.StatusUnauthorized, "stream_ticket_invalid", "Tiket pembaruan langsung tidak valid atau sudah kedaluwarsa.")
		return
	}
	if !s.acquire(t.UserID) {
		httpx.Problem(w, r, http.StatusTooManyRequests, "too_many_streams", "Terlalu banyak tab yang membuka pembaruan langsung. Tutup salah satu tab lalu coba lagi.")
		return
	}
	defer s.release(t.UserID)
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	h.Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, "retry: 5000\n: terhubung\n\n"); err != nil {
		return
	}
	if rc.Flush() != nil {
		return
	}
	sigs, cancel := s.Hub.Subscribe(t.Key)
	defer cancel()
	hb := time.NewTicker(s.Heartbeat)
	defer hb.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-hb.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		case sig := <-sigs:
			b, _ := json.Marshal(sig)
			if _, err := fmt.Fprintf(w, "event: invalidate\ndata: %s\n\n", b); err != nil {
				return
			}
		}
		if rc.Flush() != nil {
			return
		}
	}
}

// Target adalah pemilik dan org sebuah sinyal.
type Target struct{ UserID, OrgID string }

// payloadKey mengembalikan kunci ID payload per tipe event.
func payloadKey(typ string) string {
	switch typ {
	case outbox.TicketRequested, outbox.RegistrationCancelled:
		return "registration_id"
	case outbox.TicketIssued, outbox.TicketRevoked, outbox.PassRegistered:
		return "ticket_id"
	case outbox.PaymentExpired:
		return "payment_id"
	case outbox.AttendanceRecorded:
		return "attendance_id"
	case outbox.CertificateIssued, outbox.CertificateReissued:
		return "certificate_id"
	case outbox.EventClosed:
		return "event_id"
	}
	return ""
}

func (s *Service) resolve(ctx context.Context, typ, id string) (Target, error) {
	var q string
	switch payloadKey(typ) {
	case "registration_id":
		q = `SELECT user_id::text, org_id::text FROM registrations WHERE id = $1::uuid`
	case "ticket_id":
		q = `SELECT user_id::text, org_id::text FROM tickets WHERE id = $1::uuid`
	case "payment_id":
		q = `SELECT r.user_id::text, r.org_id::text FROM payments p JOIN registrations r ON r.id = p.registration_id WHERE p.id = $1::uuid`
	case "attendance_id":
		q = `SELECT t.user_id::text, a.org_id::text FROM attendances a JOIN tickets t ON t.id = a.ticket_id WHERE a.id = $1::uuid`
	case "certificate_id":
		q = `SELECT user_id::text, org_id::text FROM certificates WHERE id = $1::uuid`
	case "event_id":
		q = `SELECT '', org_id::text FROM events WHERE id = $1::uuid`
	default:
		return Target{}, fmt.Errorf("tipe tidak didukung: %s", typ)
	}
	var t Target
	err := s.Pool.QueryRow(ctx, q, id).Scan(&t.UserID, &t.OrgID)
	return t, err
}

// Dispatch meneruskan satu pesan AMQP ke hub.
func (s *Service) Dispatch(ctx context.Context, typ string, body []byte, ts time.Time) {
	key := payloadKey(typ)
	if key == "" {
		return
	}
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		return
	}
	id, _ := payload[key].(string)
	if id == "" {
		return
	}
	t, err := s.resolve(ctx, typ, id)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.Log.Debug("SSE: gagal menentukan penerima", slog.String("type", typ), slog.String("error", err.Error()))
		}
		return
	}
	if ts.IsZero() {
		ts = time.Now()
	}
	sig := Signal{Type: typ, ID: id, V: ts.UnixMilli()}
	if t.UserID != "" {
		s.Hub.Publish("user:"+t.UserID, sig)
	}
	if t.OrgID != "" {
		s.Hub.Publish("org:"+t.OrgID, sig)
	}
}

// Feed mengonsumsi eventbem.events lewat queue exclusive server-named sampai ctx selesai.
func (s *Service) Feed(ctx context.Context, url string) {
	conn := mq.Dial(ctx, url, "eventbemhim-api-sse", s.Log, nil)
	backoff := time.Second
	for ctx.Err() == nil {
		err := s.feedSession(ctx, conn)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.Log.Warn("SSE: sesi AMQP berakhir", slog.String("error", err.Error()), slog.Duration("retry_in", backoff))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (s *Service) feedSession(ctx context.Context, conn *mq.Conn) error {
	c, err := conn.Get(ctx)
	if err != nil {
		return err
	}
	ch, err := c.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	// Exchange dideklarasikan sama persis dengan topologi worker (idempoten).
	if err := ch.ExchangeDeclare(mq.ExchangeUnroutable, amqp.ExchangeFanout, true, false, false, false, nil); err != nil {
		return err
	}
	if err := ch.ExchangeDeclare(mq.ExchangeEvents, amqp.ExchangeTopic, true, false, false, false,
		amqp.Table{"alternate-exchange": mq.ExchangeUnroutable}); err != nil {
		return err
	}
	q, err := ch.QueueDeclare("", false, true, true, false, amqp.Table{
		"x-queue-type": "classic", "x-message-ttl": int32(60000), "x-max-length": int32(1000),
	})
	if err != nil {
		return err
	}
	for _, k := range Whitelist {
		if err := ch.QueueBind(q.Name, k, mq.ExchangeEvents, false, nil); err != nil {
			return err
		}
	}
	deliveries, err := ch.Consume(q.Name, "", true, true, false, false, nil)
	if err != nil {
		return err
	}
	s.Log.Info("SSE: pengumpan AMQP aktif")
	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("channel consumer SSE ditutup")
			}
			typ := d.Type
			if typ == "" {
				typ = d.RoutingKey
			}
			dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			s.Dispatch(dctx, typ, d.Body, d.Timestamp)
			cancel()
		}
	}
}
