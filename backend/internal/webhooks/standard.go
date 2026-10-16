// Package webhooks menerima webhook masuk. Absensi (mitra) mengirim format
// Standard Webhooks (docs/PLAN.md §4e): header webhook-id (sama di setiap
// retry), webhook-timestamp (unix detik, diperbarui tiap percobaan), dan
// webhook-signature "v1,<base64 HMAC-SHA256(secret, id.timestamp.body)>";
// saat rotasi secret dikirim dua tanda tangan dipisah spasi. Core memakai
// toleransi ±5 mnt, hmac.Equal, dan dedupe inbound_webhooks(source, webhook_id).
package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Nama header Standard Webhooks.
const (
	HeaderID        = "webhook-id"
	HeaderTimestamp = "webhook-timestamp"
	HeaderSignature = "webhook-signature"
)

// DefaultTolerance adalah toleransi selisih webhook-timestamp dengan jam core.
const DefaultTolerance = 5 * time.Minute

// Galat verifikasi (pesan tanpa nilai rahasia).
var (
	ErrNoSecret       = errors.New("webhooks: secret belum dikonfigurasi")
	ErrMissingHeaders = errors.New("webhooks: header Standard Webhooks tidak lengkap")
	ErrBadTimestamp   = errors.New("webhooks: webhook-timestamp tidak valid")
	ErrTimestampRange = errors.New("webhooks: webhook-timestamp di luar toleransi")
	ErrBadSignature   = errors.New("webhooks: tanda tangan tidak cocok")
)

// Verifier memverifikasi tanda tangan Standard Webhooks.
type Verifier struct {
	// Secrets: secret aktif lalu secret lama (rotasi). Kunci HMAC adalah byte
	// mentah string secret (tanpa dekode prefiks whsec_), sama dengan mitra.
	Secrets   [][]byte
	Tolerance time.Duration
	Now       func() time.Time
}

// Sign menghitung satu tanda tangan "v1,<base64>" atas id.timestamp.body.
func Sign(secret []byte, id string, ts int64, body []byte) string {
	return "v1," + base64.StdEncoding.EncodeToString(mac(secret, id, ts, body))
}

func mac(secret []byte, id string, ts int64, body []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(id))
	m.Write([]byte{'.'})
	m.Write([]byte(strconv.FormatInt(ts, 10)))
	m.Write([]byte{'.'})
	m.Write(body)
	return m.Sum(nil)
}

// Verify memeriksa header terhadap body. Tanda tangan yang cocok dengan salah
// satu secret diterima; perbandingan memakai hmac.Equal (waktu konstan).
func (v Verifier) Verify(id, tsHeader, sigHeader string, body []byte) error {
	secrets := make([][]byte, 0, len(v.Secrets))
	for _, s := range v.Secrets {
		if len(s) > 0 {
			secrets = append(secrets, s)
		}
	}
	if len(secrets) == 0 {
		return ErrNoSecret
	}
	id, tsHeader, sigHeader = strings.TrimSpace(id), strings.TrimSpace(tsHeader), strings.TrimSpace(sigHeader)
	if id == "" || tsHeader == "" || sigHeader == "" || len(id) > 256 {
		return ErrMissingHeaders
	}
	ts, err := strconv.ParseInt(tsHeader, 10, 64)
	if err != nil || ts <= 0 {
		return ErrBadTimestamp
	}
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	tol := v.Tolerance
	if tol <= 0 {
		tol = DefaultTolerance
	}
	if d := now().Sub(time.Unix(ts, 0)); d > tol || d < -tol {
		return ErrTimestampRange
	}
	want := make([][]byte, len(secrets))
	for i, s := range secrets {
		want[i] = mac(s, id, ts, body)
	}
	ok := false
	for _, part := range strings.Fields(sigHeader) {
		ver, sig, found := strings.Cut(part, ",")
		if !found || ver != "v1" {
			continue
		}
		got, err := base64.StdEncoding.DecodeString(sig)
		if err != nil {
			continue
		}
		for _, w := range want {
			if hmac.Equal(got, w) {
				ok = true
			}
		}
	}
	if !ok {
		return ErrBadSignature
	}
	return nil
}

// SecretsFromEnv membaca ABSENSI_WEBHOOK_SECRET (aktif) dan
// ABSENSI_WEBHOOK_SECRET_PREVIOUS (opsional, masa rotasi).
func SecretsFromEnv(get func(string) string) [][]byte {
	var out [][]byte
	for _, k := range []string{"ABSENSI_WEBHOOK_SECRET", "ABSENSI_WEBHOOK_SECRET_PREVIOUS"} {
		if v := strings.TrimSpace(get(k)); v != "" {
			out = append(out, []byte(v))
		}
	}
	return out
}
