// Command api adalah biner core Eventbemhim.
//
// Subcommand:
//
//	(tanpa arg) | serve     menjalankan HTTP API di HTTP_ADDR (default :8080) dan listener
//	                        internal HEALTH_ADDR (default :8081) untuk /metrics
//	migrate [up|status]     migrasi goose dengan DATABASE_URL_OWNER
//	healthcheck             GET http://127.0.0.1:<port>/healthz, exit 0 bila 200
//	config check            mencetak NAMA variabel yang hilang/tidak valid
//	mailtest [-to alamat]   kirim satu email uji ke ADMIN_EMAILS pertama atau ke -to (mailer.RunMailtestArgs;
//	                        allowlist dan MAIL_SMTP_MAX_SENDS tetap berlaku)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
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
	"github.com/daaandiii/eventbemhim/backend/internal/monitor"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
	"github.com/daaandiii/eventbemhim/backend/migrations"
)

const usage = `Pemakaian: api [serve | migrate [up|status] | healthcheck | config check | mailtest [-to alamat]]`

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
		if err := mailer.RunMailtestArgs(ctx, args[1:], os.Getenv, log); err != nil {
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
	logTrustedProxies(log, cfg.EdgeSubnets)
	h := newRouter(log, pool, routerOpts{
		trusted:    cfg.EdgeSubnets,
		origin:     cfg.PublicBaseURL.String(),
		issuer:     iss,
		loader:     loader,
		membership: membership,
		lastRun:    monitorLastRun(log, os.Getenv),
		mount:      func(r *httpx.Registrar) { app.Routes(r, d) },
	})

	// Listener internal (BL-77): /metrics tidak dilayani di port API yang diteruskan
	// gateway. Galat di listener ini hanya dicatat agar API tetap melayani peserta.
	if platform.PortFromAddr(cfg.HealthAddr, "8081") == platform.PortFromAddr(cfg.HTTPAddr, "8080") {
		log.Error("HEALTH_ADDR dan HTTP_ADDR tidak boleh memakai port yang sama")
		return 1
	}
	internal := platform.NewHTTPServer(cfg.HealthAddr, internalHandler(), log)
	internalDone := make(chan struct{})
	go func() {
		defer close(internalDone)
		if err := platform.Serve(ctx, internal, log); err != nil {
			log.Error("listener internal berhenti dengan error; API tetap berjalan", slog.String("error", err.Error()))
		}
	}()

	srv := platform.NewHTTPServer(cfg.HTTPAddr, h, log)
	code := 0
	if err := platform.Serve(ctx, srv, log); err != nil {
		log.Error("server berhenti dengan error", slog.String("error", err.Error()))
		code = 1
	}
	cancel() // hentikan listener internal juga bila server utama gagal
	<-internalDone
	log.Info("api berhenti")
	return code
}

// logTrustedProxies mencatat proxy tepercaya X-Forwarded-For (EDGE_SUBNET api,
// semestinya hanya IP gateway /32) untuk verifikasi pascadeploy, dan memberi
// peringatan bila kosong (IP klien = alamat gateway, sehingga audit dan rate
// limit per IP menyatu) atau lebih luas dari satu alamat. Proses tetap jalan:
// header hanya dipercaya dari daftar ini (gagal-tertutup).
func logTrustedProxies(log *slog.Logger, trusted []netip.Prefix) {
	if len(trusted) == 0 {
		log.Warn("EDGE_SUBNET kosong: X-Forwarded-For diabaikan, IP klien tercatat sebagai alamat gateway")
		return
	}
	names := make([]string, len(trusted))
	for i, p := range trusted {
		names[i] = p.String()
	}
	log.Info("proxy tepercaya X-Forwarded-For", slog.String("edge_subnet", strings.Join(names, ",")))
	for _, p := range reqctx.BroadPrefixes(trusted) {
		log.Warn("proxy tepercaya lebih luas dari satu alamat; sebaiknya hanya IP gateway (/32)", slog.String("prefix", p.String()))
	}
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
	lastRun    func(ctx context.Context) (time.Time, error) // putaran monitor worker; nil = /api/readyz degraded
	mount      func(r *httpx.Registrar)
}

// Kesiapan publik (/api/readyz): jawaban di-cache readyTTL agar banjir
// permintaan tidak membebani DB dan worker; monitor dianggap macet bila
// putaran terakhirnya lebih tua dari readyMaxAge (interval bawaan 30 dtk).
const (
	readyTTL     = 10 * time.Second
	readyMaxAge  = 2 * time.Minute
	readyTimeout = 3 * time.Second
)

// monitorLastRun membaca waktu putaran monitor dari /metrics internal worker
// (MONITOR_METRICS_URL, bawaan http://worker:8081/metrics). Proses api tidak
// menjalankan monitor sendiri; worker mati atau monitor macet = degraded.
func monitorLastRun(log *slog.Logger, get platform.Getenv) func(ctx context.Context) (time.Time, error) {
	metricsURL := strings.TrimSpace(get("MONITOR_METRICS_URL"))
	if metricsURL == "" {
		metricsURL = monitor.DefaultMetricsURL
	}
	if u, err := url.Parse(metricsURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		log.Error("MONITOR_METRICS_URL tidak valid; /api/readyz akan melaporkan monitor macet")
	}
	hc := &http.Client{
		Timeout:       readyTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(ctx context.Context) (time.Time, error) { return monitor.FetchLastRun(ctx, hc, metricsURL) }
}

// readyBody adalah jawaban /api/readyz: hanya status kasar per komponen
// (tanpa galat, angka, atau nama host).
type readyBody struct {
	Status    string            `json:"status"` // ok | degraded
	CheckedAt time.Time         `json:"checked_at"`
	Checks    map[string]string `json:"checks"` // database: ok|down, monitor: ok|stale
}

// readiness menyajikan /api/readyz untuk monitor uptime eksternal: 200 bila DB
// menjawab ping dan monitor invarian worker masih berputar, selain itu 503.
// Satu pemeriksaan berjalan pada satu waktu; permintaan lain memakai cache.
type readiness struct {
	db      pinger
	lastRun func(ctx context.Context) (time.Time, error)
	log     *slog.Logger
	now     func() time.Time

	mu   sync.Mutex
	at   time.Time
	body readyBody
	ok   bool
}

func (rd *readiness) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, ok := rd.result(req.Context())
	status := http.StatusOK
	if !ok {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, body)
}

func (rd *readiness) result(ctx context.Context) (readyBody, bool) {
	rd.mu.Lock()
	defer rd.mu.Unlock()
	now := rd.now()
	if !rd.at.IsZero() && now.Sub(rd.at) < readyTTL {
		return rd.body, rd.ok
	}
	// Dilepas dari pembatalan klien: klien yang memutus koneksi tidak boleh
	// membuat "degraded" palsu tersimpan di cache. Kedua cek berjalan paralel
	// dengan batas waktu masing-masing.
	base := context.WithoutCancel(ctx)
	dbOK, monOK := false, false
	var wg sync.WaitGroup
	wg.Go(func() {
		cctx, cancel := context.WithTimeout(base, readyTimeout)
		defer cancel()
		dbOK = rd.db != nil && rd.db.Ping(cctx) == nil
	})
	wg.Go(func() {
		if rd.lastRun == nil {
			return
		}
		cctx, cancel := context.WithTimeout(base, readyTimeout)
		defer cancel()
		t, err := rd.lastRun(cctx)
		monOK = err == nil && now.Sub(t) <= readyMaxAge
	})
	wg.Wait()
	checks := map[string]string{"database": "ok", "monitor": "ok"}
	if !dbOK {
		checks["database"] = "down"
	}
	if !monOK {
		checks["monitor"] = "stale"
	}
	ok := dbOK && monOK
	body := readyBody{Status: "ok", CheckedAt: now.UTC(), Checks: checks}
	if !ok {
		body.Status = "degraded"
	}
	// Catat hanya perubahan status (dan degraded pada pemeriksaan pertama).
	if first := rd.at.IsZero(); rd.log != nil && ((first && !ok) || (!first && ok != rd.ok)) {
		if ok {
			rd.log.Info("readyz pulih")
		} else {
			rd.log.Warn("readyz terdegradasi", slog.String("database", checks["database"]), slog.String("monitor", checks["monitor"]))
		}
	}
	rd.at, rd.body, rd.ok = now, body, ok
	return body, ok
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

	// /metrics hanya di listener internal (internalHandler, HEALTH_ADDR); di port ini
	// 404 seperti alamat lain yang tidak dikenal. Gateway juga memblokirnya (PLAN §3.2).

	// Publik: gateway meneruskan /api/ tanpa men-strip prefix.
	r.Get("/api/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "api"})
	})
	// Publik: kesiapan untuk monitor uptime eksternal (DB + monitor worker, cache 10 dtk).
	r.Get("/api/readyz", (&readiness{db: db, lastRun: o.lastRun, log: log, now: time.Now}).ServeHTTP)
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

// internalHandler melayani listener internal api (HEALTH_ADDR): /metrics dan
// /healthz. Port ini tidak pernah diteruskan gateway dan api tidak berada di
// jaringan ingress, jadi hanya terjangkau kontainer di jaringan internal compose.
func internalHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "api"})
	})
	mux.Handle("GET /metrics", metricsHandler())
	return mux
}

// metricsHandler menyajikan metrik proses api beserta kolektor paket domain.
func metricsHandler() http.Handler {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	reg.MustRegister(auditapi.Collectors()...)
	// Batas per IP dan throttle login (BL-40), dibaca saat uji beban BL-39 (scripts/loadtest).
	// Didaftarkan sekali di sini; mendaftarkan ulang di tempat lain membuat MustRegister panik.
	reg.MustRegister(auth.Collectors()...)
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
