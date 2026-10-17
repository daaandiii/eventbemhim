// Package httpx berisi registrar rute ber-policy, problem details RFC 9457,
// dan helper JSON. Setiap rute /api/v1 WAJIB didaftarkan lewat Registrar.Handle
// dengan Policy; tes chi.Walk (CheckPolicies) gagal bila ada rute tanpa policy.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Prefix adalah prefix semua rute API publik.
const Prefix = "/api/v1"

// Policy adalah kebijakan otorisasi rute.
type Policy int

const (
	policyInvalid Policy = iota
	Public               // tanpa autentikasi
	Participant          // pengguna login (Bearer JWT)
	OrgMember            // anggota org pada URL param {orgID} dengan peran (HandleOrg)
	Admin                // admin efektif
	HMACTripay           // callback Tripay; handler memverifikasi signature
	HMACAbsensi          // webhook Absensi (Standard Webhooks); handler memverifikasi
	Internal             // hanya jaringan internal
)

func (p Policy) String() string {
	switch p {
	case Public:
		return "public"
	case Participant:
		return "participant"
	case OrgMember:
		return "org_member"
	case Admin:
		return "admin"
	case HMACTripay:
		return "hmac_tripay"
	case HMACAbsensi:
		return "hmac_absensi"
	case Internal:
		return "internal"
	}
	return "invalid"
}

// Guard adalah middleware penegak policy.
type Guard func(http.Handler) http.Handler

// Registrar mendaftarkan rute ber-policy ke router.
type Registrar struct {
	router chi.Router
	guards map[Policy]Guard
	routes map[string]Policy // "METHOD /api/v1/pattern"
	// orgRoles mencatat himpunan peran rute OrgMember (HandleOrg, BL-60).
	orgRoles map[string]RoleSet
}

// passthrough dipakai policy yang verifikasinya ada di handler (HMAC) atau
// yang memang terbuka (Public).
func passthrough(h http.Handler) http.Handler { return h }

// NewRegistrar membuat Registrar di atas router root. Guard untuk Public,
// HMACTripay, HMACAbsensi default passthrough; Participant, OrgMember,
// Admin, dan Internal WAJIB diberi guard (Handle panic bila tidak ada).
func NewRegistrar(r chi.Router, guards map[Policy]Guard) *Registrar {
	g := map[Policy]Guard{Public: passthrough, HMACTripay: passthrough, HMACAbsensi: passthrough}
	for p, fn := range guards {
		if fn != nil {
			g[p] = fn
		}
	}
	return &Registrar{router: r, guards: g, routes: map[string]Policy{}, orgRoles: map[string]RoleSet{}}
}

// Router mengembalikan router root.
func (r *Registrar) Router() chi.Router { return r.router }

func fullPattern(pattern string) string {
	if strings.HasPrefix(pattern, Prefix+"/") || pattern == Prefix {
		return pattern
	}
	if !strings.HasPrefix(pattern, "/") {
		pattern = "/" + pattern
	}
	return Prefix + pattern
}

// Handle mendaftarkan handler dengan policy p di Prefix+pattern. Rute
// OrgMember wajib lewat HandleOrg (dengan himpunan peran); Handle panic.
func (r *Registrar) Handle(method, pattern string, p Policy, h http.HandlerFunc) {
	if p == OrgMember {
		panic(fmt.Sprintf("httpx: rute org %s %s wajib didaftarkan lewat HandleOrg dengan peran", method, pattern))
	}
	r.handle(method, pattern, p, h)
}

func (r *Registrar) handle(method, pattern string, p Policy, h http.Handler) {
	guard, ok := r.guards[p]
	if p == policyInvalid || !ok {
		panic(fmt.Sprintf("httpx: rute %s %s tanpa guard untuk policy %s", method, pattern, p))
	}
	full := fullPattern(pattern)
	key := strings.ToUpper(method) + " " + full
	if _, dup := r.routes[key]; dup {
		panic("httpx: rute duplikat " + key)
	}
	r.routes[key] = p
	r.router.Method(strings.ToUpper(method), full, guard(h))
}

// PolicyOf mengembalikan policy rute terdaftar.
func (r *Registrar) PolicyOf(method, fullRoute string) (Policy, bool) {
	p, ok := r.routes[strings.ToUpper(method)+" "+fullRoute]
	return p, ok
}

// orgRoutePrefix adalah awalan rute panel org; semuanya wajib ber-peran.
const orgRoutePrefix = Prefix + "/orgs/{orgID}"

// CheckPolicies menelusuri router (chi.Walk) dan mengembalikan error bila ada
// rute di bawah Prefix yang tidak didaftarkan lewat Handle/HandleOrg, atau
// rute di bawah /orgs/{orgID} yang bukan OrgMember dengan himpunan peran.
func (r *Registrar) CheckPolicies() error {
	var missing, noRole []string
	err := chi.Walk(r.router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(route, "/*")
		if route != Prefix && !strings.HasPrefix(route, Prefix+"/") {
			return nil
		}
		p, ok := r.PolicyOf(method, route)
		if !ok {
			missing = append(missing, method+" "+route)
			return nil
		}
		if route == orgRoutePrefix || strings.HasPrefix(route, orgRoutePrefix+"/") || p == OrgMember {
			if s, ok := r.OrgRolesOf(method, route); p != OrgMember || !ok || s == 0 {
				noRole = append(noRole, method+" "+route)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("rute tanpa policy: %s", strings.Join(missing, ", "))
	}
	if len(noRole) > 0 {
		return fmt.Errorf("rute org tanpa kebijakan peran: %s", strings.Join(noRole, ", "))
	}
	return nil
}

// JSON menulis respons JSON.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

var titles = map[int]string{
	http.StatusBadRequest:            "Permintaan tidak valid",
	http.StatusUnauthorized:          "Perlu masuk",
	http.StatusForbidden:             "Akses ditolak",
	http.StatusNotFound:              "Tidak ditemukan",
	http.StatusMethodNotAllowed:      "Metode tidak didukung",
	http.StatusConflict:              "Konflik",
	http.StatusGone:                  "Tidak tersedia lagi",
	http.StatusRequestEntityTooLarge: "Permintaan terlalu besar",
	http.StatusUnsupportedMediaType:  "Format tidak didukung",
	http.StatusUnprocessableEntity:   "Data tidak valid",
	http.StatusTooManyRequests:       "Terlalu banyak permintaan",
	http.StatusInternalServerError:   "Terjadi kesalahan",
	http.StatusServiceUnavailable:    "Layanan tidak tersedia",
}

// Problem menulis RFC 9457 problem details. code berbentuk SCREAMING_SNAKE
// (mis. "NOT_FOUND"); detail adalah teks untuk pengguna (bahasa Indonesia).
func Problem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	title, ok := titles[status]
	if !ok {
		title = http.StatusText(status)
	}
	slug := strings.ReplaceAll(strings.ToLower(code), "_", "-")
	rid := ""
	if r != nil {
		rid = platform.RequestIDFrom(r.Context())
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":       "/problems/" + slug,
		"title":      title,
		"status":     status,
		"detail":     detail,
		"code":       code,
		"request_id": rid,
	})
}

// MaxBodyBytes adalah batas default body JSON.
const MaxBodyBytes = 1 << 20

// DecodeError menjelaskan kegagalan Decode beserta status HTTP yang sesuai.
type DecodeError struct {
	Status int
	Code   string
	Detail string
	Err    error
}

func (e *DecodeError) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Err.Error()
	}
	return e.Code
}

func (e *DecodeError) Unwrap() error { return e.Err }

// Decode mengurai body JSON ke dst: Content-Type harus JSON, field asing
// ditolak, ukuran dibatasi MaxBodyBytes, dan hanya satu nilai JSON.
func Decode(r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || (mt != "application/json" && !strings.HasSuffix(mt, "+json")) {
			return &DecodeError{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_MEDIA_TYPE", Detail: "Kirim data dalam format JSON."}
		}
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return &DecodeError{Status: http.StatusRequestEntityTooLarge, Code: "BODY_TOO_LARGE", Detail: "Data yang Anda kirim terlalu besar.", Err: err}
		}
		return &DecodeError{Status: http.StatusBadRequest, Code: "INVALID_JSON", Detail: "Format data tidak valid. Periksa kembali isian Anda.", Err: err}
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return &DecodeError{Status: http.StatusBadRequest, Code: "INVALID_JSON", Detail: "Format data tidak valid. Periksa kembali isian Anda."}
	}
	return nil
}

// DecodeOrProblem memanggil Decode dan menulis Problem bila gagal.
// Mengembalikan false bila handler harus berhenti.
func DecodeOrProblem(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := Decode(r, dst); err != nil {
		var de *DecodeError
		if errors.As(err, &de) {
			Problem(w, r, de.Status, de.Code, de.Detail)
		} else {
			Problem(w, r, http.StatusBadRequest, "INVALID_JSON", "Format data tidak valid.")
		}
		return false
	}
	return true
}
