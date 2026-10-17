package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// Notice adalah satu versi Pemberitahuan Privasi (satu baris privacy_notices).
// Consent merujuk Version; SHA256 mengikat versi itu ke teks kanoniknya.
type Notice struct {
	Version     string
	Text        string    // teks kanonik yang di-hash ke privacy_notices.sha256
	EffectiveAt time.Time // UTC
}

// SHA256 mengembalikan hex sha256 dari teks kanonik.
func (n Notice) SHA256() string {
	sum := sha256.Sum256([]byte(n.Text))
	return hex.EncodeToString(sum[:])
}

// NoticeV1 adalah versi 1.0 yang dibuat migrasi 00080_privacy_notice.sql, bukan
// oleh seed demo, agar instans tanpa data demo tetap menerima pendaftaran akun
// dan event. Nilainya sama persis dengan baris yang dulu ditulis seed (versi dan
// teks kanonik yang di-hash) sehingga consent lama tetap cocok; versi dan tanggal
// efektif (00.00 WIB) sama dengan privacyNotice di web/src/config.ts. Versi
// berikutnya ditambahkan lewat migrasi baru, tidak dengan mengubah nilai ini.
var NoticeV1 = Notice{
	Version:     "1.0",
	Text:        "Pemberitahuan Privasi Eventbemhim versi 1.0 (2026-10-17)",
	EffectiveAt: time.Date(2026, 10, 16, 17, 0, 0, 0, time.UTC), // 17 Oktober 2026 00.00 WIB
}
