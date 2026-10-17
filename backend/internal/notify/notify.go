// Package notify adalah consumer antrean "notifications": memetakan event
// outbox ke email transaksional (paket mailer). Consumer berbasis state:
// data dibaca ulang dari DB; dedupe lewat email_log.dedupe_key.
package notify

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// Bindings antrean notifications (auth.* mencakup semua event email auth).
var Bindings = []string{
	outbox.PassRegistered, outbox.CertificateIssued, outbox.CertificateReissued, outbox.PaymentExpired,
	"auth.*", outbox.UserErased,
}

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
	}
	if v := strings.TrimSpace(os.Getenv("AUTH_CODE_KEY")); v != "" {
		if k, err := authn.ParseKey("AUTH_CODE_KEY", v); err == nil {
			s.AuthKey = k
		} else {
			log.Error("AUTH_CODE_KEY tidak valid: email OTP tidak bisa dikirim")
		}
	}
	return s
}

// Consumer mendeskripsikan consumer antrean notifications (prefetch 5).
func Consumer(d deps.Deps) mq.Consumer {
	s := New(d)
	return mq.Consumer{Queue: mq.QueueNotifications, Bindings: Bindings, Prefetch: 5, Handle: s.Handle}
}

// Handle memproses satu event.
func (s *Service) Handle(ctx context.Context, m mq.Message) error {
	if s.Mail == nil || s.Pool == nil {
		return errors.New("notify: database belum tersedia")
	}
	idOf := func(key string) (uuid.UUID, error) {
		id, err := uuid.Parse(m.PayloadString(key))
		if err != nil {
			return id, mq.Permanent(fmt.Errorf("%s tidak valid pada %s", key, m.Type))
		}
		return id, nil
	}
	var key string
	switch m.Type {
	case outbox.PassRegistered:
		key = "ticket_id"
	case outbox.PaymentExpired:
		key = "payment_id"
	case outbox.CertificateIssued, outbox.CertificateReissued:
		key = "certificate_id"
	case outbox.AuthVerificationReqd, outbox.AuthResetRequested:
		key = "auth_code_id"
	case outbox.AuthAccountExists, outbox.AuthGoogleLinked, outbox.UserErased:
		key = "user_id"
	default:
		s.Log.Debug("event tanpa email dilewati", slog.String("type", m.Type))
		return nil
	}
	id, err := idOf(key)
	if err != nil {
		return err
	}
	switch m.Type {
	case outbox.PassRegistered:
		return s.ticketReady(ctx, id)
	case outbox.PaymentExpired:
		return s.paymentExpired(ctx, id)
	case outbox.CertificateIssued:
		return s.certificate(ctx, id, false)
	case outbox.CertificateReissued:
		return s.certificate(ctx, id, true)
	case outbox.AuthVerificationReqd:
		return s.otp(ctx, id, "verify")
	case outbox.AuthResetRequested:
		return s.otp(ctx, id, "reset")
	case outbox.AuthAccountExists:
		return s.accountExists(ctx, id, m.ID)
	case outbox.AuthGoogleLinked:
		return s.googleLinked(ctx, id, m.ID)
	default: // user.erased
		return s.erased(ctx, id, m.PayloadString("email_enc"))
	}
}

// jam/tanggalJam tanpa akhiran " WIB" (templat menuliskan WIB sendiri).
func jam(t time.Time) string        { return strings.TrimSuffix(idfmt.Jam(t), " WIB") }
func tanggalJam(t time.Time) string { return strings.TrimSuffix(idfmt.TanggalJam(t), " WIB") }

func (s *Service) send(ctx context.Context, e mailer.Email) (mailer.Result, error) {
	return s.Mail.Send(ctx, e)
}

func (s *Service) ticketReady(ctx context.Context, ticketID uuid.UUID) error {
	var email, name, title, venue, short, status, regID string
	var erased bool
	var code *string
	var starts time.Time
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), e.title, e.venue,
			t.short_code, t.status, t.registration_id::text, t.code, e.starts_at
		FROM tickets t JOIN users u ON u.id = t.user_id JOIN events e ON e.id = t.event_id
		WHERE t.id = $1::uuid`, ticketID.String()).Scan(&email, &name, &erased, &title, &venue, &short, &status, &regID, &code, &starts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if erased || status == "void" || code == nil {
		return nil
	}
	if venue == "" {
		venue = "Akan diumumkan panitia"
	}
	data := map[string]any{"Name": name, "Event": title, "Tanggal": idfmt.Tanggal(starts), "JamMulai": jam(starts),
		"Lokasi": venue, "KodeTiket": short, "URLTiket": s.Cfg.Abs("/app/pendaftaran/" + regID)}
	var inline []mailer.Inline
	if png, err := mailer.QRPNG(*code, 240); err == nil {
		inline = append(inline, mailer.Inline{Name: mailer.QRContentID, ContentType: "image/png", Data: png})
		data["HasQR"] = true
	}
	_, err = s.send(ctx, mailer.Email{Template: mailer.TplTicketReady, To: email,
		DedupeKey: ticketID.String() + ":ticket_ready", Data: data, Inline: inline})
	return err
}

func (s *Service) paymentExpired(ctx context.Context, paymentID uuid.UUID) error {
	var email, name, title, eventID, regStatus, payStatus string
	var erased bool
	var expires *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), e.title, e.id::text,
			p.expires_at, r.status, upper(p.status)
		FROM payments p JOIN registrations r ON r.id = p.registration_id
		JOIN users u ON u.id = r.user_id JOIN events e ON e.id = p.event_id
		WHERE p.id = $1::uuid`, paymentID.String()).Scan(&email, &name, &erased, &title, &eventID, &expires, &regStatus, &payStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Consumer berbasis state: email hanya bila attempt ini masih EXPIRED dan
	// pendaftaran masih kedaluwarsa (bukan PAID terlambat, refund, batal, atau dihapus).
	if !ShouldSendPaymentExpired(erased, regStatus, payStatus) {
		return nil
	}
	at := s.Now()
	if expires != nil {
		at = *expires
	}
	_, err = s.send(ctx, mailer.Email{Template: mailer.TplPaymentExpired, To: email,
		DedupeKey: paymentID.String() + ":payment_expired",
		Data:      map[string]any{"Name": name, "Event": title, "TanggalJam": tanggalJam(at), "URLEvent": s.Cfg.Abs("/events/" + eventID)}})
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
	var email, name, title, serial, verify, regID, reason string
	var recipient *string
	var erased, revoked bool
	var version int
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), c.recipient_name, e.title,
			c.serial, c.verify_code, c.registration_id::text, c.current_version, (c.revoked_at IS NOT NULL),
			coalesce(f.reason_code, '')
		FROM certificates c JOIN users u ON u.id = c.user_id JOIN events e ON e.id = c.event_id
		LEFT JOIN certificate_files f ON f.certificate_id = c.id AND f.version = c.current_version
		WHERE c.id = $1::uuid`, certID.String()).Scan(&email, &name, &erased, &recipient, &title, &serial, &verify,
		&regID, &version, &revoked, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if erased || revoked {
		return nil
	}
	if recipient != nil && *recipient != "" {
		name = *recipient
	}
	data := map[string]any{"Name": name, "Event": title, "Serial": serial,
		"URLSertifikat": s.Cfg.Abs("/app/pendaftaran/" + regID), "URLVerifikasi": s.Cfg.Abs("/verify/" + verify)}
	e := mailer.Email{Template: mailer.TplCertificateIssued, To: email, DedupeKey: certID.String() + ":certificate_issued", Data: data}
	if reissued {
		data["Alasan"] = ReasonLabel(reason)
		e.Template = mailer.TplCertificateReissued
		e.DedupeKey = fmt.Sprintf("%s:certificate_reissued:v%d", certID, version)
	}
	_, err = s.send(ctx, e)
	return err
}

func (s *Service) otp(ctx context.Context, codeID uuid.UUID, purpose string) error {
	var userID, gotPurpose, email, name string
	var enc []byte
	var expires time.Time
	var used, erased bool
	err := s.Pool.QueryRow(ctx, `SELECT a.user_id::text, a.purpose, a.code_enc, a.expires_at, (a.used_at IS NOT NULL),
			u.email::text, u.full_name, (u.erased_at IS NOT NULL)
		FROM auth_codes a JOIN users u ON u.id = a.user_id WHERE a.id = $1::uuid`, codeID.String()).Scan(
		&userID, &gotPurpose, &enc, &expires, &used, &email, &name, &erased)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(enc) == 0 || used || erased || gotPurpose != purpose || !expires.After(s.Now()) {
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
	res, err := s.send(ctx, mailer.Email{Template: tpl, To: email, DedupeKey: codeID.String() + ":" + purpose,
		Data: map[string]any{"Name": name, "Email": email, "Code": code, "Jam": jam(expires)}})
	if err != nil {
		return err
	}
	// Kode terenkripsi hanya disimpan sampai email diproses.
	_, err = s.Pool.Exec(ctx, `UPDATE auth_codes SET code_enc = NULL,
		sent_at = CASE WHEN $2 THEN coalesce(sent_at, now()) ELSE sent_at END WHERE id = $1::uuid`,
		codeID.String(), res.Status == "sent")
	return err
}

func (s *Service) accountExists(ctx context.Context, userID uuid.UUID, msgID string) error {
	var email string
	var erased bool
	err := s.Pool.QueryRow(ctx, `SELECT email::text, (erased_at IS NOT NULL) FROM users WHERE id = $1::uuid`,
		userID.String()).Scan(&email, &erased)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && erased) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.send(ctx, mailer.Email{Template: mailer.TplAccountExists, To: email, DedupeKey: msgID + ":account_exists",
		Data: map[string]any{"Email": email, "URLLogin": s.Cfg.Abs("/login"), "URLForgot": s.Cfg.Abs("/lupa-password")}})
	return err
}

func (s *Service) googleLinked(ctx context.Context, userID uuid.UUID, msgID string) error {
	var email, name string
	var googleEmail *string
	var linkedAt *time.Time
	var erased bool
	err := s.Pool.QueryRow(ctx, `SELECT u.email::text, u.full_name, (u.erased_at IS NOT NULL), i.email::text, i.created_at
		FROM users u LEFT JOIN identities i ON i.user_id = u.id AND i.provider = 'google'
		WHERE u.id = $1::uuid`, userID.String()).Scan(&email, &name, &erased, &googleEmail, &linkedAt)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (erased || linkedAt == nil)) {
		return nil
	}
	if err != nil {
		return err
	}
	ge := email
	if googleEmail != nil && *googleEmail != "" {
		ge = *googleEmail
	}
	_, err = s.send(ctx, mailer.Email{Template: mailer.TplGoogleLinked, To: email, DedupeKey: msgID + ":google_linked",
		Data: map[string]any{"Name": name, "GoogleEmail": ge, "TanggalJam": tanggalJam(*linkedAt), "URLForgot": s.Cfg.Abs("/lupa-password")}})
	return err
}

func (s *Service) erased(ctx context.Context, userID uuid.UUID, emailEnc string) error {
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
