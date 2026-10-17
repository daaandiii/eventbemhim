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
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// CloseInfo adalah isi dialog penutupan event (informatif). Penutupan manual
// ditolak sebelum starts_at dan butuh confirm_early sebelum ends_at (BL-31).
type CloseInfo struct {
	EventID            string     `json:"event_id"`
	Status             string     `json:"status"`
	ClosedAt           *time.Time `json:"closed_at"`
	StartsAt           time.Time  `json:"starts_at"`
	EndsAt             time.Time  `json:"ends_at"`
	AutoCloseAt        time.Time  `json:"auto_close_at"`
	Attended           int        `json:"attended"`            // N hadir akan menerima sertifikat
	Absent             int        `json:"absent"`              // M tidak hadir
	NamesToCheck       int        `json:"names_to_check"`      // K nama perlu dicek
	TicketsUnsynced    int        `json:"tickets_unsynced"`    // tiket belum tersinkron ke gerbang
	CertificatesIssued int        `json:"certificates_issued"` // sudah terbit
	// CanClose: event published dan sudah dimulai (tombol tutup boleh aktif).
	CanClose bool `json:"can_close"`
	// EarlyClose: menutup sekarang berarti sebelum ends_at; POST wajib confirm_early=true.
	EarlyClose bool     `json:"early_close"`
	Messages   []string `json:"messages"`
}

// ErrEventNotFound dikembalikan bila event tidak ada di org tersebut.
var ErrEventNotFound = errors.New("certificate: event tidak ditemukan")

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// NameNeedsCheckSQL adalah predikat SQL "nama perlu dicek" untuk ekspresi nama
// (kosong, huruf kecil semua, kapital semua, satu kata, atau di luar 3 sampai
// 80 karakter). Dipakai dialog tutup dan daftar sertifikat panel.
func NameNeedsCheckSQL(expr string) string {
	n := "btrim(coalesce(" + expr + ", ''))"
	return "(" + n + " = '' OR " + n + " = lower(" + n + ") OR " + n + " = upper(" + n + ") OR position(' ' in " + n +
		") = 0 OR char_length(" + n + ") < 3 OR char_length(" + n + ") > 80)"
}

var closeInfoSQL = `SELECT e.id::text, e.status, e.closed_at, e.starts_at, e.ends_at, e.ends_at + e.close_grace,
	(SELECT count(*) FROM registrations r WHERE r.event_id = e.id AND r.status = 'confirmed'
		AND EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id)),
	(SELECT count(*) FROM registrations r WHERE r.event_id = e.id AND r.status = 'confirmed'
		AND NOT EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id)),
	(SELECT count(*) FROM (
		SELECT coalesce(nullif(btrim(r.certificate_name), ''), btrim(u.full_name)) AS nm
		FROM registrations r JOIN users u ON u.id = r.user_id
		WHERE r.event_id = e.id AND r.status = 'confirmed'
		AND EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id)) n
		WHERE ` + NameNeedsCheckSQL("n.nm") + `),
	(SELECT count(*) FROM tickets t WHERE t.event_id = e.id AND t.status = 'issued'
		AND t.absensi_synced_version < t.version),
	(SELECT count(*) FROM certificates c WHERE c.event_id = e.id)
	FROM events e WHERE e.id = $1::uuid AND e.org_id = $2::uuid`

// LoadCloseInfo menghitung isi dialog penutupan event pada waktu now.
func LoadCloseInfo(ctx context.Context, q querier, orgID, eventID uuid.UUID, now time.Time) (*CloseInfo, error) {
	var ci CloseInfo
	err := q.QueryRow(ctx, closeInfoSQL, eventID.String(), orgID.String()).Scan(&ci.EventID, &ci.Status,
		&ci.ClosedAt, &ci.StartsAt, &ci.EndsAt, &ci.AutoCloseAt, &ci.Attended, &ci.Absent, &ci.NamesToCheck,
		&ci.TicketsUnsynced, &ci.CertificatesIssued)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	ci.StartsAt, ci.EndsAt, ci.AutoCloseAt = ci.StartsAt.UTC(), ci.EndsAt.UTC(), ci.AutoCloseAt.UTC()
	if ci.ClosedAt != nil {
		t := ci.ClosedAt.UTC()
		ci.ClosedAt = &t
	}
	if ci.Status == "published" {
		ci.CanClose = !now.Before(ci.StartsAt)
		ci.EarlyClose = ci.CanClose && now.Before(ci.EndsAt)
	}
	ci.Messages = closeMessages(ci, now)
	return &ci, nil
}

func closeMessages(ci CloseInfo, now time.Time) []string {
	var msgs []string
	switch {
	case ci.Status == "published" && now.Before(ci.StartsAt):
		msgs = append(msgs, "Event belum dimulai (mulai "+idfmt.TanggalJam(ci.StartsAt)+") sehingga belum dapat ditutup.")
	case ci.EarlyClose:
		msgs = append(msgs, earlyCloseDetail(ci.EndsAt))
	}
	msgs = append(msgs,
		itoa(ci.Attended)+" peserta hadir akan menerima sertifikat otomatis.",
		itoa(ci.Absent)+" peserta tidak hadir.",
	)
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

// earlyCloseDetail menjelaskan dampak menutup event sebelum jadwal selesai.
func earlyCloseDetail(endsAt time.Time) string {
	return "Event belum selesai (berakhir " + idfmt.TanggalJam(endsAt) + "). Menutup sekarang langsung mencabut semua " +
		"perangkat gerbang dan sertifikat hanya terbit untuk peserta yang sudah hadir."
}

// Galat CloseManual.
var (
	ErrAlreadyClosed = errors.New("certificate: event sudah ditutup")
	ErrNotPublished  = errors.New("certificate: event belum dipublikasikan atau dibatalkan")
	// ErrNotStarted: penutupan manual sebelum starts_at selalu ditolak.
	ErrNotStarted = errors.New("certificate: event belum dimulai")
	// ErrEarlyCloseUnconfirmed: penutupan sebelum ends_at tanpa confirm_early.
	ErrEarlyCloseUnconfirmed = errors.New("certificate: penutupan lebih awal belum dikonfirmasi")
)

// EarlyCloseError membawa jadwal selesai untuk pesan galat; errors.Is cocok
// dengan ErrEarlyCloseUnconfirmed.
type EarlyCloseError struct{ EndsAt time.Time }

func (e *EarlyCloseError) Error() string { return ErrEarlyCloseUnconfirmed.Error() }

// Is membuat errors.Is(err, ErrEarlyCloseUnconfirmed) bernilai true.
func (e *EarlyCloseError) Is(target error) bool { return target == ErrEarlyCloseUnconfirmed }

// CloseOptions adalah pilihan penutupan manual.
type CloseOptions struct {
	// ConfirmEarly wajib true untuk menutup event yang belum mencapai ends_at.
	ConfirmEarly bool
	// LegacyClient: klien tidak mengirim field confirm_early sama sekali (web
	// live dan skrip e2e lama). Selama masa kompatibilitas (CERT_EARLY_CLOSE_STRICT
	// tidak true) klien lama tetap boleh menutup lebih awal seperti perilaku
	// sebelumnya; audit mencatat konfirmasi "legacy". confirm_early=false yang
	// dikirim eksplisit selalu ditolak.
	LegacyClient bool
}

// earlyCloseStrict: CERT_EARLY_CLOSE_STRICT=true mengakhiri masa kompatibilitas
// sehingga klien tanpa confirm_early ikut ditolak sebelum ends_at.
func earlyCloseStrict() bool {
	v, _ := strconv.ParseBool(os.Getenv("CERT_EARLY_CLOSE_STRICT"))
	return v
}

// effectiveConfirm menentukan konfirmasi efektif dan label audit-nya.
func effectiveConfirm(opts CloseOptions, strict bool) (bool, string) {
	switch {
	case opts.ConfirmEarly:
		return true, "explicit"
	case opts.LegacyClient && !strict:
		return true, "legacy"
	default:
		return false, "none"
	}
}

// CheckManualClose menerapkan pagar penutupan manual pada waktu now: ditolak
// sebelum starts_at; sebelum ends_at hanya dengan konfirmasi eksplisit.
func CheckManualClose(now, startsAt, endsAt time.Time, confirmEarly bool) error {
	if now.Before(startsAt) {
		return ErrNotStarted
	}
	if now.Before(endsAt) && !confirmEarly {
		return &EarlyCloseError{EndsAt: endsAt}
	}
	return nil
}

// CloseManual menutup event milik org (status published → closed) dan
// menulis outbox event.closed + audit di tx yang sama. Baris event dikunci
// (hanya events, tanpa kunci lain sesudahnya) agar pagar waktu dan UPDATE
// melihat jadwal yang sama.
func CloseManual(ctx context.Context, d deps.Deps, orgID, eventID, actorID uuid.UUID, opts CloseOptions) error {
	now := nowOf(d)
	return d.DB.InTx(ctx, func(tx *db.Tx) error {
		var status string
		var startsAt, endsAt time.Time
		err := tx.QueryRow(ctx, `SELECT status, starts_at, ends_at FROM events
			WHERE id = $1::uuid AND org_id = $2::uuid FOR UPDATE`, eventID.String(), orgID.String()).Scan(&status, &startsAt, &endsAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEventNotFound
		}
		if err != nil {
			return err
		}
		switch {
		case status == "closed":
			return ErrAlreadyClosed
		case status != "published":
			return ErrNotPublished
		}
		confirm, confirmMode := effectiveConfirm(opts, earlyCloseStrict())
		if err := CheckManualClose(now, startsAt, endsAt, confirm); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `UPDATE events SET status = 'closed', closed_at = now(), updated_at = now(),
			version = version + 1
			WHERE id = $1::uuid AND org_id = $2::uuid AND status = 'published' RETURNING id::text`,
			eventID.String(), orgID.String()).Scan(&id); err != nil {
			return err
		}
		tx.Audit(audit.Entry{
			ActorType: "user", ActorID: actorID.String(), SourceSystem: "panel",
			Action: "event.closed", EntityType: "event", EntityID: id,
			OrgID: &orgID, EventID: &eventID, Details: map[string]any{"mode": "manual", "early": now.Before(endsAt), "confirm": confirmMode},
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
