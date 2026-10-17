package notify

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// Notifikasi perubahan jadwal/lokasi dan pembatalan event (BL-42). Emisi
// event.rescheduled, event.venue_changed {event_id, version}, dan event.cancelled
// {event_id} ada di paket events (jalur D). Di sini event itu di-fan-out menjadi
// satu pesan per pendaftaran (notify.event_changed/notify.event_cancelled) yang
// dikirim lewat jalur massal antrean notifications: tiap email melewati kuota
// global dan ditunda (bukan dibuang) bila kuota penuh (BL-16).

// Penanda processed_messages fan-out.
const (
	// markerEventChanged: satu fan-out per (event, versi); jadwal dan lokasi yang
	// berubah di versi yang sama menjadi satu email.
	markerEventChanged = "notify:event_changed"
	// markerEventChangedSent: versi yang benar-benar dikabarkan (bukan dilewati
	// karena tergantikan versi lebih baru); dasar penggabungan jenis perubahan.
	markerEventChangedSent = "notify:event_changed_sent"
	markerEventCancelled   = "notify:event_cancelled"
)

// ChangeSettle: perubahan baru dikabarkan setelah tenang 1 menit, agar suntingan
// beruntun (mis. memperbaiki salah ketik lokasi) menjadi satu email. Pesan yang
// lebih muda ditunda lewat antrean tunda (mq.Defer), tanpa sleep.
const ChangeSettle = time.Minute

// Jenis perubahan (payload "changes" notify.event_changed).
const (
	ChangeSchedule = "schedule"
	ChangeVenue    = "venue"
)

var errSettling = errors.New("perubahan event masih dalam jeda tenang")

func changeOf(typ string) string {
	switch typ {
	case outbox.EventRescheduled:
		return ChangeSchedule
	case outbox.EventVenueChanged:
		return ChangeVenue
	}
	return ""
}

// ChangePhrase menerjemahkan jenis perubahan ke frasa email.
func ChangePhrase(changes []string) string {
	s, v := slices.Contains(changes, ChangeSchedule), slices.Contains(changes, ChangeVenue)
	switch {
	case s && v:
		return "jadwal dan lokasi"
	case v:
		return "lokasi"
	}
	return "jadwal"
}

// WaktuEvent memformat rentang waktu event dalam WIB:
// "Sabtu, 24 Oktober 2026, 09.00 sampai 12.00 WIB", atau dengan tanggal selesai
// bila berbeda hari.
func WaktuEvent(starts, ends time.Time) string {
	if !ends.After(starts) {
		return idfmt.TanggalJam(starts)
	}
	if idfmt.Tanggal(starts) == idfmt.Tanggal(ends) {
		return tanggalJam(starts) + " sampai " + idfmt.Jam(ends)
	}
	return tanggalJam(starts) + " sampai " + idfmt.TanggalJam(ends)
}

// uuidTime mengembalikan waktu pembuatan UUIDv7 (id outbox = message_id).
func uuidTime(id string) (time.Time, bool) {
	u, err := uuid.Parse(id)
	if err != nil || u[6]>>4 != 7 {
		return time.Time{}, false
	}
	var b [8]byte
	copy(b[2:], u[:6])
	return time.UnixMilli(int64(binary.BigEndian.Uint64(b[:]))), true
}

// settleWait: sisa jeda tenang pesan perubahan (0 bila sudah boleh diproses).
// Pesan tanpa waktu UUIDv7 dianggap sudah tenang.
func settleWait(msgID string, now time.Time) time.Duration {
	at, ok := uuidTime(msgID)
	if !ok {
		return 0
	}
	if w := at.Add(ChangeSettle).Sub(now); w > 0 {
		return w
	}
	return 0
}

func payloadInt(p map[string]any, key string) (int, bool) {
	switch v := p[key].(type) {
	case float64:
		if v == float64(int(v)) {
			return int(v), true
		}
	case string:
		n, err := strconv.Atoi(v)
		return n, err == nil
	}
	return 0, false
}

func payloadStrings(p map[string]any, key string) []string {
	raw, _ := p[key].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// emitPerRegistration menulis satu pesan fan-out per pendaftaran.
func emitPerRegistration(ctx context.Context, tx pgx.Tx, typ string, ids []string, payload func(id string) map[string]any) error {
	for _, id := range ids {
		if _, err := outbox.Insert(ctx, tx, outbox.Event{Type: typ, AggregateType: "registration", AggregateID: id,
			CorrelationID: id, Payload: payload(id)}); err != nil {
			return err
		}
	}
	return nil
}

// markOnce menulis penanda processed_messages; false bila sudah ada.
func markOnce(ctx context.Context, tx pgx.Tx, consumer, id string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO processed_messages (consumer, message_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		consumer, id)
	if err != nil {
		return false, fmt.Errorf("processed_messages: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func queryIDs(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// fanOutEventChanged: event.rescheduled/event.venue_changed -> notify.event_changed
// per pendaftaran aktif (pending_payment, confirmed) setelah jeda tenang. Versi
// yang sudah tergantikan perubahan lebih baru dilewati; versi yang dikabarkan
// menggabungkan jenis perubahan sejak versi terakhir yang dikabarkan.
func (s *Service) fanOutEventChanged(ctx context.Context, eventID uuid.UUID, m mq.Message) error {
	version, ok := payloadInt(m.Payload, "version")
	if !ok || version <= 0 {
		return mq.Permanent(fmt.Errorf("version tidak valid pada %s", m.Type))
	}
	if wait := settleWait(m.ID, s.now()); wait > 0 {
		return mq.Defer(errSettling, wait)
	}
	ev := eventID.String()
	return pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		first, err := markOnce(ctx, tx, markerEventChanged, fmt.Sprintf("%s:v%d", ev, version))
		if err != nil || !first {
			return err
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM events WHERE id = $1::uuid`, ev).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if status != "published" {
			return nil // dibatalkan/ditutup: email pembatalan yang berlaku
		}
		// Riwayat perubahan event ini dari outbox (retensi 7 hari).
		rows, err := tx.Query(ctx, `SELECT event_type, coalesce((payload->>'version')::int, 0) FROM outbox
			WHERE aggregate_type = 'event' AND aggregate_id = $1 AND event_type IN ($2, $3)`,
			ev, outbox.EventRescheduled, outbox.EventVenueChanged)
		if err != nil {
			return err
		}
		type change struct {
			kind    string
			version int
		}
		hist, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (change, error) {
			var typ string
			var v int
			err := r.Scan(&typ, &v)
			return change{changeOf(typ), v}, err
		})
		if err != nil {
			return err
		}
		keys := make([]string, 0, len(hist))
		for _, c := range hist {
			if c.version > version {
				return nil // tergantikan: versi lebih baru yang mengabarkan
			}
			keys = append(keys, fmt.Sprintf("%s:v%d", ev, c.version))
		}
		sent, err := queryIDs(ctx, tx, `SELECT message_id FROM processed_messages WHERE consumer = $1 AND message_id = ANY($2::text[])`,
			markerEventChangedSent, keys)
		if err != nil {
			return err
		}
		last := 0
		for _, k := range sent {
			if n, err := strconv.Atoi(k[strings.LastIndex(k, ":v")+2:]); err == nil && n > last {
				last = n
			}
		}
		var changes []string
		for _, c := range hist {
			if c.version > last && c.kind != "" && !slices.Contains(changes, c.kind) {
				changes = append(changes, c.kind)
			}
		}
		if len(changes) == 0 {
			changes = []string{changeOf(m.Type)}
		}
		slices.Sort(changes)
		ids, err := queryIDs(ctx, tx, `SELECT id::text FROM registrations WHERE event_id = $1::uuid
			AND status IN ('pending_payment', 'confirmed') ORDER BY created_at`, ev)
		if err != nil {
			return err
		}
		if err := emitPerRegistration(ctx, tx, outbox.NotifyEventChanged, ids, func(id string) map[string]any {
			return map[string]any{"registration_id": id, "event_id": ev, "version": version, "changes": changes}
		}); err != nil {
			return err
		}
		_, err = markOnce(ctx, tx, markerEventChangedSent, fmt.Sprintf("%s:v%d", ev, version))
		return err
	})
}

// fanOutEventCancelled: event.cancelled -> notify.event_cancelled per pendaftaran
// yang terdampak (aktif saat dibatalkan, atau dibatalkan dengan alasan event_cancelled).
func (s *Service) fanOutEventCancelled(ctx context.Context, eventID uuid.UUID) error {
	ev := eventID.String()
	return pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		first, err := markOnce(ctx, tx, markerEventCancelled, ev)
		if err != nil || !first {
			return err
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM events WHERE id = $1::uuid`, ev).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if status != "cancelled" {
			return nil
		}
		ids, err := queryIDs(ctx, tx, `SELECT id::text FROM registrations WHERE event_id = $1::uuid
			AND (status IN ('pending_payment', 'confirmed') OR cancel_reason = 'event_cancelled') ORDER BY created_at`, ev)
		if err != nil {
			return err
		}
		return emitPerRegistration(ctx, tx, outbox.NotifyEventCancelled, ids, func(id string) map[string]any {
			return map[string]any{"registration_id": id, "event_id": ev}
		})
	})
}

// eventChanged: email event_changed untuk satu pendaftaran (dedupe per versi).
func (s *Service) eventChanged(ctx context.Context, regID uuid.UUID, m mq.Message) error {
	version, ok := payloadInt(m.Payload, "version")
	if !ok {
		return mq.Permanent(fmt.Errorf("version tidak valid pada %s", m.Type))
	}
	key := fmt.Sprintf("%s:event_changed:v%d", regID, version)
	var regStatus, email, name, title, venue, evStatus, eventID, orgName string
	var erased, hasTicket bool
	var starts, ends time.Time
	var evVersion int
	err := s.Pool.QueryRow(ctx, `SELECT r.status, u.email::text, u.full_name, (u.erased_at IS NOT NULL), e.title, e.venue,
			e.starts_at, e.ends_at, e.status, e.id::text, o.name, e.version,
			EXISTS (SELECT 1 FROM tickets t WHERE t.registration_id = r.id AND t.status = 'issued')
		FROM registrations r JOIN users u ON u.id = r.user_id JOIN events e ON e.id = r.event_id
		JOIN organizations o ON o.id = e.org_id WHERE r.id = $1::uuid`, regID.String()).Scan(&regStatus, &email, &name, &erased,
		&title, &venue, &starts, &ends, &evStatus, &eventID, &orgName, &evVersion, &hasTicket)
	if errors.Is(err, pgx.ErrNoRows) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	if erased || evStatus != "published" || (regStatus != "pending_payment" && regStatus != "confirmed") {
		s.dropStale(ctx, key)
		return nil
	}
	ticketed := regStatus == "confirmed" && hasTicket
	var attach []mailer.Attachment
	if ticketed {
		// UID sama dengan lampiran email tiket dan SEQUENCE lebih tinggi: mengimpor
		// berkas ini memperbarui entri kalender lama (BL-43).
		attach = append(attach, s.calendar(calendarInfo{EventID: eventID, Title: title, Venue: venue, Starts: starts, Ends: ends,
			Version: evVersion, RegID: regID.String()}))
	}
	if venue == "" {
		venue = "Akan diumumkan panitia"
	}
	changes := payloadStrings(m.Payload, "changes")
	data := map[string]any{"Name": name, "Event": title, "Perubahan": ChangePhrase(changes), "Waktu": WaktuEvent(starts, ends),
		"Lokasi": venue, "Tiket": ticketed, "Menunggu": regStatus == "pending_payment",
		"URLStatus": s.Cfg.Abs("/app/pendaftaran/" + regID.String())}
	snd := s.eventFooter(ctx, data, eventID, orgName)
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplEventChanged, To: email, DedupeKey: key, Data: data,
		Attach: attach, RegistrationID: regID.String()}))
	return err
}

// eventCancelled: email event_cancelled untuk satu pendaftaran. Peserta yang sudah
// membayar diberi tahu bahwa pembayarannya dicatat sebagai pengecualian refund
// (refund_pending menyusul terpisah); pendaftar yang belum membayar diminta tidak
// membayar.
func (s *Service) eventCancelled(ctx context.Context, regID uuid.UUID) error {
	key := regID.String() + ":event_cancelled"
	var regStatus, email, name, title, evStatus, eventID, orgName string
	var cancelReason *string
	var erased, confirmed bool
	var starts, ends time.Time
	var refunded, paid *int64
	err := s.Pool.QueryRow(ctx, `SELECT r.status, r.cancel_reason, (r.confirmed_at IS NOT NULL), u.email::text, u.full_name,
			(u.erased_at IS NOT NULL), e.title, e.starts_at, e.ends_at, e.status, e.id::text, o.name,
			(SELECT f.amount FROM refunds f WHERE f.registration_id = r.id AND f.reason = 'event_cancelled'
				ORDER BY f.created_at DESC LIMIT 1),
			(SELECT coalesce(p.total_amount, p.amount + coalesce(p.fee_customer, 0)) FROM payments p
				WHERE p.id = r.confirmed_payment_id AND p.status IN ('PAID', 'REFUND') AND p.amount > 0)
		FROM registrations r JOIN users u ON u.id = r.user_id JOIN events e ON e.id = r.event_id
		JOIN organizations o ON o.id = e.org_id WHERE r.id = $1::uuid`, regID.String()).Scan(&regStatus, &cancelReason, &confirmed,
		&email, &name, &erased, &title, &starts, &ends, &evStatus, &eventID, &orgName, &refunded, &paid)
	if errors.Is(err, pgx.ErrNoRows) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	affected := regStatus == "pending_payment" || regStatus == "confirmed" ||
		(cancelReason != nil && *cancelReason == "event_cancelled")
	if erased || evStatus != "cancelled" || !affected {
		s.dropStale(ctx, key)
		return nil
	}
	amount := int64(0)
	switch {
	case refunded != nil:
		amount = *refunded
	case paid != nil:
		amount = *paid
	}
	data := map[string]any{"Name": name, "Event": title, "Waktu": WaktuEvent(starts, ends), "Tiket": confirmed,
		"Dibayar": amount > 0, "Nominal": idfmt.Rupiah(amount), "Menunggu": !confirmed && amount == 0,
		"Kontak": s.contactLine(ctx, eventID), "URLStatus": s.Cfg.Abs("/app/pendaftaran/" + regID.String())}
	snd := s.eventFooter(ctx, data, eventID, orgName)
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplEventCancelled, To: email, DedupeKey: key, Data: data,
		RegistrationID: regID.String()}))
	return err
}
