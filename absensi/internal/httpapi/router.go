// Package httpapi berisi router HTTP layanan absensi.
//
// Prefix /absensi/ TIDAK di-strip oleh gateway, sehingga rute publik terdaftar
// lengkap dengan prefiks-nya:
//   - GET /healthz              liveness (internal, tanpa DB)
//   - GET /readyz               readiness (ping DB)
//   - GET /absensi/             UI petugas gerbang (go:embed)
//   - GET /absensi/v/<versi>/.. aset UI berversi, immutable (lihat uiBundle)
//   - GET /absensi/sw.js        service worker UI, berisi versi bundle (BL-53)
//   - GET /absensi/api/v1/...   API mitra (lihat routes() dan api/openapi.yaml)
package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"path"
	"regexp"
	"sort"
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

// routes adalah daftar lengkap operasi API (14 operasi, selaras kontrak).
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
		{http.MethodGet, "/scans/offline-pack", AuthzDeviceKey, func(a *api) http.HandlerFunc { return a.offlinePack }},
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
	ui, err := newUIBundle(static)
	if err != nil {
		panic("httpapi: aset UI web/static tidak bisa dibaca: " + err.Error())
	}
	serveIndex := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(ui.index)
	}
	files := http.StripPrefix("/absensi", http.FileServerFS(static))

	r.Get("/absensi", func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, "/absensi/", http.StatusMovedPermanently)
	})
	r.Get("/absensi/", serveIndex)
	r.Get("/absensi/pasang", serveIndex)
	r.Get("/absensi/"+uiServiceWorker, func(w http.ResponseWriter, req *http.Request) {
		if ui.sw == nil {
			notFoundJSON(w, req)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		// Peramban memeriksa skrip worker ke jaringan setiap navigasi; no-cache
		// mencegah proxy atau CDN menahan versi lama.
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(ui.sw)
	})
	r.Get(uiVersionPrefix+"{version}/*", func(w http.ResponseWriter, req *http.Request) {
		name := chi.URLParam(req, "*")
		if !ui.assets[name] {
			notFoundJSON(w, req)
			return
		}
		if chi.URLParam(req, "version") != ui.version {
			// index.html versi lain (dimuat tepat saat deploy): arahkan ke versi
			// yang berjalan tanpa di-cache, sehingga app.js dan impor relatif
			// ./core.js tetap berasal dari versi yang sama.
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, req, ui.assetURL(name), http.StatusFound)
			return
		}
		w.Header().Set("Cache-Control", cacheImmutable)
		http.ServeFileFS(w, req, static, name)
	})
	r.Get("/absensi/*", func(w http.ResponseWriter, req *http.Request) {
		// Tolak path direktori agar FileServer tidak menampilkan daftar isi.
		if strings.HasSuffix(req.URL.Path, "/") {
			notFoundJSON(w, req)
			return
		}
		w.Header().Set("Cache-Control", staticCacheControl(req.URL.Path))
		if strings.HasSuffix(req.URL.Path, ".webmanifest") {
			// Tidak ada di tabel MIME bawaan Go maupun image distroless.
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		files.ServeHTTP(w, req)
	})
}

// cacheImmutable dipakai untuk URL yang isinya tidak pernah berubah.
const cacheImmutable = "public, max-age=31536000, immutable"

// staticCacheControl: vendor memakai path berversi (mis. vendor/zxing-wasm-3.1.3/)
// dan font praktis tidak berubah, sehingga aman di-cache permanen (wasm 1,1 MB
// tidak diunduh ulang). Berkas aplikasi di path tanpa versi (dipakai index.html
// lama) tetap no-cache; index.html baru memakai URL berversi (uiBundle).
func staticCacheControl(path string) string {
	if strings.HasPrefix(path, "/absensi/vendor/") || strings.HasPrefix(path, "/absensi/fonts/") {
		return cacheImmutable
	}
	return "no-cache"
}

// uiVersionPrefix adalah awalan URL aset aplikasi berversi:
// /absensi/v/<versi>/<berkas>, mis. /absensi/v/0123456789abcdef/js/app.js.
const uiVersionPrefix = "/absensi/v/"

// uiBuildMeta adalah penanda versi di index.html sumber; diganti versi nyata
// saat start agar bisa dicek dengan curl setelah deploy.
const uiBuildMeta = `<meta name="absensi-build" content="dev">`

// uiBundle adalah aset aplikasi pemindai (semua berkas di web/static selain
// vendor/ dan fonts/, yang sudah berversi sendiri) beserta versinya: 16 hex
// pertama SHA-256 seluruh isinya, dihitung sekali saat start. Karena isi URL
// berversi tidak pernah berubah, URL itu aman disajikan immutable, sedangkan
// index.html (no-cache) selalu menunjuk versi yang berjalan. Hotfix langsung
// terpakai saat halaman dimuat ulang walau CDN memaksa cache browser 4 jam
// untuk berkas statis, dan app.js tidak pernah bercampur dengan core.js versi
// lain karena impor relatif './core.js' di-resolve terhadap URL berversi.
//
// Berkas ber-URL tetap (uiStableFile: sw.js, manifest, ikon) ikut dihitung
// dalam versi tetapi tidak ditulis ulang ke URL berversi. Service worker
// (BL-53) menerima versi dan daftar berkas yang disimpannya lewat baris
// BUNDLE yang diisi saat start (renderServiceWorker).
type uiBundle struct {
	version string
	index   []byte          // index.html dengan URL aset berversi
	assets  map[string]bool // path relatif web/static yang tersedia berversi
	sw      []byte          // sw.js dengan baris BUNDLE terisi; nil bila tidak ada
}

// Berkas UI ber-URL tetap. Service worker wajib di /absensi/sw.js agar scope-
// nya /absensi/; manifest dan ikon dirujuk peramban dari alamat stabil
// (identitas aplikasi Layar Utama).
const (
	uiServiceWorker = "sw.js"
	uiManifest      = "manifest.webmanifest"
)

func uiStableFile(p string) bool {
	return p == uiServiceWorker || p == uiManifest || strings.HasPrefix(p, "icons/")
}

// uiPrecacheImmutable: berkas vendor dan font yang dibutuhkan pemindai saat
// dimuat ulang tanpa sinyal (bukan lisensi atau catatan).
func uiPrecacheImmutable(p string) bool {
	switch path.Ext(p) {
	case ".js", ".wasm", ".woff2":
		return true
	}
	return false
}

func newUIBundle(static fs.FS) (*uiBundle, error) {
	sum := sha256.New()
	assets := map[string]bool{}
	stable := []string{}
	immutable := []string{}
	// WalkDir berurutan leksikal sehingga versi dan daftar deterministik.
	err := fs.WalkDir(static, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasPrefix(p, "vendor/") || strings.HasPrefix(p, "fonts/") {
			// Sudah berversi sendiri: tidak memengaruhi versi bundle.
			if uiPrecacheImmutable(p) {
				immutable = append(immutable, p)
			}
			return nil
		}
		b, err := fs.ReadFile(static, p)
		if err != nil {
			return err
		}
		fmt.Fprintf(sum, "%s\x00%d\x00", p, len(b))
		sum.Write(b)
		switch {
		case p == "index.html":
		case uiStableFile(p):
			if p != uiServiceWorker {
				stable = append(stable, p)
			}
		default:
			assets[p] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	index, err := fs.ReadFile(static, "index.html")
	if err != nil {
		return nil, fmt.Errorf("web/static/index.html: %w", err)
	}
	ui := &uiBundle{version: hex.EncodeToString(sum.Sum(nil))[:16], assets: assets}
	page := string(index)
	for p := range assets {
		page = strings.ReplaceAll(page, `"/absensi/`+p+`"`, `"`+ui.assetURL(p)+`"`)
	}
	page = strings.Replace(page, uiBuildMeta, `<meta name="absensi-build" content="`+ui.version+`">`, 1)
	ui.index = []byte(page)

	src, err := fs.ReadFile(static, uiServiceWorker)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Tanpa sw.js: /absensi/sw.js dibalas 404.
	case err != nil:
		return nil, err
	default:
		app := make([]string, 0, len(assets))
		for p := range assets {
			app = append(app, p)
		}
		sort.Strings(app)
		ui.sw, err = renderServiceWorker(src, swBundle{Build: ui.version, App: app, Stable: stable, Immutable: immutable})
		if err != nil {
			return nil, err
		}
	}
	return ui, nil
}

// swBundleRe adalah baris data bundle di sw.js. Server menggantinya saat
// start; isi skrip ikut berubah tiap versi sehingga peramban memasang worker
// baru dan menyimpan aset versi itu.
var swBundleRe = regexp.MustCompile(`(?m)^const BUNDLE = .*;$`)

// swBundle: data untuk sw.js. App relatif terhadap /absensi/v/<build>/,
// Stable dan Immutable relatif terhadap /absensi/.
type swBundle struct {
	Build     string   `json:"build"`
	App       []string `json:"app"`
	Stable    []string `json:"stable"`
	Immutable []string `json:"immutable"`
}

func renderServiceWorker(src []byte, b swBundle) ([]byte, error) {
	if n := len(swBundleRe.FindAllIndex(src, -1)); n != 1 {
		return nil, fmt.Errorf("web/static/sw.js: baris \"const BUNDLE = ...;\" harus tepat satu, ada %d", n)
	}
	data, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	return swBundleRe.ReplaceAllLiteral(src, []byte("const BUNDLE = "+string(data)+";")), nil
}

// assetURL mengembalikan URL berversi untuk path relatif web/static.
func (u *uiBundle) assetURL(name string) string {
	return uiVersionPrefix + u.version + "/" + name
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
