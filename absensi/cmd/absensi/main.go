// Command absensi adalah sistem mitra "Absensi QR" yang terpisah dari core
// Eventbemhim: modul Go sendiri, DB sendiri (absensi-db), dan hanya
// berkomunikasi dengan core lewat REST dan webhook.
//
// Subcommand:
//
//	absensi [serve]      jalankan migrasi goose lalu server HTTP (default :8080)
//	absensi healthcheck  GET http://127.0.0.1:<port>/healthz, exit 0 bila 200
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/daaandiii/eventbemhim/absensi/internal/httpapi"
	"github.com/daaandiii/eventbemhim/absensi/internal/platform"
	"github.com/daaandiii/eventbemhim/absensi/internal/service"
	"github.com/daaandiii/eventbemhim/absensi/internal/store"
	"github.com/daaandiii/eventbemhim/absensi/internal/webhook"
	"github.com/daaandiii/eventbemhim/absensi/web"
)

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "serve":
		return serve(getenv, stdout, stderr)
	case "healthcheck":
		return healthcheck(getenv, stderr)
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "perintah tidak dikenal: %q\n\n", cmd)
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Pemakaian: absensi [perintah]

Perintah:
  serve        jalankan migrasi DB lalu server HTTP (bawaan)
  healthcheck  cek GET /healthz lokal, exit 0 bila sehat
  help         tampilkan bantuan ini
`)
}

func serve(getenv func(string) string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serveContext(ctx, getenv, stdout, stderr)
}

// serveContext menjalankan migrasi, bootstrap klien core, dispatcher webhook,
// dan server HTTP sampai ctx selesai.
func serveContext(ctx context.Context, getenv func(string) string, stdout, stderr io.Writer) int {
	cfg, err := platform.LoadConfig(getenv)
	if err != nil {
		fmt.Fprintf(stderr, "konfigurasi tidak valid:\n%v\n", err)
		return 1
	}
	logger := platform.NewLogger(stdout, cfg.LogLevel)
	slog.SetDefault(logger)

	if err := store.Migrate(ctx, cfg.MigrateDSN(), logger); err != nil {
		logger.Error("migrasi gagal", slog.String("error", err.Error()))
		return 1
	}
	pool, err := store.OpenPool(ctx, cfg.DatabaseURL.Reveal(), logger)
	if err != nil {
		logger.Error("koneksi DB gagal", slog.String("error", err.Error()))
		return 1
	}
	defer pool.Close()

	svc := service.New(pool, logger)
	if cfg.CoreClientConfigured() {
		if err := svc.BootstrapCoreClient(ctx, service.CoreClientConfig{
			APIKey:         cfg.APIKey.Reveal(),
			WebhookURL:     cfg.CoreWebhookURL,
			WebhookSecret:  cfg.WebhookSecret.Reveal(),
			PreviousSecret: cfg.WebhookSecretPrevious.Reveal(),
		}); err != nil {
			logger.Error("bootstrap klien core gagal", slog.String("error", err.Error()))
			return 1
		}
	} else {
		logger.Warn("klien core belum dikonfigurasi: endpoint ber-API key akan menolak semua permintaan")
	}

	dispatcher := webhook.NewDispatcher(pool, logger, webhook.DefaultSchedule().Scaled(cfg.WebhookRetryDivisor))
	svc.OnScan = dispatcher.Wake
	dispatcherCtx, stopDispatcher := context.WithCancel(ctx)
	dispatcherDone := make(chan struct{})
	go func() {
		defer close(dispatcherDone)
		dispatcher.Run(dispatcherCtx)
	}()
	defer func() {
		stopDispatcher()
		<-dispatcherDone
	}()

	h := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: pool, Static: web.Static(), Svc: svc, TrustedProxies: cfg.TrustedProxies})
	srv := platform.NewHTTPServer(cfg.HTTPAddr, h, logger)
	logger.Info("absensi siap",
		slog.String("addr", cfg.HTTPAddr),
		slog.Bool("core_webhook_configured", cfg.CoreWebhookURL != ""),
		slog.Bool("webhook_secret_configured", cfg.WebhookSecret.IsSet()),
		slog.Bool("api_key_configured", cfg.APIKey.IsSet()),
		slog.Int("webhook_retry_divisor", cfg.WebhookRetryDivisor))
	if err := platform.RunServer(ctx, srv, logger); err != nil {
		logger.Error("server berhenti dengan galat", slog.String("error", err.Error()))
		return 1
	}
	logger.Info("absensi berhenti")
	return 0
}

func healthcheck(getenv func(string) string, stderr io.Writer) int {
	url, err := platform.HealthcheckURL(getenv("HTTP_ADDR"))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := platform.Healthcheck(context.Background(), url); err != nil {
		fmt.Fprintf(stderr, "tidak sehat: %v\n", err)
		return 1
	}
	return 0
}
