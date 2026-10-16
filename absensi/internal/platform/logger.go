package platform

import (
	"io"
	"log/slog"
)

// ServiceName dipakai sebagai atribut "service" di setiap baris log.
const ServiceName = "absensi"

// NewLogger membuat logger slog berformat JSON dengan atribut service.
func NewLogger(w io.Writer, level slog.Level) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(h).With(slog.String("service", ServiceName))
}

// Secret menyimpan nilai rahasia (DSN, kunci API, secret webhook).
// Nilainya tidak pernah muncul di log, fmt, maupun JSON.
type Secret string

const redacted = "[REDACTED]"

// Reveal mengembalikan nilai asli. Panggil hanya di titik pemakaian.
func (s Secret) Reveal() string { return string(s) }

// IsSet melaporkan apakah rahasia terisi.
func (s Secret) IsSet() bool { return s != "" }

// String menyamarkan nilai untuk fmt (%s, %v).
func (s Secret) String() string { return redacted }

// GoString menyamarkan nilai untuk %#v.
func (s Secret) GoString() string { return redacted }

// LogValue menyamarkan nilai untuk slog.
func (s Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalText menyamarkan nilai untuk encoding JSON/teks.
func (s Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }
