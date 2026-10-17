// Package mailer mengirim email transaksional berbahasa Indonesia
// (docs/design/MICROCOPY.md §20) dengan mode MAIL_DELIVERY=log|sink|smtp.
// Setiap email dicatat di email_log (tanpa isi maupun token): dedupe_key,
// penerima dimasking + hash, status queued|sending|sent|failed|suppressed|deferred.
//
// Aturan suppress (permanen): domain cadangan RFC 2606/6761; mode log tidak
// mengirim; mode smtp hanya ke MAIL_SMTP_RECIPIENT_ALLOWLIST ("*" = semua
// penerima, kosong = tidak ada); throttle per penerima per kelas templat;
// alamat penerima ditolak server SMTP (5xx 5.1.x, alasan rejected).
//
// Aturan tunda (deferred, bukan dibuang): kuota global MAIL_GLOBAL_PER_HOUR
// (sebagian dicadangkan untuk OTP) dan batas total MAIL_SMTP_MAX_SENDS
// (0 = tanpa batas). Send mengembalikan *DeferredError; consumer menunda pesan
// lewat antrean tunda lalu mencoba lagi.
//
// Status sending (BL-74): slot dipesan dengan status sending, baru sent setelah
// server SMTP menerima pesan. Baris sending yang macet (worker berhenti di
// tengah kirim) dikirim ulang setelah SendingStaleAfter: email ganda lebih baik
// daripada hilang. Penolakan SMTP 5xx tidak diulang (lihat sendclass.go).
package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	gomail "github.com/wneessen/go-mail"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Mode pengiriman.
const (
	DeliveryLog  = "log"
	DeliverySink = "sink"
	DeliverySMTP = "smtp"
)

// Alasan suppress/tunda (kolom email_log.suppress_reason). global_quota dan
// max_sends berarti ditunda (status deferred), sisanya suppressed permanen.
const (
	ReasonReservedDomain = "reserved_domain"
	ReasonInvalidAddress = "invalid_address"
	ReasonDeliveryLog    = "delivery_log"
	ReasonNotAllowlisted = "not_allowlisted"
	ReasonThrottled      = "throttled"
	ReasonGlobalQuota    = "global_quota"
	ReasonMaxSends       = "max_sends"
	ReasonNotConfigured  = "not_configured"
	// ReasonStale: email sempat ditunda lalu tidak relevan lagi sebelum
	// terkirim (OTP kedaluwarsa, tiket batal); ditandai lewat DropDeferred.
	ReasonStale = "stale"
	// ReasonRejected: server SMTP menolak alamat penerima secara permanen
	// (5xx dengan kode 5.1.x/5.2.1); status suppressed, tidak diulang.
	ReasonRejected = "rejected"
	// ReasonSMTPPermanent: penolakan SMTP 5xx lain (status failed); pesan ke
	// DLQ tanpa retry dan dikirim ulang operator setelah penyebabnya dibereskan.
	ReasonSMTPPermanent = "smtp_permanent"
	// ReasonInterrupted: baris sending macet ditutup RecoverSending (status failed).
	ReasonInterrupted = "interrupted"
	// ReasonDeferExpired: baris deferred yang melewati batas penundaan ditutup
	// ExpireDeferred (status failed): pesannya sudah dipindah ke DLQ atau tidak
	// kembali lagi. Pesan yang dikirim ulang dari DLQ tetap diproses (failed bukan duplikat).
	ReasonDeferExpired = "defer_expired"
	// ReasonInFlight: alasan DeferredError saat email yang sama sedang dikirim
	// proses lain (status sending yang masih baru). Tidak disimpan di email_log.
	ReasonInFlight = "in_flight"
)

// Status email_log.
const (
	StatusQueued     = "queued"
	StatusSending    = "sending"
	StatusSent       = "sent"
	StatusFailed     = "failed"
	StatusSuppressed = "suppressed"
	StatusDeferred   = "deferred"
)

// Pemulihan status sending: baris sending lebih tua dari SendingStaleAfter
// dianggap macet (worker berhenti di tengah kirim) sehingga pesan yang kembali
// boleh dikirim ulang; RecoverSending menutup baris yang macet lebih dari
// SendingRecoverAfter (pesannya tidak kembali lagi) menjadi failed/interrupted.
const (
	SendingStaleAfter   = 3 * time.Minute
	SendingRecoverAfter = 15 * time.Minute
)

// Default kuota (bisa diubah lewat env; 0 = tanpa batas).
const (
	DefaultGlobalPerHour   = 200
	DefaultPerRecipient24h = 10
)

// Jeda tunda: max_sends menunggu operator (dicoba tiap jam); kuota global
// menunggu slot jendela 1 jam terlama kedaluwarsa (minimal 1 menit untuk
// email massal, maksimal 1 menit untuk OTP yang hanya berlaku 10 menit).
const (
	MaxSendsWait = time.Hour
	minQuotaWait = time.Minute
	otpQuotaWait = time.Minute
)

// slotLockKey: advisory xact lock agar kuota global dan MAIL_SMTP_MAX_SENDS
// atomik antar consumer ("EBHMAILQ", nilai lama dipertahankan).
const slotLockKey int64 = 0x4542484D41494C51

var (
	throttledTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "email_throttled_total", Help: "Email yang ditahan karena batas per penerima, per kelas templat.",
	}, []string{"class"})
	suppressedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "email_suppressed_total", Help: "Email yang tidak dikirim permanen (suppressed), per alasan.",
	}, []string{"reason"})
	deferredTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "email_deferred_total", Help: "Email yang ditunda karena kuota (global_quota, max_sends), per alasan.",
	}, []string{"reason"})
)

func init() {
	// Seri bernilai 0 sudah ada sejak start agar alert bisa memakai increase().
	for _, c := range Classes() {
		throttledTotal.WithLabelValues(c)
	}
	for _, r := range []string{ReasonReservedDomain, ReasonInvalidAddress, ReasonDeliveryLog, ReasonNotAllowlisted,
		ReasonThrottled, ReasonNotConfigured, ReasonStale, ReasonRejected} {
		suppressedTotal.WithLabelValues(r)
	}
	deferredTotal.WithLabelValues(ReasonGlobalQuota)
	deferredTotal.WithLabelValues(ReasonMaxSends)
}

// Collectors mengembalikan metrik paket mailer.
func Collectors() []prometheus.Collector {
	return []prometheus.Collector{throttledTotal, suppressedTotal, deferredTotal}
}

// Config adalah konfigurasi mailer dari env.
type Config struct {
	Delivery    string
	FromName    string
	FromAddress string
	SMTPHost    string
	SMTPPort    int // 0 = sesuai mode (465 SSL / 587 STARTTLS)
	SMTPMode    string
	SMTPUser    string
	SMTPPass    platform.Secret
	SinkAddr    string // host:port (mode sink, mis. mailpit:1025)
	Allowlist   []string
	AllowAll    bool // MAIL_SMTP_RECIPIENT_ALLOWLIST=*: mode terbuka eksplisit (semua penerima)
	MaxSends    int  // batas total kiriman smtp seumur email_log; 0 = tanpa batas
	AppName     string
	PDPContact  string
	Operator    string // PDP_CONTROLLER_NAME: penyelenggara pada kaki email mode produksi
	PaymentMode string // platform.PaymentMode(TRIPAY_BASE_URL): menentukan kaki email
	BaseURL     platform.BaseURL

	PerRecipient24h int // MAIL_PER_RECIPIENT_24H: batas 24 jam kelas verify dan reset (masing-masing); 0 = tanpa
	GlobalPerHour   int // MAIL_GLOBAL_PER_HOUR: kuota semua email per jam; 0 = tanpa
}

// ConfigFromEnv membaca MAIL_DELIVERY, MAIL_FROM_*, SMTP_*, MAIL_SINK_ADDR,
// MAIL_SMTP_RECIPIENT_ALLOWLIST, MAIL_SMTP_MAX_SENDS, MAIL_GLOBAL_PER_HOUR,
// MAIL_PER_RECIPIENT_24H, APP_NAME, PDP_CONTACT_EMAIL, PDP_CONTROLLER_NAME,
// TRIPAY_BASE_URL (mode kaki email), PUBLIC_BASE_URL. Galat hanya memuat nama
// variabel; pemanggil wajib gagal-tertutup (mis. MAIL_DELIVERY=log).
func ConfigFromEnv(get platform.Getenv) (Config, error) {
	env := func(k, def string) string {
		if v := strings.TrimSpace(get(k)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		Delivery:        strings.ToLower(env("MAIL_DELIVERY", DeliveryLog)),
		FromName:        env("MAIL_FROM_NAME", "Eventbemhim"),
		FromAddress:     env("MAIL_FROM_ADDRESS", ""),
		SMTPHost:        env("SMTP_HOST", ""),
		SMTPMode:        strings.ToLower(env("SMTP_MODE", "auto")),
		SMTPUser:        env("SMTP_USERNAME", ""),
		SMTPPass:        platform.Secret(get("SMTP_PASSWORD")),
		SinkAddr:        env("MAIL_SINK_ADDR", "mailpit:1025"),
		AppName:         env("APP_NAME", "Eventbemhim"),
		PDPContact:      env("PDP_CONTACT_EMAIL", ""),
		Operator:        env("PDP_CONTROLLER_NAME", ""),
		PaymentMode:     platform.PaymentMode(get("TRIPAY_BASE_URL")),
		PerRecipient24h: DefaultPerRecipient24h,
		GlobalPerHour:   DefaultGlobalPerHour,
	}
	var invalid []string
	nonNegative := func(k string, dst *int) {
		v := env(k, "")
		if v == "" {
			return
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			invalid = append(invalid, k)
			return
		}
		*dst = n
	}
	switch c.Delivery {
	case DeliveryLog, DeliverySink, DeliverySMTP:
	default:
		invalid = append(invalid, "MAIL_DELIVERY")
	}
	switch c.SMTPMode {
	case "auto", "ssl", "starttls":
	default:
		invalid = append(invalid, "SMTP_MODE")
	}
	if v := env("SMTP_PORT", ""); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p <= 0 || p > 65535 {
			invalid = append(invalid, "SMTP_PORT")
		}
		c.SMTPPort = p
	}
	nonNegative("MAIL_SMTP_MAX_SENDS", &c.MaxSends)
	nonNegative("MAIL_GLOBAL_PER_HOUR", &c.GlobalPerHour)
	nonNegative("MAIL_PER_RECIPIENT_24H", &c.PerRecipient24h)
	for _, part := range strings.Split(get("MAIL_SMTP_RECIPIENT_ALLOWLIST"), ",") {
		switch p := strings.ToLower(strings.TrimSpace(part)); p {
		case "":
		case "*":
			c.AllowAll = true
		default:
			c.Allowlist = append(c.Allowlist, p)
		}
	}
	if v := env("PUBLIC_BASE_URL", ""); v != "" {
		b, err := platform.ParseBaseURL(v)
		if err != nil {
			invalid = append(invalid, "PUBLIC_BASE_URL")
		}
		c.BaseURL = b
	}
	if len(invalid) > 0 {
		return c, errors.New("format tidak valid: " + strings.Join(invalid, ", "))
	}
	return c, nil
}

// Abs membuat URL absolut dari PUBLIC_BASE_URL.
func (c Config) Abs(p string) string { return c.BaseURL.Abs(p) }

// senderAddress adalah alamat From (MAIL_FROM_ADDRESS; cadangan mode sink/log).
func (c Config) senderAddress() string {
	if a := strings.TrimSpace(c.FromAddress); a != "" {
		return a
	}
	return "no-reply@eventbemhim.test"
}

// SenderDomain adalah domain MAIL_FROM_ADDRESS: dipakai untuk HELO/EHLO dan
// Message-ID (BL-74) agar keduanya bukan hostname kontainer.
func (c Config) SenderDomain() string {
	_, domain, ok := strings.Cut(c.senderAddress(), "@")
	domain = strings.ToLower(strings.Trim(strings.TrimSpace(domain), ".>"))
	if !ok || domain == "" || strings.ContainsAny(domain, " \t\r\n<>@") {
		return "localhost.localdomain"
	}
	return domain
}

// Allowed melaporkan apakah addr ada di allowlist (alamat persis, "@domain",
// atau "domain"); "*" berarti semua penerima. Allowlist kosong = tidak ada.
func (c Config) Allowed(addr string) bool {
	if c.AllowAll {
		return true
	}
	addr = strings.ToLower(addr)
	_, domain, _ := strings.Cut(addr, "@")
	for _, a := range c.Allowlist {
		switch {
		case a == addr:
			return true
		case strings.HasPrefix(a, "@") && a[1:] == domain:
			return true
		case !strings.Contains(a, "@") && a == domain:
			return true
		}
	}
	return false
}

// IsReservedDomain: domain cadangan RFC 2606/6761 (selalu suppressed).
func IsReservedDomain(addr string) bool {
	_, domain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(addr)), "@")
	if !ok {
		return false
	}
	domain = strings.TrimSuffix(domain, ".")
	for _, d := range []string{"example.com", "example.net", "example.org"} {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}
	for _, tld := range []string{"example", "test", "invalid", "localhost"} {
		if domain == tld || strings.HasSuffix(domain, "."+tld) {
			return true
		}
	}
	return false
}

// MaskEmail menyamarkan alamat: "budi@gmail.com" -> "b***@gmail.com".
func MaskEmail(addr string) string {
	local, domain, ok := strings.Cut(addr, "@")
	if !ok || local == "" {
		return "***"
	}
	r := []rune(local)
	return string(r[0]) + "***@" + domain
}

// HashEmail = hex(sha256(lowercase(addr))) untuk throttle tanpa menyimpan alamat.
func HashEmail(addr string) string {
	h := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(addr))))
	return hex.EncodeToString(h[:])
}

// Inline adalah lampiran inline (mis. QR) yang dirujuk lewat cid:Name.
type Inline struct {
	Name        string
	ContentType string
	Data        []byte
}

// Attachment adalah lampiran biasa (Content-Disposition: attachment), mis.
// berkas .ics jadwal event.
type Attachment struct {
	Name        string
	ContentType string
	Data        []byte
}

// Email adalah satu permintaan kirim.
type Email struct {
	Template  string
	To        string
	DedupeKey string         // kosong = tanpa dedupe
	Data      map[string]any // field templat (Name, Code, Event, ...)
	Inline    []Inline
	Attach    []Attachment
	// RegistrationID mengaitkan baris email_log ke pendaftaran (status email di
	// view 360, BL-41); kosong untuk email akun.
	RegistrationID string
	// AnnouncementID mengaitkan baris email_log ke pengumuman panitia
	// (statistik kiriman pengumuman, BL-59).
	AnnouncementID string
	// ReplyTo adalah alamat balasan (kontak panitia event, BL-74). Alamat tidak
	// valid diabaikan. Bila terisi, kaki email menyebut balasan diteruskan ke
	// panitia alih-alih "Jangan membalas email ini".
	ReplyTo string
	// FromName menimpa nama pengirim (mis. "BEM X via Eventbemhim"); alamat
	// pengirim tetap MAIL_FROM_ADDRESS.
	FromName string
	// Unsubscribe adalah URL berhenti berlangganan untuk header List-Unsubscribe
	// (email promosi, BL-59). https = one-click RFC 8058.
	Unsubscribe string
}

// Result adalah hasil Send.
type Result struct {
	Status    string // sent | suppressed | deferred | sending | failed
	Reason    string
	Duplicate bool // dedupe_key sudah sent/suppressed sebelumnya
}

// DeferredError: email belum boleh dikirim karena kuota (global_quota atau
// max_sends). Ini bukan kegagalan: baris email_log berstatus deferred dan
// pemanggil menunda pesan minimal Wait (consumer: mq.Defer) lalu mencoba
// lagi dengan dedupe_key yang sama. Reason in_flight: email yang sama sedang
// dikirim proses lain (baris sending masih baru), dicek lagi setelah Wait.
type DeferredError struct {
	Reason string
	Wait   time.Duration
}

func (e *DeferredError) Error() string {
	if e.Reason == ReasonInFlight {
		return "email yang sama sedang dikirim; dicek lagi nanti"
	}
	return "email ditunda karena kuota (" + e.Reason + ")"
}

// PermanentError menandai penolakan SMTP 5xx yang bukan khusus penerima
// (pengirim, kebijakan, kuota penyedia): tidak dicoba ulang otomatis.
// Consumer memindahkan pesannya ke DLQ (mq.Permanent) agar terlihat dan bisa
// dikirim ulang setelah penyebabnya dibereskan.
type PermanentError struct{ Err error }

func (e *PermanentError) Error() string { return "server SMTP menolak email: " + e.Err.Error() }
func (e *PermanentError) Unwrap() error { return e.Err }

// Transport mengirim pesan yang sudah dirakit.
type Transport interface {
	Send(ctx context.Context, m *gomail.Msg) error
}

// Mailer mengirim email dan mencatatnya di email_log.
type Mailer struct {
	Cfg       Config
	Pool      *pgxpool.Pool
	Log       *slog.Logger
	Transport Transport // nil = dibuat dari Cfg
}

// New membuat Mailer.
func New(cfg Config, pool *pgxpool.Pool, log *slog.Logger) *Mailer {
	if log == nil {
		log = slog.Default()
	}
	m := &Mailer{Cfg: cfg, Pool: pool, Log: log}
	switch cfg.Delivery {
	case DeliverySink:
		m.Transport = &sinkTransport{addr: cfg.SinkAddr, helo: cfg.SenderDomain()}
	case DeliverySMTP:
		m.Transport = &smtpTransport{cfg: cfg, log: log}
	}
	return m
}

// TemporaryError menandai kegagalan kirim yang layak dicoba ulang.
type TemporaryError struct{ Err error }

func (e *TemporaryError) Error() string { return "kirim email gagal: " + e.Err.Error() }
func (e *TemporaryError) Unwrap() error { return e.Err }

// RenderPreview merender templat dengan field bawaan Config seperti Send (tanpa
// mengirim), mis. pratinjau pengumuman panitia. BalasKePanitia diisi pemanggil.
func (c Config) RenderPreview(tpl string, data map[string]any) (Rendered, error) {
	all := c.baseData()
	for k, v := range data {
		all[k] = v
	}
	return Render(tpl, all)
}

// baseData adalah field templat bawaan dari Config (bisa ditimpa Email.Data,
// mis. Penyelenggara = nama organisasi event).
func (c Config) baseData() map[string]any {
	return map[string]any{
		"AppName":       c.AppName,
		"PDPContact":    c.PDPContact,
		"ModeProduksi":  c.PaymentMode == platform.PaymentModeProduction,
		"Penyelenggara": c.Operator,
		"KontakPanitia": c.PDPContact,
	}
}

// Send merender, menerapkan aturan suppress dan kuota, lalu mengirim email.
// Email yang terkena kuota tidak dibuang: Send mengembalikan Result deferred
// beserta *DeferredError. Alur status: queued -> sending (slot dipesan) ->
// sent setelah server SMTP menerima pesan. Galat transport: 4xx dan galat
// jaringan = failed + *TemporaryError (retry); alamat penerima ditolak 5xx =
// suppressed/rejected tanpa galat (tidak diulang); 5xx lain = failed/
// smtp_permanent + *PermanentError (DLQ).
func (m *Mailer) Send(ctx context.Context, e Email) (Result, error) {
	replyTo := CleanAddress(e.ReplyTo)
	data := m.Cfg.baseData()
	for k, v := range e.Data {
		data[k] = v
	}
	data["BalasKePanitia"] = replyTo != ""
	rendered, err := Render(e.Template, data)
	if err != nil {
		return Result{}, err
	}
	to := strings.TrimSpace(e.To)
	parsed, perr := mail.ParseAddress(to)
	if perr == nil {
		to = parsed.Address
	}
	row, err := m.reserve(ctx, e, to)
	if err != nil {
		return Result{}, err
	}
	log := m.Log.With(slog.String("template", e.Template), slog.String("to", MaskEmail(to)), slog.String("email_log_id", row.id))
	if !row.inserted {
		switch row.status {
		case StatusSent, StatusSuppressed:
			return Result{Status: row.status, Duplicate: true}, nil
		case StatusSending:
			if row.age < SendingStaleAfter {
				// Proses lain sedang mengirim email yang sama: cek lagi setelah baris dianggap macet.
				return Result{Status: StatusSending}, &DeferredError{Reason: ReasonInFlight, Wait: SendingStaleAfter - row.age}
			}
			log.Warn("email macet di status sending; dikirim ulang", slog.Duration("age", row.age))
		}
	}

	reason, err := m.precheck(ctx, e.Template, to, perr)
	if err != nil {
		return Result{}, err
	}
	if reason != "" {
		if reason == ReasonThrottled {
			throttledTotal.WithLabelValues(ClassOf(e.Template)).Inc()
		}
		suppressedTotal.WithLabelValues(reason).Inc()
		if _, err := m.Pool.Exec(ctx, `UPDATE email_log SET status = 'suppressed', suppress_reason = $2, error = NULL, sent_at = NULL
			WHERE id = $1::uuid`, row.id, reason); err != nil {
			return Result{}, err
		}
		log.Info("email tidak dikirim (suppressed)", slog.String("reason", reason))
		return Result{Status: StatusSuppressed, Reason: reason}, nil
	}
	reason, wait, err := m.reserveSlot(ctx, row.id, e.Template)
	if err != nil {
		return Result{}, err
	}
	switch reason {
	case "":
	case ReasonInFlight:
		return Result{Status: StatusSending}, &DeferredError{Reason: ReasonInFlight, Wait: wait}
	default:
		deferredTotal.WithLabelValues(reason).Inc()
		if _, err := m.Pool.Exec(ctx, `UPDATE email_log SET status = 'deferred', suppress_reason = $2, error = NULL, sent_at = NULL
			WHERE id = $1::uuid`, row.id, reason); err != nil {
			return Result{}, err
		}
		log.Info("email ditunda (kuota)", slog.String("reason", reason), slog.Duration("wait", wait))
		return Result{Status: StatusDeferred, Reason: reason}, &DeferredError{Reason: reason, Wait: wait}
	}

	msg, err := m.build(to, rendered, e, replyTo)
	if err == nil {
		err = m.Transport.Send(ctx, msg)
		if err != nil && msg.IsDelivered() {
			// Server sudah menerima pesan (DATA selesai); galat RSET/QUIT sesudahnya diabaikan
			// agar email tidak dikirim dua kali.
			log.Warn("galat setelah email diterima server diabaikan", slog.String("error", sanitize(err)))
			err = nil
		}
	}
	if err != nil {
		return m.fail(ctx, log, row.id, err)
	}
	// WithoutCancel: email sudah diterima server; status tetap dicatat walau worker sedang berhenti.
	if _, err := m.Pool.Exec(context.WithoutCancel(ctx), `UPDATE email_log SET status = 'sent', sent_at = now(), error = NULL,
		suppress_reason = NULL WHERE id = $1::uuid`, row.id); err != nil {
		return Result{}, err
	}
	log.Info("email terkirim", slog.String("delivery", m.Cfg.Delivery))
	return Result{Status: StatusSent}, nil
}

// fail mencatat kegagalan transport sesuai klasifikasi (sendclass.go).
func (m *Mailer) fail(ctx context.Context, log *slog.Logger, id string, err error) (Result, error) {
	errText := sanitize(err)
	kind, f := classifySend(err)
	status, reason := StatusFailed, ""
	switch kind {
	case failRejected:
		status, reason = StatusSuppressed, ReasonRejected
	case failPermanent:
		reason = ReasonSMTPPermanent
	}
	if _, uerr := m.Pool.Exec(context.WithoutCancel(ctx), `UPDATE email_log SET status = $2, suppress_reason = NULLIF($3, ''),
		error = $4, sent_at = NULL WHERE id = $1::uuid`, id, status, reason, errText); uerr != nil {
		log.Warn("gagal mencatat email_log", slog.String("error", uerr.Error()))
	}
	switch kind {
	case failRejected:
		suppressedTotal.WithLabelValues(ReasonRejected).Inc()
		log.Info("alamat penerima ditolak server SMTP; tidak diulang", slog.String("smtp", f.summary()))
		return Result{Status: StatusSuppressed, Reason: ReasonRejected}, nil
	case failPermanent:
		log.Warn("server SMTP menolak email (5xx); tanpa retry", slog.String("smtp", f.summary()), slog.String("error", errText))
		return Result{Status: StatusFailed, Reason: ReasonSMTPPermanent}, &PermanentError{Err: errors.New(errText)}
	}
	log.Warn("kirim email gagal", slog.String("error", errText))
	return Result{Status: StatusFailed}, &TemporaryError{Err: errors.New(errText)}
}

// reservation adalah baris email_log untuk satu permintaan kirim.
type reservation struct {
	id, status string
	inserted   bool
	age        time.Duration // umur pesanan slot (sent_at) baris yang sudah ada
}

// reserve menulis/menemukan baris email_log untuk dedupe_key. Kolom
// announcement_id hanya ditulis bila terisi (email lain tetap jalan walau
// migrasi 00103 belum diterapkan).
func (m *Mailer) reserve(ctx context.Context, e Email, to string) (reservation, error) {
	var dedupe, regID any
	if e.DedupeKey != "" {
		dedupe = e.DedupeKey
	}
	if r, perr := uuid.Parse(e.RegistrationID); perr == nil {
		regID = r.String()
	}
	args := []any{uuid.NewV7().String(), dedupe, e.Template, MaskEmail(to), HashEmail(to), regID}
	cols, vals := "", ""
	if a, perr := uuid.Parse(e.AnnouncementID); perr == nil {
		args = append(args, a.String())
		cols, vals = ", announcement_id", ", $7::uuid"
	}
	var r reservation
	var ageSecs float64
	err := m.Pool.QueryRow(ctx, `INSERT INTO email_log (id, dedupe_key, template, to_masked, to_hash, status, registration_id`+cols+`)
		VALUES ($1::uuid, $2, $3, $4, $5, 'queued', $6::uuid`+vals+`)
		ON CONFLICT (dedupe_key) DO UPDATE SET template = EXCLUDED.template,
			registration_id = coalesce(email_log.registration_id, EXCLUDED.registration_id)
		RETURNING id::text, status, (xmax = 0), coalesce(extract(epoch FROM (now() - sent_at)), 0)::float8`,
		args...).Scan(&r.id, &r.status, &r.inserted, &ageSecs)
	r.age = time.Duration(ageSecs * float64(time.Second))
	return r, err
}

// precheck menerapkan aturan suppress permanen (tanpa kunci): alamat,
// mode, allowlist, dan throttle per penerima per kelas.
func (m *Mailer) precheck(ctx context.Context, tpl, to string, parseErr error) (string, error) {
	switch {
	case parseErr != nil:
		return ReasonInvalidAddress, nil
	case IsReservedDomain(to):
		return ReasonReservedDomain, nil
	case m.Cfg.Delivery == DeliveryLog:
		return ReasonDeliveryLog, nil
	case m.Transport == nil:
		return ReasonNotConfigured, nil
	case m.Cfg.Delivery == DeliverySMTP && (m.Cfg.SMTPHost == "" || m.Cfg.FromAddress == ""):
		return ReasonNotConfigured, nil
	case m.Cfg.Delivery == DeliverySMTP && !m.Cfg.Allowed(to):
		return ReasonNotAllowlisted, nil
	}
	class := ClassOf(tpl)
	lim := m.Cfg.RecipientLimit(class)
	if class == "" || (lim.PerHour <= 0 && lim.Per24h <= 0) {
		return "", nil
	}
	// Dihitung dari sent_at: email yang sempat ditunda dihitung saat terkirim.
	var hour, day int
	if err := m.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE sent_at > now() - interval '1 hour'), count(*)
		FROM email_log WHERE to_hash = $1 AND status = 'sent' AND template = ANY($2)
		AND sent_at > now() - interval '24 hours'`, HashEmail(to), ClassTemplates(class)).Scan(&hour, &day); err != nil {
		return "", err
	}
	if (lim.PerHour > 0 && hour >= lim.PerHour) || (lim.Per24h > 0 && day >= lim.Per24h) {
		return ReasonThrottled, nil
	}
	return "", nil
}

// reserveSlot memesan satu slot kirim secara atomik (pg_advisory_xact_lock
// bersama semua consumer): MAIL_SMTP_MAX_SENDS (mode smtp, >0) lalu kuota
// global per jam sesuai prioritas templat; kiriman yang sedang berjalan
// (sending) ikut dihitung. Bila lolos, baris diklaim dengan status 'sending'
// (sent_at = waktu pesan slot) sebelum kirim; baris sending yang masih baru
// milik proses lain sehingga reason in_flight. Bila kuota penuh, reason
// global_quota/max_sends dan perkiraan jeda sampai slot tersedia.
func (m *Mailer) reserveSlot(ctx context.Context, id, tpl string) (reason string, wait time.Duration, err error) {
	quota := m.Cfg.QuotaFor(tpl)
	maxSends := 0
	if m.Cfg.Delivery == DeliverySMTP {
		maxSends = m.Cfg.MaxSends
	}
	err = pgx.BeginTxFunc(ctx, m.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		reason, wait = "", 0
		if quota > 0 || maxSends > 0 {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, slotLockKey); err != nil {
				return err
			}
		}
		if maxSends > 0 {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM email_log WHERE status IN ('sent', 'sending')`).Scan(&n); err != nil {
				return err
			}
			if n >= maxSends {
				reason, wait = ReasonMaxSends, MaxSendsWait
				return nil
			}
		}
		if quota > 0 {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM email_log WHERE status IN ('sent', 'sending')
				AND sent_at > now() - interval '1 hour'`).Scan(&n); err != nil {
				return err
			}
			if n >= quota {
				// Slot berikutnya terbuka saat kiriman ke-(n-quota+1) tertua keluar dari jendela 1 jam.
				var secs float64
				if err := tx.QueryRow(ctx, `SELECT coalesce(extract(epoch FROM (sent_at + interval '1 hour' - now())), 0)::float8
					FROM email_log WHERE status IN ('sent', 'sending') AND sent_at > now() - interval '1 hour'
					ORDER BY sent_at OFFSET $1 LIMIT 1`, n-quota).Scan(&secs); err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				reason, wait = ReasonGlobalQuota, quotaWait(time.Duration(secs*float64(time.Second)), IsPriority(tpl))
				return nil
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE email_log SET status = 'sending', sent_at = now(), error = NULL
			WHERE id = $1::uuid AND (status <> 'sending' OR sent_at IS NULL OR sent_at < now() - make_interval(secs => $2))`,
			id, SendingStaleAfter.Seconds())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			reason, wait = ReasonInFlight, SendingStaleAfter
		}
		return nil
	})
	return reason, wait, err
}

// quotaWait membatasi jeda kuota global: email massal minimal minQuotaWait,
// OTP maksimal otpQuotaWait (kode berlaku 10 menit, jadi dicoba lagi cepat).
func quotaWait(d time.Duration, priority bool) time.Duration {
	if priority {
		return min(max(d, 0), otpQuotaWait)
	}
	return min(max(d, minQuotaWait), time.Hour)
}

// DropDeferred menandai email berstatus deferred dengan dedupe_key ini sebagai
// suppressed/stale: pesan tunda yang kembali setelah datanya tidak berlaku
// (OTP kedaluwarsa, tiket batal) tidak tercatat "ditunda" selamanya. Baris
// sending yang sudah macet (lebih tua dari SendingStaleAfter) ikut ditutup;
// sending yang masih baru dibiarkan (mungkin sedang dikirim proses lain).
func (m *Mailer) DropDeferred(ctx context.Context, dedupeKey string) error {
	if dedupeKey == "" || m.Pool == nil {
		return nil
	}
	tag, err := m.Pool.Exec(ctx, `UPDATE email_log SET status = 'suppressed', suppress_reason = 'stale', sent_at = NULL
		WHERE dedupe_key = $1 AND (status = 'deferred'
			OR (status = 'sending' AND sent_at < now() - make_interval(secs => $2)))`, dedupeKey, SendingStaleAfter.Seconds())
	if err == nil && tag.RowsAffected() > 0 {
		suppressedTotal.WithLabelValues(ReasonStale).Add(float64(tag.RowsAffected()))
	}
	return err
}

// RecoverSending menutup baris sending yang lebih tua dari olderThan menjadi
// failed/interrupted: worker berhenti di tengah kirim dan pesannya tidak
// kembali lagi, sehingga panel tidak menampilkan "sedang dikirim" selamanya.
// Pesan yang ternyata masih beredar tetap dikirim ulang (failed bukan duplikat).
func RecoverSending(ctx context.Context, pool *pgxpool.Pool, olderThan time.Duration) (int64, error) {
	if pool == nil {
		return 0, nil
	}
	tag, err := pool.Exec(ctx, `UPDATE email_log SET status = 'failed', suppress_reason = 'interrupted', sent_at = NULL,
		error = 'pengiriman terputus sebelum selesai (worker berhenti saat mengirim)'
		WHERE status = 'sending' AND sent_at < now() - make_interval(secs => $1)`, olderThan.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ExpireDeferred menutup baris deferred yang dibuat lebih dari olderThan lalu
// menjadi failed/defer_expired. Penundaan pesan dibatasi mq.MaxDeferAge (lalu
// DLQ); baris yang masih deferred setelah itu tidak akan diselesaikan siapa pun
// (pesan di DLQ, pesan yang tidak kembali, atau kunci dedupe yang berganti),
// sehingga tanpa penutupan ini alarm email bermasalah menyala sampai retensi
// 90 hari. Mengembalikan jumlah baris yang ditutup.
func ExpireDeferred(ctx context.Context, pool *pgxpool.Pool, olderThan time.Duration) (int64, error) {
	if pool == nil {
		return 0, nil
	}
	tag, err := pool.Exec(ctx, `UPDATE email_log SET status = 'failed', suppress_reason = 'defer_expired', sent_at = NULL,
		error = 'ditunda melewati batas penundaan; pesan dipindah ke DLQ atau tidak kembali'
		WHERE status = 'deferred' AND created_at < now() - make_interval(secs => $1)`, olderThan.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// CleanAddress mengembalikan alamat email polos yang valid (tanpa nama tampilan,
// tanpa karakter kontrol), atau "" bila tidak valid. Dipakai untuk Reply-To.
func CleanAddress(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 254 || strings.ContainsAny(s, "\r\n\t<>\"") {
		return ""
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Name != "" || a.Address != s || !strings.Contains(s[strings.LastIndexByte(s, '@')+1:], ".") {
		return ""
	}
	return s
}

// cleanHeaderText merapikan teks header bebas (nama pengirim): tanpa karakter
// kontrol atau format, spasi dirapikan, maksimal 120 karakter.
func cleanHeaderText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120])
	}
	return s
}

// messageID membuat Message-ID acak (128 bit) di domain MAIL_FROM_ADDRESS.
func messageID(domain string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand tidak gagal di platform yang didukung; cadangan tetap unik per proses.
		return uuid.NewV7().String() + "@" + domain
	}
	return hex.EncodeToString(b[:]) + "@" + domain
}

func (m *Mailer) build(to string, r Rendered, e Email, replyTo string) (*gomail.Msg, error) {
	msg := gomail.NewMsg()
	name := m.Cfg.FromName
	if n := cleanHeaderText(e.FromName); n != "" {
		name = n
	}
	if err := msg.FromFormat(name, m.Cfg.senderAddress()); err != nil {
		return nil, fmt.Errorf("alamat pengirim tidak valid: %w", err)
	}
	if err := msg.To(to); err != nil {
		return nil, fmt.Errorf("alamat penerima tidak valid")
	}
	if replyTo != "" {
		if err := msg.ReplyTo(replyTo); err != nil {
			return nil, fmt.Errorf("alamat Reply-To tidak valid")
		}
	}
	msg.Subject(r.Subject)
	msg.SetMessageIDWithValue(messageID(m.Cfg.SenderDomain()))
	msg.SetDate()
	if u := strings.TrimSpace(e.Unsubscribe); u != "" {
		if strings.HasPrefix(u, "https://") {
			if err := msg.SetListUnsubscribeOneClick(u); err != nil {
				return nil, fmt.Errorf("URL berhenti berlangganan tidak valid")
			}
		} else {
			// Tanpa https (mis. demo lokal): List-Unsubscribe biasa tanpa one-click.
			msg.SetListUnsubscribe(u)
		}
	}
	msg.SetBodyString(gomail.TypeTextPlain, r.Text)
	msg.AddAlternativeString(gomail.TypeTextHTML, r.HTML)
	for _, in := range e.Inline {
		ct := in.ContentType
		if ct == "" {
			ct = "image/png"
		}
		if err := msg.EmbedReader(in.Name, bytes.NewReader(in.Data), gomail.WithFileContentID(in.Name),
			gomail.WithFileContentType(gomail.ContentType(ct))); err != nil {
			return nil, err
		}
	}
	for _, a := range e.Attach {
		ct := a.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		if err := msg.AttachReader(a.Name, bytes.NewReader(a.Data), gomail.WithFileContentType(gomail.ContentType(ct))); err != nil {
			return nil, err
		}
	}
	return msg, nil
}

func sanitize(err error) string {
	s := strings.ReplaceAll(err.Error(), "\n", " ")
	if at := strings.Index(s, "@"); at >= 0 {
		// Jangan simpan alamat email di kolom error.
		fields := strings.Fields(s)
		for i, f := range fields {
			if strings.Contains(f, "@") {
				fields[i] = "<email>"
			}
		}
		s = strings.Join(fields, " ")
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// sinkTransport mengirim ke SMTP sink (Mailpit) tanpa TLS/auth. helo kosong =
// bawaan go-mail (hostname).
type sinkTransport struct{ addr, helo string }

// NewSinkTransport membuat transport SMTP polos tanpa TLS/auth ke addr
// (host:port), mis. server SMTP palsu di tes; helo = nama HELO/EHLO.
func NewSinkTransport(addr, helo string) Transport { return &sinkTransport{addr: addr, helo: helo} }

func (t *sinkTransport) Send(ctx context.Context, m *gomail.Msg) error {
	host, portStr, err := net.SplitHostPort(t.addr)
	if err != nil {
		return fmt.Errorf("MAIL_SINK_ADDR tidak valid")
	}
	port, _ := strconv.Atoi(portStr)
	opts := []gomail.Option{gomail.WithPort(port), gomail.WithTLSPolicy(gomail.NoTLS), gomail.WithTimeout(10 * time.Second)}
	if t.helo != "" {
		opts = append(opts, gomail.WithHELO(t.helo))
	}
	c, err := gomail.NewClient(host, opts...)
	if err != nil {
		return err
	}
	return c.DialAndSendWithContext(ctx, m)
}

// smtpTransport: SMTP_MODE auto = coba 465 SSL lalu 587 STARTTLS (fallback
// hanya bila gagal tersambung, agar tidak mengirim dua kali).
type smtpTransport struct {
	cfg Config
	log *slog.Logger
}

func (t *smtpTransport) client(port int, ssl bool) (*gomail.Client, error) {
	// HELO/EHLO = domain MAIL_FROM_ADDRESS (bukan hostname kontainer, BL-74).
	opts := []gomail.Option{gomail.WithPort(port), gomail.WithTimeout(20 * time.Second), gomail.WithHELO(t.cfg.SenderDomain())}
	if ssl {
		opts = append(opts, gomail.WithSSL())
	} else {
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSMandatory))
	}
	if t.cfg.SMTPUser != "" {
		opts = append(opts, gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover),
			gomail.WithUsername(t.cfg.SMTPUser), gomail.WithPassword(t.cfg.SMTPPass.Reveal()))
	}
	return gomail.NewClient(t.cfg.SMTPHost, opts...)
}

func (t *smtpTransport) Send(ctx context.Context, m *gomail.Msg) error {
	type attempt struct {
		port int
		ssl  bool
	}
	var plan []attempt
	switch t.cfg.SMTPMode {
	case "ssl":
		plan = []attempt{{465, true}}
	case "starttls":
		plan = []attempt{{587, false}}
	default:
		plan = []attempt{{465, true}, {587, false}}
	}
	if t.cfg.SMTPPort > 0 {
		for i := range plan {
			plan[i].port = t.cfg.SMTPPort
		}
		plan = plan[:1]
	}
	var lastErr error
	for _, a := range plan {
		c, err := t.client(a.port, a.ssl)
		if err != nil {
			return err
		}
		if err := c.DialWithContext(ctx); err != nil {
			lastErr = fmt.Errorf("sambung port %d: %w", a.port, err)
			t.log.Warn("SMTP gagal tersambung", slog.Int("port", a.port), slog.String("error", sanitize(err)))
			continue
		}
		err = c.Send(m)
		_ = c.Close()
		return err
	}
	return lastErr
}
