// Command api adalah biner core Eventbemhim.
//
// Subcommand:
//
//	(tanpa arg) | serve     menjalankan HTTP API di HTTP_ADDR (default :8080)
//	migrate [up|status]     migrasi goose dengan DATABASE_URL_OWNER
//	healthcheck             GET http://127.0.0.1:<port>/healthz, exit 0 bila 200
//	config check            mencetak NAMA variabel yang hilang/tidak valid
//	mailtest                stub (M4)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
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
		fmt.Println("mailtest belum diimplementasikan (M4)")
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

	srv := platform.NewHTTPServer(cfg.HTTPAddr, newRouter(log, pool), log)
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

func newRouter(log *slog.Logger, db pinger) http.Handler {
	r := chi.NewRouter()
	r.Use(platform.RequestID)
	r.Use(platform.AccessLog(log))
	r.Use(middleware.Recoverer)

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

	// Publik: gateway meneruskan /api/ tanpa men-strip prefix.
	r.Route("/api", func(r chi.Router) {
		r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "api"})
		})
		r.Route("/v1", func(r chi.Router) {
			r.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusOK, map[string]any{"pong": true, "time": time.Now().UTC().Format(time.RFC3339)})
			})
		})
	})
	return r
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
