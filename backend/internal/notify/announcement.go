package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// Pengumuman panitia (BL-59). Panitia menulis subjek dan teks polos untuk
// peserta satu event (audiens confirmed = semua peserta terkonfirmasi, attended
// = yang sudah hadir) atau promosi event ke pemberi consent promotion yang
// mencakup penyelenggaranya (audiens promotion, dengan List-Unsubscribe).
// Rute panel ada di announcement_http.go. Pengiriman: outbox
// notify.announcement -> fan-out worker (satu tx, penanda processed_messages)
// -> notify.announcement_email per penerima lewat jalur massal antrean
// notifications (kuota global, ditunda bila penuh), dedupe
// <announcement_id>:announcement:<user_id>.

// Audiens pengumuman.
const (
	AudienceConfirmed = "confirmed"
	AudienceAttended  = "attended"
	AudiencePromotion = "promotion"
)

// Batas pengumuman.
const (
	// AnnouncementLimit24h: pengumuman (semua audiens) per event per 24 jam.
	AnnouncementLimit24h = 3
	// PromotionLimit24h: promosi per event per 24 jam (termasuk dalam batas di atas).
	PromotionLimit24h = 1
	// Panjang subjek dan isi (karakter), sama dengan CHECK migrasi 00103.
	SubjectMinLen = 3
	SubjectMaxLen = 120
	BodyMinLen    = 10
	BodyMaxLen    = 3000
	// ActionAnnouncementSent adalah aksi audit pengumuman (tanpa subjek dan isi).
	ActionAnnouncementSent = "event.announcement_sent"
	markerAnnouncement     = "notify:announcement"
)

// ValidAudience melaporkan apakah audiens dikenal.
func ValidAudience(a string) bool {
	return a == AudienceConfirmed || a == AudienceAttended || a == AudiencePromotion
}

// bidiControl: karakter pengubah arah teks yang bisa menyamarkan isi (mis. tautan).
func bidiControl(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
}

// CleanSubject merapikan subjek pengumuman: satu baris, spasi dirapikan, tanpa
// karakter kontrol atau pengubah arah teks, 3 sampai 120 karakter.
func CleanSubject(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) || bidiControl(r) {
			return "", false
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	n := utf8.RuneCountInString(s)
	return s, n >= SubjectMinLen && n <= SubjectMaxLen
}

// CleanBody merapikan isi pengumuman (teks polos): baris baru dinormalkan,
// spasi di ujung baris dan baris kosong beruntun dirapikan, tanpa karakter
// kontrol selain baris baru dan tab, tanpa pengubah arah teks, 10 sampai 3000
// karakter.
func CleanBody(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	for _, r := range s {
		if (unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t') || bidiControl(r) {
			return "", false
		}
	}
	s, _ = mailer.PlainParagraphs(s)
	n := utf8.RuneCountInString(s)
	return s, n >= BodyMinLen && n <= BodyMaxLen
}

// annEvent adalah event sasaran pengumuman.
type annEvent struct {
	ID, OrgID, Title, Venue, Status, Ref, OrgName string
	Starts, Ends                                  time.Time
	RegCloses                                     *time.Time
}

var errAnnEventNotFound = errors.New("notify: event tidak ditemukan")

// loadAnnEvent membaca event milik org (org lain = errAnnEventNotFound).
func loadAnnEvent(ctx context.Context, q querier, eventID, orgID string) (*annEvent, error) {
	ev := &annEvent{}
	err := q.QueryRow(ctx, `SELECT e.id::text, e.org_id::text, e.title, e.venue, e.status, coalesce(e.slug::text, e.id::text), o.name,
			e.starts_at, e.ends_at, e.registration_closes_at
		FROM events e JOIN organizations o ON o.id = e.org_id
		WHERE e.id = $1::uuid AND e.org_id = $2::uuid`, eventID, orgID).Scan(&ev.ID, &ev.OrgID, &ev.Title, &ev.Venue, &ev.Status,
		&ev.Ref, &ev.OrgName, &ev.Starts, &ev.Ends, &ev.RegCloses)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errAnnEventNotFound
	}
	return ev, err
}

// eventAllows menilai apakah event boleh diberi pengumuman audiens ini.
func eventAllows(ev *annEvent, audience string, now time.Time) (bool, string) {
	if audience == AudiencePromotion {
		if ev.Status != "published" || !ev.Starts.After(now) || (ev.RegCloses != nil && !ev.RegCloses.After(now)) {
			return false, "Promosi hanya untuk event yang sudah terbit, belum dimulai, dan pendaftarannya masih dibuka."
		}
		return true, ""
	}
	if ev.Status != "published" && ev.Status != "closed" {
		return false, "Pengumuman hanya bisa dikirim untuk event yang sudah terbit atau sudah selesai."
	}
	return true, ""
}

// promotionGrantSQL: grant consent promotion milik u (alias user) yang mencakup
// org $org dan belum ditarik sesudahnya. Consent tingkat akun (event_id NULL,
// "BEM dan HIMA") mencakup semua penyelenggara; consent saat mendaftar event
// mencakup penyelenggara event itu saja (teks consent.promo di web).
const promotionGrantSQL = `EXISTS (SELECT 1 FROM consents g LEFT JOIN events ge ON ge.id = g.event_id
	WHERE g.user_id = u.id AND g.purpose = 'promotion' AND g.granted AND g.created_at <= %[1]s
		AND (g.event_id IS NULL OR ge.org_id = %[2]s)
		AND NOT EXISTS (SELECT 1 FROM consents w WHERE w.user_id = g.user_id AND w.purpose = 'promotion'
			AND NOT w.granted AND w.created_at >= g.created_at))`

// recipientQuery mengembalikan kueri penerima (user_id, registration_id) satu
// audiens dengan batas waktu cutoff (snapshot saat pengumuman dibuat; nil =
// waktu DB sekarang, untuk pratinjau dan hitungan saat kirim).
func recipientQuery(audience, eventID, orgID string, cutoff *time.Time) (string, []any) {
	const at = "coalesce($2::timestamptz, now())"
	switch audience {
	case AudienceConfirmed, AudienceAttended:
		attended := ""
		if audience == AudienceAttended {
			attended = ` AND EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id AND a.received_at <= ` + at + `)`
		}
		return `SELECT r.user_id::text, r.id::text FROM registrations r JOIN users u ON u.id = r.user_id
			WHERE r.event_id = $1::uuid AND r.status = 'confirmed' AND u.erased_at IS NULL
				AND coalesce(r.confirmed_at, r.created_at) <= ` + at + attended + `
			ORDER BY r.created_at, r.id`, []any{eventID, cutoff}
	}
	return `SELECT u.id::text, '' FROM users u
		WHERE u.erased_at IS NULL AND u.email_verified_at IS NOT NULL AND ` + fmt.Sprintf(promotionGrantSQL, at, "$3::uuid") + `
			AND NOT EXISTS (SELECT 1 FROM registrations r WHERE r.user_id = u.id AND r.event_id = $1::uuid
				AND r.status IN ('pending_payment', 'confirmed'))
		ORDER BY u.id`, []any{eventID, cutoff, orgID}
}

// countRecipients menghitung penerima audiens saat ini (waktu DB).
func countRecipients(ctx context.Context, q querier, audience, eventID, orgID string) (int, error) {
	var cutoff *time.Time
	sql, args := recipientQuery(audience, eventID, orgID, cutoff)
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM (`+sql+`) q`, args...).Scan(&n)
	return n, err
}

// annContent adalah isi satu pengumuman untuk dirender.
type annContent struct {
	ID, Audience, Subject, Body string
}

// annTemplate mengembalikan templat email audiens.
func annTemplate(audience string) string {
	if audience == AudiencePromotion {
		return mailer.TplPromotion
	}
	return mailer.TplAnnouncement
}

// announcementData mengisi field templat pengumuman/promosi untuk satu
// penerima (dipakai worker dan pratinjau agar hasilnya sama). unsubToken
// kosong = pratinjau.
func (s *Service) announcementData(a annContent, ev *annEvent, name, regID, unsubToken string) map[string]any {
	data := map[string]any{"Name": name, "Event": ev.Title, "Subjek": a.Subject, "Isi": a.Body, "Waktu": WaktuEvent(ev.Starts, ev.Ends),
		"Org": ev.OrgName}
	if a.Audience == AudiencePromotion {
		token := unsubToken
		if token == "" {
			token = "contoh-tautan-pribadi"
		}
		data["Lokasi"] = ev.Venue
		data["URLEvent"] = s.Cfg.Abs("/events/" + ev.Ref)
		if UnsubscribePageReady {
			data["URLBerhenti"] = s.Cfg.Abs(UnsubscribePagePath + token)
		}
		data["URLProfil"] = s.Cfg.Abs("/app/profil")
		return data
	}
	status := "/app/pendaftaran/"
	if regID != "" {
		status += regID
	}
	data["URLStatus"] = s.Cfg.Abs(status)
	return data
}

// fanOutAnnouncement: notify.announcement -> notify.announcement_email per
// penerima (snapshot saat pengumuman dibuat) dalam satu tx dengan penandanya;
// recipient_count diperbarui menjadi jumlah penerima sebenarnya.
func (s *Service) fanOutAnnouncement(ctx context.Context, annID uuid.UUID) error {
	id := annID.String()
	return pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		first, err := markOnce(ctx, tx, markerAnnouncement, id)
		if err != nil || !first {
			return err
		}
		var a annContent
		var eventID, orgID string
		var created time.Time
		err = tx.QueryRow(ctx, `SELECT audience, event_id::text, org_id::text, created_at FROM announcements WHERE id = $1::uuid`,
			id).Scan(&a.Audience, &eventID, &orgID, &created)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ev, err := loadAnnEvent(ctx, tx, eventID, orgID)
		if errors.Is(err, errAnnEventNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		type rcpt struct{ user, reg string }
		var list []rcpt
		if ok, _ := eventAllows(ev, a.Audience, s.now()); ok {
			sql, args := recipientQuery(a.Audience, eventID, orgID, &created)
			rows, err := tx.Query(ctx, sql, args...)
			if err != nil {
				return err
			}
			list, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (rcpt, error) {
				var x rcpt
				return x, r.Scan(&x.user, &x.reg)
			})
			if err != nil {
				return err
			}
		}
		for _, r := range list {
			payload := map[string]any{"announcement_id": id, "user_id": r.user}
			if r.reg != "" {
				payload["registration_id"] = r.reg
			}
			if _, err := outbox.Insert(ctx, tx, outbox.Event{Type: outbox.NotifyAnnouncementEmail, AggregateType: "announcement",
				AggregateID: id, CorrelationID: id, Payload: payload}); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE announcements SET recipient_count = $2, fanned_out_at = now() WHERE id = $1::uuid`, id, len(list))
		return err
	})
}

// AnnouncementDedupeKey adalah dedupe_key email pengumuman satu penerima.
func AnnouncementDedupeKey(announcementID, userID string) string {
	return announcementID + ":announcement:" + userID
}

// announcementEmail: email pengumuman/promosi untuk satu penerima. Berbasis
// state: penerima yang mendaftar ulang, membatalkan, dihapus, atau menarik
// consent setelah fan-out tidak dikirimi.
func (s *Service) announcementEmail(ctx context.Context, annID uuid.UUID, m mq.Message) error {
	uid, err := uuid.Parse(m.PayloadString("user_id"))
	if err != nil {
		return mq.Permanent(fmt.Errorf("user_id tidak valid pada %s", m.Type))
	}
	regID := m.PayloadString("registration_id")
	key := AnnouncementDedupeKey(annID.String(), uid.String())
	var a annContent
	var eventID, orgID, email, name string
	var erased, verified bool
	err = s.Pool.QueryRow(ctx, `SELECT a.id::text, a.audience, a.subject, a.body, a.event_id::text, a.org_id::text,
			u.email::text, u.full_name, (u.erased_at IS NOT NULL), (u.email_verified_at IS NOT NULL)
		FROM announcements a CROSS JOIN users u WHERE a.id = $1::uuid AND u.id = $2::uuid`, annID.String(), uid.String()).Scan(
		&a.ID, &a.Audience, &a.Subject, &a.Body, &eventID, &orgID, &email, &name, &erased, &verified)
	if errors.Is(err, pgx.ErrNoRows) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	ev, err := loadAnnEvent(ctx, s.Pool, eventID, orgID)
	if errors.Is(err, errAnnEventNotFound) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	if ok, _ := eventAllows(ev, a.Audience, s.now()); erased || !ok {
		s.dropStale(ctx, key)
		return nil
	}
	e := mailer.Email{Template: annTemplate(a.Audience), To: email, DedupeKey: key, AnnouncementID: a.ID}
	if a.Audience == AudiencePromotion {
		var eligible bool
		if err := s.Pool.QueryRow(ctx, `SELECT `+fmt.Sprintf(promotionGrantSQL, "now()", "$2::uuid")+`
				AND NOT EXISTS (SELECT 1 FROM registrations r WHERE r.user_id = u.id AND r.event_id = $3::uuid
					AND r.status IN ('pending_payment', 'confirmed'))
			FROM users u WHERE u.id = $1::uuid`, uid.String(), orgID, eventID).Scan(&eligible); err != nil {
			return err
		}
		if !verified || !eligible {
			s.dropStale(ctx, key)
			return nil
		}
		if s.AuthKey == nil {
			// Tanpa tautan berhenti berlangganan, promosi tidak boleh dikirim.
			s.Log.Error("AUTH_CODE_KEY belum diisi: email promosi tanpa tautan berhenti berlangganan tidak dikirim")
			s.dropStale(ctx, key)
			return nil
		}
		token := UnsubscribeToken(s.AuthKey, uid)
		e.Data = s.announcementData(a, ev, name, "", token)
		e.Unsubscribe = s.Cfg.Abs(UnsubscribeAPIPath + token)
	} else {
		if _, perr := uuid.Parse(regID); perr != nil {
			return mq.Permanent(fmt.Errorf("registration_id tidak valid pada %s", m.Type))
		}
		var ok bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM registrations r WHERE r.id = $1::uuid AND r.user_id = $2::uuid
				AND r.event_id = $3::uuid AND r.status = 'confirmed'
				AND ($4 <> 'attended' OR EXISTS (SELECT 1 FROM attendances t WHERE t.registration_id = r.id)))`,
			regID, uid.String(), eventID, a.Audience).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			s.dropStale(ctx, key)
			return nil
		}
		e.Data = s.announcementData(a, ev, name, regID, "")
		e.RegistrationID = regID
	}
	snd := s.eventFooter(ctx, e.Data, eventID, ev.OrgName)
	_, err = s.send(ctx, snd.apply(e))
	return err
}
