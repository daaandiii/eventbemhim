// Package workerapp merangkai semua job latar dan consumer worker.
package workerapp

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"

	"github.com/daaandiii/eventbemhim/backend/internal/absensisync"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/certificate"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/monitor"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/retention"
	"github.com/daaandiii/eventbemhim/backend/internal/ticketing"
)

// Consumers mengembalikan daftar consumer worker.
func Consumers(d deps.Deps) []mq.Consumer {
	return []mq.Consumer{
		ticketing.Consumer(d),
		absensisync.Consumer(d),
		notify.Consumer(d),
		notify.AuthConsumer(d), // email akun/OTP di antrean sendiri (BL-16)
		certificate.Consumer(d),
	}
}

// OpenBroker membuka 2 koneksi RabbitMQ worker (publish, consume) dari
// AMQP_URL; tier retry dari MQ_RETRY_TTLS, antrean tunda kuota email default
// (15m, 1h). Variabel agar bisa diganti di tes.
var OpenBroker = func(ctx context.Context, d deps.Deps, cs []mq.Consumer) *mq.Broker {
	return mq.OpenBroker(ctx, d.Cfg.AMQPURL.Reveal(), mq.RetryTiersFromEnv(os.Getenv), cs, d.Log)
}

// RunConsumers menjalankan consumer lewat runner paket mq (Ack setelah
// commit, retry tier, permanen ke DLX).
var RunConsumers = func(ctx context.Context, b *mq.Broker, cs []mq.Consumer) error {
	return b.RunConsumers(ctx, cs)
}

// relayPublisher mengembalikan publisher relay; nil bila AMQP belum diisi.
func relayPublisher(b *mq.Broker) outbox.Publisher {
	if !b.Configured() {
		return nil
	}
	return mq.OutboxPublisher{P: b.Publisher}
}

// Start menjalankan semua job sampai ctx selesai. Error satu job dicatat dan
// membatalkan job lain; Start mengembalikan error pertama.
func Start(ctx context.Context, d deps.Deps) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	cs := Consumers(d)
	broker := OpenBroker(ctx, d, cs)
	jobs := map[string]func(context.Context) error{
		"outbox_relay":       func(ctx context.Context) error { return outbox.RunRelay(ctx, d.DB.Pool, relayPublisher(broker), log) },
		"consumers":          func(ctx context.Context) error { return RunConsumers(ctx, broker, cs) },
		"payment_sweeper":    func(ctx context.Context) error { return payment.RunSweeper(ctx, d) },
		"payment_reconciler": func(ctx context.Context) error { return payment.RunReconciler(ctx, d) }, // rekonsiliasi harian (BL-58, jalur B)
		"absensi_sweeper":    func(ctx context.Context) error { return absensisync.RunSweeper(ctx, d) },
		"certificate_close":  func(ctx context.Context) error { return certificate.RunAutoClose(ctx, d) },
		"audit_checkpointer": func(ctx context.Context) error { return audit.RunCheckpointer(ctx, d.DB.Pool, log) },
		"auth_cleanup":       func(ctx context.Context) error { return auth.RunCleanup(ctx, d) },
		"monitor":            func(ctx context.Context) error { return monitor.Run(ctx, d) },
		"payment_reminder":   func(ctx context.Context) error { return notify.RunPaymentReminders(ctx, d) },
		"event_reminder":     func(ctx context.Context) error { return notify.RunEventReminders(ctx, d) }, // H-1/H-0 (BL-43)
		"email_recovery":     func(ctx context.Context) error { return notify.RunEmailRecovery(ctx, d) },  // status sending macet (BL-74)
		"retention":          func(ctx context.Context) error { return retention.Run(ctx, d) },
	}
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	for name, job := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := job(ctx)
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Error("job worker berhenti dengan error", slog.String("job", name), slog.String("error", err.Error()))
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				cancel()
			}
		}()
	}
	wg.Wait()
	return firstErr
}
