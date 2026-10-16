// Package httpapi berisi router HTTP layanan absensi.
//
// Prefix /absensi/ TIDAK di-strip oleh gateway, sehingga rute publik terdaftar
// lengkap dengan prefiks-nya:
//   - GET /healthz              liveness (internal, tanpa DB)
//   - GET /readyz               readiness (ping DB)
//   - GET /absensi/             UI petugas gerbang (go:embed)
//   - GET /absensi/api/v1/...   API mitra (lihat routes() dan api/openapi.yaml)
package httpapi

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/daaandiii/eventbemhim/absensi/internal/service"
)

// ServiceName adalah nama layanan untuk log dan status.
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
	// Svc adalah logika bisnis; nil berarti API membalas 503 (tes tanpa DB).
	Svc *service.Service
	// Limits adalah pembatas laju; nil berarti DefaultLimits().
	Limits *Limits
	// Now dipakai pembatas laju; nil berarti time.Now.
	Now func() time.Time
	// TrustedProxies adalah CIDR proxy (gateway) yang boleh menyetel X-Real-IP.
	TrustedProxies []netip.Prefix
}

// Kebijakan otorisasi per rute (sama dengan x-authz di api/openapi.yaml).
const (
	AuthzPublic    = "public"
	AuthzCoreAPI   = "core-api-key"
	AuthzDeviceKey = "device-key"
)

// Route adalah satu operasi API mitra beserta kebijakan otorisasinya.
type Route struct {
	Method  string
	Pattern string // relatif terhadap /absensi/api/v1
	Authz   string
	handler func(a *api) http.HandlerFunc
}

// routes adalah daftar lengkap operasi API (13 operasi, selaras kontrak).
// Setiap rute WAJIB punya Authz; lihat TestEveryRouteHasPolicy.
func routes() []Route {
	return []Route{
		{http.MethodPut, "/passes/{ticket_ref}", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.upsertPass }},
		{http.MethodGet, "/passes/{ticket_ref}", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.getPass }},
		{http.MethodGet, "/passes", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.listPasses }},
		{http.MethodPost, "/passes/{ticket_ref}/checkin", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.checkinPass }},
		{http.MethodPost, "/devices", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.createDevice }},
		{http.MethodGet, "/devices", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.listDevices }},
		{http.MethodDelete, "/devices/{device_id}", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.revokeDevice }},
		{http.MethodPost, "/devices/enroll", AuthzPublic, func(a *api) http.HandlerFunc { return a.enrollDevice }},
		{http.MethodPost, "/scans", AuthzDeviceKey, func(a *api) http.HandlerFunc { return a.createScan }},
		{http.MethodGet, "/scans/recent", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.listRecentScans }},
		{http.MethodGet, "/webhook-deliveries", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.listDeliveries }},
		{http.MethodPost, "/webhook-deliveries/{delivery_id}/retry", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.retryDelivery }},
		{http.MethodGet, "/status", AuthzCoreAPI, func(a *api) http.HandlerFunc { return a.partnerStatus }},
	}
}

// NewRouter membangun handler HTTP lengkap.
func NewRouter(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.Limits == nil {
		d.Limits = DefaultLimits()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	a := &api{svc: d.Svc, logger: d.Logger, limits: d.Limits, now: d.Now, trusted: d.TrustedProxies}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(requestIDHeader)
	r.Use(requestLogger(d.Logger))
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)

	r.NotFound(notFoundJSON)
	r.MethodNotAllowed(methodNotAllowedJSON)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", readyz(d.DB))

	r.Route("/absensi/api/v1", func(sub chi.Router) {
		sub.Use(middleware.RequestSize(maxBodyBytes))
		sub.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeProblem(w, r, http.StatusNotFound, "NOT_FOUND", "Alamat yang Anda minta tidak ditemukan.", nil)
		})
		sub.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			writeProblem(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Metode HTTP ini tidak didukung untuk alamat tersebut.", nil)
		})
		for _, rt := range routes() {
			var h http.Handler = rt.handler(a)
			switch rt.Authz {
			case AuthzCoreAPI:
				h = a.coreAPIKey(h)
			case AuthzDeviceKey:
				h = a.deviceKey(h)
			case AuthzPublic:
				h = a.requireService(h)
			default:
				panic("httpapi: rute tanpa kebijakan otorisasi: " + rt.Method + " " + rt.Pattern)
			}
			sub.Method(rt.Method, rt.Pattern, h)
		}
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
		w.Header().Set("Cache-Control", staticCacheControl(req.URL.Path))
		files.ServeHTTP(w, req)
	})
}

// staticCacheControl: vendor memakai path berversi (mis. vendor/zxing-wasm-3.1.3/)
// dan font praktis tidak berubah, sehingga aman di-cache permanen (wasm 1,1 MB
// tidak diunduh ulang). Berkas aplikasi lain tetap no-cache.
func staticCacheControl(path string) string {
	if strings.HasPrefix(path, "/absensi/vendor/") || strings.HasPrefix(path, "/absensi/fonts/") {
		return "public, max-age=31536000, immutable"
	}
	return "no-cache"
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

// requestIDHeader memantulkan ID permintaan ke header X-Request-Id
// (dipakai juga di field request_id problem+json).
func requestIDHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := middleware.GetReqID(r.Context()); id != "" {
			w.Header().Set("X-Request-Id", id)
		}
		next.ServeHTTP(w, r)
	})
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
