package mq

import (
	"context"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Broker adalah sambungan worker ke RabbitMQ: 2 koneksi (publish, consume),
// topologi dideklarasikan tiap kali tersambung.
type Broker struct {
	PubConn    *Conn
	ConConn    *Conn
	Publisher  *Publisher
	Tiers      []RetryTier
	DeferTiers []RetryTier
	Topology   Topology
	Log        *slog.Logger
	// Breaker consumer (0 = default Runner: 5 galat beruntun, jeda 30 dtk).
	BreakerThreshold int
	BreakerCooldown  time.Duration
	// MaxDeferAge batas total penundaan pesan (0 = default MaxDeferAge).
	MaxDeferAge time.Duration
}

// OpenBroker memulai supervisor kedua koneksi (non-blok) dengan tier tunda
// default. url kosong menghasilkan Broker yang tidak terkonfigurasi
// (Configured() false).
func OpenBroker(ctx context.Context, url string, tiers []RetryTier, consumers []Consumer, log *slog.Logger) *Broker {
	return OpenBrokerWith(ctx, url, tiers, DefaultDeferTiers(), consumers, log)
}

// OpenBrokerWith sama dengan OpenBroker dengan tier tunda eksplisit.
func OpenBrokerWith(ctx context.Context, url string, tiers, deferTiers []RetryTier, consumers []Consumer, log *slog.Logger) *Broker {
	if log == nil {
		log = slog.Default()
	}
	if len(tiers) == 0 {
		tiers = DefaultRetryTiers()
	}
	if len(deferTiers) == 0 {
		deferTiers = DefaultDeferTiers()
	}
	b := &Broker{Tiers: tiers, DeferTiers: deferTiers, Topology: BuildTopologyWith(tiers, deferTiers, consumers), Log: log}
	declare := func(conn *amqp.Connection) error {
		ch, err := conn.Channel()
		if err != nil {
			return err
		}
		defer ch.Close()
		return Declare(ch, b.Topology)
	}
	b.PubConn = Dial(ctx, url, "eventbemhim-worker-publish", log, declare)
	b.ConConn = Dial(ctx, url, "eventbemhim-worker-consume", log, declare)
	b.Publisher = NewPublisher(b.PubConn)
	return b
}

// Configured melaporkan apakah AMQP_URL terisi.
func (b *Broker) Configured() bool { return b.PubConn.Configured() }

// RunConsumers menjalankan consumer sampai ctx selesai.
func (b *Broker) RunConsumers(ctx context.Context, cs []Consumer) error {
	if !b.Configured() {
		b.Log.Warn("AMQP_URL kosong: consumer tidak dijalankan")
		<-ctx.Done()
		return nil
	}
	r := &Runner{Consume: b.ConConn, Publish: b.Publisher, Tiers: b.Tiers, DeferTiers: b.DeferTiers, Log: b.Log,
		BreakerThreshold: b.BreakerThreshold, BreakerCooldown: b.BreakerCooldown, MaxDeferAge: b.MaxDeferAge}
	return r.Run(ctx, cs)
}
