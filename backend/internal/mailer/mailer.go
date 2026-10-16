// Package mailer mengirim email transaksional berbahasa Indonesia
// (docs/design/MICROCOPY.md §20) dengan mode MAIL_DELIVERY=log|sink|smtp.
// Setiap email dicatat di email_log (tanpa isi maupun token): dedupe_key,
// penerima dimasking + hash, status queued|sent|failed|suppressed.
//
// Aturan suppress: domain cadangan RFC 2606/6761 selalu suppressed; mode log
// tidak mengirim; mode smtp hanya ke MAIL_SMTP_RECIPIENT_ALLOWLIST dan maksimal
// MAIL_SMTP_MAX_SENDS kiriman (dihitung dari email_log); templat yang bisa
// dipicu pihak lain dibatasi 3 per penerima per 24 jam; kuota global 200/jam.
package mailer

import (
	"bytes"
	"context"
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

// Alasan suppress (kolom email_log.suppress_reason).
const (
	ReasonReservedDomain = "reserved_domain"
	ReasonInvalidAddress = "invalid_address"
	ReasonDeliveryLog    = "delivery_log"
	ReasonNotAllowlisted = "not_allowlisted"
	ReasonThrottled      = "throttled"
	ReasonGlobalQuota    = "global_quota"
	ReasonMaxSends       = "max_sends"
	ReasonNotConfigured  = "not_configured"
)

// maxSendsLockKey: advisory xact lock agar kuota MAIL_SMTP_MAX_SENDS atomik ("EBHMAILQ").
const maxSendsLockKey int64 = 0x4542484D41494C51

var throttledTotal = prometheus.NewCounter(prometheus.CounterOpts{
	Name: "email_throttled_total", Help: "Email yang ditahan karena batas per penerima.",
})

// Collectors mengembalikan metrik paket mailer.
func Collectors() []prometheus.Collector { return []prometheus.Collector{throttledTotal} }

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
	MaxSends    int
	AppName     string
	PDPContact  string
	BaseURL     platform.BaseURL

	PerRecipient24h int // default 3
	GlobalPerHour   int // default 200
}

// ConfigFromEnv membaca MAIL_DELIVERY, MAIL_FROM_*, SMTP_*, MAIL_SINK_ADDR,
// MAIL_SMTP_RECIPIENT_ALLOWLIST, MAIL_SMTP_MAX_SENDS, APP_NAME,
// PDP_CONTACT_EMAIL, PUBLIC_BASE_URL. Galat hanya memuat nama variabel.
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
		PerRecipient24h: 3,
		GlobalPerHour:   200,
	}
	var invalid []string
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
	if v := env("MAIL_SMTP_MAX_SENDS", "0"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			invalid = append(invalid, "MAIL_SMTP_MAX_SENDS")
		}
		c.MaxSends = n
	}
	for _, part := range strings.Split(get("MAIL_SMTP_RECIPIENT_ALLOWLIST"), ",") {
		if p := strings.ToLower(strings.TrimSpace(part)); p != "" {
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

// Allowed melaporkan apakah addr ada di allowlist (alamat persis, "@domain", atau "domain").
func (c Config) Allowed(addr string) bool {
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

// Email adalah satu permintaan kirim.
type Email struct {
	Template  string
	To        string
	DedupeKey string         // kosong = tanpa dedupe
	Data      map[string]any // field templat (Name, Code, Event, ...)
	Inline    []Inline
}

// Result adalah hasil Send.
type Result struct {
	Status    string // sent | suppressed
	Reason    string
	Duplicate bool // dedupe_key sudah sent/suppressed sebelumnya
}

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
		m.Transport = &sinkTransport{addr: cfg.SinkAddr}
	case DeliverySMTP:
		m.Transport = &smtpTransport{cfg: cfg, log: log}
	}
	return m
}

// TemporaryError menandai kegagalan kirim yang layak dicoba ulang.
type TemporaryError struct{ Err error }

func (e *TemporaryError) Error() string { return "kirim email gagal: " + e.Err.Error() }
func (e *TemporaryError) Unwrap() error { return e.Err }

// Send merender, menerapkan aturan suppress, lalu mengirim email.
func (m *Mailer) Send(ctx context.Context, e Email) (Result, error) {
	data := map[string]any{"AppName": m.Cfg.AppName, "PDPContact": m.Cfg.PDPContact}
	for k, v := range e.Data {
		data[k] = v
	}
	rendered, err := Render(e.Template, data)
	if err != nil {
		return Result{}, err
	}
	to := strings.TrimSpace(e.To)
	parsed, perr := mail.ParseAddress(to)
	if perr == nil {
		to = parsed.Address
	}
	id, status, inserted, err := m.reserve(ctx, e, to)
	if err != nil {
		return Result{}, err
	}
	if !inserted && (status == "sent" || status == "suppressed") {
		return Result{Status: status, Duplicate: true}, nil
	}
	log := m.Log.With(slog.String("template", e.Template), slog.String("to", MaskEmail(to)), slog.String("email_log_id", id))

	reason, err := m.precheck(ctx, e.Template, to, perr)
	if err != nil {
		return Result{}, err
	}
	if reason == "" && m.Cfg.Delivery == DeliverySMTP {
		if reason, err = m.reserveSMTPSlot(ctx, id); err != nil {
			return Result{}, err
		}
	}
	if reason != "" {
		if reason == ReasonThrottled {
			throttledTotal.Inc()
		}
		if _, err := m.Pool.Exec(ctx, `UPDATE email_log SET status = 'suppressed', suppress_reason = $2, error = NULL
			WHERE id = $1::uuid`, id, reason); err != nil {
			return Result{}, err
		}
		log.Info("email tidak dikirim (suppressed)", slog.String("reason", reason))
		return Result{Status: "suppressed", Reason: reason}, nil
	}

	msg, err := m.build(to, rendered, e.Inline)
	if err == nil {
		err = m.Transport.Send(ctx, msg)
	}
	if err != nil {
		errText := sanitize(err)
		if _, uerr := m.Pool.Exec(context.WithoutCancel(ctx), `UPDATE email_log SET status = 'failed', error = $2, sent_at = NULL
			WHERE id = $1::uuid`, id, errText); uerr != nil {
			log.Warn("gagal mencatat email_log", slog.String("error", uerr.Error()))
		}
		log.Warn("kirim email gagal", slog.String("error", errText))
		return Result{}, &TemporaryError{Err: errors.New(errText)}
	}
	if _, err := m.Pool.Exec(ctx, `UPDATE email_log SET status = 'sent', sent_at = coalesce(sent_at, now()), error = NULL,
		suppress_reason = NULL WHERE id = $1::uuid`, id); err != nil {
		return Result{}, err
	}
	log.Info("email terkirim", slog.String("delivery", m.Cfg.Delivery))
	return Result{Status: "sent"}, nil
}

// reserve menulis/menemukan baris email_log untuk dedupe_key.
func (m *Mailer) reserve(ctx context.Context, e Email, to string) (id, status string, inserted bool, err error) {
	var dedupe any
	if e.DedupeKey != "" {
		dedupe = e.DedupeKey
	}
	err = m.Pool.QueryRow(ctx, `INSERT INTO email_log (id, dedupe_key, template, to_masked, to_hash, status)
		VALUES ($1::uuid, $2, $3, $4, $5, 'queued')
		ON CONFLICT (dedupe_key) DO UPDATE SET template = EXCLUDED.template
		RETURNING id::text, status, (xmax = 0)`,
		uuid.NewV7().String(), dedupe, e.Template, MaskEmail(to), HashEmail(to)).Scan(&id, &status, &inserted)
	return id, status, inserted, err
}

// precheck menerapkan aturan suppress yang tidak butuh kunci.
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
	if IsThrottled(tpl) && m.Cfg.PerRecipient24h > 0 {
		var n int
		if err := m.Pool.QueryRow(ctx, `SELECT count(*) FROM email_log WHERE to_hash = $1 AND status = 'sent'
			AND template = ANY($2) AND created_at > now() - interval '24 hours'`,
			HashEmail(to), throttledList()).Scan(&n); err != nil {
			return "", err
		}
		if n >= m.Cfg.PerRecipient24h {
			return ReasonThrottled, nil
		}
	}
	if m.Cfg.GlobalPerHour > 0 {
		var n int
		if err := m.Pool.QueryRow(ctx, `SELECT count(*) FROM email_log WHERE status = 'sent'
			AND sent_at > now() - interval '1 hour'`).Scan(&n); err != nil {
			return "", err
		}
		if n >= m.Cfg.GlobalPerHour {
			return ReasonGlobalQuota, nil
		}
	}
	return "", nil
}

func throttledList() []string {
	out := make([]string, 0, len(throttledTemplates))
	for k := range throttledTemplates {
		out = append(out, k)
	}
	return out
}

// reserveSMTPSlot memesan satu kuota MAIL_SMTP_MAX_SENDS secara atomik
// (status 'sent' dipasang sebelum kirim; dikembalikan ke 'failed' bila gagal).
func (m *Mailer) reserveSMTPSlot(ctx context.Context, id string) (string, error) {
	var reason string
	err := pgx.BeginTxFunc(ctx, m.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, maxSendsLockKey); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM email_log WHERE status = 'sent'`).Scan(&n); err != nil {
			return err
		}
		if n >= m.Cfg.MaxSends {
			reason = ReasonMaxSends
			return nil
		}
		_, err := tx.Exec(ctx, `UPDATE email_log SET status = 'sent', sent_at = now() WHERE id = $1::uuid`, id)
		return err
	})
	return reason, err
}

func (m *Mailer) build(to string, r Rendered, inline []Inline) (*gomail.Msg, error) {
	msg := gomail.NewMsg()
	from := m.Cfg.FromAddress
	if from == "" {
		from = "no-reply@eventbemhim.test"
	}
	if err := msg.FromFormat(m.Cfg.FromName, from); err != nil {
		return nil, fmt.Errorf("alamat pengirim tidak valid: %w", err)
	}
	if err := msg.To(to); err != nil {
		return nil, fmt.Errorf("alamat penerima tidak valid")
	}
	msg.Subject(r.Subject)
	msg.SetMessageID()
	msg.SetDate()
	msg.SetBodyString(gomail.TypeTextPlain, r.Text)
	msg.AddAlternativeString(gomail.TypeTextHTML, r.HTML)
	for _, in := range inline {
		ct := in.ContentType
		if ct == "" {
			ct = "image/png"
		}
		if err := msg.EmbedReader(in.Name, bytes.NewReader(in.Data), gomail.WithFileContentID(in.Name),
			gomail.WithFileContentType(gomail.ContentType(ct))); err != nil {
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

// sinkTransport mengirim ke SMTP sink (Mailpit) tanpa TLS/auth.
type sinkTransport struct{ addr string }

func (t *sinkTransport) Send(ctx context.Context, m *gomail.Msg) error {
	host, portStr, err := net.SplitHostPort(t.addr)
	if err != nil {
		return fmt.Errorf("MAIL_SINK_ADDR tidak valid")
	}
	port, _ := strconv.Atoi(portStr)
	c, err := gomail.NewClient(host, gomail.WithPort(port), gomail.WithTLSPolicy(gomail.NoTLS), gomail.WithTimeout(10*time.Second))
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
	opts := []gomail.Option{gomail.WithPort(port), gomail.WithTimeout(20 * time.Second)}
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
