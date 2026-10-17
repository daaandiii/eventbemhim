package notify

import (
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events/contact"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestPayloadKey(t *testing.T) {
	cases := map[string]string{
		outbox.PassRegistered: "ticket_id", outbox.NotifyTicketResend: "ticket_id",
		outbox.PaymentPending: "payment_id", outbox.PaymentReceived: "payment_id", outbox.PaymentReminderDue: "payment_id",
		outbox.PaymentExpired: "payment_id", outbox.RefundCreated: "refund_id", outbox.RefundCompleted: "refund_id",
		"refund.declined": "refund_id", outbox.EventCancelled: "event_id", outbox.EventRescheduled: "event_id",
		outbox.EventVenueChanged: "event_id", outbox.NotifyEventChanged: "registration_id", outbox.NotifyEventCancelled: "registration_id",
		outbox.UserErased: "user_id", outbox.AuthVerificationReqd: "auth_code_id", outbox.TicketIssued: "", "event.closed": "",
	}
	for typ, want := range cases {
		if got := payloadKey(typ); got != want {
			t.Errorf("payloadKey(%s) = %q, mau %q", typ, got, want)
		}
	}
}

func TestConsumerBindingsCoverNewEvents(t *testing.T) {
	c := Consumer(deps.Deps{})
	for _, want := range []string{outbox.PaymentPending, outbox.PaymentReceived, outbox.PaymentReminderDue, "refund.*",
		outbox.EventCancelled, outbox.EventRescheduled, outbox.EventVenueChanged, outbox.NotifyEventChanged,
		outbox.NotifyEventCancelled, outbox.NotifyTicketResend} {
		if !slices.Contains(c.Bindings, want) {
			t.Errorf("binding %s hilang", want)
		}
		if !slices.Contains(mq.NotificationBindings, want) {
			t.Errorf("binding %s hilang dari topologi notifications", want)
		}
	}
	// Setiap event yang punya email (payloadKey) masuk antrean notifications atau notifications-auth.
	for _, b := range c.Bindings {
		if b != "refund.*" && payloadKey(b) == "" {
			t.Errorf("binding %s tanpa handler", b)
		}
	}
}

func TestEnvSettings(t *testing.T) {
	if !PaymentPendingFromEnv(envOf(nil), nil) || PaymentPendingFromEnv(envOf(map[string]string{"MAIL_PAYMENT_PENDING": "off"}), nil) ||
		!PaymentPendingFromEnv(envOf(map[string]string{"MAIL_PAYMENT_PENDING": "aneh"}), nil) {
		t.Fatal("MAIL_PAYMENT_PENDING")
	}
	for v, want := range map[string]time.Duration{"": 30 * time.Minute, "0": 0, "45": 45 * time.Minute, "-1": 30 * time.Minute,
		"999": 30 * time.Minute, "x": 30 * time.Minute} {
		if got := ReminderBeforeFromEnv(envOf(map[string]string{"MAIL_PAYMENT_REMINDER_MINUTES": v}), nil); got != want {
			t.Errorf("MAIL_PAYMENT_REMINDER_MINUTES=%q -> %v, mau %v", v, got, want)
		}
	}
}

func TestLabels(t *testing.T) {
	if MethodLabel("briva") != "BRI Virtual Account" || MethodLabel("QRIS") != "QRIS" || MethodLabel("KANALBARU") != "KANALBARU" ||
		MethodLabel("MANUAL_CASH") != "Tunai (dicatat panitia)" {
		t.Fatal("MethodLabel")
	}
	if RefundMethodLabel("manual_transfer") != "transfer manual oleh panitia" || RefundMethodLabel("Transfer BCA 12 Okt") != "Transfer BCA 12 Okt" ||
		RefundMethodLabel(" ") != "dicatat panitia" {
		t.Fatal("RefundMethodLabel")
	}
	for _, r := range []string{"duplicate_payment", "late_payment_full", "event_cancelled"} {
		if l, ok := ExceptionLabel(r); !ok || l == "" {
			t.Errorf("pengecualian %s", r)
		}
	}
	for _, r := range []string{"manual", "provider_refund", ""} {
		if _, ok := ExceptionLabel(r); ok {
			t.Errorf("%s bukan pengecualian peserta", r)
		}
	}
	str := func(s string) *string { return &s }
	cases := []struct {
		c    *contact.Contact
		want string
	}{
		{nil, ""},
		{&contact.Contact{GroupLink: str("https://chat.whatsapp.com/x")}, ""},
		{&contact.Contact{Name: str("Rina"), WhatsApp: str("+6281234567890"), Email: str("rina@bem.ac.id")}, "Rina (WhatsApp +6281234567890 atau rina@bem.ac.id)"},
		{&contact.Contact{Email: str("humas@bem.ac.id")}, "humas@bem.ac.id"},
		{&contact.Contact{Name: str("Rina")}, "Rina"},
	}
	for _, c := range cases {
		if got := ContactText(c.c); got != c.want {
			t.Errorf("ContactText = %q, mau %q", got, c.want)
		}
	}
}

func TestChangeHelpers(t *testing.T) {
	if ChangePhrase([]string{ChangeVenue, ChangeSchedule}) != "jadwal dan lokasi" || ChangePhrase([]string{ChangeVenue}) != "lokasi" ||
		ChangePhrase([]string{ChangeSchedule}) != "jadwal" || ChangePhrase(nil) != "jadwal" {
		t.Fatal("ChangePhrase")
	}
	s := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC) // 09.00 WIB
	if got := WaktuEvent(s, s.Add(3*time.Hour)); got != "Sabtu, 24 Oktober 2026, 09.00 sampai 12.00 WIB" {
		t.Errorf("satu hari: %s", got)
	}
	if got := WaktuEvent(s, s.Add(27*time.Hour)); got != "Sabtu, 24 Oktober 2026, 09.00 sampai Minggu, 25 Oktober 2026, 12.00 WIB" {
		t.Errorf("lintas hari: %s", got)
	}
	if got := WaktuEvent(s, s); got != "Sabtu, 24 Oktober 2026, 09.00 WIB" {
		t.Errorf("tanpa durasi: %s", got)
	}
	if v, ok := payloadInt(map[string]any{"version": float64(7)}, "version"); !ok || v != 7 {
		t.Fatal("payloadInt float")
	}
	if _, ok := payloadInt(map[string]any{"version": 7.5}, "version"); ok {
		t.Fatal("payloadInt pecahan harus ditolak")
	}
	if got := payloadStrings(map[string]any{"changes": []any{"schedule", 3, "venue"}}, "changes"); !slices.Equal(got, []string{"schedule", "venue"}) {
		t.Fatalf("payloadStrings = %v", got)
	}
}

func TestSettleWait(t *testing.T) {
	// now diambil SETELAH UUID dibuat: stempel UUIDv7 dipotong ke milidetik, jadi
	// waktunya <= now dan jeda tidak pernah melebihi ChangeSettle (sebelumnya flaky).
	fresh := uuid.NewV7().String()
	now := time.Now()
	if at, ok := uuidTime(fresh); !ok || now.Sub(at) > time.Second || at.Sub(now) > time.Second {
		t.Fatalf("uuidTime = %v %v", at, ok)
	}
	if w := settleWait(fresh, now); w <= 50*time.Second || w > ChangeSettle {
		t.Fatalf("pesan baru harus ditunda sekitar 1 menit, dapat %v", w)
	}
	if w := settleWait(fresh, now.Add(2*time.Minute)); w != 0 {
		t.Fatalf("pesan lama tidak ditunda, dapat %v", w)
	}
	if w := settleWait(uuid.New().String(), now); w != 0 { // v4: tanpa waktu
		t.Fatalf("UUIDv4 dianggap tenang, dapat %v", w)
	}
	if w := settleWait("bukan-uuid", now); w != 0 {
		t.Fatalf("id rusak dianggap tenang, dapat %v", w)
	}
}

func TestResendInfoRules(t *testing.T) {
	str := func(s string) *string { return &s }
	now := time.Now()
	ready := func() *regState {
		return &regState{ID: "r", Status: "confirmed", EventStatus: "published", TicketID: str("t"), TicketStatus: str("issued"),
			TicketHasCode: true, PassRegistered: true}
	}
	row := func(status, reason string) []emailRow {
		e := emailRow{Template: mailer.TplTicketReady, Status: status, CreatedAt: now}
		if reason != "" {
			e.Reason = &reason
		}
		return []emailRow{e}
	}
	ago := func(d time.Duration) *time.Time { t := now.Add(-d); return &t }
	cases := []struct {
		name           string
		st             *regState
		rows           []emailRow
		used           int
		oldest, newest *time.Time
		code           string
	}{
		{"siap", ready(), row(mailer.StatusSent, ""), 0, nil, nil, ""},
		{"tertahan allowlist boleh dikirim ulang", ready(), row(mailer.StatusSuppressed, mailer.ReasonNotAllowlisted), 0, nil, nil, ""},
		{"tanpa tiket", func() *regState { s := ready(); s.TicketID = nil; return s }(), nil, 0, nil, nil, ResendNoTicket},
		{"dihapus", func() *regState { s := ready(); s.Erased = true; return s }(), nil, 0, nil, nil, ResendErased},
		{"tiket dipakai", func() *regState { s := ready(); s.TicketStatus = str("used"); return s }(), nil, 0, nil, nil, ResendTicketInactive},
		{"event batal", func() *regState { s := ready(); s.EventStatus = "cancelled"; return s }(), nil, 0, nil, nil, ResendEventInactive},
		{"belum di gerbang", func() *regState { s := ready(); s.PassRegistered = false; return s }(), nil, 0, nil, nil, ResendTicketNotReady},
		{"masih antre", ready(), row(mailer.StatusDeferred, mailer.ReasonGlobalQuota), 0, nil, nil, ResendInProgress},
		{"domain uji", ready(), row(mailer.StatusSuppressed, mailer.ReasonReservedDomain), 0, nil, nil, ResendUndeliverable},
		{"batas 24 jam", ready(), row(mailer.StatusSent, ""), 3, ago(20 * time.Hour), ago(time.Hour), ResendLimitReached},
		{"jeda 2 menit", ready(), row(mailer.StatusSent, ""), 1, ago(time.Minute), ago(time.Minute), ResendTooSoon},
		{"setelah jeda", ready(), row(mailer.StatusSent, ""), 2, ago(3 * time.Hour), ago(3 * time.Minute), ""},
	}
	for _, c := range cases {
		got := resendInfo(c.st, c.rows, c.used, c.oldest, c.newest, now)
		if got.Code != c.code || got.Allowed != (c.code == "") || got.Limit24h != ResendLimit24h || got.Used24h != c.used {
			t.Errorf("%s: %+v", c.name, got)
		}
		if c.code == ResendLimitReached && (got.NextAllowedAt == nil || !got.NextAllowedAt.Equal(c.oldest.Add(24*time.Hour))) {
			t.Errorf("%s: next_allowed_at = %v", c.name, got.NextAllowedAt)
		}
		if c.code == ResendTooSoon && (got.NextAllowedAt == nil || !got.NextAllowedAt.Equal(c.newest.Add(ResendCooldown))) {
			t.Errorf("%s: next_allowed_at = %v", c.name, got.NextAllowedAt)
		}
		if strings.ContainsAny(got.Reason, "—·") {
			t.Errorf("%s: em-dash di alasan", c.name)
		}
	}
	// Status ringkas: tiket belum siap, belum tercatat, dan dari baris email terbaru.
	st := ready()
	st.PassRegistered = false
	if s := ticketSummary(st, nil, false); s.State != "waiting" {
		t.Errorf("waiting: %+v", s)
	}
	if s := ticketSummary(ready(), nil, false); s.State != "not_sent" || s.Level != mailer.LevelWarning {
		t.Errorf("not_sent: %+v", s)
	}
	if s := ticketSummary(ready(), row(mailer.StatusQueued, ""), false); s.State != "processing" {
		t.Errorf("processing: %+v", s)
	}
	if s := ticketSummary(ready(), row(mailer.StatusSuppressed, mailer.ReasonDeliveryLog), true); s.State != "suppressed" || s.Level != mailer.LevelWarning {
		t.Errorf("suppressed produksi: %+v", s)
	}
	if s := certificateSummary(&regState{}, nil, false); s.State != "none" {
		t.Errorf("tanpa sertifikat: %+v", s)
	}
	keys := (&regState{TicketID: str("t1"), CertID: str("c1"), CertVersion: 3, PaymentIDs: []string{"p1"}}).legacyKeys()
	if !slices.Equal(keys, []string{"t1:ticket_ready", "c1:certificate_issued", "c1:certificate_reissued:v2", "c1:certificate_reissued:v3",
		"p1:payment_expired"}) {
		t.Errorf("legacyKeys = %v", keys)
	}
}

func TestPaymentRowRules(t *testing.T) {
	now := time.Now()
	exp := now.Add(20 * time.Minute)
	fee, total := int64(1500), int64(0)
	p := &paymentRow{Status: "UNPAID", RegStatus: "pending_payment", ExpiresAt: &exp, Amount: 25000, FeeCustomer: &fee, TotalAmount: &total}
	if !p.awaiting(now, sendMinLeft) || p.Total() != 26500 {
		t.Fatalf("awaiting/total: %v %d", p.awaiting(now, sendMinLeft), p.Total())
	}
	total = 27000
	if p.Total() != 27000 {
		t.Fatal("total_amount dari Tripay diutamakan")
	}
	for name, mut := range map[string]func(q *paymentRow){
		"superseded":  func(q *paymentRow) { q.Superseded = true },
		"paid":        func(q *paymentRow) { q.Status = "PAID" },
		"reg lunas":   func(q *paymentRow) { q.RegStatus = "confirmed" },
		"dihapus":     func(q *paymentRow) { q.Erased = true },
		"hampir":      func(q *paymentRow) { e := now.Add(time.Minute); q.ExpiresAt = &e },
		"tanpa batas": func(q *paymentRow) { q.ExpiresAt = nil },
	} {
		q := *p
		mut(&q)
		if q.awaiting(now, sendMinLeft) {
			t.Errorf("%s: tidak boleh dikirim", name)
		}
	}
	if httpsURL(nil) != "" || httpsURL(strPtr("javascript:alert(1)")) != "" || httpsURL(strPtr("https://tripay.co.id/checkout/x")) == "" {
		t.Fatal("httpsURL")
	}
}

func strPtr(s string) *string { return &s }
