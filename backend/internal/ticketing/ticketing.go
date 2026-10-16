// Package ticketing menerbitkan tiket dari event ticket.requested (consumer
// antrean "ticketing"): kode QR 20 byte acak (32 karakter Crockford base32)
// dan short_code 8 karakter unik global, lalu outbox ticket.issued.
package ticketing

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// ConsumerName dipakai di processed_messages dan audit (worker:ticketing).
const ConsumerName = "ticketing"

// Alphabet Crockford base32 (tanpa I, L, O, U).
const Alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var crockford = base32.NewEncoding(Alphabet).WithPadding(base32.NoPadding)

// NewCodes membuat kode QR (20 byte -> 32 karakter) dan short_code (5 byte -> 8 karakter).
func NewCodes() (code, short string, err error) {
	buf := make([]byte, 25)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	return crockford.EncodeToString(buf[:20]), crockford.EncodeToString(buf[20:]), nil
}

// Service menerbitkan tiket.
type Service struct {
	DB  *db.DB
	Log *slog.Logger
}

// Consumer mendeskripsikan consumer antrean ticketing (prefetch 10).
func Consumer(d deps.Deps) mq.Consumer {
	s := &Service{DB: d.DB, Log: d.Log}
	return mq.Consumer{Queue: mq.QueueTicketing, Bindings: []string{outbox.TicketRequested}, Prefetch: 10, Handle: s.Handle}
}

// Handle memproses ticket.requested{registration_id}.
func (s *Service) Handle(ctx context.Context, m mq.Message) error {
	if m.Type != outbox.TicketRequested {
		return mq.Permanent(fmt.Errorf("tipe pesan tidak dikenal: %s", m.Type))
	}
	regID, err := uuid.Parse(m.PayloadString("registration_id"))
	if err != nil {
		return mq.Permanent(errors.New("registration_id tidak valid"))
	}
	return s.DB.InTx(ctx, func(tx *db.Tx) error {
		first, err := tx.MarkProcessed(ConsumerName, m.ID)
		if err != nil || !first {
			return err
		}
		_, err = Issue(ctx, tx, regID)
		return err
	})
}

// ErrRegistrationNotFound: pendaftaran tidak ada (permanen).
var ErrRegistrationNotFound = errors.New("pendaftaran tidak ditemukan")

// Issue menerbitkan tiket untuk pendaftaran confirmed (idempoten: tiket yang
// sudah ada dikembalikan apa adanya; status lain dilewati dengan id kosong).
func Issue(ctx context.Context, tx *db.Tx, regID uuid.UUID) (string, error) {
	var status, eventID, orgID, userID string
	err := tx.QueryRow(ctx, `SELECT status, event_id::text, org_id::text, user_id::text
		FROM registrations WHERE id = $1::uuid FOR UPDATE`, regID.String()).Scan(&status, &eventID, &orgID, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", mq.Permanent(ErrRegistrationNotFound)
	}
	if err != nil {
		return "", err
	}
	var existing string
	err = tx.QueryRow(ctx, `SELECT id::text FROM tickets WHERE registration_id = $1::uuid`, regID.String()).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if status != "confirmed" {
		// Consumer berbasis state: pendaftaran sudah batal/kedaluwarsa, tidak ada tiket.
		return "", nil
	}
	var ticketID string
	for range 5 {
		code, short, err := NewCodes()
		if err != nil {
			return "", err
		}
		err = tx.QueryRow(ctx, `INSERT INTO tickets (registration_id, event_id, org_id, user_id, code, short_code)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6)
			ON CONFLICT DO NOTHING RETURNING id::text`,
			regID.String(), eventID, orgID, userID, code, short).Scan(&ticketID)
		if err == nil {
			break
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		// Bentrok kode/short_code (sangat jarang): ulangi dengan kode baru.
	}
	if ticketID == "" {
		return "", errors.New("gagal membuat kode tiket unik")
	}
	if err := tx.Emit(outbox.Event{Type: outbox.TicketIssued, AggregateType: "ticket", AggregateID: ticketID,
		CorrelationID: regID.String(), Payload: map[string]any{"ticket_id": ticketID}}); err != nil {
		return "", err
	}
	uid, oid, eid := uuid.MustParse(userID), uuid.MustParse(orgID), uuid.MustParse(eventID)
	tx.Audit(audit.Entry{
		ActorType: "worker", ActorID: ConsumerName, SourceSystem: "worker:" + ConsumerName,
		Action: "ticket.issued", EntityType: "ticket", EntityID: ticketID,
		SubjectUserID: &uid, OrgID: &oid, EventID: &eid,
		Details: map[string]any{"registration_id": regID.String(), "version": 1},
	})
	return ticketID, nil
}
