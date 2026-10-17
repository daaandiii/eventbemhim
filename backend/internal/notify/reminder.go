package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events/contact"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Pengingat event H-1 dan H-0 (BL-43) dan lampiran kalender .ics. Job worker
// tiap 15 menit menulis outbox notify.event_reminder untuk tiket issued (sudah
// siap di gerbang) pada event published yang mulai dalam jendela pengingat;
// penanda processed_messages di tx yang sama menjamin satu pengingat per tiket
// per jenis walau worker lebih dari satu. Email dikirim lewat jalur massal
// antrean notifications (kuota global, ditunda bila penuh) dengan dedupe
// <ticket_id>:reminder_h1|h0.

// Jenis pengingat event.
const (
	ReminderH1 = "h1" // sekitar 24 jam sebelum mulai
	ReminderH0 = "h0" // sekitar 3 jam sebelum mulai
)

// ReminderKind mengatur satu jenis pengingat: dijadwalkan saat sisa waktu
// sampai mulai <= Lead dan masih > Cutoff, hanya untuk tiket yang sudah siap
// (pass terdaftar) sebelum titik Lead (tiket yang baru terbit sudah menerima
// email tiket); email yang baru diproses saat sisa waktu <= Stale dibuang.
type ReminderKind struct {
	Kind                string
	Lead, Cutoff, Stale time.Duration
}

// ReminderKinds: H-1 tidak dimulai lagi bila event tinggal 6 jam (H-0 yang
// mengingatkan); H-0 tidak dimulai lagi 30 menit sebelum mulai dan basi saat
// event dimulai.
var ReminderKinds = []ReminderKind{
	{Kind: ReminderH1, Lead: 24 * time.Hour, Cutoff: 6 * time.Hour, Stale: 6 * time.Hour},
	{Kind: ReminderH0, Lead: 3 * time.Hour, Cutoff: 30 * time.Minute, Stale: 0},
}

// Pengaturan job pengingat event.
const (
	// EventReminderMarker adalah penanda processed_messages "<ticket_id>:<kind>".
	EventReminderMarker = "notify:event_reminder"
	// EventReminderInterval adalah jeda job pengingat event.
	EventReminderInterval   = 15 * time.Minute
	eventReminderBatch      = 500
	eventReminderMaxBatches = 20
)

func reminderKindOf(kind string) (ReminderKind, bool) {
	for _, k := range ReminderKinds {
		if k.Kind == kind {
			return k, true
		}
	}
	return ReminderKind{}, false
}

// ReminderDedupeKey adalah dedupe_key email pengingat event.
func ReminderDedupeKey(ticketID, kind string) string { return ticketID + ":reminder_" + kind }

// EventRemindersFromEnv membaca MAIL_EVENT_REMINDERS (on/off, bawaan on).
func EventRemindersFromEnv(get platform.Getenv, log *slog.Logger) bool {
	return envBool(get, "MAIL_EVENT_REMINDERS", true, log)
}

// EmitDueEventReminders menulis outbox notify.event_reminder untuk paling banyak
// limit tiket yang jatuh tempo (lihat ReminderKinds), dalam satu tx bersama
// penandanya. Mengembalikan jumlah pengingat yang dijadwalkan.
func EmitDueEventReminders(ctx context.Context, d *db.DB, limit int) (int, error) {
	h1, h0 := ReminderKinds[0], ReminderKinds[1]
	n := 0
	err := d.InTx(ctx, func(tx *db.Tx) error {
		n = 0
		rows, err := tx.Query(ctx, `SELECT t.id::text, k.kind
			FROM (VALUES ($1::text, $2::float8, $3::float8), ($4::text, $5::float8, $6::float8)) AS k(kind, lead_s, cutoff_s)
			JOIN events e ON e.status = 'published'
				AND e.starts_at > now() + make_interval(secs => k.cutoff_s)
				AND e.starts_at <= now() + make_interval(secs => k.lead_s)
			JOIN tickets t ON t.event_id = e.id
			JOIN registrations r ON r.id = t.registration_id
			JOIN users u ON u.id = t.user_id
			WHERE t.status = 'issued' AND t.code IS NOT NULL AND r.status = 'confirmed' AND u.erased_at IS NULL
				AND t.pass_registered_at IS NOT NULL AND t.pass_registered_at <= e.starts_at - make_interval(secs => k.lead_s)
				AND NOT EXISTS (SELECT 1 FROM processed_messages m WHERE m.consumer = $7 AND m.message_id = t.id::text || ':' || k.kind)
			ORDER BY e.starts_at, t.id LIMIT $8`,
			h1.Kind, h1.Lead.Seconds(), h1.Cutoff.Seconds(), h0.Kind, h0.Lead.Seconds(), h0.Cutoff.Seconds(),
			EventReminderMarker, limit)
		if err != nil {
			return err
		}
		type due struct{ ticket, kind string }
		items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
			var x due
			return x, r.Scan(&x.ticket, &x.kind)
		})
		if err != nil {
			return err
		}
		for _, it := range items {
			first, err := tx.MarkProcessed(EventReminderMarker, it.ticket+":"+it.kind)
			if err != nil {
				return err
			}
			if !first {
				continue
			}
			if err := tx.Emit(outbox.Event{Type: outbox.NotifyEventReminder, AggregateType: "ticket", AggregateID: it.ticket,
				Payload: map[string]any{"ticket_id": it.ticket, "kind": it.kind}}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// RunEventReminders menjalankan EmitDueEventReminders tiap EventReminderInterval
// sampai ctx selesai (beberapa batch per putaran). MAIL_EVENT_REMINDERS=off
// mematikannya. Galat satu putaran hanya dicatat.
func RunEventReminders(ctx context.Context, d deps.Deps) error {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	if !EventRemindersFromEnv(os.Getenv, log) || d.DB == nil {
		log.Info("pengingat event nonaktif")
		<-ctx.Done()
		return nil
	}
	t := time.NewTicker(EventReminderInterval)
	defer t.Stop()
	for {
		total := 0
		for range eventReminderMaxBatches {
			n, err := EmitDueEventReminders(ctx, d.DB, eventReminderBatch)
			if err != nil {
				if ctx.Err() == nil {
					log.Warn("pengingat event gagal", slog.String("error", err.Error()))
				}
				break
			}
			total += n
			if n < eventReminderBatch {
				break
			}
		}
		if total > 0 {
			log.Info("pengingat event dijadwalkan", slog.Int("jumlah", total))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// KapanText menyebut waktu mulai relatif terhadap now (tanggal WIB): "hari ini
// pukul 09.00 WIB", "besok pukul 09.00 WIB", atau "Sabtu, 24 Oktober 2026
// pukul 09.00 WIB".
func KapanText(starts, now time.Time) string {
	day := func(t time.Time) time.Time {
		y, m, d := t.In(idfmt.WIB).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	switch day(starts).Sub(day(now)) {
	case 0:
		return "hari ini pukul " + idfmt.Jam(starts)
	case 24 * time.Hour:
		return "besok pukul " + idfmt.Jam(starts)
	}
	return idfmt.Tanggal(starts) + " pukul " + idfmt.Jam(starts)
}

// eventReminder: email pengingat H-1/H-0 untuk satu tiket. Berbasis state:
// tiket, pendaftaran, event, dan waktu dibaca ulang saat email diproses.
func (s *Service) eventReminder(ctx context.Context, ticketID uuid.UUID, kind string) error {
	rk, ok := reminderKindOf(kind)
	if !ok {
		return mq.Permanent(fmt.Errorf("jenis pengingat tidak valid: %q", kind))
	}
	key := ReminderDedupeKey(ticketID.String(), rk.Kind)
	var email, name, title, venue, short, ticketStatus, regStatus, evStatus, regID, eventID, orgName string
	var code *string
	var erased bool
	var starts, ends time.Time
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), e.title, e.venue, t.short_code,
			t.status, t.code, r.status, e.status, e.starts_at, e.ends_at, t.registration_id::text, e.id::text, o.name
		FROM tickets t JOIN registrations r ON r.id = t.registration_id JOIN users u ON u.id = t.user_id
		JOIN events e ON e.id = t.event_id JOIN organizations o ON o.id = e.org_id
		WHERE t.id = $1::uuid`, ticketID.String()).Scan(&email, &name, &erased, &title, &venue, &short, &ticketStatus, &code,
		&regStatus, &evStatus, &starts, &ends, &regID, &eventID, &orgName)
	if errors.Is(err, pgx.ErrNoRows) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	now := s.now()
	left := starts.Sub(now)
	if erased || ticketStatus != "issued" || code == nil || regStatus != "confirmed" || evStatus != "published" || left <= rk.Stale {
		s.dropStale(ctx, key)
		return nil
	}
	if left > rk.Lead+EventReminderInterval {
		// Jadwal dimundurkan setelah pengingat dijadwalkan: penanda dilepas agar job
		// menjadwalkan ulang pada waktunya. Baris email yang sempat ditunda kuota
		// dihapus (email belum pernah terkirim): pengingat yang dijadwalkan ulang
		// menulis baris baru dengan kunci yang sama, dan bila tidak pernah dijadwalkan
		// ulang (mis. event dibatalkan) baris itu tidak tertinggal sebagai deferred.
		// Tidak memakai DropDeferred: baris suppressed akan dianggap duplikat dan
		// pengingat yang dijadwalkan ulang tidak terkirim.
		if _, err := s.Pool.Exec(ctx, `DELETE FROM email_log WHERE dedupe_key = $1 AND status = 'deferred'`, key); err != nil {
			return err
		}
		_, err := s.Pool.Exec(ctx, `DELETE FROM processed_messages WHERE consumer = $1 AND message_id = $2`,
			EventReminderMarker, ticketID.String()+":"+rk.Kind)
		return err
	}
	if venue == "" {
		venue = "Akan diumumkan panitia"
	}
	data := map[string]any{"Name": name, "Event": title, "Kapan": KapanText(starts, now), "Waktu": WaktuEvent(starts, ends),
		"Lokasi": venue, "KodeTiket": short, "URLTiket": s.Cfg.Abs("/app/pendaftaran/" + regID), "Kontak": "", "GrupLink": ""}
	if c, err := contact.Load(ctx, s.Pool, eventID); err == nil && c != nil {
		data["Kontak"] = ContactText(c)
		if c.GroupLink != nil {
			data["GrupLink"] = *c.GroupLink
		}
	}
	snd := s.eventFooter(ctx, data, eventID, orgName)
	var inline []mailer.Inline
	if png, err := mailer.QRPNG(*code, 240); err == nil {
		inline = append(inline, mailer.Inline{Name: mailer.QRContentID, ContentType: "image/png", Data: png})
		data["HasQR"] = true
	}
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplEventReminder, To: email, DedupeKey: key, Data: data,
		Inline: inline, RegistrationID: regID}))
	return err
}

// calendarInfo adalah data event untuk lampiran .ics.
type calendarInfo struct {
	EventID, Title, Venue, RegID string
	Starts, Ends                 time.Time
	Version                      int
}

// calendar membuat lampiran .ics jadwal event: UID stabil per event (host
// PUBLIC_BASE_URL), SEQUENCE = versi event - 1, tautan ke halaman pendaftaran.
// Kode tiket sengaja tidak dimuat karena kalender bisa dibagikan ke orang lain.
func (s *Service) calendar(c calendarInfo) mailer.Attachment {
	host := ""
	if u, err := url.Parse(s.Cfg.BaseURL.String()); err == nil {
		host = u.Hostname()
	}
	link := s.Cfg.Abs("/app/pendaftaran/" + c.RegID)
	ev := mailer.CalendarEvent{UID: mailer.CalendarUID(c.EventID, host), Sequence: c.Version - 1, Start: c.Starts, End: c.Ends,
		Summary: c.Title, Location: c.Venue, Description: "Tiket dan kode QR: " + link, URL: link, Stamp: s.now()}
	return mailer.Attachment{Name: mailer.ICSFileName, ContentType: mailer.ICSContentType, Data: mailer.ICS(ev)}
}
