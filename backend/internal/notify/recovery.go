package notify

import (
	"context"
	"log/slog"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
)

// EmailRecoveryInterval adalah jeda job pemulihan status sending (BL-74).
const EmailRecoveryInterval = 5 * time.Minute

// DeferredExpireAfter: umur baris email_log deferred yang ditutup menjadi
// failed/defer_expired. Lebih panjang dari mq.MaxDeferAge (batas penundaan
// pesan sebelum DLQ) agar pesan yang masih beredar tidak ikut ditutup.
const DeferredExpireAfter = mq.MaxDeferAge + time.Hour

// RunEmailRecovery menutup baris email_log berstatus sending yang macet lebih
// dari mailer.SendingRecoverAfter (worker berhenti di tengah kirim dan pesannya
// tidak kembali) menjadi failed/interrupted, serta baris deferred yang lebih tua
// dari DeferredExpireAfter menjadi failed/defer_expired, tiap EmailRecoveryInterval sampai
// ctx selesai. Pesan yang masih beredar tetap dikirim ulang oleh consumer
// setelah mailer.SendingStaleAfter. Galat satu putaran hanya dicatat.
func RunEmailRecovery(ctx context.Context, d deps.Deps) error {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	if d.DB == nil {
		<-ctx.Done()
		return nil
	}
	t := time.NewTicker(EmailRecoveryInterval)
	defer t.Stop()
	for {
		n, err := mailer.RecoverSending(ctx, d.DB.Pool, mailer.SendingRecoverAfter)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Warn("pemulihan email sending gagal", slog.String("error", err.Error()))
		case n > 0:
			log.Warn("email macet di status sending ditutup (interrupted)", slog.Int64("jumlah", n))
		}
		n, err = mailer.ExpireDeferred(ctx, d.DB.Pool, DeferredExpireAfter)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Warn("penutupan email deferred kedaluwarsa gagal", slog.String("error", err.Error()))
		case n > 0:
			log.Warn("email deferred melewati batas penundaan ditutup (defer_expired)", slog.Int64("jumlah", n))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}
