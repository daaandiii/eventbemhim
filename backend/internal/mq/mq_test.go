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
	if !hasBinding(top, QueueNotifications, ExchangeEvents, "auth.*") || !hasBinding(top, QueueAbsensiSync, ExchangeEvents, "user.erased") {
		t.Error("binding auth.*/user.erased hilang")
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
	}
	for _, c := range cases {
		if got := Decide(c.err, c.attempt); got != c.want {
			t.Errorf("Decide(%v,%d) = %v mau %v", c.err, c.attempt, got, c.want)
		}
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
