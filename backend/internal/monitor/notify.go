package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	gomail "github.com/wneessen/go-mail"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Format badan webhook (ALERT_WEBHOOK_FORMAT).
const (
	// WebhookJSON: JSON generik dengan "text" (Slack, Mattermost, Google Chat,
	// Telegram dengan chat_id di query), "content" (Discord), dan field terstruktur.
	WebhookJSON = "json"
	// WebhookText: teks polos plus header Title, Priority, dan Tags (ntfy).
	WebhookText = "text"
)

// discordLimit: Discord menolak content lebih dari 2000 karakter.
const discordLimit = 1900

// WebhookNotifier mengirim alert ke ALERT_WEBHOOK_URL.
type WebhookNotifier struct {
	URL    platform.Secret // URL webhook biasanya memuat token: tidak pernah dicatat
	Format string          // WebhookJSON | WebhookText
	HTTP   *http.Client
}

// Name memenuhi Notifier.
func (w *WebhookNotifier) Name() string { return "webhook" }

type webhookPayload struct {
	Text      string    `json:"text"`
	Content   string    `json:"content"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	Source    string    `json:"source"`
	CheckedAt time.Time `json:"checked_at"`
	Alerts    []Notice  `json:"alerts"`
}

// Notify mengirim satu POST; sukses hanya bila dijawab 2xx (redirect = gagal).
func (w *WebhookNotifier) Notify(ctx context.Context, m Message) error {
	body, ct := []byte(m.Text), "text/plain; charset=utf-8"
	if w.Format != WebhookText {
		b, err := json.Marshal(webhookPayload{
			Text: m.Text, Content: truncateRunes(m.Text, discordLimit), Title: m.Title, Status: m.Status,
			Source: "eventbemhim", CheckedAt: m.At, Alerts: m.Notices,
		})
		if err != nil {
			return err
		}
		body, ct = b, "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL.Reveal(), bytes.NewReader(body))
	if err != nil {
		return errors.New("ALERT_WEBHOOK_URL tidak valid")
	}
	req.Header.Set("Content-Type", ct)
	req.Header.Set("User-Agent", "eventbemhim-monitor")
	if w.Format == WebhookText {
		req.Header.Set("Title", asciiHeader(m.Title))
		if m.Status == KindResolved {
			req.Header.Set("Priority", "default")
			req.Header.Set("Tags", "white_check_mark")
		} else {
			req.Header.Set("Priority", "high")
			req.Header.Set("Tags", "warning")
		}
	}
	resp, err := w.HTTP.Do(req)
	if err != nil {
		// Galat *url.Error memuat URL (berisi token), jadi tidak diteruskan.
		if ctx.Err() != nil {
			return errors.New("webhook tidak menjawab sebelum batas waktu")
		}
		return errors.New("webhook tidak bisa dihubungi")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webhook membalas status %d", resp.StatusCode)
	}
	return nil
}

// EmailNotifier mengirim alert ke admin lewat transport mailer (MAIL_DELIVERY),
// di luar email_log, kuota global per jam, dan throttle per penerima: email
// operasional tidak boleh tertahan oleh kuota yang justru sedang bermasalah.
type EmailNotifier struct {
	To          []string
	FromName    string
	FromAddress string
	Transport   mailer.Transport
	Log         *slog.Logger
}

// Name memenuhi Notifier.
func (e *EmailNotifier) Name() string { return "email" }

// Notify mengirim satu email per penerima. Sukses bila minimal satu terkirim;
// galat tidak memuat alamat (galat SMTP bisa berisi alamat penerima).
func (e *EmailNotifier) Notify(ctx context.Context, m Message) error {
	failed := 0
	for _, to := range e.To {
		msg := gomail.NewMsg()
		if err := msg.FromFormat(e.FromName, e.FromAddress); err != nil {
			return errors.New("alamat pengirim email tidak valid")
		}
		if err := msg.To(to); err != nil {
			failed++
			continue
		}
		msg.Subject(m.Title)
		msg.SetMessageID()
		msg.SetDate()
		msg.SetGenHeader(gomail.Header("Auto-Submitted"), "auto-generated")
		msg.SetBodyString(gomail.TypeTextPlain, m.Text)
		if err := e.Transport.Send(ctx, msg); err != nil {
			failed++
		}
	}
	if failed == len(e.To) {
		return fmt.Errorf("email alert gagal ke %d penerima", failed)
	}
	if failed > 0 && e.Log != nil {
		e.Log.Warn("email alert gagal ke sebagian penerima", slog.Int("gagal", failed), slog.Int("total", len(e.To)))
	}
	return nil
}

// AlerterFromEnv merangkai Alerter dari env worker:
//
//	ALERT_WEBHOOK_URL     kosong = kanal webhook mati
//	ALERT_WEBHOOK_FORMAT  auto (bawaan: host memuat "ntfy" = text, selain itu json) | json | text
//	ALERT_EMAILS          kosong = ADMIN_EMAILS; "off" = kanal email mati
//
// Kanal email mengikuti MAIL_DELIVERY: log = hanya log, sink = Mailpit, smtp =
// hanya bila MAIL_SMTP_MAX_SENDS=0 (tidak ada batas kiriman uji) dan penerima
// lolos MAIL_SMTP_RECIPIENT_ALLOWLIST ("*" = semua). Tanpa kanal, alert tetap
// tercatat di log worker.
func AlerterFromEnv(d deps.Deps, get platform.Getenv, log *slog.Logger) *Alerter {
	if log == nil {
		log = slog.Default()
	}
	a := &Alerter{Log: log, AppName: d.Cfg.AppName, BaseURL: d.Cfg.PublicBaseURL}
	channels := []string{}
	if w, host := webhookFromEnv(get, log); w != nil {
		a.Notifiers = append(a.Notifiers, w)
		channels = append(channels, "webhook "+host+" ("+w.Format+")")
	}
	if e, reason := emailFromEnv(d, get, log); e != nil {
		a.Notifiers = append(a.Notifiers, e)
		channels = append(channels, fmt.Sprintf("email %d penerima", len(e.To)))
	} else {
		log.Info("kanal email alert nonaktif", slog.String("alasan", reason))
	}
	if len(channels) == 0 {
		log.Info("alert monitor siap tanpa kanal: alert hanya dicatat di log worker")
	} else {
		log.Info("alert monitor siap", slog.Any("kanal", channels))
	}
	return a
}

// webhookFromEnv membaca ALERT_WEBHOOK_URL dan ALERT_WEBHOOK_FORMAT. URL tidak
// valid mematikan kanal (dicatat tanpa nilai); format tidak dikenal memakai auto.
func webhookFromEnv(get platform.Getenv, log *slog.Logger) (*WebhookNotifier, string) {
	raw := strings.TrimSpace(get("ALERT_WEBHOOK_URL"))
	if raw == "" {
		return nil, ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		log.Warn("kanal webhook alert nonaktif: ALERT_WEBHOOK_URL harus URL http atau https")
		return nil, ""
	}
	host := strings.ToLower(u.Hostname())
	format := strings.ToLower(strings.TrimSpace(get("ALERT_WEBHOOK_FORMAT")))
	switch format {
	case WebhookJSON, WebhookText:
	default:
		if format != "" && format != "auto" {
			log.Warn("ALERT_WEBHOOK_FORMAT tidak dikenal; memakai auto", slog.String("nilai", format))
		}
		format = WebhookJSON
		if strings.Contains(host, "ntfy") {
			format = WebhookText
		}
	}
	hc := &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &WebhookNotifier{URL: platform.Secret(raw), Format: format, HTTP: hc}, host
}

// emailFromEnv merangkai kanal email; nil beserta alasan bila nonaktif.
func emailFromEnv(d deps.Deps, get platform.Getenv, log *slog.Logger) (*EmailNotifier, string) {
	raw := strings.TrimSpace(get("ALERT_EMAILS"))
	if strings.EqualFold(raw, "off") {
		return nil, "ALERT_EMAILS=off"
	}
	to := d.Cfg.AdminEmails
	if raw != "" {
		to = nil
		for _, part := range strings.Split(raw, ",") {
			if p := strings.ToLower(strings.TrimSpace(part)); strings.Contains(p, "@") {
				to = append(to, p)
			}
		}
	}
	cfg, err := mailer.ConfigFromEnv(get)
	if err != nil {
		return nil, "konfigurasi email tidak valid"
	}
	switch cfg.Delivery {
	case mailer.DeliveryLog:
		return nil, "MAIL_DELIVERY=log"
	case mailer.DeliverySMTP:
		if cfg.SMTPHost == "" || cfg.FromAddress == "" {
			return nil, "SMTP_HOST atau MAIL_FROM_ADDRESS kosong"
		}
		if cfg.MaxSends > 0 {
			return nil, "MAIL_SMTP_MAX_SENDS masih membatasi kiriman uji"
		}
	}
	allowAll := slices.Contains(cfg.Allowlist, "*")
	var ok []string
	for _, addr := range to {
		if mailer.IsReservedDomain(addr) {
			continue
		}
		if cfg.Delivery == mailer.DeliverySMTP && !allowAll && !cfg.Allowed(addr) {
			continue
		}
		ok = append(ok, addr)
	}
	if len(ok) == 0 {
		return nil, "tidak ada penerima admin yang lolos (ADMIN_EMAILS/ALERT_EMAILS, domain cadangan, allowlist)"
	}
	tr := mailer.New(cfg, nil, log).Transport
	if tr == nil {
		return nil, "transport email belum dikonfigurasi"
	}
	from := cfg.FromAddress
	if from == "" {
		from = "no-reply@eventbemhim.test" // hanya mode sink (Mailpit)
	}
	return &EmailNotifier{To: ok, FromName: cfg.FromName, FromAddress: from, Transport: tr, Log: log}, ""
}

// truncateRunes memotong s menjadi paling banyak n rune.
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// asciiHeader membuang karakter non-ASCII/kontrol dari nilai header HTTP.
func asciiHeader(s string) string {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 0x20 && r < 0x7f:
			b = append(b, byte(r))
		default:
			b = append(b, '?')
		}
	}
	return string(b)
}
