package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Source adalah nilai inbound_webhooks.source dan audit source_system.
const Source = "absensi"

// Jenis event dari mitra.
const (
	EventScanAccepted = "scan.accepted"
	EventScanRejected = "scan.rejected"
)

// GateOpenBefore sama dengan jendela pass absensisync: valid_from = starts_at - 3 jam.
const GateOpenBefore = 3 * time.Hour

const maxBody = 256 << 10

// Alasan penolakan kehadiran (attendance_rejections.reason).
const (
	RejectInvalidRef      = "INVALID_REF"
	RejectTicketUnknown   = "TICKET_UNKNOWN"
	RejectWrongEvent      = "WRONG_EVENT"
	RejectTicketVoid      = "TICKET_VOID"
	RejectTicketUsed      = "TICKET_USED"
	RejectAlreadyAttended = "ALREADY_ATTENDED"
	RejectNotConfirmed    = "REGISTRATION_NOT_CONFIRMED"
	RejectEventNotActive  = "EVENT_NOT_ACTIVE"
	RejectOutsideWindow   = "OUTSIDE_WINDOW"
)

// Payload adalah body webhook mitra.
type Payload struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Data      ScanData  `json:"data"`
}

// ScanData adalah data pemindaian.
type ScanData struct {
	TicketRef    *string   `json:"ticket_ref"`
	ScanID       string    `json:"scan_id"`
	ClientScanID string    `json:"client_scan_id"`
	EventRef     string    `json:"event_ref"`
	ScannedAt    time.Time `json:"scanned_at"`
	ReceivedAt   time.Time `json:"received_at"`
	DeviceLabel  string    `json:"device_label"`
	EntryMethod  string    `json:"entry_method"`
	Result       string    `json:"result"`
	Reason       *string   `json:"reason"`
}

// Result adalah hasil pemrosesan webhook (dibalas 200).
type Result struct {
	Status       string `json:"status"` // recorded | duplicate | rejected | logged | ignored
	Reason       string `json:"reason,omitempty"`
	AttendanceID string `json:"attendance_id,omitempty"`
}

// Register mendaftarkan POST /webhooks/absensi (internal; gateway membalas 404 dari publik).
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &Handler{D: d, Verifier: Verifier{Secrets: SecretsFromEnv(os.Getenv), Tolerance: DefaultTolerance}}
	r.Handle(http.MethodPost, "/webhooks/absensi", httpx.HMACAbsensi, h.ServeHTTP)
}

// Handler memproses webhook absensi.
type Handler struct {
	D        deps.Deps
	Verifier Verifier
}

func (h *Handler) log() *slog.Logger {
	if h.D.Log == nil {
		return slog.Default()
	}
	return h.D.Log
}

func (h *Handler) now() time.Time {
	if h.D.Clock == nil {
		return time.Now()
	}
	return h.D.Clock.Now()
}

// ServeHTTP memverifikasi tanda tangan lalu memproses secara sinkron dalam satu tx.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		httpx.Problem(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "Body webhook terlalu besar.")
		return
	}
	v := h.Verifier
	if v.Now == nil {
		v.Now = h.now
	}
	id := r.Header.Get(HeaderID)
	if err := v.Verify(id, r.Header.Get(HeaderTimestamp), r.Header.Get(HeaderSignature), body); err != nil {
		if errors.Is(err, ErrNoSecret) {
			httpx.Problem(w, r, http.StatusServiceUnavailable, "WEBHOOK_NOT_CONFIGURED", "Penerima webhook belum dikonfigurasi.")
			return
		}
		reason := "bad_signature"
		switch {
		case errors.Is(err, ErrMissingHeaders):
			reason = "missing_headers"
		case errors.Is(err, ErrBadTimestamp), errors.Is(err, ErrTimestampRange):
			reason = "timestamp"
		}
		if h.D.DB != nil {
			if aerr := h.D.DB.WriteAuditStandalone(r.Context(), audit.Entry{
				ActorType: "partner", ActorID: Source, SourceSystem: Source,
				Action: "webhook.signature_invalid", EntityType: "webhook", EntityID: truncate(id, 100),
				Details: map[string]any{"reason": reason},
			}); aerr != nil {
				h.log().Warn("audit webhook gagal", slog.String("error", aerr.Error()))
			}
		}
		httpx.Problem(w, r, http.StatusUnauthorized, "INVALID_SIGNATURE", "Tanda tangan webhook tidak valid.")
		return
	}
	res, err := h.Process(r.Context(), id, body)
	if err != nil {
		h.log().Error("webhook absensi gagal diproses", slog.String("error", err.Error()),
			slog.String("request_id", reqctx.RequestID(r.Context())))
		httpx.Problem(w, r, http.StatusServiceUnavailable, "WEBHOOK_RETRY", "Webhook belum bisa diproses. Silakan kirim ulang.")
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Process menjalankan dedupe + pemrosesan dalam satu tx. Galat hanya untuk
// kegagalan infrastruktur (mitra akan retry); pelanggaran invarian tetap sukses.
func (h *Handler) Process(ctx context.Context, webhookID string, body []byte) (Result, error) {
	var res Result
	err := h.D.DB.InTx(ctx, func(tx *db.Tx) error {
		res = Result{}
		tag, err := tx.Exec(ctx, `INSERT INTO inbound_webhooks (source, webhook_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING`, Source, webhookID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			res.Status = "duplicate"
			return nil
		}
		var p Payload
		if err := json.Unmarshal(body, &p); err != nil {
			tx.Audit(audit.Entry{ActorType: "partner", ActorID: Source, SourceSystem: Source,
				Action: "webhook.malformed", EntityType: "webhook", EntityID: truncate(webhookID, 100)})
			res.Status = "ignored"
			return nil
		}
		switch p.Type {
		case EventScanAccepted:
			res, err = h.accepted(ctx, tx, webhookID, p.Data)
			return err
		case EventScanRejected:
			res, err = h.rejected(ctx, tx, webhookID, p.Data)
			return err
		default:
			tx.Audit(audit.Entry{ActorType: "partner", ActorID: Source, SourceSystem: Source,
				Action: "webhook.ignored", EntityType: "webhook", EntityID: truncate(webhookID, 100),
				Details: map[string]any{"type": truncate(p.Type, 60)}})
			res.Status = "ignored"
			return nil
		}
	})
	return res, err
}

type ticketState struct {
	ID, RegID, EventID, OrgID, UserID string
	Status, RegStatus, EventStatus    string
	StartsAt, EndsAt                  time.Time
	GraceSeconds                      int64
	AttendanceID, AttendanceScanID    *string
}

func loadTicket(ctx context.Context, tx *db.Tx, ticketID string, lock bool) (*ticketState, error) {
	q := `SELECT t.id::text, t.registration_id::text, t.event_id::text, t.org_id::text, t.user_id::text,
		t.status, r.status, e.status, e.starts_at, e.ends_at, extract(epoch FROM e.close_grace)::bigint,
		a.id::text, a.external_scan_id
		FROM tickets t
		JOIN registrations r ON r.id = t.registration_id
		JOIN events e ON e.id = t.event_id
		LEFT JOIN attendances a ON a.ticket_id = t.id
		WHERE t.id = $1::uuid`
	if lock {
		q += ` FOR UPDATE OF t`
	}
	var s ticketState
	err := tx.QueryRow(ctx, q, ticketID).Scan(&s.ID, &s.RegID, &s.EventID, &s.OrgID, &s.UserID,
		&s.Status, &s.RegStatus, &s.EventStatus, &s.StartsAt, &s.EndsAt, &s.GraceSeconds,
		&s.AttendanceID, &s.AttendanceScanID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func uuidPtr(s string) *uuid.UUID {
	u, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &u
}

func normalizeUUID(s *string) (string, bool) {
	if s == nil {
		return "", false
	}
	u, err := uuid.Parse(*s)
	if err != nil {
		return "", false
	}
	return u.String(), true
}

func entryMethod(m string) string {
	switch m {
	case "qr", "short_code", "manual":
		return m
	}
	return "qr"
}

// checkInvariants memeriksa invarian kehadiran (murni, dites unit). "" = lolos.
func checkInvariants(s *ticketState, eventRef, scanID string, scannedAt time.Time) string {
	switch {
	case s == nil:
		return RejectTicketUnknown
	case s.EventID != eventRef:
		return RejectWrongEvent
	case s.AttendanceID != nil:
		if s.AttendanceScanID != nil && *s.AttendanceScanID == scanID {
			return "" // sudah tercatat oleh scan yang sama (idempoten)
		}
		return RejectAlreadyAttended
	case s.Status == "void":
		return RejectTicketVoid
	case s.Status != "issued":
		return RejectTicketUsed
	case s.RegStatus != "confirmed":
		return RejectNotConfirmed
	case s.EventStatus != "published" && s.EventStatus != "closed":
		return RejectEventNotActive
	}
	from := s.StartsAt.Add(-GateOpenBefore)
	until := s.EndsAt.Add(time.Duration(s.GraceSeconds) * time.Second)
	if scannedAt.Before(from) || scannedAt.After(until) {
		return RejectOutsideWindow
	}
	return ""
}

func (h *Handler) accepted(ctx context.Context, tx *db.Tx, webhookID string, d ScanData) (Result, error) {
	scannedAt := d.ScannedAt
	if scannedAt.IsZero() {
		scannedAt = d.ReceivedAt
	}
	if scannedAt.IsZero() {
		scannedAt = h.now()
	}
	ticketID, okT := normalizeUUID(d.TicketRef)
	eventRef, okE := normalizeUUID(&d.EventRef)
	if !okT || !okE || d.ScanID == "" {
		return h.reject(ctx, tx, webhookID, d, nil, RejectInvalidRef, scannedAt)
	}
	s, err := loadTicket(ctx, tx, ticketID, true)
	if err != nil {
		return Result{}, err
	}
	if reason := checkInvariants(s, eventRef, d.ScanID, scannedAt); reason != "" {
		return h.reject(ctx, tx, webhookID, d, s, reason, scannedAt)
	}
	if s.AttendanceID != nil {
		return Result{Status: "duplicate", AttendanceID: *s.AttendanceID}, nil
	}
	var attID string
	err = tx.QueryRow(ctx, `INSERT INTO attendances
		(ticket_id, registration_id, event_id, org_id, external_scan_id, source, entry_method, scanned_at, received_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 'absensi', $6, $7, $8)
		ON CONFLICT DO NOTHING RETURNING id::text`,
		s.ID, s.RegID, s.EventID, s.OrgID, d.ScanID, entryMethod(d.EntryMethod), scannedAt, h.now()).Scan(&attID)
	if errors.Is(err, pgx.ErrNoRows) {
		// external_scan_id sudah dipakai (scan yang sama lewat webhook-id lain).
		return Result{Status: "duplicate"}, nil
	}
	if err != nil {
		return Result{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE tickets SET status = 'used', used_at = $2, updated_at = now()
		WHERE id = $1::uuid AND status = 'issued'`, s.ID, scannedAt); err != nil {
		return Result{}, err
	}
	tx.Audit(audit.Entry{
		ActorType: "partner", ActorID: Source, SourceSystem: Source,
		Action: "attendance.recorded", EntityType: "attendance", EntityID: attID,
		SubjectUserID: uuidPtr(s.UserID), OrgID: uuidPtr(s.OrgID), EventID: uuidPtr(s.EventID),
		Details: map[string]any{"ticket_id": s.ID, "registration_id": s.RegID, "scan_id": d.ScanID,
			"entry_method": entryMethod(d.EntryMethod), "webhook_id": webhookID},
	})
	if err := tx.Emit(outbox.Event{Type: outbox.AttendanceRecorded, AggregateType: "attendance", AggregateID: attID,
		CorrelationID: s.RegID, Payload: map[string]any{"attendance_id": attID}}); err != nil {
		return Result{}, err
	}
	return Result{Status: "recorded", AttendanceID: attID}, nil
}

func (h *Handler) reject(ctx context.Context, tx *db.Tx, webhookID string, d ScanData, s *ticketState, reason string, scannedAt time.Time) (Result, error) {
	var ticketID, eventID, orgID any
	var subject, org, ev *uuid.UUID
	if s != nil {
		ticketID, eventID, orgID = s.ID, s.EventID, s.OrgID
		subject, org, ev = uuidPtr(s.UserID), uuidPtr(s.OrgID), uuidPtr(s.EventID)
	}
	ref := ""
	if d.TicketRef != nil {
		ref = truncate(*d.TicketRef, 64)
	}
	detail, _ := json.Marshal(map[string]any{"event_ref": truncate(d.EventRef, 64), "entry_method": truncate(d.EntryMethod, 20),
		"result": truncate(d.Result, 30)})
	var rejID string
	if err := tx.QueryRow(ctx, `INSERT INTO attendance_rejections
		(source, webhook_id, external_scan_id, ticket_ref, ticket_id, event_id, org_id, reason, detail, scanned_at)
		VALUES ($1, $2, $3, $4, $5::uuid, $6::uuid, $7::uuid, $8, $9::jsonb, $10) RETURNING id::text`,
		Source, webhookID, nullable(truncate(d.ScanID, 100)), nullable(ref), ticketID, eventID, orgID, reason,
		string(detail), scannedAt).Scan(&rejID); err != nil {
		return Result{}, err
	}
	tx.Audit(audit.Entry{
		ActorType: "partner", ActorID: Source, SourceSystem: Source,
		Action: "attendance.rejected", EntityType: "attendance_rejection", EntityID: rejID,
		SubjectUserID: subject, OrgID: org, EventID: ev,
		Details: map[string]any{"reason": reason, "scan_id": truncate(d.ScanID, 100), "ticket_ref": ref, "webhook_id": webhookID},
	})
	return Result{Status: "rejected", Reason: reason}, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// rejected mencatat scan.rejected mitra ke timeline/audit saja.
func (h *Handler) rejected(ctx context.Context, tx *db.Tx, webhookID string, d ScanData) (Result, error) {
	var subject, org, ev *uuid.UUID
	entityType, entityID := "scan", truncate(d.ScanID, 100)
	if ticketID, ok := normalizeUUID(d.TicketRef); ok {
		s, err := loadTicket(ctx, tx, ticketID, false)
		if err != nil {
			return Result{}, err
		}
		if s != nil {
			subject, org, ev = uuidPtr(s.UserID), uuidPtr(s.OrgID), uuidPtr(s.EventID)
			entityType, entityID = "ticket", s.ID
		}
	}
	if ev == nil {
		if eid, ok := normalizeUUID(&d.EventRef); ok {
			var orgID string
			if err := tx.QueryRow(ctx, `SELECT org_id::text FROM events WHERE id = $1::uuid`, eid).Scan(&orgID); err == nil {
				ev, org = uuidPtr(eid), uuidPtr(orgID)
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return Result{}, err
			}
		}
	}
	reason := ""
	if d.Reason != nil {
		reason = truncate(*d.Reason, 60)
	}
	tx.Audit(audit.Entry{
		ActorType: "partner", ActorID: Source, SourceSystem: Source,
		Action: "scan.rejected", EntityType: entityType, EntityID: entityID,
		SubjectUserID: subject, OrgID: org, EventID: ev,
		Details: map[string]any{"result": truncate(d.Result, 30), "reason": reason, "scan_id": truncate(d.ScanID, 100),
			"entry_method": truncate(d.EntryMethod, 20), "device_label": truncate(d.DeviceLabel, 60), "webhook_id": webhookID},
	})
	return Result{Status: "logged"}, nil
}
