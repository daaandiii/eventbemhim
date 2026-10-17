// Package notify adalah consumer antrean "notifications" (email transaksional
// dan massal) dan "notifications-auth" (email akun/OTP, dipisah agar tidak
// antre di belakang email massal): memetakan event outbox ke email (paket
// mailer). Consumer berbasis state: data dibaca ulang dari DB; dedupe lewat
// email_log.dedupe_key. Email yang terkena kuota ditunda lewat mq.Defer.
package notify

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events/contact"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Bindings antrean notifications: tiket, pembayaran, sertifikat, hapus data,
// refund (keputusan apa pun lewat refund.*), perubahan/pembatalan event, dan
// event internal notify (fan-out per pendaftaran, pengingat bayar, kirim ulang,
// pengingat event, pengumuman panitia).
var Bindings = []string{
	outbox.PassRegistered, outbox.CertificateIssued, outbox.CertificateReissued, outbox.PaymentExpired,
	outbox.UserErased,
	outbox.PaymentPending, outbox.PaymentReceived, outbox.PaymentReminderDue, "refund.*",
	outbox.EventCancelled, outbox.EventRescheduled, outbox.EventVenueChanged,
	outbox.NotifyEventChanged, outbox.NotifyEventCancelled, outbox.NotifyTicketResend,
	outbox.NotifyEventReminder, outbox.NotifyAnnouncement, outbox.NotifyAnnouncementEmail,
}

// NotificationLongRetries: percobaan tambahan tiap 1 jam untuk email saat SMTP
// terganggu lama (BL-74): 3 retry singkat (10 dtk, 1 mnt, 10 mnt) lalu 6 kali
// tiap jam sebelum DLQ. Antrean OTP tidak memakainya (kode berlaku 10 menit).
const NotificationLongRetries = 6

// AuthBindings antrean notifications-auth: semua event email auth (OTP
// verifikasi/reset, akun sudah ada, Google ditautkan).
var AuthBindings = []string{"auth.*"}

// Sender adalah bagian mailer yang dipakai (bisa dipalsukan di tes).
type Sender interface {
	Send(ctx context.Context, e mailer.Email) (mailer.Result, error)
}

// Service memetakan event ke email.
type Service struct {
	Pool    *pgxpool.Pool
	Mail    Sender
	Cfg     mailer.Config
	AuthKey []byte // AUTH_CODE_KEY; nil = OTP/erase email tidak bisa dibuka
	Log     *slog.Logger
	Now     func() time.Time
	// NoPaymentPending: MAIL_PAYMENT_PENDING=off, email instruksi bayar tidak
	// dikirim (mis. bila Tripay sudah mengirim instruksi ke customer_email).
	NoPaymentPending bool
}

// New membuat Service dari deps dan env (MAIL_*, SMTP_*, AUTH_CODE_KEY).
func New(d deps.Deps) *Service {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	cfg, err := mailer.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Error("konfigurasi email tidak valid; memakai MAIL_DELIVERY=log", slog.String("error", err.Error()))
		cfg.Delivery = mailer.DeliveryLog
	}
	if cfg.BaseURL.String() == "" {
		cfg.BaseURL = d.Cfg.PublicBaseURL
	}
	s := &Service{Cfg: cfg, Log: log, Now: time.Now}
	if d.DB != nil {
		s.Pool = d.DB.Pool
		s.Mail = mailer.New(cfg, d.DB.Pool, log)
		modeOnce.Do(func() { mailer.LogMode(log, cfg) })
	}
	if v := strings.TrimSpace(os.Getenv("AUTH_CODE_KEY")); v != "" {
		if k, err := authn.ParseKey("AUTH_CODE_KEY", v); err == nil {
			s.AuthKey = k
		} else {
			log.Error("AUTH_CODE_KEY tidak valid: email OTP tidak bisa dikirim")
		}
	}
	s.NoPaymentPending = !PaymentPendingFromEnv(os.Getenv, log)
	return s
}

// modeOnce: mode email efektif dicatat sekali per proses (dua consumer).
var modeOnce sync.Once

// Consumer mendeskripsikan consumer antrean notifications (prefetch 5, tier
// retry panjang NotificationLongRetries).
func Consumer(d deps.Deps) mq.Consumer {
	s := New(d)
	return mq.Consumer{Queue: mq.QueueNotifications, Bindings: Bindings, Prefetch: 5, Handle: s.Handle,
		LongRetries: NotificationLongRetries}
}

// AuthConsumer mendeskripsikan consumer antrean notifications-auth (prefetch
// 5). Handler sama: pesan auth.* lama yang masih ada di notifications tetap
// diproses di sana.
func AuthConsumer(d deps.Deps) mq.Consumer {
	s := New(d)
	return mq.Consumer{Queue: mq.QueueNotificationsAuth, Bindings: AuthBindings, Prefetch: 5, Handle: s.Handle}
}

// payloadKey mengembalikan kunci ID payload untuk jenis event ("" = event tanpa email).
func payloadKey(typ string) string {
	switch typ {
	case outbox.PassRegistered, outbox.NotifyTicketResend, outbox.NotifyEventReminder:
		return "ticket_id"
	case outbox.NotifyAnnouncement, outbox.NotifyAnnouncementEmail:
		return "announcement_id"
	case outbox.PaymentExpired, outbox.PaymentPending, outbox.PaymentReceived, outbox.PaymentReminderDue:
		return "payment_id"
	case outbox.CertificateIssued, outbox.CertificateReissued:
		return "certificate_id"
	case outbox.AuthVerificationReqd, outbox.AuthResetRequested:
		return "auth_code_id"
	case outbox.AuthAccountExists, outbox.AuthGoogleLinked, outbox.UserErased:
		return "user_id"
	case outbox.EventCancelled, outbox.EventRescheduled, outbox.EventVenueChanged:
		return "event_id"
	case outbox.NotifyEventChanged, outbox.NotifyEventCancelled:
		return "registration_id"
	}
	if strings.HasPrefix(typ, "refund.") {
		return "refund_id"
	}
	return ""
}

// Handle memproses satu event.
func (s *Service) Handle(ctx context.Context, m mq.Message) error {
	if s.Mail == nil || s.Pool == nil {
		return errors.New("notify: database belum tersedia")
	}
	key := payloadKey(m.Type)
	if key == "" {
		s.Log.Debug("event tanpa email dilewati", slog.String("type", m.Type))
		return nil
	}
	id, err := uuid.Parse(m.PayloadString(key))
	if err != nil {
		return mq.Permanent(fmt.Errorf("%s tidak valid pada %s", key, m.Type))
	}
	switch m.Type {
	case outbox.PassRegistered:
		return s.ticketReady(ctx, id)
	case outbox.NotifyTicketResend:
		return s.ticketResend(ctx, id, m.PayloadString("resend_id"))
	case outbox.PaymentExpired:
		return s.paymentExpired(ctx, id)
	case outbox.PaymentPending:
		return s.paymentPending(ctx, id)
	case outbox.PaymentReminderDue:
		return s.paymentReminder(ctx, id)
	case outbox.PaymentReceived:
		return s.paymentReceived(ctx, id)
	case outbox.CertificateIssued:
		return s.certificate(ctx, id, false)
	case outbox.CertificateReissued:
		return s.certificate(ctx, id, true)
	case outbox.AuthVerificationReqd:
		return s.otp(ctx, id, "verify")
	case outbox.AuthResetRequested:
		return s.otp(ctx, id, "reset")
	case outbox.AuthAccountExists:
		return s.accountExists(ctx, id, s.msgDay(m.ID))
	case outbox.AuthGoogleLinked:
		return s.googleLinked(ctx, id, s.msgDay(m.ID))
	case outbox.UserErased:
		return s.erased(ctx, id, m.PayloadString("email_enc"))
	case outbox.EventRescheduled, outbox.EventVenueChanged:
		return s.fanOutEventChanged(ctx, id, m)
	case outbox.EventCancelled:
		return s.fanOutEventCancelled(ctx, id)
	case outbox.NotifyEventChanged:
		return s.eventChanged(ctx, id, m)
	case outbox.NotifyEventCancelled:
		return s.eventCancelled(ctx, id)
	case outbox.NotifyEventReminder:
		return s.eventReminder(ctx, id, m.PayloadString("kind"))
	case outbox.NotifyAnnouncement:
		return s.fanOutAnnouncement(ctx, id)
	case outbox.NotifyAnnouncementEmail:
		return s.announcementEmail(ctx, id, m)
	case outbox.RefundCreated:
		return s.refundCreated(ctx, id)
	}
	// refund.* selain created (refund.completed, keputusan lain): status dibaca ulang dari DB.
	return s.refundDecided(ctx, id)
}

// now mengembalikan waktu sekarang (Service.Now bila diisi tes).
func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// jam/tanggalJam tanpa akhiran " WIB" (templat menuliskan WIB sendiri).
func jam(t time.Time) string        { return strings.TrimSuffix(idfmt.Jam(t), " WIB") }
func tanggalJam(t time.Time) string { return strings.TrimSuffix(idfmt.TanggalJam(t), " WIB") }

// hariWIB: kunci dedupe harian (tanggal WIB) untuk account_exists/google_linked.
func hariWIB(t time.Time) string { return t.In(idfmt.WIB).Format("20060102") }

// msgDay: tanggal WIB pembuatan pesan (waktu UUIDv7 id outbox), bukan waktu
// pemrosesan. Pesan yang ditunda kuota melewati tengah malam WIB kembali dengan
// kunci dedupe yang sama, sehingga baris deferred-nya ikut diselesaikan alih-alih
// tertinggal dan baris baru terkirim. Id tanpa waktu UUIDv7: waktu sekarang.
func (s *Service) msgDay(msgID string) string {
	if at, ok := uuidTime(msgID); ok {
		return hariWIB(at)
	}
	return hariWIB(s.now())
}

// send mengirim lewat mailer. Kuota habis atau email yang sama sedang dikirim
// (mailer.DeferredError) dipetakan ke mq.Defer: pesan ditunda di antrean tunda
// tanpa memakan jatah percobaan. Penolakan SMTP 5xx non-penerima
// (mailer.PermanentError) dipetakan ke mq.Permanent: langsung ke DLQ tanpa retry.
func (s *Service) send(ctx context.Context, e mailer.Email) (mailer.Result, error) {
	res, err := s.Mail.Send(ctx, e)
	var de *mailer.DeferredError
	if errors.As(err, &de) {
		return res, mq.Defer(err, de.Wait)
	}
	var pe *mailer.PermanentError
	if errors.As(err, &pe) {
		return res, mq.Permanent(err)
	}
	return res, err
}

// dropStale menutup baris email_log yang sempat ditunda bila datanya sudah
// tidak berlaku saat pesan kembali (OTP kedaluwarsa, tiket batal). Galat
// hanya dicatat: email memang tidak dikirim.
func (s *Service) dropStale(ctx context.Context, dedupeKey string) {
	d, ok := s.Mail.(interface {
		DropDeferred(ctx context.Context, dedupeKey string) error
	})
	if !ok {
		return
	}
	if err := d.DropDeferred(ctx, dedupeKey); err != nil {
		s.Log.Warn("gagal menutup email tertunda", slog.String("error", err.Error()))
	}
}

// sender adalah identitas pengirim email event (BL-74): Reply-To ke email
// kontak panitia dan nama pengirim per org ("BEM X via Eventbemhim"). Hanya di
// mode pembayaran produksi, selaras kaki email; di sandbox kosong.
type sender struct{ replyTo, fromName string }

// apply memasang identitas pengirim ke email.
func (snd sender) apply(e mailer.Email) mailer.Email {
	e.ReplyTo, e.FromName = snd.replyTo, snd.fromName
	return e
}

// FromNameFor membentuk nama pengirim per org: "<org> via <aplikasi>"; kosong
// bila org kosong atau sama dengan nama aplikasi (nama bawaan dipakai).
func FromNameFor(org, app string) string {
	org, app = strings.TrimSpace(org), strings.TrimSpace(app)
	if org == "" || strings.EqualFold(org, app) {
		return ""
	}
	if app == "" {
		return org
	}
	return org + " via " + app
}

// eventFooter mengisi kaki email event (BL-05): penyelenggara = nama org, dan
// di mode produksi kontak panitia event (cadangan org, BL-29). Tanpa kontak,
// mailer memakai PDP_CONTACT_EMAIL. Mengembalikan identitas pengirim (Reply-To
// ke email kontak panitia, nama pengirim per org) untuk mode produksi.
func (s *Service) eventFooter(ctx context.Context, data map[string]any, eventID, orgName string) sender {
	data["Penyelenggara"] = orgName
	if s.Cfg.PaymentMode != platform.PaymentModeProduction {
		return sender{}
	}
	snd := sender{fromName: FromNameFor(orgName, s.Cfg.AppName)}
	c, err := contact.Load(ctx, s.Pool, eventID)
	if err != nil {
		// Mis. kolom kontak (migrasi 00110) belum ada: tetap kirim dengan kontak bawaan.
		s.Log.Debug("kontak panitia tidak terbaca", slog.String("error", err.Error()))
		return snd
	}
	switch {
	case c == nil:
	case c.Email != nil && *c.Email != "":
		data["KontakPanitia"] = *c.Email
		snd.replyTo = mailer.CleanAddress(*c.Email)
	case c.WhatsApp != nil && *c.WhatsApp != "":
		data["KontakPanitia"] = "WhatsApp " + *c.WhatsApp
	}
	return snd
}

func (s *Service) ticketReady(ctx context.Context, ticketID uuid.UUID) error {
	return s.ticketEmail(ctx, ticketID, ticketID.String()+":ticket_ready", false)
}

// ticketResend mengirim ulang email tiket atas permintaan panitia (BL-41): templat
// yang sama dengan penanda "kiriman ulang", dedupe per permintaan (resend_id).
func (s *Service) ticketResend(ctx context.Context, ticketID uuid.UUID, resendID string) error {
	rid, err := uuid.Parse(resendID)
	if err != nil {
		return mq.Permanent(fmt.Errorf("resend_id tidak valid pada %s", outbox.NotifyTicketResend))
	}
	return s.ticketEmail(ctx, ticketID, ResendDedupeKey(ticketID.String(), rid.String()), true)
}

// ResendDedupeKey adalah dedupe_key email tiket kiriman ulang.
func ResendDedupeKey(ticketID, resendID string) string {
	return ticketID + ":ticket_ready:resend:" + resendID
}

func (s *Service) ticketEmail(ctx context.Context, ticketID uuid.UUID, key string, resend bool) error {
	var email, name, title, venue, short, status, regID, eventID, orgName string
	var erased bool
	var code *string
	var starts, ends time.Time
	var version int
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), e.title, e.venue,
			t.short_code, t.status, t.registration_id::text, t.code, e.starts_at, e.ends_at, e.version, e.id::text, o.name
		FROM tickets t JOIN users u ON u.id = t.user_id JOIN events e ON e.id = t.event_id
		JOIN organizations o ON o.id = e.org_id
		WHERE t.id = $1::uuid`, ticketID.String()).Scan(&email, &name, &erased, &title, &venue, &short, &status, &regID, &code, &starts,
		&ends, &version, &eventID, &orgName)
	if errors.Is(err, pgx.ErrNoRows) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	if erased || status == "void" || code == nil {
		s.dropStale(ctx, key)
		return nil
	}
	cal := s.calendar(calendarInfo{EventID: eventID, Title: title, Venue: venue, Starts: starts, Ends: ends, Version: version,
		RegID: regID})
	if venue == "" {
		venue = "Akan diumumkan panitia"
	}
	data := map[string]any{"Name": name, "Event": title, "Tanggal": idfmt.Tanggal(starts), "JamMulai": jam(starts),
		"Lokasi": venue, "KodeTiket": short, "URLTiket": s.Cfg.Abs("/app/pendaftaran/" + regID), "Ulang": resend}
	snd := s.eventFooter(ctx, data, eventID, orgName)
	var inline []mailer.Inline
	if png, err := mailer.QRPNG(*code, 240); err == nil {
		inline = append(inline, mailer.Inline{Name: mailer.QRContentID, ContentType: "image/png", Data: png})
		data["HasQR"] = true
	}
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplTicketReady, To: email,
		DedupeKey: key, Data: data, Inline: inline, Attach: []mailer.Attachment{cal}, RegistrationID: regID}))
	return err
}

func (s *Service) paymentExpired(ctx context.Context, paymentID uuid.UUID) error {
	var email, name, title, eventID, regStatus, payStatus, orgName, regID string
	var erased bool
	var expires *time.Time
	key := paymentID.String() + ":payment_expired"
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), e.title, e.id::text,
			p.expires_at, r.status, upper(p.status), o.name, r.id::text
		FROM payments p JOIN registrations r ON r.id = p.registration_id
		JOIN users u ON u.id = r.user_id JOIN events e ON e.id = p.event_id
		JOIN organizations o ON o.id = e.org_id
		WHERE p.id = $1::uuid`, paymentID.String()).Scan(&email, &name, &erased, &title, &eventID, &expires, &regStatus, &payStatus,
		&orgName, &regID)
	if errors.Is(err, pgx.ErrNoRows) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	// Consumer berbasis state: email hanya bila attempt ini masih EXPIRED dan
	// pendaftaran masih kedaluwarsa (bukan PAID terlambat, refund, batal, atau dihapus).
	if !ShouldSendPaymentExpired(erased, regStatus, payStatus) {
		s.dropStale(ctx, key)
		return nil
	}
	at := s.Now()
	if expires != nil {
		at = *expires
	}
	data := map[string]any{"Name": name, "Event": title, "TanggalJam": tanggalJam(at), "URLEvent": s.Cfg.Abs("/events/" + eventID)}
	snd := s.eventFooter(ctx, data, eventID, orgName)
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplPaymentExpired, To: email, DedupeKey: key, Data: data,
		RegistrationID: regID}))
	return err
}

// ShouldSendPaymentExpired: email "pembayaran kedaluwarsa" hanya untuk attempt
// berstatus EXPIRED pada pendaftaran yang masih expired dan pemilik belum dihapus.
func ShouldSendPaymentExpired(erased bool, regStatus, payStatus string) bool {
	return !erased && regStatus == "expired" && strings.EqualFold(payStatus, "EXPIRED")
}

// ReasonLabel menerjemahkan reason_code terbit ulang ke frasa Indonesia.
func ReasonLabel(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "name_typo", "typo", "name_fix":
		return "perbaikan ejaan nama"
	case "name_change":
		return "perubahan nama"
	case "data_fix", "data":
		return "perbaikan data"
	case "template", "design":
		return "pembaruan desain sertifikat"
	}
	return "pembaruan data sertifikat"
}

func (s *Service) certificate(ctx context.Context, certID uuid.UUID, reissued bool) error {
	var email, name, title, serial, verify, regID, reason, eventID, orgName string
	var recipient *string
	var erased, revoked bool
	var version int
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), c.recipient_name, e.title,
			c.serial, c.verify_code, c.registration_id::text, c.current_version, (c.revoked_at IS NOT NULL),
			coalesce(f.reason_code, ''), e.id::text, o.name
		FROM certificates c JOIN users u ON u.id = c.user_id JOIN events e ON e.id = c.event_id
		JOIN organizations o ON o.id = c.org_id
		LEFT JOIN certificate_files f ON f.certificate_id = c.id AND f.version = c.current_version
		WHERE c.id = $1::uuid`, certID.String()).Scan(&email, &name, &erased, &recipient, &title, &serial, &verify,
		&regID, &version, &revoked, &reason, &eventID, &orgName)
	if errors.Is(err, pgx.ErrNoRows) {
		// Kunci terbit ulang memuat versi yang tidak diketahui lagi; baris
		// deferred-nya ditutup ExpireDeferred setelah batas penundaan.
		if !reissued {
			s.dropStale(ctx, certID.String()+":certificate_issued")
		}
		return nil
	}
	if err != nil {
		return err
	}
	key := certID.String() + ":certificate_issued"
	if reissued {
		key = fmt.Sprintf("%s:certificate_reissued:v%d", certID, version)
	}
	if erased || revoked {
		s.dropStale(ctx, key)
		return nil
	}
	if recipient != nil && *recipient != "" {
		name = *recipient
	}
	data := map[string]any{"Name": name, "Event": title, "Serial": serial,
		"URLSertifikat": s.Cfg.Abs("/app/pendaftaran/" + regID), "URLVerifikasi": s.Cfg.Abs("/verify/" + verify)}
	snd := s.eventFooter(ctx, data, eventID, orgName)
	e := mailer.Email{Template: mailer.TplCertificateIssued, To: email, DedupeKey: key, Data: data, RegistrationID: regID}
	if reissued {
		data["Alasan"] = ReasonLabel(reason)
		e.Template = mailer.TplCertificateReissued
	}
	_, err = s.send(ctx, snd.apply(e))
	return err
}

func (s *Service) otp(ctx context.Context, codeID uuid.UUID, purpose string) error {
	var userID, gotPurpose, email, name string
	var enc []byte
	var expires time.Time
	var used, erased bool
	key := codeID.String() + ":" + purpose
	err := s.Pool.QueryRow(ctx, `SELECT a.user_id::text, a.purpose, a.code_enc, a.expires_at, (a.used_at IS NOT NULL),
			u.email::text, u.full_name, (u.erased_at IS NOT NULL)
		FROM auth_codes a JOIN users u ON u.id = a.user_id WHERE a.id = $1::uuid`, codeID.String()).Scan(
		&userID, &gotPurpose, &enc, &expires, &used, &email, &name, &erased)
	if errors.Is(err, pgx.ErrNoRows) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	if len(enc) == 0 || used || erased || gotPurpose != purpose || !expires.After(s.Now()) {
		// Termasuk OTP yang sempat ditunda kuota lalu kedaluwarsa atau diganti kode baru.
		s.dropStale(ctx, key)
		return nil
	}
	if s.AuthKey == nil {
		return mq.Permanent(errors.New("AUTH_CODE_KEY belum diisi"))
	}
	code, err := authn.OpenCode(s.AuthKey, codeID, enc)
	if err != nil {
		return mq.Permanent(errors.New("code_enc tidak bisa dibuka"))
	}
	tpl := mailer.TplVerify
	if purpose == "reset" {
		tpl = mailer.TplReset
	}
	res, err := s.send(ctx, mailer.Email{Template: tpl, To: email, DedupeKey: key,
		Data: map[string]any{"Name": name, "Email": email, "Code": code, "Jam": jam(expires)}})
	if err != nil {
		// Termasuk penundaan kuota: code_enc dipertahankan untuk percobaan berikutnya.
		return err
	}
	// Kode terenkripsi hanya disimpan sampai email diproses.
	_, err = s.Pool.Exec(ctx, `UPDATE auth_codes SET code_enc = NULL,
		sent_at = CASE WHEN $2 THEN coalesce(sent_at, now()) ELSE sent_at END WHERE id = $1::uuid`,
		codeID.String(), res.Status == mailer.StatusSent)
	return err
}

// accountExists: dedupe per penerima per hari (WIB), ditambah throttle kelas
// account_exists 1 per 24 jam di mailer, sehingga register berulang dengan
// email korban tidak membanjiri kotak masuknya (BL-28).
func (s *Service) accountExists(ctx context.Context, userID uuid.UUID, day string) error {
	var email string
	var erased bool
	key := "account_exists:" + userID.String() + ":" + day
	err := s.Pool.QueryRow(ctx, `SELECT email::text, (erased_at IS NOT NULL) FROM users WHERE id = $1::uuid`,
		userID.String()).Scan(&email, &erased)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && erased) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.send(ctx, mailer.Email{Template: mailer.TplAccountExists, To: email,
		DedupeKey: key,
		Data:      map[string]any{"Email": email, "URLLogin": s.Cfg.Abs("/login"), "URLForgot": s.Cfg.Abs("/lupa-password")}})
	return err
}

// googleLinked: dedupe per penerima per hari (WIB) seperti accountExists.
func (s *Service) googleLinked(ctx context.Context, userID uuid.UUID, day string) error {
	var email, name string
	var googleEmail *string
	var linkedAt *time.Time
	var erased bool
	key := "google_linked:" + userID.String() + ":" + day
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), i.email::text, i.created_at
		FROM users u LEFT JOIN identities i ON i.user_id = u.id AND i.provider = 'google'
		WHERE u.id = $1::uuid`, userID.String()).Scan(&email, &name, &erased, &googleEmail, &linkedAt)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (erased || linkedAt == nil)) {
		s.dropStale(ctx, key)
		return nil
	}
	if err != nil {
		return err
	}
	ge := email
	if googleEmail != nil && *googleEmail != "" {
		ge = *googleEmail
	}
	_, err = s.send(ctx, mailer.Email{Template: mailer.TplGoogleLinked, To: email,
		DedupeKey: key,
		Data:      map[string]any{"Name": name, "GoogleEmail": ge, "TanggalJam": tanggalJam(*linkedAt), "URLForgot": s.Cfg.Abs("/lupa-password")}})
	return err
}

func (s *Service) erased(ctx context.Context, userID uuid.UUID, emailEnc string) error {
	// Hapus data (PDP): catatan email tidak lagi dikaitkan ke pendaftaran milik
	// akun yang dihapus (alamat di email_log sudah dimasking + hash, retensi 90 hari).
	if _, err := s.Pool.Exec(ctx, `UPDATE email_log SET registration_id = NULL
		WHERE registration_id IN (SELECT id FROM registrations WHERE user_id = $1::uuid)`, userID.String()); err != nil {
		return err
	}
	if emailEnc == "" {
		s.Log.Warn("user.erased tanpa email_enc: email konfirmasi tidak dikirim", slog.String("user_id", userID.String()))
		return nil
	}
	if s.AuthKey == nil {
		return mq.Permanent(errors.New("AUTH_CODE_KEY belum diisi"))
	}
	email, err := OpenErasedEmail(s.AuthKey, userID, emailEnc)
	if err != nil {
		return mq.Permanent(errors.New("email_enc tidak bisa dibuka"))
	}
	at := s.Now()
	var erasedAt *time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT erased_at FROM users WHERE id = $1::uuid`, userID.String()).Scan(&erasedAt); err == nil && erasedAt != nil {
		at = *erasedAt
	}
	_, err = s.send(ctx, mailer.Email{Template: mailer.TplErased, To: email, DedupeKey: userID.String() + ":erased",
		Data: map[string]any{"TanggalJam": tanggalJam(at)}})
	return err
}

const erasedEmailLabel = "eventbemhim/erased-email"

// erasedEmailLabelLegacy dipakai api (internal/registration) sebelum perbaikan
// integrasi G3. Pesan user.erased lama, mis. yang sudah masuk DLQ karena label
// tidak cocok, tetap bisa dibuka setelah di-requeue.
const erasedEmailLabelLegacy = "eventbemhim/user-erased-email"

// SealErasedEmail mengenkripsi alamat email untuk payload user.erased
// (email_enc): AES-256-GCM dengan kunci turunan AUTH_CODE_KEY, AAD = user_id,
// base64url tanpa padding. Dipakai produsen event (alur hapus akun).
func SealErasedEmail(authCodeKey []byte, userID uuid.UUID, email string) (string, error) {
	sealed, err := authn.Seal(authn.DeriveKey(authCodeKey, erasedEmailLabel), []byte(email), []byte(userID.String()))
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// OpenErasedEmail membalik SealErasedEmail.
func OpenErasedEmail(authCodeKey []byte, userID uuid.UUID, enc string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	aad := []byte(userID.String())
	pt, err := authn.Open(authn.DeriveKey(authCodeKey, erasedEmailLabel), raw, aad)
	if err != nil {
		legacy, lerr := authn.Open(authn.DeriveKey(authCodeKey, erasedEmailLabelLegacy), raw, aad)
		if lerr != nil {
			return "", err
		}
		pt = legacy
	}
	return string(pt), nil
}
