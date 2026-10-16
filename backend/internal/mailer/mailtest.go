package mailer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// RunMailtest mengirim satu email uji ke alamat pertama ADMIN_EMAILS lewat
// jalur kirim biasa (allowlist, MAIL_SMTP_MAX_SENDS, domain cadangan, dan
// throttle tetap berlaku). Dipanggil subcommand "api mailtest" (wiring cmd
// milik A1b). Log hanya memuat alamat yang dimasking.
func RunMailtest(ctx context.Context, get platform.Getenv, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	cfg, err := ConfigFromEnv(get)
	if err != nil {
		return err
	}
	var admin string
	for _, part := range strings.Split(get("ADMIN_EMAILS"), ",") {
		if p := strings.TrimSpace(part); p != "" {
			admin = p
			break
		}
	}
	if admin == "" {
		return errors.New("variabel wajib hilang: ADMIN_EMAILS")
	}
	dsn := platform.Secret(strings.TrimSpace(get("DATABASE_URL")))
	if dsn.IsZero() {
		return errors.New("variabel wajib hilang: DATABASE_URL")
	}
	pool, err := platform.ConnectDB(ctx, log, dsn, 2, 30*time.Second)
	if err != nil {
		return err
	}
	defer pool.Close()
	m := New(cfg, pool, log)
	res, err := m.Send(ctx, Email{
		Template:  TplMailtest,
		To:        admin,
		DedupeKey: "mailtest:" + time.Now().UTC().Format("20060102T150405"),
	})
	if err != nil {
		return err
	}
	log.Info("mailtest selesai", slog.String("to", MaskEmail(admin)), slog.String("delivery", cfg.Delivery),
		slog.String("status", res.Status), slog.String("reason", res.Reason))
	if res.Status != "sent" {
		return fmt.Errorf("email uji tidak dikirim (%s)", res.Reason)
	}
	return nil
}
