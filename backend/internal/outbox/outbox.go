// Package outbox menulis event domain ke tabel outbox di dalam tx bisnis yang
// sama (transactional outbox). Relay ke RabbitMQ ada di relay.go (milik A2-async).
// Nama event sama dengan routing key RabbitMQ; payload hanya berisi ID.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Nama event (= routing key). Payload di komentar.
const (
	TicketRequested       = "ticket.requested"            // {registration_id}
	TicketIssued          = "ticket.issued"               // {ticket_id}
	TicketRevoked         = "ticket.revoked"              // {ticket_id}
	RegistrationCancelled = "registration.cancelled"      // {registration_id}
	PassRegistered        = "pass.registered"             // {ticket_id}
	PaymentExpired        = "payment.expired"             // {payment_id}
	AttendanceRecorded    = "attendance.recorded"         // {attendance_id}
	EventClosed           = "event.closed"                // {event_id}
	CertificateRequested  = "certificate.requested"       // {registration_id}
	CertificateIssued     = "certificate.issued"          // {certificate_id}
	CertificateReissued   = "certificate.reissued"        // {certificate_id}
	UserErased            = "user.erased"                 // {user_id, email_enc}
	AuthVerificationReqd  = "auth.verification_requested" // {auth_code_id}
	AuthResetRequested    = "auth.reset_requested"        // {auth_code_id}
	AuthAccountExists     = "auth.account_exists"         // {user_id}
	AuthGoogleLinked      = "auth.google_linked"          // {user_id}

	// Siap produksi: diemisi paket pembayaran/event, dikonsumsi notifikasi.
	PaymentPending    = "payment.pending"     // {payment_id} attempt UNPAID, instruksi bayar tersedia
	PaymentReceived   = "payment.received"    // {payment_id} PAID terverifikasi
	RefundCreated     = "refund.created"      // {refund_id}
	RefundCompleted   = "refund.completed"    // {refund_id}
	EventCancelled    = "event.cancelled"     // {event_id}
	EventRescheduled  = "event.rescheduled"   // {event_id, version}
	EventVenueChanged = "event.venue_changed" // {event_id, version}

	// Antrean pembayaran perlu ditinjau dan rekonsiliasi harian (jalur B, BL-58):
	// untuk email admin (consumer jalur C membaca ulang status dari DB).
	PaymentNeedsReview          = "payment.needs_review"          // {payment_id} butuh keputusan panitia/admin
	PaymentReconcileDifferences = "payment.reconcile_differences" // {reconciliation_id} rekonsiliasi menemukan selisih
)

// Event notifikasi internal: diemisi dan dikonsumsi paket notify lewat antrean
// notifications (fan-out per pendaftaran, pengingat bayar, kirim ulang tiket).
const (
	PaymentReminderDue   = "payment.reminder_due"   // {payment_id} job pengingat, 30 mnt sebelum expires_at
	NotifyEventChanged   = "notify.event_changed"   // {registration_id, event_id, version, changes}
	NotifyEventCancelled = "notify.event_cancelled" // {registration_id, event_id}
	NotifyTicketResend   = "notify.ticket_resend"   // {ticket_id, registration_id, resend_id} kirim ulang dari panel
	// Jalur C gelombang 3: pengingat H-1/H-0 (BL-43) dan pengumuman panitia (BL-59).
	NotifyEventReminder     = "notify.event_reminder"     // {ticket_id, kind: h1|h0} job pengingat tiap 15 menit
	NotifyAnnouncement      = "notify.announcement"       // {announcement_id} fan-out pengumuman ke penerima
	NotifyAnnouncementEmail = "notify.announcement_email" // {announcement_id, user_id, registration_id?} satu penerima
)

// Event adalah satu pesan outbox.
type Event struct {
	Type          string
	AggregateType string
	AggregateID   string
	CorrelationID string         // kosong: diambil dari context
	Payload       map[string]any // hanya ID, tanpa PII
}

// ErrNoType dikembalikan bila Event.Type kosong.
var ErrNoType = errors.New("outbox: event type wajib diisi")

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Insert menulis event ke outbox di dalam tx dan mengembalikan id-nya (UUIDv7).
func Insert(ctx context.Context, tx pgx.Tx, e Event) (uuid.UUID, error) {
	if e.Type == "" {
		return uuid.Nil(), ErrNoType
	}
	payload := e.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("outbox: payload %s: %w", e.Type, err)
	}
	cid := e.CorrelationID
	if cid == "" {
		cid = reqctx.CorrelationID(ctx)
	}
	id := uuid.NewV7()
	if _, err := tx.Exec(ctx, `INSERT INTO outbox
		(id, event_type, aggregate_type, aggregate_id, correlation_id, request_id, payload)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::jsonb)`,
		id.String(), e.Type, nullable(e.AggregateType), nullable(e.AggregateID),
		nullable(cid), nullable(reqctx.RequestID(ctx)), string(body)); err != nil {
		return uuid.Nil(), fmt.Errorf("outbox: insert %s: %w", e.Type, err)
	}
	return id, nil
}
