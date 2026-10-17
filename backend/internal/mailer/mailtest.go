package mailer

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// MailtestUsage adalah ringkasan pemakaian subcommand mailtest.
const MailtestUsage = "mailtest [-to alamat]"

// RunMailtest mengirim satu email uji ke alamat pertama ADMIN_EMAILS lewat
// jalur kirim biasa (allowlist, MAIL_SMTP_MAX_SENDS, kuota, domain cadangan,
// dan throttle tetap berlaku). Dipanggil subcommand "api mailtest". Log hanya
// memuat alamat yang dimasking.
func RunMailtest(ctx context.Context, get platform.Getenv, log *slog.Logger) error {
	return RunMailtestArgs(ctx, nil, get, log)
}

// RunMailtestArgs sama dengan RunMailtest dengan argumen baris perintah:
// -to alamat mengirim ke alamat itu (mis. uji Gmail, Outlook, dan email
// kampus setelah mode terbuka diaktifkan) alih-alih ADMIN_EMAILS pertama.
func RunMailtestArgs(ctx context.Context, args []string, get platform.Getenv, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	fs := flag.NewFlagSet("mailtest", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	toFlag := fs.String("to", "", "alamat tujuan email uji")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("argumen tidak valid (%s); pemakaian: %s", err.Error(), MailtestUsage)
	}
	if fs.NArg() > 0 {
		return errors.New("argumen tidak dikenal; pemakaian: " + MailtestUsage)
	}
	to := strings.TrimSpace(*toFlag)
	if to != "" {
		parsed, err := mail.ParseAddress(to)
		if err != nil {
			return errors.New("alamat -to tidak valid")
		}
		to = parsed.Address
	}
	cfg, err := ConfigFromEnv(get)
	if err != nil {
		return err
	}
	if to == "" {
		for _, part := range strings.Split(get("ADMIN_EMAILS"), ",") {
			if p := strings.TrimSpace(part); p != "" {
				to = p
				break
			}
		}
	}
	if to == "" {
		return errors.New("variabel wajib hilang: ADMIN_EMAILS (atau berikan -to alamat)")
	}
	dsn := platform.Secret(strings.TrimSpace(get("DATABASE_URL")))
	if dsn.IsZero() {
		return errors.New("variabel wajib hilang: DATABASE_URL")
	}
	LogMode(log, cfg)
	pool, err := platform.ConnectDB(ctx, log, dsn, 2, 30*time.Second)
	if err != nil {
		return err
	}
	defer pool.Close()
	m := New(cfg, pool, log)
	key := "mailtest:" + time.Now().UTC().Format("20060102T150405.000")
	res, err := m.Send(ctx, Email{
		Template:  TplMailtest,
		To:        to,
		DedupeKey: key,
	})
	var de *DeferredError
	if errors.As(err, &de) {
		// Kunci uji unik per jalankan dan tidak ada yang mengulangnya: baris deferred
		// ditutup (suppressed/stale) agar tidak dihitung email bermasalah selamanya.
		if derr := m.DropDeferred(context.WithoutCancel(ctx), key); derr != nil {
			log.Warn("gagal menutup baris email uji yang ditunda", slog.String("error", derr.Error()))
		}
		return fmt.Errorf("email uji ditunda karena kuota (%s); coba lagi setelah kuota tersedia", de.Reason)
	}
	if err != nil {
		return err
	}
	log.Info("mailtest selesai", slog.String("to", MaskEmail(to)), slog.String("delivery", cfg.Delivery),
		slog.String("status", res.Status), slog.String("reason", res.Reason))
	if res.Status != StatusSent {
		return fmt.Errorf("email uji tidak dikirim (%s)", res.Reason)
	}
	return nil
}
