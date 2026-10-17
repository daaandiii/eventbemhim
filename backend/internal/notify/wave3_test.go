package notify

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

func TestWave3Routing(t *testing.T) {
	for typ, want := range map[string]string{outbox.NotifyEventReminder: "ticket_id", outbox.NotifyAnnouncement: "announcement_id",
		outbox.NotifyAnnouncementEmail: "announcement_id"} {
		if got := payloadKey(typ); got != want {
			t.Errorf("payloadKey(%s) = %q, mau %q", typ, got, want)
		}
	}
	c := Consumer(deps.Deps{})
	for _, b := range []string{outbox.NotifyEventReminder, outbox.NotifyAnnouncement, outbox.NotifyAnnouncementEmail} {
		if !slices.Contains(c.Bindings, b) || !slices.Contains(mq.NotificationBindings, b) {
			t.Errorf("binding %s hilang", b)
		}
	}
	// Tier retry panjang hanya untuk email massal; OTP tetap langsung DLQ setelah 3 percobaan.
	if c.LongRetries != NotificationLongRetries || NotificationLongRetries <= 0 || AuthConsumer(deps.Deps{}).LongRetries != 0 {
		t.Fatalf("long retries: notifications %d auth %d", c.LongRetries, AuthConsumer(deps.Deps{}).LongRetries)
	}
}

func TestSendMapsPermanentToDLQ(t *testing.T) {
	f := &fakeSender{err: &mailer.PermanentError{Err: errString("550 5.7.1 rejected")}}
	s := &Service{Mail: f, Log: slog.Default()}
	_, err := s.send(context.Background(), mailer.Email{})
	if !mq.IsPermanent(err) || mq.DecideFor(err, 0, NotificationLongRetries) != mq.OutcomeDead {
		t.Fatalf("penolakan SMTP 5xx harus langsung DLQ: %v", err)
	}
	f.err = &mailer.DeferredError{Reason: mailer.ReasonInFlight, Wait: time.Minute}
	if _, err := s.send(context.Background(), mailer.Email{}); !mq.IsDeferred(err) {
		t.Fatalf("email yang sedang dikirim proses lain harus ditunda: %v", err)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestReminderKindsAndKapan(t *testing.T) {
	h1, ok1 := reminderKindOf(ReminderH1)
	h0, ok0 := reminderKindOf(ReminderH0)
	if !ok1 || !ok0 || h1.Cutoff <= h0.Lead || h0.Cutoff <= 0 || h1.Lead != 24*time.Hour || h0.Lead != 3*time.Hour {
		t.Fatalf("jendela pengingat harus terpisah: h1 %+v h0 %+v", h1, h0)
	}
	if _, ok := reminderKindOf("h2"); ok {
		t.Fatal("jenis tidak dikenal")
	}
	if ReminderDedupeKey("t1", ReminderH1) != "t1:reminder_h1" || ReminderDedupeKey("t1", ReminderH0) != "t1:reminder_h0" {
		t.Fatal("dedupe pengingat")
	}
	start := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC) // Sabtu 09.00 WIB
	cases := map[time.Time]string{
		start.Add(-3 * time.Hour):  "hari ini pukul 09.00 WIB",
		start.Add(-24 * time.Hour): "besok pukul 09.00 WIB",
		// Jumat 23.30 WIB = 16.30 UTC: tanggal WIB berbeda dari tanggal UTC.
		time.Date(2026, 10, 23, 16, 30, 0, 0, time.UTC): "besok pukul 09.00 WIB",
		start.Add(-72 * time.Hour):                      "Sabtu, 24 Oktober 2026 pukul 09.00 WIB",
	}
	for now, want := range cases {
		if got := KapanText(start, now); got != want {
			t.Errorf("KapanText(%v) = %q, mau %q", now, got, want)
		}
	}
	for v, want := range map[string]bool{"": true, "off": false, "on": true, "tidak": false} {
		if got := EventRemindersFromEnv(envOf(map[string]string{"MAIL_EVENT_REMINDERS": v}), nil); got != want {
			t.Errorf("MAIL_EVENT_REMINDERS=%q -> %v", v, got)
		}
	}
}

func TestAnnouncementValidation(t *testing.T) {
	for in, ok := range map[string]bool{"Ruang pindah": true, "  Ruang   pindah  ": true, "ab": false, "Baris\nbaru": false,
		"Tautan ‮gnp.exe": false, strings.Repeat("a", 121): false, strings.Repeat("é", 120): true} {
		if _, got := CleanSubject(in); got != ok {
			t.Errorf("CleanSubject(%q) = %v", in, got)
		}
	}
	if s, _ := CleanSubject("  Ruang   pindah  "); s != "Ruang pindah" {
		t.Errorf("subjek dirapikan = %q", s)
	}
	body, ok := CleanBody("Ruang pindah ke Aula B.\r\n\r\n\r\nBawa KTM.\t \n")
	if !ok || body != "Ruang pindah ke Aula B.\n\nBawa KTM." {
		t.Fatalf("CleanBody = %q %v", body, ok)
	}
	for _, bad := range []string{"pendek", "Isi\x00 dengan null", "Isi ⁦tersamar⁩ panjang", strings.Repeat("x", 3001)} {
		if _, ok := CleanBody(bad); ok {
			t.Errorf("CleanBody(%q) harus ditolak", bad)
		}
	}
	for _, c := range []struct {
		req AnnouncementRequest
		ok  bool
	}{
		{AnnouncementRequest{Audience: AudienceConfirmed, Subject: "Ruang pindah", Body: "Ruang pindah ke Aula B."}, true},
		{AnnouncementRequest{Audience: "semua", Subject: "Ruang pindah", Body: "Ruang pindah ke Aula B."}, false},
		{AnnouncementRequest{Audience: AudienceAttended, Subject: "x", Body: "Ruang pindah ke Aula B."}, false},
		{AnnouncementRequest{Audience: AudiencePromotion, Subject: "Seminar baru", Body: "singkat"}, false},
	} {
		if _, msg := c.req.clean(); (msg == "") != c.ok || strings.ContainsAny(msg, "—·") {
			t.Errorf("clean(%+v) = %q", c.req, msg)
		}
	}
}

func TestAnnouncementGate(t *testing.T) {
	now := time.Now()
	ev := &annEvent{Status: "published", Starts: now.Add(48 * time.Hour), Ends: now.Add(50 * time.Hour)}
	ago := func(d time.Duration) *time.Time { x := now.Add(-d); return &x }
	cases := []struct {
		name     string
		ev       *annEvent
		audience string
		use      annUsage
		n        int
		code     string
		status   int
	}{
		{"boleh", ev, AudienceConfirmed, annUsage{}, 10, "", 0},
		{"draft", &annEvent{Status: "draft", Starts: ev.Starts}, AudienceConfirmed, annUsage{}, 10, AnnouncementEventInactive, http.StatusConflict},
		{"selesai boleh untuk peserta", &annEvent{Status: "closed", Starts: now.Add(-48 * time.Hour)}, AudienceAttended, annUsage{}, 3, "", 0},
		{"promosi event selesai", &annEvent{Status: "closed", Starts: now.Add(-48 * time.Hour)}, AudiencePromotion, annUsage{}, 3,
			AnnouncementEventInactive, http.StatusConflict},
		{"promosi pendaftaran tutup", &annEvent{Status: "published", Starts: ev.Starts, RegCloses: ago(time.Hour)}, AudiencePromotion,
			annUsage{}, 3, AnnouncementEventInactive, http.StatusConflict},
		{"batas 3", ev, AudienceConfirmed, annUsage{used: 3, oldest: ago(20 * time.Hour)}, 10, AnnouncementLimitReached, http.StatusTooManyRequests},
		{"promosi sekali", ev, AudiencePromotion, annUsage{used: 1, promo: 1, oldest: ago(time.Hour), promoOldest: ago(time.Hour)}, 10,
			AnnouncementLimitReached, http.StatusTooManyRequests},
		{"promosi lalu peserta boleh", ev, AudienceConfirmed, annUsage{used: 1, promo: 1, oldest: ago(time.Hour), promoOldest: ago(time.Hour)},
			10, "", 0},
		{"tanpa penerima", ev, AudienceConfirmed, annUsage{}, 0, AnnouncementNoRecipients, http.StatusConflict},
	}
	for _, c := range cases {
		p := annGate(c.ev, c.audience, c.use, c.n, now)
		switch {
		case c.code == "" && p != nil:
			t.Errorf("%s: ditolak %+v", c.name, p)
		case c.code != "" && (p == nil || p.code != c.code || p.status != c.status || strings.ContainsAny(p.detail, "—·")):
			t.Errorf("%s: %+v, mau %s", c.name, p, c.code)
		case c.code == AnnouncementLimitReached && (p.next == nil || !p.next.After(now)):
			t.Errorf("%s: next_allowed_at = %v", c.name, p.next)
		}
	}
	if l := (annUsage{used: 3, oldest: ago(2 * time.Hour)}).limits(); l.NextAllowedAt == nil || l.Used24h != 3 || l.Limit24h != AnnouncementLimit24h {
		t.Fatalf("limits = %+v", l)
	}
}

func TestUnsubscribeToken(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	uid := uuid.New()
	tok := UnsubscribeToken(key, uid)
	if strings.ContainsAny(tok, "+/=") || len(tok) != 44 || strings.Contains(tok, uid.String()) {
		t.Fatalf("token = %q", tok)
	}
	if got, ok := ParseUnsubscribeToken(key, tok); !ok || got != uid {
		t.Fatalf("parse = %v %v", got, ok)
	}
	tampered := []byte(tok)
	tampered[10] ^= 1
	for _, bad := range []string{"", "bukan-token", string(tampered), UnsubscribeToken([]byte(strings.Repeat("x", 32)), uid)} {
		if _, ok := ParseUnsubscribeToken(key, bad); ok {
			t.Errorf("token %q harus ditolak", bad)
		}
	}
	if _, ok := ParseUnsubscribeToken(nil, tok); ok {
		t.Fatal("tanpa kunci harus ditolak")
	}
}

func TestFromNameFor(t *testing.T) {
	for _, c := range [][3]string{{"BEM Uji", "Eventbemhim", "BEM Uji via Eventbemhim"}, {"Eventbemhim", "Eventbemhim", ""},
		{" ", "Eventbemhim", ""}, {"HIMA", "", "HIMA"}} {
		if got := FromNameFor(c[0], c[1]); got != c[2] {
			t.Errorf("FromNameFor(%q, %q) = %q, mau %q", c[0], c[1], got, c[2])
		}
	}
	// Mode sandbox: tanpa identitas pengirim (kaki email tetap "Jangan membalas").
	snd := (&Service{Cfg: mailer.Config{PaymentMode: "sandbox"}}).eventFooter(context.Background(), map[string]any{}, "e", "BEM")
	if snd != (sender{}) {
		t.Fatalf("sandbox sender = %+v", snd)
	}
	e := sender{replyTo: "p@bem.ac.id", fromName: "BEM via App"}.apply(mailer.Email{Template: "x"})
	if e.ReplyTo != "p@bem.ac.id" || e.FromName != "BEM via App" || e.Template != "x" {
		t.Fatalf("apply = %+v", e)
	}
}
