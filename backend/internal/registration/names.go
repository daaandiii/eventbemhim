package registration

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Batas panjang nama di sertifikat (rune, setelah NFC dan rapikan spasi).
const (
	CertNameMin = 3
	CertNameMax = 80
)

// NormalizeCertificateName menormalkan nama sertifikat ke NFC, merapikan
// spasi, dan menolak karakter kontrol/format (mis. zero-width). ok=false bila
// tidak valid.
func NormalizeCertificateName(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	s = norm.NFC.String(s)
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return "", false
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	n := utf8.RuneCountInString(s)
	if n < CertNameMin || n > CertNameMax {
		return "", false
	}
	return s, true
}
