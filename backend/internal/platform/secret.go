package platform

import "log/slog"

// redacted adalah teks pengganti untuk semua nilai rahasia di log dan keluaran.
const redacted = "[REDACTED]"

// Secret menyimpan nilai rahasia (password, kunci API, DSN berpassword).
// Nilainya tidak pernah muncul lewat slog, fmt (%v, %s, %+v, %#v), JSON, atau text marshaling.
// Gunakan Reveal() hanya tepat di titik pemakaian.
type Secret string

// Reveal mengembalikan nilai asli. Jangan pernah meneruskan hasilnya ke logger.
func (s Secret) Reveal() string { return string(s) }

// IsZero bernilai true bila rahasia kosong.
func (s Secret) IsZero() bool { return s == "" }

// LogValue memenuhi slog.LogValuer.
func (s Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// String memenuhi fmt.Stringer.
func (s Secret) String() string { return redacted }

// GoString memenuhi fmt.GoStringer (%#v).
func (s Secret) GoString() string { return redacted }

// MarshalText memenuhi encoding.TextMarshaler (dipakai juga oleh encoding/json).
func (s Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }
