// Package webhook mengirim webhook keluar sistem absensi ke core dengan format
// Standard Webhooks (PLAN §4e):
//   - webhook-id sama di setiap retry;
//   - webhook-timestamp (unix detik) diperbarui tiap percobaan;
//   - webhook-signature "v1,<base64 HMAC-SHA256(secret, id.timestamp.body)>",
//     dua tanda tangan dipisah spasi saat rotasi secret.
//
// Kunci HMAC adalah byte mentah string ABSENSI_WEBHOOK_SECRET (tanpa dekode
// prefiks whsec_), sama dengan verifikasi di core.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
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

// Sign menghitung satu tanda tangan "v1,<base64>" atas id.timestamp.body.
func Sign(secret []byte, id string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(id))
	mac.Write([]byte{'.'})
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte{'.'})
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// SignatureHeader menyusun nilai header webhook-signature untuk semua secret
// yang terisi (secret aktif dulu, lalu secret lama saat rotasi).
func SignatureHeader(secrets [][]byte, id string, ts int64, body []byte) string {
	parts := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if len(s) == 0 {
			continue
		}
		parts = append(parts, Sign(s, id, ts, body))
	}
	return strings.Join(parts, " ")
}

// Verify memeriksa header webhook-signature terhadap secret dengan toleransi
// waktu. Dipakai di tes dan sebagai referensi implementasi sisi core.
func Verify(secret []byte, id, tsHeader, sigHeader string, body []byte, now time.Time, tolerance time.Duration) bool {
	ts, err := strconv.ParseInt(tsHeader, 10, 64)
	if err != nil {
		return false
	}
	d := now.Sub(time.Unix(ts, 0))
	if d > tolerance || d < -tolerance {
		return false
	}
	want := Sign(secret, id, ts, body)
	ok := false
	for _, sig := range strings.Fields(sigHeader) {
		if hmac.Equal([]byte(sig), []byte(want)) {
			ok = true
		}
	}
	return ok
}

// Schedule adalah jadwal retry pengiriman webhook.
type Schedule struct {
	// Delays adalah jeda setelah percobaan gagal ke-1, ke-2, dan seterusnya.
	Delays []time.Duration
	// Repeat adalah jeda setelah Delays habis.
	Repeat time.Duration
	// MaxAge adalah umur maksimum pengiriman (dihitung dari created_at);
	// percobaan berikutnya yang jatuh setelahnya membuat status failed.
	MaxAge time.Duration
}

// DefaultSchedule: 10 dtk, 30 dtk, 2 mnt, 10 mnt, 30 mnt, 1 jam, lalu per jam
// sampai 24 jam, kemudian failed.
func DefaultSchedule() Schedule {
	return Schedule{
		Delays: []time.Duration{
			10 * time.Second, 30 * time.Second, 2 * time.Minute,
			10 * time.Minute, 30 * time.Minute, time.Hour,
		},
		Repeat: time.Hour,
		MaxAge: 24 * time.Hour,
	}
}

// Scaled membagi semua durasi dengan div (uji "TTL dipadatkan").
func (s Schedule) Scaled(div int) Schedule {
	if div <= 1 {
		return s
	}
	out := Schedule{Repeat: s.Repeat / time.Duration(div), MaxAge: s.MaxAge / time.Duration(div)}
	for _, d := range s.Delays {
		out.Delays = append(out.Delays, d/time.Duration(div))
	}
	return out
}

// Next menentukan waktu percobaan berikutnya setelah attempts percobaan gagal
// (attempts >= 1). ok=false berarti menyerah (status failed).
func (s Schedule) Next(attempts int, createdAt, now time.Time) (time.Time, bool) {
	d := s.Repeat
	if attempts >= 1 && attempts <= len(s.Delays) {
		d = s.Delays[attempts-1]
	}
	next := now.Add(d)
	if next.After(createdAt.Add(s.MaxAge)) {
		return time.Time{}, false
	}
	return next, true
}
