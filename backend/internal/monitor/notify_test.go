package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	gomail "github.com/wneessen/go-mail"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

func envMap(m map[string]string) platform.Getenv { return func(k string) string { return m[k] } }

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func sampleMessage(t *testing.T) Message {
	t.Helper()
	a := newTestAlerter(t)
	return a.compose([]Notice{{Stage: StageDLQ, Label: stageLabel(StageDLQ), Kind: KindFiring, Value: 2}}, t0)
}

func TestWebhookJSONPayload(t *testing.T) {
	var got map[string]any
	var ct string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ct = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusNoContent) // Discord menjawab 204
	}))
	defer srv.Close()
	w := &WebhookNotifier{URL: platform.Secret(srv.URL + "/api/webhooks/1/token-rahasia"), Format: WebhookJSON, HTTP: srv.Client()}
	m := sampleMessage(t)
	if err := w.Notify(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if ct != "application/json" || got["text"] != m.Text || got["content"] != m.Text || got["status"] != KindFiring ||
		got["source"] != "eventbemhim" || got["title"] != m.Title {
		t.Fatalf("payload: %s %v", ct, got)
	}
	alerts, _ := got["alerts"].([]any)
	if len(alerts) != 1 || alerts[0].(map[string]any)["stage"] != StageDLQ || alerts[0].(map[string]any)["value"] != float64(2) {
		t.Fatalf("alerts: %v", got["alerts"])
	}
}

func TestWebhookTextFormatForNtfy(t *testing.T) {
	var body, title, prio, tags string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body, title, prio, tags = string(b), r.Header.Get("Title"), r.Header.Get("Priority"), r.Header.Get("Tags")
	}))
	defer srv.Close()
	w := &WebhookNotifier{URL: platform.Secret(srv.URL + "/eventbemhim-ops"), Format: WebhookText, HTTP: srv.Client()}
	m := sampleMessage(t)
	if err := w.Notify(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if body != m.Text || title != m.Title || prio != "high" || tags != "warning" {
		t.Fatalf("ntfy: body=%q title=%q prio=%q tags=%q", body, title, prio, tags)
	}
}

func TestWebhookErrorsNeverLeakURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/pindah") {
			http.Redirect(w, r, "/lain", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	cases := map[string]string{
		srv.URL + "/token-rahasia":         "status 500",
		srv.URL + "/token-rahasia/pindah":  "status 302",
		"http://127.0.0.1:1/token-rahasia": "tidak bisa dihubungi",
	}
	for u, want := range cases {
		w := &WebhookNotifier{URL: platform.Secret(u), Format: WebhookJSON, HTTP: hc}
		err := w.Notify(context.Background(), sampleMessage(t))
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "token-rahasia") {
			t.Errorf("%s: galat %v (harus memuat %q tanpa URL)", u, err, want)
		}
	}
}

func TestWebhookFromEnv(t *testing.T) {
	log := discard()
	if w, _ := webhookFromEnv(envMap(nil), log); w != nil {
		t.Fatal("kosong = mati")
	}
	if w, _ := webhookFromEnv(envMap(map[string]string{"ALERT_WEBHOOK_URL": "ftp://contoh"}), log); w != nil {
		t.Fatal("skema selain http/https ditolak")
	}
	w, host := webhookFromEnv(envMap(map[string]string{"ALERT_WEBHOOK_URL": "https://ntfy.sh/eventbem-ops"}), log)
	if w == nil || w.Format != WebhookText || host != "ntfy.sh" {
		t.Fatalf("auto ntfy = text: %+v %s", w, host)
	}
	w, _ = webhookFromEnv(envMap(map[string]string{"ALERT_WEBHOOK_URL": "https://discord.com/api/webhooks/1/x"}), log)
	if w == nil || w.Format != WebhookJSON {
		t.Fatalf("auto lainnya = json: %+v", w)
	}
	w, _ = webhookFromEnv(envMap(map[string]string{"ALERT_WEBHOOK_URL": "https://ntfy.sh/x", "ALERT_WEBHOOK_FORMAT": "json"}), log)
	if w == nil || w.Format != WebhookJSON {
		t.Fatalf("format eksplisit menang: %+v", w)
	}
}

// fakeTransport mencatat email yang "dikirim".
type fakeTransport struct {
	mu     sync.Mutex
	failTo string
	sent   []*gomail.Msg
}

func (f *fakeTransport) Send(_ context.Context, m *gomail.Msg) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if to := m.GetTo(); len(to) == 1 && to[0].Address == f.failTo {
		return errors.New("550 mailbox " + f.failTo + " ditolak")
	}
	f.sent = append(f.sent, m)
	return nil
}

func TestEmailNotifier(t *testing.T) {
	tr := &fakeTransport{failTo: "b@kampus.ac.id"}
	e := &EmailNotifier{To: []string{"a@kampus.ac.id", "b@kampus.ac.id"}, FromName: "Eventbemhim", FromAddress: "noreply@kampus.ac.id", Transport: tr, Log: discard()}
	m := sampleMessage(t)
	if err := e.Notify(context.Background(), m); err != nil {
		t.Fatalf("sebagian gagal tetap sukses: %v", err)
	}
	if len(tr.sent) != 1 {
		t.Fatalf("terkirim %d", len(tr.sent))
	}
	msg := tr.sent[0]
	if msg.GetGenHeader(gomail.HeaderSubject)[0] != m.Title || msg.GetGenHeader(gomail.Header("Auto-Submitted"))[0] != "auto-generated" {
		t.Fatalf("header: %v %v", msg.GetGenHeader(gomail.HeaderSubject), msg.GetGenHeader(gomail.Header("Auto-Submitted")))
	}
	e.To = []string{"b@kampus.ac.id"}
	err := e.Notify(context.Background(), m)
	if err == nil || strings.Contains(err.Error(), "@") {
		t.Fatalf("semua gagal = galat tanpa alamat: %v", err)
	}
}

func TestEmailFromEnv(t *testing.T) {
	admins := deps.Deps{Cfg: platform.Config{AdminEmails: []string{"admin@kampus.ac.id", "demo@eventbemhim.test"}}}
	cases := []struct {
		name string
		env  map[string]string
		want []string // nil = kanal mati
	}{
		{"mode log", map[string]string{"MAIL_DELIVERY": "log"}, nil},
		{"sink tanpa domain cadangan", map[string]string{"MAIL_DELIVERY": "sink"}, []string{"admin@kampus.ac.id"}},
		{"smtp batas uji aktif", map[string]string{"MAIL_DELIVERY": "smtp", "SMTP_HOST": "mail.kampus.ac.id",
			"MAIL_FROM_ADDRESS": "noreply@kampus.ac.id", "MAIL_SMTP_MAX_SENDS": "2", "MAIL_SMTP_RECIPIENT_ALLOWLIST": "*"}, nil},
		{"smtp allowlist kosong", map[string]string{"MAIL_DELIVERY": "smtp", "SMTP_HOST": "mail.kampus.ac.id",
			"MAIL_FROM_ADDRESS": "noreply@kampus.ac.id"}, nil},
		{"smtp terbuka", map[string]string{"MAIL_DELIVERY": "smtp", "SMTP_HOST": "mail.kampus.ac.id",
			"MAIL_FROM_ADDRESS": "noreply@kampus.ac.id", "MAIL_SMTP_RECIPIENT_ALLOWLIST": "*"}, []string{"admin@kampus.ac.id"}},
		{"smtp allowlist domain", map[string]string{"MAIL_DELIVERY": "smtp", "SMTP_HOST": "mail.kampus.ac.id",
			"MAIL_FROM_ADDRESS": "noreply@kampus.ac.id", "MAIL_SMTP_RECIPIENT_ALLOWLIST": "@kampus.ac.id"}, []string{"admin@kampus.ac.id"}},
		{"smtp tanpa pengirim", map[string]string{"MAIL_DELIVERY": "smtp", "SMTP_HOST": "mail.kampus.ac.id",
			"MAIL_SMTP_RECIPIENT_ALLOWLIST": "*"}, nil},
		{"ALERT_EMAILS menimpa", map[string]string{"MAIL_DELIVERY": "sink", "ALERT_EMAILS": "Ops@Kampus.ac.id, bukan-email"}, []string{"ops@kampus.ac.id"}},
		{"ALERT_EMAILS off", map[string]string{"MAIL_DELIVERY": "sink", "ALERT_EMAILS": "off"}, nil},
	}
	for _, c := range cases {
		e, reason := emailFromEnv(admins, envMap(c.env), discard())
		switch {
		case c.want == nil && e != nil:
			t.Errorf("%s: harus mati, dapat %v", c.name, e.To)
		case c.want == nil && reason == "":
			t.Errorf("%s: kanal mati tanpa alasan", c.name)
		case c.want != nil && (e == nil || strings.Join(e.To, ",") != strings.Join(c.want, ",")):
			t.Errorf("%s: penerima %v (alasan %q), mau %v", c.name, e, reason, c.want)
		}
	}
}

func TestAlerterFromEnvWithoutChannels(t *testing.T) {
	a := AlerterFromEnv(deps.Deps{}, envMap(map[string]string{"MAIL_DELIVERY": "log"}), discard())
	if len(a.Notifiers) != 0 {
		t.Fatalf("tanpa webhook dan mode log: tidak ada kanal, dapat %d", len(a.Notifiers))
	}
	a = AlerterFromEnv(deps.Deps{}, envMap(map[string]string{"ALERT_WEBHOOK_URL": "https://hooks.slack.com/services/x"}), discard())
	if len(a.Notifiers) != 1 || a.Notifiers[0].Name() != "webhook" {
		t.Fatalf("webhook: %+v", a.Notifiers)
	}
}

func TestHelpers(t *testing.T) {
	if got := truncateRunes("abcdef", 4); got != "abc…" {
		t.Fatalf("truncate: %q", got)
	}
	if got := truncateRunes("abc", 4); got != "abc" {
		t.Fatalf("truncate pendek: %q", got)
	}
	if got := asciiHeader("Ops ✓\n"); got != "Ops ??" {
		t.Fatalf("ascii: %q", got)
	}
}
