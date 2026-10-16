// Package codes berisi utilitas kode dan token sistem absensi: normalisasi
// kode pendek Crockford base32, pembangkit kode/token acak, dan hash sha256.
//
// Mitra tidak pernah menyimpan kode mentah: pass_code, token pemasangan, kode
// pemasangan, dan token perangkat hanya disimpan sebagai sha256.
package codes

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// Alphabet adalah alfabet Crockford base32 (tanpa I, L, O, U).
const Alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// ShortCodeLen adalah panjang kode pendek tiket dan kode pemasangan perangkat.
const ShortCodeLen = 8

// Batas panjang pass_code (isi QR) sesuai kontrak PassUpsert.
const (
	PassCodeMinLen = 16
	PassCodeMaxLen = 128
)

// ErrInvalidFormat dikembalikan bila kode tidak sesuai format.
var ErrInvalidFormat = errors.New("format kode tidak valid")

// NormalizeShortCode menormalkan input kode pendek ala Crockford: huruf
// besar, buang spasi dan tanda hubung, O menjadi 0, I/L menjadi 1, tolak U.
// Hasilnya wajib tepat 8 karakter alfabet Crockford.
func NormalizeShortCode(s string) (string, error) {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == ' ' || r == '-' || r == '\t' || r == '_':
			continue
		case r >= 'a' && r <= 'z':
			r -= 'a' - 'A'
		}
		switch r {
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		case 'U':
			return "", ErrInvalidFormat
		}
		if r > 127 || strings.IndexRune(Alphabet, r) < 0 {
			return "", ErrInvalidFormat
		}
		b.WriteRune(r)
		if b.Len() > ShortCodeLen {
			return "", ErrInvalidFormat
		}
	}
	if b.Len() != ShortCodeLen {
		return "", ErrInvalidFormat
	}
	return b.String(), nil
}

// IsShortCode melaporkan apakah s sudah berupa kode pendek kanonik.
func IsShortCode(s string) bool {
	if len(s) != ShortCodeLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(Alphabet, s[i]) < 0 {
			return false
		}
	}
	return true
}

// ValidPassCode memeriksa format isi QR: 16 sampai 128 karakter ASCII cetak
// tanpa spasi.
func ValidPassCode(s string) bool {
	if len(s) < PassCodeMinLen || len(s) > PassCodeMaxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

// NewShortCode membangkitkan kode Crockford acak 8 karakter (40 bit).
func NewShortCode() (string, error) {
	var buf [ShortCodeLen]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	out := make([]byte, ShortCodeLen)
	for i, v := range buf {
		out[i] = Alphabet[int(v)&31]
	}
	return string(out), nil
}

// NewToken membangkitkan n byte acak dan mengembalikan bentuk base64url
// (tanpa padding) beserta byte mentahnya.
func NewToken(n int) (string, []byte, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	return base64.RawURLEncoding.EncodeToString(raw), raw, nil
}

// DecodeToken mengurai token base64url tanpa padding dengan panjang byte n.
func DecodeToken(s string, n int) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(raw) != n {
		return nil, ErrInvalidFormat
	}
	return raw, nil
}

// Hash mengembalikan sha256 mentah (32 byte) dari b.
func Hash(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

// HashString mengembalikan sha256 mentah (32 byte) dari s.
func HashString(s string) []byte { return Hash([]byte(s)) }
