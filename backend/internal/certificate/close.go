package certificate

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// CloseInfo adalah isi dialog penutupan event (informatif, tidak memblokir).
type CloseInfo struct {
	EventID            string     `json:"event_id"`
	Status             string     `json:"status"`
	ClosedAt           *time.Time `json:"closed_at"`
	EndsAt             time.Time  `json:"ends_at"`
	AutoCloseAt        time.Time  `json:"auto_close_at"`
	Attended           int        `json:"attended"`            // N hadir akan menerima sertifikat
	Absent             int        `json:"absent"`              // M tidak hadir
	NamesToCheck       int        `json:"names_to_check"`      // K nama perlu dicek
	TicketsUnsynced    int        `json:"tickets_unsynced"`    // tiket belum tersinkron ke gerbang
	CertificatesIssued int        `json:"certificates_issued"` // sudah terbit
	Messages           []string   `json:"messages"`
}

// ErrEventNotFound dikembalikan bila event tidak ada di org tersebut.
var ErrEventNotFound = errors.New("certificate: event tidak ditemukan")

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const closeInfoSQL = `SELECT e.id::text, e.status, e.closed_at, e.ends_at, e.ends_at + e.close_grace,
	(SELECT count(*) FROM registrations r WHERE r.event_id = e.id AND r.status = 'confirmed'
		AND EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id)),
	(SELECT count(*) FROM registrations r WHERE r.event_id = e.id AND r.status = 'confirmed'
		AND NOT EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id)),
	(SELECT count(*) FROM (
		SELECT coalesce(nullif(btrim(r.certificate_name), ''), btrim(u.full_name)) AS nm
		FROM registrations r JOIN users u ON u.id = r.user_id
		WHERE r.event_id = e.id AND r.status = 'confirmed'
		AND EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id)) n
		WHERE n.nm = '' OR n.nm = lower(n.nm) OR n.nm = upper(n.nm) OR position(' ' in n.nm) = 0
		OR char_length(n.nm) < 3 OR char_length(n.nm) > 80),
	(SELECT count(*) FROM tickets t WHERE t.event_id = e.id AND t.status = 'issued'
		AND t.absensi_synced_version < t.version),
	(SELECT count(*) FROM certificates c WHERE c.event_id = e.id)
	FROM events e WHERE e.id = $1::uuid AND e.org_id = $2::uuid`

// LoadCloseInfo menghitung isi dialog penutupan event.
func LoadCloseInfo(ctx context.Context, q querier, orgID, eventID uuid.UUID) (*CloseInfo, error) {
	var ci CloseInfo
	err := q.QueryRow(ctx, closeInfoSQL, eventID.String(), orgID.String()).Scan(&ci.EventID, &ci.Status,
		&ci.ClosedAt, &ci.EndsAt, &ci.AutoCloseAt, &ci.Attended, &ci.Absent, &ci.NamesToCheck,
		&ci.TicketsUnsynced, &ci.CertificatesIssued)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	ci.Messages = closeMessages(ci)
	return &ci, nil
}

func closeMessages(ci CloseInfo) []string {
	msgs := []string{
		itoa(ci.Attended) + " peserta hadir akan menerima sertifikat otomatis.",
		itoa(ci.Absent) + " peserta tidak hadir.",
	}
	if ci.NamesToCheck > 0 {
		msgs = append(msgs, itoa(ci.NamesToCheck)+" nama di sertifikat perlu dicek (huruf kecil semua, kapital semua, atau satu kata).")
	}
	if ci.TicketsUnsynced > 0 {
		msgs = append(msgs, itoa(ci.TicketsUnsynced)+" tiket belum tersinkron ke gerbang.")
	}
	msgs = append(msgs, "Gunakan Lihat pratinjau untuk memeriksa tampilan sertifikat.")
	return msgs
}

func itoa(n int) string { return strconv.Itoa(n) }

// ErrAlreadyClosed dan ErrNotPublished dikembalikan CloseManual.
var (
	ErrAlreadyClosed = errors.New("certificate: event sudah ditutup")
	ErrNotPublished  = errors.New("certificate: event belum dipublikasikan atau dibatalkan")
)

// CloseManual menutup event milik org (status published → closed) dan
// menulis outbox event.closed + audit di tx yang sama.
func CloseManual(ctx context.Context, d deps.Deps, orgID, eventID, actorID uuid.UUID) error {
	return d.DB.InTx(ctx, func(tx *db.Tx) error {
		var id string
		err := tx.QueryRow(ctx, `UPDATE events SET status = 'closed', closed_at = now(), updated_at = now(),
			version = version + 1
			WHERE id = $1::uuid AND org_id = $2::uuid AND status = 'published' RETURNING id::text`,
			eventID.String(), orgID.String()).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			var status string
			if err := tx.QueryRow(ctx, `SELECT status FROM events WHERE id = $1::uuid AND org_id = $2::uuid`,
				eventID.String(), orgID.String()).Scan(&status); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrEventNotFound
				}
				return err
			}
			if status == "closed" {
				return ErrAlreadyClosed
			}
			return ErrNotPublished
		}
		if err != nil {
			return err
		}
		tx.Audit(audit.Entry{
			ActorType: "user", ActorID: actorID.String(), SourceSystem: "panel",
			Action: "event.closed", EntityType: "event", EntityID: id,
			OrgID: &orgID, EventID: &eventID, Details: map[string]any{"mode": "manual"},
		})
		return tx.Emit(outbox.Event{Type: outbox.EventClosed, AggregateType: "event", AggregateID: id,
			CorrelationID: id, Payload: map[string]any{"event_id": id}})
	})
}

// AutoCloseOnce menutup event published yang melewati ends_at + close_grace.
// UPDATE … WHERE status='published' … RETURNING membuat penutupan aman
// dijalankan beberapa worker sekaligus.
func AutoCloseOnce(ctx context.Context, d deps.Deps) (int, error) {
	n := 0
	err := d.DB.InTx(ctx, func(tx *db.Tx) error {
		n = 0
		rows, err := tx.Query(ctx, `UPDATE events SET status = 'closed', closed_at = now(), updated_at = now(),
			version = version + 1
			WHERE id IN (SELECT id FROM events WHERE status = 'published' AND ends_at + close_grace <= now()
				ORDER BY ends_at LIMIT 50 FOR UPDATE SKIP LOCKED)
			RETURNING id::text, org_id::text`)
		if err != nil {
			return err
		}
		type ev struct{ id, org string }
		var evs []ev
		for rows.Next() {
			var e ev
			if err := rows.Scan(&e.id, &e.org); err != nil {
				rows.Close()
				return err
			}
			evs = append(evs, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, e := range evs {
			tx.Audit(audit.Entry{
				ActorType: "system", ActorID: "certificates", SourceSystem: SourceWorker,
				Action: "event.closed", EntityType: "event", EntityID: e.id,
				OrgID: uuidPtr(e.org), EventID: uuidPtr(e.id), Details: map[string]any{"mode": "auto"},
			})
			if err := tx.Emit(outbox.Event{Type: outbox.EventClosed, AggregateType: "event", AggregateID: e.id,
				CorrelationID: e.id, Payload: map[string]any{"event_id": e.id}}); err != nil {
				return err
			}
		}
		n = len(evs)
		return nil
	})
	return n, err
}

// RunAutoClose menjalankan AutoCloseOnce tiap CERT_AUTOCLOSE_INTERVAL
// (default 30 dtk) sampai ctx selesai.
func RunAutoClose(ctx context.Context, d deps.Deps) error {
	interval := 30 * time.Second
	if v, err := time.ParseDuration(os.Getenv("CERT_AUTOCLOSE_INTERVAL")); err == nil && v >= time.Second {
		interval = v
	}
	log := logOf(d)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		if d.DB == nil {
			continue
		}
		n, err := AutoCloseOnce(ctx, d)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Warn("auto-close event gagal", slog.String("error", err.Error()))
			continue
		}
		if n > 0 {
			log.Info("event ditutup otomatis", slog.Int("count", n))
		}
	}
}
