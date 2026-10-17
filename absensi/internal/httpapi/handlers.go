package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/absensi/internal/ratelimit"
	"github.com/daaandiii/eventbemhim/absensi/internal/service"
)

// Header autentikasi.
const (
	headerAPIKey    = "X-Api-Key"
	headerDeviceKey = "X-Device-Key"
)

// Limits adalah pembatas laju in-memory di lapisan HTTP.
type Limits struct {
	// DeviceRate membatasi semua permintaan per kunci perangkat (3 r/s).
	DeviceRate *ratelimit.Bucket
	// EnrollFailures membatasi pemasangan gagal per IP (10/menit).
	EnrollFailures *ratelimit.Failures
	// EnrollGlobal menghitung total pemasangan gagal dari semua IP (ambang 30/menit).
	// Sengaja TIDAK memblokir: melewati ambang hanya memperlambat respons gagal
	// (tarpit) dan mencatat peringatan, supaya penyerang tidak bisa mengunci
	// pemasangan perangkat yang sah (temuan review: unauthenticated lockout).
	EnrollGlobal *ratelimit.Failures
	// EnrollTarpit adalah jeda respons gagal saat ambang global terlewati.
	EnrollTarpit time.Duration
	// PackRate membatasi unduhan paket offline per perangkat (BL-61): 4
	// beruntun, lalu 1 per 15 dtk. Pemindai memperbaruinya tiap 3 menit.
	PackRate *ratelimit.Bucket
}

// enrollGlobalKey adalah kunci tunggal penghitung kegagalan pemasangan global.
const enrollGlobalKey = "global"

// DefaultLimits mengembalikan batas bawaan PLAN §4d.
func DefaultLimits() *Limits {
	return &Limits{
		DeviceRate:     ratelimit.NewBucket(3, 3),
		EnrollFailures: ratelimit.NewFailures(10, time.Minute),
		EnrollGlobal:   ratelimit.NewFailures(30, time.Minute),
		EnrollTarpit:   time.Second,
		PackRate:       ratelimit.NewBucket(1.0/15, 4),
	}
}

type ctxKey int

const (
	ctxClient ctxKey = iota
	ctxDevice
)

type api struct {
	svc     *service.Service
	logger  *slog.Logger
	limits  *Limits
	now     func() time.Time
	trusted []netip.Prefix
}

// requireService membalas 503 bila layanan belum dikonfigurasi (mis. tes tanpa DB).
func (a *api) requireService(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.svc == nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "UNAVAILABLE", "Layanan absensi belum siap.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// coreAPIKey: x-authz core-api-key (header X-Api-Key, constant-time).
func (a *api) coreAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.Header.Get(headerAPIKey))
		if key == "" {
			writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Header X-Api-Key wajib diisi.", nil)
			return
		}
		if a.svc == nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "UNAVAILABLE", "Layanan absensi belum siap.", nil)
			return
		}
		c, err := a.svc.AuthenticateClient(r.Context(), key)
		if err != nil {
			writeError(w, r, a.logger, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxClient, c)))
	})
}

// deviceKey: x-authz device-key (header X-Device-Key) + batas 3 r/s per perangkat.
func (a *api) deviceKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.Header.Get(headerDeviceKey))
		if key == "" {
			writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Header X-Device-Key wajib diisi.", nil)
			return
		}
		if a.svc == nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "UNAVAILABLE", "Layanan absensi belum siap.", nil)
			return
		}
		d, err := a.svc.AuthenticateDevice(r.Context(), key)
		if err != nil {
			writeError(w, r, a.logger, err)
			return
		}
		if a.limits != nil && a.limits.DeviceRate != nil {
			if ok, wait := a.limits.DeviceRate.Allow(d.ID, a.now()); !ok {
				tooMany(w, r, wait, service.CodeRateLimited, "Permintaan dari perangkat ini terlalu cepat. Tunggu sebentar.")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxDevice, d)))
	})
}

func queryInt(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		writeProblem(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "Parameter "+name+" harus bilangan bulat positif.",
			[]service.FieldError{{Field: name, Message: "Harus bilangan bulat positif."}})
		return 0, false
	}
	return n, true
}

// clientIP memakai X-Real-IP HANYA bila koneksi datang dari proxy tepercaya
// (gateway di EDGE_SUBNET); selain itu memakai RemoteAddr apa adanya, sehingga
// service lain di jaringan internal tidak bisa memalsukan kunci rate limit.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	for _, p := range trusted {
		if p.Contains(addr.Unmap()) {
			if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(ip) != nil {
				return ip
			}
			break
		}
	}
	return host
}

// ---- Passes ----

func (a *api) upsertPass(w http.ResponseWriter, r *http.Request) {
	var in service.PassUpsert
	if !decodeJSON(w, r, &in) {
		return
	}
	res, created, err := a.svc.UpsertPass(r.Context(), chi.URLParam(r, "ticket_ref"), in)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, res)
}

func (a *api) getPass(w http.ResponseWriter, r *http.Request) {
	p, err := a.svc.GetPass(r.Context(), chi.URLParam(r, "ticket_ref"))
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *api) listPasses(w http.ResponseWriter, r *http.Request) {
	limit, ok := queryInt(w, r, "limit")
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := a.svc.ListPasses(r.Context(), q.Get("event_ref"), q.Get("after"), limit)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *api) checkinPass(w http.ResponseWriter, r *http.Request) {
	var in service.CheckinInput
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := a.svc.Checkin(r.Context(), chi.URLParam(r, "ticket_ref"), in)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---- Devices ----

func (a *api) createDevice(w http.ResponseWriter, r *http.Request) {
	var in service.DeviceCreate
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := a.svc.CreateDevice(r.Context(), in)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (a *api) listDevices(w http.ResponseWriter, r *http.Request) {
	limit, ok := queryInt(w, r, "limit")
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := a.svc.ListDevices(r.Context(), q.Get("event_ref"), q.Get("status"), q.Get("cursor"), limit)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *api) revokeDevice(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.RevokeDevice(r.Context(), chi.URLParam(r, "device_id")); err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) enrollDevice(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, a.trusted)
	if a.limits != nil && a.limits.EnrollFailures != nil {
		if ok, wait := a.limits.EnrollFailures.Allow(ip, a.now()); !ok {
			tooMany(w, r, wait, service.CodeEnrollLocked, "Terlalu banyak percobaan pemasangan yang gagal. Tunggu sebentar lalu coba lagi.")
			return
		}
	}
	var in service.EnrollInput
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := a.svc.Enroll(r.Context(), in)
	if err != nil {
		if service.IsEnrollFailure(err) && a.limits != nil {
			if a.limits.EnrollFailures != nil {
				a.limits.EnrollFailures.Record(ip, a.now())
			}
			if a.limits.EnrollGlobal != nil {
				a.limits.EnrollGlobal.Record(enrollGlobalKey, a.now())
				if ok, _ := a.limits.EnrollGlobal.Allow(enrollGlobalKey, a.now()); !ok {
					a.logger.Warn("lonjakan kegagalan pemasangan perangkat (global)", slog.String("ip", ip))
					if a.limits.EnrollTarpit > 0 {
						select {
						case <-time.After(a.limits.EnrollTarpit):
						case <-r.Context().Done():
						}
					}
				}
			}
		}
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// ---- Scans ----

func (a *api) createScan(w http.ResponseWriter, r *http.Request) {
	dev, _ := r.Context().Value(ctxDevice).(service.Device)
	var in service.ScanInput
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := a.svc.Scan(r.Context(), dev, in)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// offlinePack: paket verifikasi offline untuk event perangkat (BL-61).
// ETag = versi isi paket; If-None-Match yang cocok dibalas 304 tanpa body.
func (a *api) offlinePack(w http.ResponseWriter, r *http.Request) {
	dev, _ := r.Context().Value(ctxDevice).(service.Device)
	if a.limits != nil && a.limits.PackRate != nil {
		if ok, wait := a.limits.PackRate.Allow(dev.ID, a.now()); !ok {
			tooMany(w, r, wait, service.CodeRateLimited, "Daftar offline baru saja diunduh. Tunggu sebentar lalu coba lagi.")
			return
		}
	}
	pack, err := a.svc.OfflinePack(r.Context(), dev)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	w.Header().Set("ETag", `"`+pack.Version+`"`)
	if etagMatches(r.Header.Get("If-None-Match"), pack.Version) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeJSON(w, http.StatusOK, pack)
}

// etagMatches melaporkan apakah If-None-Match memuat versi paket. Perbandingan
// lemah (RFC 9110 §13.1.2): awalan W/ diabaikan karena CDN boleh melemahkan
// ETag saat mengompresi respons.
func etagMatches(header, version string) bool {
	if header == "" || version == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(part)
		if tag == "*" {
			return true
		}
		if strings.Trim(strings.TrimPrefix(tag, "W/"), `"`) == version {
			return true
		}
	}
	return false
}

func (a *api) listRecentScans(w http.ResponseWriter, r *http.Request) {
	limit, ok := queryInt(w, r, "limit")
	if !ok {
		return
	}
	items, err := a.svc.RecentScans(r.Context(), r.URL.Query().Get("event_ref"), limit)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---- Deliveries & status ----

func (a *api) listDeliveries(w http.ResponseWriter, r *http.Request) {
	limit, ok := queryInt(w, r, "limit")
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := a.svc.ListDeliveries(r.Context(), q.Get("status"), q.Get("cursor"), limit)
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *api) retryDelivery(w http.ResponseWriter, r *http.Request) {
	res, err := a.svc.RetryDelivery(r.Context(), chi.URLParam(r, "delivery_id"))
	if err != nil {
		writeError(w, r, a.logger, err)
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

func (a *api) partnerStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.svc.Status(r.Context()))
}
