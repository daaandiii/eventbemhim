// Command worker adalah biner pemroses latar Eventbemhim.
//
// Subcommand:
//
//	(tanpa arg) | run   listener internal HEALTH_ADDR (default :8081) /healthz /metrics, menunggu sinyal
//	healthcheck         GET http://127.0.0.1:<port>/healthz, exit 0 bila 200
//	rabbit-init         membuat vhost/user RabbitMQ lewat management API (idempoten)
//	mailtest [-to a]    kirim satu email uji (default ADMIN_EMAILS pertama) dengan env worker:
//	                    docker compose exec worker /app/worker mailtest -to alamat@gmail.com
package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/monitor"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/rabbitinit"
	"github.com/daaandiii/eventbemhim/backend/internal/workerapp"
)

const usage = `Pemakaian: worker [run | healthcheck | rabbit-init | ` + mailer.MailtestUsage + `]`

func main() {
	os.Exit(runCmd(os.Args[1:]))
}

func runCmd(args []string) int {
	cmd := "run"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "run":
		return run()
	case "healthcheck":
		port := platform.PortFromAddr(os.Getenv("HEALTH_ADDR"), "8081")
		if err := platform.Healthcheck(port); err != nil {
			fmt.Fprintln(os.Stderr, "healthcheck gagal:", err)
			return 1
		}
		return 0
	case "rabbit-init":
		return rabbitInit()
	case "mailtest":
		return mailtest(args[1:])
	case "-h", "--help", "help":
		fmt.Println(usage)
		return 0
	default:
		fmt.Fprintln(os.Stderr, "subcommand tidak dikenal:", cmd)
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
}

func rabbitInit() int {
	log := platform.NewLogger(os.Stdout, "rabbit-init")
	cfg, err := rabbitinit.FromEnv(os.Getenv)
	if err != nil {
		log.Error("konfigurasi tidak valid", slog.String("error", err.Error()))
		return 1
	}
	ctx, cancel := platform.SignalContext()
	defer cancel()
	if err := rabbitinit.Run(ctx, log, cfg); err != nil {
		log.Error("rabbit-init gagal", slog.String("error", err.Error()))
		return 1
	}
	log.Info("rabbit-init selesai")
	return 0
}

// mailtest mengirim satu email uji lewat jalur kirim biasa (allowlist, batas
// total, kuota, throttle) dengan env worker yang sedang dipakai.
func mailtest(args []string) int {
	log := platform.NewLogger(os.Stdout, "mailtest")
	ctx, cancel := platform.SignalContext()
	defer cancel()
	if err := mailer.RunMailtestArgs(ctx, args, os.Getenv, log); err != nil {
		log.Error("mailtest gagal", slog.String("error", err.Error()))
		return 1
	}
	return 0
}

func run() int {
	log := platform.NewLogger(os.Stdout, "worker")
	cfg, err := platform.Load(platform.ServiceWorker, os.Getenv)
	if err != nil {
		log.Error("konfigurasi tidak valid", slog.String("error", err.Error()))
		return 1
	}
	ctx, cancel := platform.SignalContext()
	defer cancel()

	pool, err := platform.ConnectDB(ctx, log, cfg.DatabaseURL, 6, 60*time.Second)
	if err != nil {
		log.Error("gagal start", slog.String("error", err.Error()))
		return 1
	}
	defer pool.Close()

	// AUDIT_HMAC_KEY wajib (plan-delta §8): tolak start bila kosong/tidak valid.
	keys, err := audit.ParseKeys(os.Getenv("AUDIT_HMAC_KEY"))
	if err != nil {
		log.Error("AUDIT_HMAC_KEY tidak valid", slog.String("error", err.Error()))
		return 1
	}
	d := deps.Deps{
		Cfg:   *cfg,
		Log:   log,
		DB:    db.New(pool, audit.NewChain(keys, log), log),
		Clock: deps.SystemClock{},
		HTTP:  &http.Client{Timeout: 15 * time.Second},
	}
	if d.Absensi, err = deps.AbsensiFromEnv(os.Getenv, d.HTTP); err != nil {
		log.Error("konfigurasi Absensi tidak valid", slog.String("error", err.Error()))
		return 1
	}

	jobsDone := make(chan error, 1)
	go func() {
		err := workerapp.Start(ctx, d)
		if err != nil {
			cancel() // job gagal: hentikan listener agar kontainer di-restart
		}
		jobsDone <- err
	}()

	srv := platform.NewHTTPServer(cfg.HealthAddr, newHealthMux(), log)
	log.Info("worker siap; menunggu sinyal berhenti")
	code := 0
	if err := platform.Serve(ctx, srv, log); err != nil {
		log.Error("listener internal berhenti dengan error", slog.String("error", err.Error()))
		code = 1
	}
	cancel()
	if err := <-jobsDone; err != nil {
		log.Error("job worker berhenti dengan error", slog.String("error", err.Error()))
		code = 1
	}
	log.Info("worker berhenti")
	return code
}

func newHealthMux() http.Handler {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	reg.MustRegister(outbox.Collectors()...)
	reg.MustRegister(mailer.Collectors()...)
	reg.MustRegister(monitor.Collectors()...)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"status":"ok","service":"worker"}` + "\n"))
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg}))
	return mux
}
