package platform

import (
	"log/slog"
	"net/http"
	"time"
	"uuid"
)

const (
	// HeaderRequestID diteruskan per hop (gateway -> api -> outbox -> AMQP -> worker -> mitra).
	HeaderRequestID = "X-Request-ID"
	// HeaderCorrelationID mengikat beberapa request dalam satu alur bisnis.
	HeaderCorrelationID = "X-Correlation-ID"
	maxIDLen            = 128
)

// NewID membuat ID acak (UUIDv7, stdlib Go 1.27).
func NewID() string { return uuid.NewV7().String() }

// validID menerima ID dari klien/gateway hanya bila pendek dan berkarakter aman,
// supaya tidak bisa dipakai untuk injeksi log.
func validID(s string) bool {
	if s == "" || len(s) > maxIDLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '-', c == '_', c == '.', c == ':':
		default:
			return false
		}
	}
	return true
}

// RequestID meneruskan X-Request-ID yang valid atau membuat yang baru, lalu
// menyimpannya di context dan header respons. Correlation ID default = request ID.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := r.Header.Get(HeaderRequestID)
		if !validID(rid) {
			rid = NewID()
		}
		cid := r.Header.Get(HeaderCorrelationID)
		if !validID(cid) {
			cid = rid
		}
		ctx := WithCorrelationID(WithRequestID(r.Context(), rid), cid)
		w.Header().Set(HeaderRequestID, rid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

// Flush meneruskan http.Flusher (dibutuhkan SSE).
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap mendukung http.ResponseController.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// AccessLog mencatat satu baris log JSON per request. Query string tidak pernah
// dicatat karena bisa berisi token.
func AccessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			level := slog.LevelInfo
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				level = slog.LevelDebug
			}
			log.LogAttrs(r.Context(), level, "http_request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int("bytes", rec.bytes),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			)
		})
	}
}
