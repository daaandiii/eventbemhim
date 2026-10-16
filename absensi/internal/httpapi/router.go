// Package httpapi berisi router HTTP layanan absensi.
//
// Prefix /absensi/ TIDAK di-strip oleh gateway, sehingga rute publik terdaftar
// lengkap dengan prefiks-nya:
//   - GET /healthz              liveness (internal, tanpa DB)
//   - GET /readyz               readiness (ping DB)
//   - GET /absensi/             UI petugas gerbang (go:embed)
//   - GET /absensi/api/v1/...   API mitra
package httpapi

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// ServiceName dikembalikan oleh GET /absensi/api/v1/status.
const ServiceName = "absensi"

// maxBodyBytes membatasi ukuran body request API.
const maxBodyBytes = 64 << 10

// Pinger diimplementasikan oleh *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps adalah dependensi router.
type Deps struct {
	Logger *slog.Logger
	DB     Pinger // boleh nil (mis. di tes); /readyz lalu membalas 503
	Static fs.FS  // aset UI, berakar di web/static
}

// NewRouter membangun handler HTTP lengkap.
func NewRouter(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(requestLogger(d.Logger))
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)

	r.NotFound(notFoundJSON)
	r.MethodNotAllowed(methodNotAllowedJSON)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", readyz(d.DB))

	r.Route("/absensi/api/v1", func(api chi.Router) {
		api.Use(middleware.RequestSize(maxBodyBytes))
		api.NotFound(notFoundJSON)
		api.MethodNotAllowed(methodNotAllowedJSON)
		api.Get("/status", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, statusBody{Status: "ok", Service: ServiceName})
		})
	})

	mountUI(r, d.Static)
	return r
}

func readyz(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if db == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// mountUI menyajikan UI statis di /absensi/. /absensi/pasang (tautan
// pendaftaran perangkat, token di fragmen #t=...) memakai index.html yang sama.
func mountUI(r chi.Router, static fs.FS) {
	if static == nil {
		return
	}
	index, err := fs.ReadFile(static, "index.html")
	if err != nil {
		panic("httpapi: web/static/index.html tidak ditemukan: " + err.Error())
	}
	serveIndex := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(index)
	}
	files := http.StripPrefix("/absensi", http.FileServerFS(static))

	r.Get("/absensi", func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, "/absensi/", http.StatusMovedPermanently)
	})
	r.Get("/absensi/", serveIndex)
	r.Get("/absensi/pasang", serveIndex)
	r.Get("/absensi/*", func(w http.ResponseWriter, req *http.Request) {
		// Tolak path direktori agar FileServer tidak menampilkan daftar isi.
		if strings.HasSuffix(req.URL.Path, "/") {
			notFoundJSON(w, req)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, req)
	})
}

// statusBody menjaga urutan kunci JSON sesuai kontrak: {"status":"ok","service":"absensi"}.
type statusBody struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func notFoundJSON(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotFound, errorBody{Error: errorDetail{
		Code: "not_found", Message: "Alamat yang Anda minta tidak ditemukan.",
	}})
}

func methodNotAllowedJSON(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusMethodNotAllowed, errorBody{Error: errorDetail{
		Code: "method_not_allowed", Message: "Metode HTTP ini tidak didukung untuk alamat tersebut.",
	}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// requestLogger mencatat satu baris JSON per request. Query string sengaja
// tidak dicatat karena bisa memuat kode tiket.
func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			level := slog.LevelInfo
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				level = slog.LevelDebug
			}
			logger.LogAttrs(r.Context(), level, "http request",
				slog.String("request_id", middleware.GetReqID(r.Context())),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", status),
				slog.Int("bytes", ww.BytesWritten()),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			)
		})
	}
}
