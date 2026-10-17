package mq

import (
	"errors"
	"strings"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

func findQueue(t Topology, name string) *QueueDecl {
	for i := range t.Queues {
		if t.Queues[i].Name == name {
			return &t.Queues[i]
		}
	}
	return nil
}

func hasBinding(t Topology, q, ex, key string) bool {
	for _, b := range t.Bindings {
		if b.Queue == q && b.Exchange == ex && b.Key == key {
			return true
		}
	}
	return false
}

func TestBuildTopology(t *testing.T) {
	top := BuildTopology(DefaultRetryTiers(), []Consumer{{Queue: QueueCertificates, Bindings: []string{"certificate.extra"}}})
	if len(top.Exchanges) != 5 {
		t.Fatalf("exchanges = %d", len(top.Exchanges))
	}
	for _, e := range top.Exchanges {
		if e.Name == ExchangeEvents && e.Args["alternate-exchange"] != ExchangeUnroutable {
			t.Fatal("events tanpa alternate-exchange")
		}
	}
	q := findQueue(top, QueueTicketing)
	if q == nil {
		t.Fatal("ticketing hilang")
	}
	want := amqp.Table{"x-queue-type": "quorum", "x-delivery-limit": int32(5), "x-dead-letter-exchange": ExchangeDLX,
		"x-dead-letter-routing-key": QueueTicketing, "x-dead-letter-strategy": "at-least-once",
		"x-overflow": "reject-publish", "x-max-length": int32(100000), "x-consumer-timeout": int32(300000)}
	for k, v := range want {
		if q.Args[k] != v {
			t.Errorf("ticketing %s = %v, mau %v", k, q.Args[k], v)
		}
	}
	if c := findQueue(top, QueueCertificates); c.Args["x-consumer-timeout"] != int32(600000) {
		t.Errorf("certificates timeout = %v", c.Args["x-consumer-timeout"])
	}
	for _, spec := range MainQueues {
		if findQueue(top, DLQName(spec.Name)) == nil || !hasBinding(top, DLQName(spec.Name), ExchangeDLX, spec.Name) {
			t.Errorf("DLQ %s tidak lengkap", spec.Name)
		}
		if !hasBinding(top, spec.Name, ExchangeRequeue, "*."+spec.Name) {
			t.Errorf("requeue binding %s hilang", spec.Name)
		}
		for _, k := range spec.Bindings {
			if !hasBinding(top, spec.Name, ExchangeEvents, k) {
				t.Errorf("binding %s<-%s hilang", spec.Name, k)
			}
		}
	}
	if !hasBinding(top, QueueCertificates, ExchangeEvents, "certificate.extra") {
		t.Error("binding tambahan consumer tidak ikut")
	}
	if !hasBinding(top, QueueNotificationsAuth, ExchangeEvents, "auth.*") || !hasBinding(top, QueueAbsensiSync, ExchangeEvents, "user.erased") {
		t.Error("binding auth.*/user.erased hilang")
	}
	// OTP dipisah dari email massal: auth.* tidak lagi masuk notifications dan dilepas saat deklarasi.
	if hasBinding(top, QueueNotifications, ExchangeEvents, "auth.*") {
		t.Error("auth.* masih di-bind ke notifications")
	}
	if len(top.Unbindings) != 1 || top.Unbindings[0] != (BindingDecl{Queue: QueueNotifications, Exchange: ExchangeEvents, Key: "auth.*"}) {
		t.Errorf("unbindings = %+v", top.Unbindings)
	}
	if na := findQueue(top, QueueNotificationsAuth); na == nil || na.Args["x-consumer-timeout"] != int32(300000) ||
		na.Args["x-dead-letter-routing-key"] != QueueNotificationsAuth || !hasBinding(top, QueueNotificationsAuth, ExchangeRequeue, "*."+QueueNotificationsAuth) {
		t.Errorf("notifications-auth tidak lengkap: %+v", na)
	}
	// Argumen antrean notifications tidak berubah (redeclare dengan argumen lain = PRECONDITION_FAILED).
	if n := findQueue(top, QueueNotifications); n.Args["x-consumer-timeout"] != int32(300000) || n.Args["x-max-length"] != int32(100000) ||
		n.Args["x-delivery-limit"] != int32(5) || len(n.Args) != len(want) {
		t.Errorf("argumen notifications berubah: %+v", n.Args)
	}
	for _, name := range []string{"15m", "1h"} {
		q := findQueue(top, "eventbem.retry."+name)
		if q == nil || q.Args["x-dead-letter-exchange"] != ExchangeRequeue || !hasBinding(top, q.Name, ExchangeRetry, name+".*") {
			t.Errorf("antrean tunda %s = %+v", name, q)
		}
	}
	if q := findQueue(top, "eventbem.retry.1h"); q.Args["x-message-ttl"] != int32(3600000) {
		t.Errorf("TTL 1h = %v", q.Args["x-message-ttl"])
	}
	// Consumer yang masih meminta binding lama: tidak dilepas.
	keep := BuildTopology(DefaultRetryTiers(), []Consumer{{Queue: QueueNotifications, Bindings: []string{"auth.*"}}})
	if len(keep.Unbindings) != 0 {
		t.Errorf("binding yang masih dipakai ikut dilepas: %+v", keep.Unbindings)
	}
	r := findQueue(top, "eventbem.retry.1m")
	if r == nil || r.Args["x-message-ttl"] != int32(60000) || r.Args["x-dead-letter-exchange"] != ExchangeRequeue {
		t.Fatalf("tier 1m = %+v", r)
	}
	if _, ok := r.Args["x-dead-letter-routing-key"]; ok {
		t.Error("tier retry tidak boleh mengganti routing key")
	}
	if !hasBinding(top, "eventbem.retry.10s", ExchangeRetry, "10s.*") || !hasBinding(top, QueueUnroutable, ExchangeUnroutable, "") {
		t.Error("binding retry/unroutable hilang")
	}
}

func TestRetryTiersFromEnv(t *testing.T) {
	get := func(v string) func(string) string { return func(string) string { return v } }
	tiers := RetryTiersFromEnv(get("1s, 2s,3s"))
	if tiers[0].TTL != time.Second || tiers[2].TTL != 3*time.Second || tiers[1].Name != "1m" {
		t.Fatalf("tiers = %+v", tiers)
	}
	for _, bad := range []string{"", "1s,2s", "x,y,z", "0s,1s,2s"} {
		if got := RetryTiersFromEnv(get(bad)); got[0].TTL != 10*time.Second {
			t.Errorf("%q: %+v", bad, got)
		}
	}
	if TierFor(tiers, 0).Name != "10s" || TierFor(tiers, 2).Name != "10m" || TierFor(tiers, 9).Name != "10m" {
		t.Fatal("TierFor")
	}
}

func TestDelayLines(t *testing.T) {
	lines := DelayLines(DefaultRetryTiers(), DefaultDeferTiers())
	var names []string
	for _, l := range lines {
		names = append(names, l.Name)
	}
	if strings.Join(names, ",") != "10s,1m,10m,15m,1h" {
		t.Fatalf("lines = %v", names)
	}
	for wait, want := range map[time.Duration]string{
		0: "10s", 30 * time.Second: "1m", time.Minute: "1m", 3 * time.Minute: "10m", 12 * time.Minute: "15m",
		40 * time.Minute: "1h", 5 * time.Hour: "1h",
	} {
		if got := DelayFor(lines, wait).Name; got != want {
			t.Errorf("DelayFor(%s) = %s mau %s", wait, got, want)
		}
	}
	// Nama ganda dengan tier retry dibuang (tier retry menang).
	if got := DelayLines(DefaultRetryTiers(), []RetryTier{{"1m", time.Hour}}); len(got) != 3 || got[1].TTL != time.Minute {
		t.Fatalf("dedupe = %+v", got)
	}
}

func TestDeferHeaders(t *testing.T) {
	err := Defer(errors.New("kuota email habis"), 15*time.Minute)
	if w, ok := DeferWait(err); !ok || w != 15*time.Minute || !IsDeferred(err) || IsPermanent(err) {
		t.Fatalf("Defer = %v %v", w, ok)
	}
	if IsDeferred(errors.New("x")) || Defer(nil, time.Second) != nil {
		t.Fatal("Defer(nil)/galat biasa")
	}
	since := time.Unix(1_760_000_000, 0)
	h := DeferHeaders(amqp.Table{HeaderAttempt: int32(1), HeaderRequestID: "r1", "x-death": []any{"a"}}, 1, QueueNotifications, since, err)
	if h[HeaderAttempt] != int32(1) || h[HeaderDeferCount] != int32(1) || h[HeaderDeferSince] != since.Unix() || h[HeaderRequestID] != "r1" {
		t.Fatalf("headers = %v", h)
	}
	if _, ok := h["x-death"]; ok {
		t.Fatal("x-death harus dibuang")
	}
	h2 := DeferHeaders(h, 1, QueueNotifications, deferSince(h), err)
	if h2[HeaderDeferCount] != int32(2) || !deferSince(h2).Equal(since) {
		t.Fatalf("penundaan kedua = %v", h2)
	}
	// Requeue manual (err nil) memulai jatah tunda baru.
	h3 := CopyHeaders(h2, 0, QueueNotifications, nil)
	if _, ok := h3[HeaderDeferSince]; ok || h3[HeaderDeferCount] != nil {
		t.Fatalf("requeue manual masih membawa jejak tunda: %v", h3)
	}
}

func TestDecide(t *testing.T) {
	transient := errors.New("absensi 503")
	cases := []struct {
		err     error
		attempt int
		want    Outcome
	}{
		{nil, 0, OutcomeAck},
		{transient, 0, OutcomeRetry},
		{transient, 2, OutcomeRetry},
		{transient, 3, OutcomeDead},
		{Permanent(transient), 0, OutcomeDead},
		{Defer(transient, time.Minute), 0, OutcomeDefer},
		{Defer(transient, time.Minute), 3, OutcomeDefer}, // penundaan tidak memakan jatah percobaan
	}
	for _, c := range cases {
		if got := Decide(c.err, c.attempt); got != c.want {
			t.Errorf("Decide(%v,%d) = %v mau %v", c.err, c.attempt, got, c.want)
		}
	}
}

// Tier panjang (BL-74): consumer email mendapat percobaan tambahan lewat antrean
// tunda 1 jam setelah MaxAttempts; galat permanen tetap langsung ke DLQ.
func TestDecideLongRetries(t *testing.T) {
	transient := errors.New("smtp 421")
	cases := []struct {
		err           error
		attempt, long int
		want          Outcome
	}{
		{transient, 2, 6, OutcomeRetry},
		{transient, 3, 6, OutcomeLongRetry},
		{transient, 8, 6, OutcomeLongRetry},
		{transient, 9, 6, OutcomeDead},
		{transient, 3, 0, OutcomeDead},
		{Permanent(transient), 3, 6, OutcomeDead},
		{Defer(transient, time.Minute), 9, 6, OutcomeDefer},
	}
	for _, c := range cases {
		if got := DecideFor(c.err, c.attempt, c.long); got != c.want {
			t.Errorf("DecideFor(%v,%d,%d) = %v mau %v", c.err, c.attempt, c.long, got, c.want)
		}
	}
	if l := DelayFor(DelayLines(DefaultRetryTiers(), DefaultDeferTiers()), LongRetryWait); l.Name != "1h" {
		t.Fatalf("tier panjang = %s, mau antrean tunda 1h yang sudah ada", l.Name)
	}
}

func TestCopyHeadersAndSanitize(t *testing.T) {
	orig := amqp.Table{"x-death": []any{"a"}, "x-first-death-reason": "rejected", HeaderRequestID: "req-1", HeaderAttempt: int32(1)}
	h := CopyHeaders(orig, 2, QueueTicketing, errors.New("gagal kirim ke budi@gmail.com kode 123456"))
	if _, ok := h["x-death"]; ok {
		t.Fatal("x-death harus dibuang")
	}
	if h[HeaderAttempt] != int32(2) || h[HeaderOriginQueue] != QueueTicketing || h[HeaderRequestID] != "req-1" {
		t.Fatalf("headers = %v", h)
	}
	last := h[HeaderLastError].(string)
	if strings.Contains(last, "budi@") || strings.Contains(last, "123456") {
		t.Fatalf("PII bocor: %s", last)
	}
	if long := SanitizeError(errors.New(strings.Repeat("x", 500))); len(long) != 200 {
		t.Fatalf("panjang = %d", len(long))
	}
	if _, ok := CopyHeaders(h, 0, QueueTicketing, nil)[HeaderLastError]; ok {
		t.Fatal("requeue manual harus menghapus eb-last-error")
	}
}

func TestMessageFromDelivery(t *testing.T) {
	m, err := MessageFromDelivery(amqp.Delivery{MessageId: "id1", RoutingKey: "10s.ticketing", Type: "ticket.requested",
		CorrelationId: "reg1", Headers: amqp.Table{HeaderAttempt: int32(2), HeaderRequestID: "r1"},
		Body: []byte(`{"registration_id":"abc"}`)})
	if err != nil || m.Type != "ticket.requested" || m.Attempt != 2 || m.RequestID != "r1" || m.PayloadString("registration_id") != "abc" {
		t.Fatalf("m = %+v err %v", m, err)
	}
	if m, _ := MessageFromDelivery(amqp.Delivery{MessageId: "x", RoutingKey: "ticket.issued"}); m.Type != "ticket.issued" || m.Payload == nil {
		t.Fatalf("fallback rk: %+v", m)
	}
	if _, err := MessageFromDelivery(amqp.Delivery{MessageId: "x", Body: []byte("[1]")}); err == nil {
		t.Fatal("payload bukan objek harus galat")
	}
	if _, err := MessageFromDelivery(amqp.Delivery{}); err == nil {
		t.Fatal("tanpa message_id harus galat")
	}
	if !IsMainQueue(QueueAbsensiSync) || IsMainQueue("eventbem.unroutable") {
		t.Fatal("IsMainQueue")
	}
}

func TestBreaker(t *testing.T) {
	b := &Breaker{Threshold: 3}
	if b.Record(true) || b.Record(true) {
		t.Fatal("belum mencapai ambang")
	}
	if !b.Record(true) {
		t.Fatal("galat ke-3 harus membuka breaker")
	}
	if !b.Record(true) {
		t.Fatal("probe gagal (half-open) harus langsung membuka lagi")
	}
	if b.Record(false) {
		t.Fatal("sukses menutup breaker")
	}
	if b.Record(true) || b.Record(true) {
		t.Fatal("setelah tertutup, ambang penuh berlaku lagi")
	}
}

// Notifikasi siap produksi hanya menambah routing key di antrean notifications
// (argumen antrean tidak berubah, diperiksa TestBuildTopology).
func TestNotificationBindingsAdditive(t *testing.T) {
	top := BuildTopology(DefaultRetryTiers(), nil)
	for _, k := range []string{"pass.registered", "certificate.issued", "certificate.reissued", "payment.expired", "user.erased",
		"payment.pending", "payment.received", "payment.reminder_due", "refund.*", "event.cancelled", "event.rescheduled",
		"event.venue_changed", "notify.event_changed", "notify.event_cancelled", "notify.ticket_resend",
		"notify.event_reminder", "notify.announcement", "notify.announcement_email"} {
		if !hasBinding(top, QueueNotifications, ExchangeEvents, k) {
			t.Errorf("binding notifications<-%s hilang", k)
		}
	}
	// Event baru tidak bocor ke antrean lain (mis. event.cancelled ke certificates).
	for _, b := range top.Bindings {
		if b.Exchange != ExchangeEvents || b.Queue == QueueNotifications {
			continue
		}
		if strings.HasPrefix(b.Key, "refund.") || strings.HasPrefix(b.Key, "notify.") || strings.HasPrefix(b.Key, "payment.") ||
			b.Key == "event.cancelled" || b.Key == "event.rescheduled" || b.Key == "event.venue_changed" {
			t.Errorf("binding %s<-%s tidak diharapkan", b.Queue, b.Key)
		}
	}
}
