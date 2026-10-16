// Command api adalah biner core Eventbemhim.
//
// Subcommand:
//
//	(tanpa arg) | serve     menjalankan HTTP API di HTTP_ADDR (default :8080)
//	migrate [up|status]     migrasi goose dengan DATABASE_URL_OWNER
//	healthcheck             GET http://127.0.0.1:<port>/healthz, exit 0 bila 200
//	config check            mencetak NAMA variabel yang hilang/tidak valid
//	mailtest                kirim satu email uji ke ADMIN_EMAILS pertama (mailer.RunMailtest)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/daaandiii/eventbemhim/backend/internal/app"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auditapi"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
	"github.com/daaandiii/eventbemhim/backend/migrations"
)

const usage = `Pemakaian: api [serve | migrate [up|status] | healthcheck | config check | mailtest]`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "serve":
		return serve()
	case "migrate":
		action := "up"
		if len(args) > 1 {
			action = args[1]
		}
		return migrate(action)
	case "healthcheck":
		port := platform.PortFromAddr(os.Getenv("HTTP_ADDR"), "8080")
		if err := platform.Healthcheck(port); err != nil {
			fmt.Fprintln(os.Stderr, "healthcheck gagal:", err)
			return 1
		}
		return 0
	case "config":
		if len(args) < 2 || args[1] != "check" {
			fmt.Fprintln(os.Stderr, usage)
			return 2
		}
		rep := platform.Check(platform.ServiceAPI, os.Getenv)
		platform.WriteReport(os.Stdout, platform.ServiceAPI, rep)
		if !rep.OK() {
			return 1
		}
		return 0
	case "mailtest":
		log := platform.NewLogger(os.Stdout, "mailtest")
		ctx, cancel := platform.SignalContext()
		defer cancel()
		if err := mailer.RunMailtest(ctx, os.Getenv, log); err != nil {
			log.Error("mailtest gagal", slog.String("error", err.Error()))
			return 1
		}
		return 0
	case "-h", "--help", "help":
		fmt.Println(usage)
		return 0
	default:
		fmt.Fprintln(os.Stderr, "subcommand tidak dikenal:", cmd)
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
}

func migrate(action string) int {
	log := platform.NewLogger(os.Stdout, "migrate")
	dsn := platform.Secret(os.Getenv("DATABASE_URL_OWNER"))
	if dsn.IsZero() {
		dsn = platform.Secret(os.Getenv("DATABASE_URL"))
		if dsn.IsZero() {
			log.Error("variabel wajib hilang: DATABASE_URL_OWNER")
			return 1
		}
		log.Warn("DATABASE_URL_OWNER kosong; memakai DATABASE_URL")
	}
	ctx, cancel := platform.SignalContext()
	defer cancel()
	if err := platform.Migrate(ctx, log, os.Stdout, dsn, migrations.FS, action); err != nil {
		log.Error("migrasi gagal", slog.String("error", err.Error()))
		return 1
	}
	return 0
}

func serve() int {
	log := platform.NewLogger(os.Stdout, "api")
	cfg, err := platform.Load(platform.ServiceAPI, os.Getenv)
	if err != nil {
		log.Error("konfigurasi tidak valid", slog.String("error", err.Error()))
		return 1
	}
	ctx, cancel := platform.SignalContext()
	defer cancel()

	pool, err := platform.ConnectDB(ctx, log, cfg.DatabaseURL, 10, 60*time.Second)
	if err != nil {
		log.Error("gagal start", slog.String("error", err.Error()))
		return 1
	}
	defer pool.Close()

	// Kunci wajib: proses menolak start bila kosong (plan-delta §8). Pesan
	// error hanya memuat nama variabel.
	keys, err := audit.ParseKeys(os.Getenv("AUDIT_HMAC_KEY"))
	if err != nil {
		log.Error("AUDIT_HMAC_KEY tidak valid", slog.String("error", err.Error()))
		return 1
	}
	iss, err := authn.NewIssuer(os.Getenv("JWT_SIGNING_KEYS"), cfg.PublicBaseURL.String(), cfg.PublicBaseURL.String(), nil)
	if err != nil {
		log.Error("JWT_SIGNING_KEYS tidak valid", slog.String("error", err.Error()))
		return 1
	}
	d := deps.Deps{
		Cfg:   *cfg,
		Log:   log,
		DB:    db.New(pool, audit.NewChain(keys, log), log),
		JWT:   iss,
		Clock: deps.SystemClock{},
		HTTP:  &http.Client{Timeout: 15 * time.Second},
	}
	if d.Absensi, err = deps.AbsensiFromEnv(os.Getenv, d.HTTP); err != nil {
		log.Error("konfigurasi Absensi tidak valid", slog.String("error", err.Error()))
		return 1
	}
	loader, membership := authHooks(d)
	h := newRouter(log, pool, routerOpts{
		trusted:    cfg.EdgeSubnets,
		origin:     cfg.PublicBaseURL.String(),
		issuer:     iss,
		loader:     loader,
		membership: membership,
		mount:      func(r *httpx.Registrar) { app.Routes(r, d) },
	})

	srv := platform.NewHTTPServer(cfg.HTTPAddr, h, log)
	if err := platform.Serve(ctx, srv, log); err != nil {
		log.Error("server berhenti dengan error", slog.String("error", err.Error()))
		return 1
	}
	log.Info("api berhenti")
	return 0
}

// pinger memudahkan tes /readyz tanpa database sungguhan.
type pinger interface {
	Ping(ctx context.Context) error
}

var _ pinger = (*pgxpool.Pool)(nil)

// authHooks mengembalikan implementasi PrincipalLoader dan OrgMembership
// milik paket auth. Bila nil (DB belum ada), rute Participant/Admin selalu
// 401 dan OrgMember 503 (fail-closed).
func authHooks(d deps.Deps) (authn.PrincipalLoader, authn.OrgMembership) {
	return auth.Hooks(d)
}

type routerOpts struct {
	trusted    []netip.Prefix
	origin     string // PUBLIC_BASE_URL: origin tepercaya CrossOriginProtection
	issuer     *authn.Issuer
	loader     authn.PrincipalLoader
	membership authn.OrgMembership
	mount      func(r *httpx.Registrar)
}

func newRouter(log *slog.Logger, db pinger, opts ...routerOpts) http.Handler {
	var o routerOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	r := chi.NewRouter()
	r.Use(platform.RequestID)
	r.Use(reqctx.ClientIPMiddleware(o.trusted))
	r.Use(platform.AccessLog(log))
	r.Use(middleware.Recoverer)
	r.Use(crossOriginProtection(log, o.origin))
	if o.issuer != nil && o.loader != nil {
		r.Use(authn.Authenticate(o.issuer, o.loader))
	}

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		writeProblem(w, req, http.StatusNotFound, "notfound", "Tidak ditemukan", "Alamat yang Anda minta tidak ditemukan.", "NOT_FOUND")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		writeProblem(w, req, http.StatusMethodNotAllowed, "methodnotallowed", "Metode tidak didukung", "Metode ini tidak didukung untuk alamat yang Anda minta.", "METHOD_NOT_ALLOWED")
	})

	// Internal (tidak lewat prefix /api/).
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if db == nil || db.Ping(ctx) != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Internal: gateway mengembalikan 404 untuk /metrics (PLAN §3.2).
	r.Get("/metrics", metricsHandler().ServeHTTP)

	// Publik: gateway meneruskan /api/ tanpa men-strip prefix.
	r.Get("/api/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "api"})
	})
	reg := httpx.NewRegistrar(r, authn.Guards(o.membership))
	reg.Handle(http.MethodGet, "/ping", httpx.Public, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"pong": true, "time": time.Now().UTC().Format(time.RFC3339)})
	})
	if o.mount != nil {
		o.mount(reg)
	}
	if err := reg.CheckPolicies(); err != nil {
		panic(err)
	}
	return r
}

// crossOriginProtection menolak permintaan browser lintas origin yang tidak
// aman (PLAN §8.1) berdasarkan Sec-Fetch-Site/Origin. Permintaan tanpa header
// itu (callback Tripay, webhook absensi, curl) tetap lolos.
func crossOriginProtection(log *slog.Logger, origin string) func(http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	if origin = strings.TrimRight(strings.TrimSpace(origin), "/"); origin != "" {
		if err := cop.AddTrustedOrigin(origin); err != nil {
			log.Warn("PUBLIC_BASE_URL tidak bisa dipakai sebagai origin tepercaya", slog.String("error", err.Error()))
		}
	}
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		writeProblem(w, req, http.StatusForbidden, "crossorigin", "Permintaan ditolak",
			"Permintaan lintas situs ditolak. Muat ulang halaman lalu coba lagi.", "CROSS_ORIGIN_FORBIDDEN")
	}))
	return cop.Handler
}

// metricsHandler menyajikan metrik proses api beserta kolektor paket domain.
func metricsHandler() http.Handler {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	reg.MustRegister(auditapi.Collectors()...)
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeProblem menulis RFC 9457 problem details (skema Problem di api/openapi.yaml).
func writeProblem(w http.ResponseWriter, r *http.Request, status int, slug, title, detail, code string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":       "/problems/" + slug,
		"title":      title,
		"status":     status,
		"detail":     detail,
		"code":       code,
		"request_id": platform.RequestIDFrom(r.Context()),
	})
}
