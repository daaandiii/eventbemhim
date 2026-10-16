// Package absensisync menyinkronkan tiket ke pass mitra absensi (plan §4c):
// consumer antrean absensi-sync (ticket.issued, ticket.revoked,
// registration.cancelled, user.erased) dan sweeper tiket tertinggal. Consumer
// berbasis state: selalu membaca state terkini lalu PUT berversi (idempoten).
package absensisync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// ConsumerName dipakai di log dan audit (worker:absensi-sync).
const ConsumerName = "absensi-sync"

// SweeperLockKey adalah advisory lock sweeper ("EBHABSSW").
const SweeperLockKey int64 = 0x4542484142535357

// ErrNotConfigured: ABSENSI_BASE_URL/ABSENSI_API_KEY belum diisi (transien).
var ErrNotConfigured = errors.New("klien absensi belum dikonfigurasi")

// PassClient adalah bagian absensiclient yang dipakai (bisa dipalsukan di tes).
type PassClient interface {
	PutPass(ctx context.Context, ticketRef string, in absensiclient.PassUpsert) (*absensiclient.PassUpsertResult, error)
}

// Service menyinkronkan tiket.
type Service struct {
	DB     *db.DB
	Client PassClient // nil bila belum dikonfigurasi
	Log    *slog.Logger
	// Window pass: valid_from = starts_at - GateOpenBefore; valid_until = ends_at + close_grace.
	GateOpenBefore time.Duration
}

// New membuat Service dari deps.
func New(d deps.Deps) *Service {
	s := &Service{DB: d.DB, Log: d.Log, GateOpenBefore: 3 * time.Hour}
	if d.Absensi != nil {
		s.Client = d.Absensi
	}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	return s
}

// Consumer mendeskripsikan consumer antrean absensi-sync (prefetch 5).
func Consumer(d deps.Deps) mq.Consumer {
	s := New(d)
	return mq.Consumer{Queue: mq.QueueAbsensiSync, Prefetch: 5, Handle: s.Handle,
		Bindings: []string{outbox.TicketIssued, outbox.TicketRevoked, outbox.RegistrationCancelled, outbox.UserErased}}
}

// TicketQuery mengembalikan SQL + argumen untuk mencari tiket yang terdampak pesan.
func TicketQuery(m mq.Message) (string, string, error) {
	switch m.Type {
	case outbox.TicketIssued, outbox.TicketRevoked:
		return `SELECT id::text FROM tickets WHERE id = $1::uuid`, m.PayloadString("ticket_id"), nil
	case outbox.RegistrationCancelled:
		return `SELECT id::text FROM tickets WHERE registration_id = $1::uuid`, m.PayloadString("registration_id"), nil
	case outbox.UserErased:
		return `SELECT id::text FROM tickets WHERE user_id = $1::uuid`, m.PayloadString("user_id"), nil
	}
	return "", "", fmt.Errorf("tipe pesan tidak dikenal: %s", m.Type)
}

// Handle memproses satu pesan: semua tiket terdampak disinkronkan.
func (s *Service) Handle(ctx context.Context, m mq.Message) error {
	q, id, err := TicketQuery(m)
	if err != nil {
		return mq.Permanent(err)
	}
	if _, err := uuid.Parse(id); err != nil {
		return mq.Permanent(fmt.Errorf("id pada payload %s tidak valid", m.Type))
	}
	rows, err := s.DB.Pool.Query(ctx, q, id)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var firstErr error
	for _, tid := range ids {
		if err := s.SyncTicket(ctx, tid); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// ticketState adalah state terkini tiket untuk dikirim ke mitra.
type ticketState struct {
	ID, EventID, ShortCode, TicketStatus, RegStatus, EventStatus string
	Code                                                         *string
	Version, SyncedVersion                                       int
	Erased, PassRegistered                                       bool
	ValidFrom, ValidUntil                                        time.Time
	UserID, OrgID                                                string
}

// PassStatus menurunkan status pass mitra dari state tiket.
func PassStatus(erased bool, code *string, ticketStatus, regStatus, eventStatus string) absensiclient.PassStatus {
	switch {
	case erased || code == nil:
		return absensiclient.PassErased
	case ticketStatus == "void", regStatus != "confirmed", eventStatus == "cancelled":
		return absensiclient.PassRevoked
	default:
		return absensiclient.PassActive
	}
}

func (s *Service) load(ctx context.Context, ticketID string) (*ticketState, error) {
	st := &ticketState{}
	err := s.DB.Pool.QueryRow(ctx, `SELECT t.id::text, t.event_id::text, t.short_code, t.status, r.status, e.status,
			t.code, t.version, t.absensi_synced_version, (u.erased_at IS NOT NULL), (t.pass_registered_at IS NOT NULL),
			e.starts_at - $2::interval, e.ends_at + e.close_grace, t.user_id::text, t.org_id::text
		FROM tickets t
		JOIN registrations r ON r.id = t.registration_id
		JOIN events e ON e.id = t.event_id
		JOIN users u ON u.id = t.user_id
		WHERE t.id = $1::uuid`, ticketID, fmt.Sprintf("%d seconds", int64(s.GateOpenBefore/time.Second))).Scan(
		&st.ID, &st.EventID, &st.ShortCode, &st.TicketStatus, &st.RegStatus, &st.EventStatus,
		&st.Code, &st.Version, &st.SyncedVersion, &st.Erased, &st.PassRegistered,
		&st.ValidFrom, &st.ValidUntil, &st.UserID, &st.OrgID)
	if err != nil {
		return nil, err
	}
	return st, nil
}

// SyncTicket membaca state terkini lalu PUT pass berversi. Bila sukses:
// absensi_synced_version = GREATEST(...), dan pada sinkron pertama (pass
// aktif) outbox pass.registered dikirim tepat sekali.
func (s *Service) SyncTicket(ctx context.Context, ticketID string) error {
	return s.sync(ctx, ticketID, false)
}

// ResyncEvent mengirim ulang (PUT) semua pass event, termasuk yang sudah
// tersinkron: tombol "Sinkronkan ulang gerbang" dan re-PUT saat gerbang
// dibuat. PUT berversi idempoten di mitra. Mengembalikan jumlah tiket sukses.
func (s *Service) ResyncEvent(ctx context.Context, eventID string) (int, error) {
	rows, err := s.DB.Pool.Query(ctx, `SELECT id::text FROM tickets WHERE event_id = $1::uuid ORDER BY issued_at`, eventID)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	ok := 0
	var firstErr error
	for _, id := range ids {
		if err := s.sync(ctx, id, true); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		ok++
	}
	return ok, firstErr
}

func (s *Service) sync(ctx context.Context, ticketID string, force bool) error {
	st, err := s.load(ctx, ticketID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.SyncedVersion >= st.Version && !force {
		return nil
	}
	if s.Client == nil {
		s.recordFailure(ctx, st.ID, ErrNotConfigured)
		return ErrNotConfigured
	}
	status := PassStatus(st.Erased, st.Code, st.TicketStatus, st.RegStatus, st.EventStatus)
	in := absensiclient.PassUpsert{EventRef: st.EventID, ValidFrom: st.ValidFrom, ValidUntil: st.ValidUntil,
		Status: status, Version: int64(st.Version)}
	if status != absensiclient.PassErased {
		short := st.ShortCode
		in.PassCode, in.ShortCode = st.Code, &short
	}
	if _, err := s.Client.PutPass(ctx, st.ID, in); err != nil {
		s.recordFailure(ctx, st.ID, err)
		if absensiclient.IsRetryable(err) {
			return err
		}
		return mq.Permanent(err)
	}
	return s.DB.InTx(ctx, func(tx *db.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE tickets SET absensi_synced_version = GREATEST(absensi_synced_version, $2),
			last_sync_attempt_at = now(), last_sync_error = NULL, updated_at = now() WHERE id = $1::uuid`,
			st.ID, st.Version); err != nil {
			return err
		}
		if status != absensiclient.PassActive {
			return nil
		}
		var marked string
		err := tx.QueryRow(ctx, `UPDATE tickets SET pass_registered_at = now()
			WHERE id = $1::uuid AND pass_registered_at IS NULL RETURNING id::text`, st.ID).Scan(&marked)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var regID string
		if err := tx.QueryRow(ctx, `SELECT registration_id::text FROM tickets WHERE id = $1::uuid`, st.ID).Scan(&regID); err != nil {
			return err
		}
		if err := tx.Emit(outbox.Event{Type: outbox.PassRegistered, AggregateType: "ticket", AggregateID: st.ID,
			CorrelationID: regID, Payload: map[string]any{"ticket_id": st.ID}}); err != nil {
			return err
		}
		uid, oid, eid := uuid.MustParse(st.UserID), uuid.MustParse(st.OrgID), uuid.MustParse(st.EventID)
		tx.Audit(audit.Entry{ActorType: "worker", ActorID: ConsumerName, SourceSystem: "worker:" + ConsumerName,
			Action: "ticket.pass_registered", EntityType: "ticket", EntityID: st.ID,
			SubjectUserID: &uid, OrgID: &oid, EventID: &eid,
			Details: map[string]any{"version": st.Version, "registration_id": regID}})
		return nil
	})
}

func (s *Service) recordFailure(ctx context.Context, ticketID string, cause error) {
	if _, err := s.DB.Pool.Exec(ctx, `UPDATE tickets SET last_sync_attempt_at = now(), last_sync_error = $2
		WHERE id = $1::uuid`, ticketID, mq.SanitizeError(cause)); err != nil {
		s.Log.Warn("gagal mencatat galat sinkron", slog.String("ticket_id", ticketID), slog.String("error", err.Error()))
	}
}

// SweepOnce menyinkronkan tiket tertinggal (maks limit), melewati tiket yang
// baru dicoba < 30 dtk lalu. Mengembalikan jumlah yang sukses.
func (s *Service) SweepOnce(ctx context.Context, limit int) (int, error) {
	rows, err := s.DB.Pool.Query(ctx, `SELECT id::text FROM tickets
		WHERE absensi_synced_version < version
		  AND (last_sync_attempt_at IS NULL OR last_sync_attempt_at < now() - interval '30 seconds')
		ORDER BY updated_at LIMIT $1`, limit)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	ok := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		if err := s.SyncTicket(ctx, id); err != nil {
			s.Log.Warn("sweeper absensi: sinkron gagal", slog.String("ticket_id", id), slog.String("error", mq.SanitizeError(err)))
			continue
		}
		ok++
	}
	return ok, nil
}

// RunSweeper menjalankan sweeper tiap 45 dtk (satu proses lewat advisory lock).
func RunSweeper(ctx context.Context, d deps.Deps) error {
	s := New(d)
	ticker := time.NewTicker(45 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		err := d.DB.WithAdvisoryLock(ctx, SweeperLockKey, func(ctx context.Context) error {
			n, err := s.SweepOnce(ctx, 50)
			if n > 0 {
				s.Log.Info("sweeper absensi memulihkan tiket", slog.Int("tickets", n))
			}
			return err
		})
		if err != nil && !errors.Is(err, db.ErrLockNotAcquired) && ctx.Err() == nil {
			s.Log.Warn("sweeper absensi gagal", slog.String("error", err.Error()))
		}
	}
}
