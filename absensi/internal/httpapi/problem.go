package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/daaandiii/eventbemhim/absensi/internal/service"
)

// problemTypeBase adalah awalan URI jenis masalah (RFC 9457), sama dengan core.
const problemTypeBase = "https://bemhim.dandi.biz.id/problems/"

// problem adalah application/problem+json (skema Problem di kontrak).
type problem struct {
	Type      string               `json:"type"`
	Title     string               `json:"title"`
	Status    int                  `json:"status"`
	Detail    string               `json:"detail,omitempty"`
	Code      string               `json:"code"`
	RequestID string               `json:"request_id"`
	Errors    []service.FieldError `json:"errors,omitempty"`
}

var problemTitles = map[int]string{
	http.StatusBadRequest:            "Permintaan tidak valid",
	http.StatusUnauthorized:          "Belum terautentikasi atau kredensial tidak sah",
	http.StatusNotFound:              "Objek tidak ditemukan",
	http.StatusMethodNotAllowed:      "Metode tidak didukung",
	http.StatusConflict:              "Konflik status",
	http.StatusRequestEntityTooLarge: "Permintaan terlalu besar",
	http.StatusUnsupportedMediaType:  "Jenis konten tidak didukung",
	http.StatusUnprocessableEntity:   "Validasi aturan bisnis gagal",
	http.StatusTooManyRequests:       "Terlalu banyak permintaan",
	http.StatusInternalServerError:   "Galat tak terduga",
	http.StatusServiceUnavailable:    "Layanan belum siap",
}

var problemSlugs = map[int]string{
	http.StatusBadRequest:            "badrequest",
	http.StatusUnauthorized:          "unauthorized",
	http.StatusNotFound:              "notfound",
	http.StatusMethodNotAllowed:      "methodnotallowed",
	http.StatusConflict:              "conflict",
	http.StatusRequestEntityTooLarge: "payloadtoolarge",
	http.StatusUnsupportedMediaType:  "unsupportedmediatype",
	http.StatusUnprocessableEntity:   "unprocessable",
	http.StatusTooManyRequests:       "toomanyrequests",
	http.StatusInternalServerError:   "internalerror",
	http.StatusServiceUnavailable:    "unavailable",
}

func problemSlug(status int) string {
	if s, ok := problemSlugs[status]; ok {
		return s
	}
	return strings.ToLower(strings.ReplaceAll(http.StatusText(status), " ", ""))
}

// writeProblem menulis galat RFC 9457.
func writeProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string, fields []service.FieldError) {
	title := problemTitles[status]
	if title == "" {
		title = http.StatusText(status)
	}
	p := problem{
		Type: problemTypeBase + problemSlug(status), Title: title, Status: status,
		Detail: detail, Code: code, RequestID: middleware.GetReqID(r.Context()), Errors: fields,
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

// writeError memetakan galat layanan ke problem+json. Galat tak terduga
// dicatat ke log tanpa membocorkan detail ke klien.
func writeError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	if e, ok := service.AsError(err); ok {
		if e.Status == http.StatusTooManyRequests {
			secs := int(math.Ceil(e.RetryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
		}
		writeProblem(w, r, e.Status, e.Code, e.Detail, e.Fields)
		return
	}
	logger.Error("galat tak terduga", slog.String("request_id", middleware.GetReqID(r.Context())),
		slog.String("path", r.URL.Path), slog.String("error", err.Error()))
	writeProblem(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi galat di sistem absensi. Silakan coba lagi.", nil)
}

// tooMany menulis Problem 429 dengan kode spesifik (service.CodeRateLimited,
// service.CodeEnrollLocked, service.CodeManualLocked) dan Retry-After.
func tooMany(w http.ResponseWriter, r *http.Request, wait time.Duration, code, detail string) {
	writeError(w, r, nil, &service.Error{Status: http.StatusTooManyRequests, Code: code, Detail: detail, RetryAfter: wait})
}

// decodeJSON mengurai body JSON tunggal dengan DisallowUnknownFields. Ukuran
// body sudah dibatasi middleware RequestSize.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	ct := r.Header.Get("Content-Type")
	if ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		writeProblem(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Kirim body dengan Content-Type application/json.", nil)
		return false
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeProblem(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Body permintaan terlalu besar.", nil)
			return false
		}
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", jsonErrorDetail(err), nil)
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", "Body harus berisi satu objek JSON.", nil)
		return false
	}
	return true
}

func jsonErrorDetail(err error) string {
	var typeErr *json.UnmarshalTypeError
	var timeErr *time.ParseError
	switch {
	case errors.As(err, &typeErr):
		return fmt.Sprintf("Field %s bertipe salah.", typeErr.Field)
	case errors.As(err, &timeErr):
		return "Format waktu harus RFC 3339, misalnya 2026-10-17T09:00:00+07:00."
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		return "Body memuat field yang tidak dikenal: " + strings.TrimPrefix(err.Error(), "json: unknown field ") + "."
	case errors.Is(err, io.EOF):
		return "Body permintaan kosong."
	}
	return "Body bukan JSON yang valid."
}
