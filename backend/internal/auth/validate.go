package auth

import (
	"net/mail"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Batas panjang isian (selaras api/openapi.yaml).
const (
	maxEmailLen    = 254
	minPasswordLen = 10
	maxPasswordLen = 128
	minNameLen     = 2
	maxNameLen     = 120
	maxNPMLen      = 20
	maxReturnToLen = 512
)

var codeRe = regexp.MustCompile(`^[0-9]{6}$`)

// NormalizeEmail memangkas spasi, menurunkan huruf, dan memvalidasi alamat
// (tanpa nama tampilan). ok=false bila tidak valid.
func NormalizeEmail(raw string) (string, bool) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if e == "" || len(e) > maxEmailLen {
		return "", false
	}
	addr, err := mail.ParseAddress(e)
	if err != nil || addr.Address != e || addr.Name != "" {
		return "", false
	}
	at := strings.LastIndexByte(e, '@')
	if at <= 0 || !strings.Contains(e[at+1:], ".") {
		return "", false
	}
	return e, true
}

// ValidPassword memeriksa panjang sandi (10..128 karakter).
func ValidPassword(p string) bool {
	n := utf8.RuneCountInString(p)
	return n >= minPasswordLen && n <= maxPasswordLen && utf8.ValidString(p)
}

// ValidCode memeriksa format OTP 6 digit.
func ValidCode(c string) bool { return codeRe.MatchString(c) }

// CleanName memangkas nama dan memvalidasi panjang 2..120 karakter tanpa
// karakter kontrol.
func CleanName(raw string) (string, bool) {
	n := strings.Join(strings.Fields(raw), " ")
	l := utf8.RuneCountInString(n)
	if l < minNameLen || l > maxNameLen || hasControl(n) {
		return "", false
	}
	return n, true
}

// CleanNPM memangkas NPM; "" berarti kosong (NULL). ok=false bila terlalu panjang.
func CleanNPM(raw string) (string, bool) {
	n := strings.TrimSpace(raw)
	if utf8.RuneCountInString(n) > maxNPMLen || hasControl(n) {
		return "", false
	}
	return n, true
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// DefaultReturnTo dipakai bila return_to kosong.
const DefaultReturnTo = "/app"

// SafeReturnTo memvalidasi return_to: wajib diawali /app, /panel, atau
// /events (diikuti akhir string, '/', '?', atau '#'); menolak '//',
// backslash, karakter kontrol, dan panjang > 512. "" menjadi DefaultReturnTo.
func SafeReturnTo(raw string) (string, bool) {
	if raw == "" {
		return DefaultReturnTo, true
	}
	if len(raw) > maxReturnToLen || strings.Contains(raw, "//") || strings.ContainsRune(raw, '\\') || hasControl(raw) {
		return "", false
	}
	for _, p := range []string{"/app", "/panel", "/events"} {
		if raw == p {
			return raw, true
		}
		if strings.HasPrefix(raw, p) {
			switch raw[len(p)] {
			case '/', '?', '#':
				return raw, true
			}
		}
	}
	return "", false
}

// IsAdminEmail: admin efektif = email ada di ADMIN_EMAILS (tanpa beda huruf)
// DAN sudah terverifikasi. Dievaluasi per request, tidak bisa diberikan dari panel.
func IsAdminEmail(admins []string, email string, verified bool) bool {
	if !verified || email == "" {
		return false
	}
	e := strings.ToLower(strings.TrimSpace(email))
	return slices.ContainsFunc(admins, func(a string) bool { return strings.ToLower(strings.TrimSpace(a)) == e })
}

// GoogleAuthoritative: Google dianggap otoritatif atas email hanya untuk
// @gmail.com, atau bila email_verified dan klaim hd terisi (serta sama dengan
// domain email).
func GoogleAuthoritative(email string, emailVerified bool, hd string) bool {
	e := strings.ToLower(email)
	if strings.HasSuffix(e, "@gmail.com") {
		return emailVerified
	}
	at := strings.LastIndexByte(e, '@')
	return emailVerified && hd != "" && at > 0 && e[at+1:] == strings.ToLower(hd)
}

// Tujuan consent yang dikenal API (§8.4).
const (
	PurposePrivacyNotice = "privacy_notice"
	PurposePromotion     = "promotion"
)

// KnownPurpose bernilai true untuk purpose yang boleh ditarik lewat API.
func KnownPurpose(p string) bool { return p == PurposePrivacyNotice || p == PurposePromotion }

// ConsentRow adalah satu baris consents (append-only).
type ConsentRow struct {
	Purpose string
	Granted bool
	Version string
	At      time.Time
}

// ConsentView adalah status consent terbaru per purpose (skema Consent).
type ConsentView struct {
	Purpose       string     `json:"purpose"`
	Status        string     `json:"status"`
	NoticeVersion string     `json:"notice_version"`
	GrantedAt     time.Time  `json:"granted_at"`
	WithdrawnAt   *time.Time `json:"withdrawn_at"`
}

// FoldConsents meringkas baris consent (urut waktu naik) menjadi status
// terbaru per purpose yang dikenal, urut nama purpose.
func FoldConsents(rows []ConsentRow) []ConsentView {
	byPurpose := map[string]*ConsentView{}
	for _, r := range rows {
		if !KnownPurpose(r.Purpose) {
			continue
		}
		v, ok := byPurpose[r.Purpose]
		if !ok {
			v = &ConsentView{Purpose: r.Purpose, GrantedAt: r.At}
			byPurpose[r.Purpose] = v
		}
		v.NoticeVersion = r.Version
		if r.Granted {
			v.Status = "granted"
			v.GrantedAt = r.At
			v.WithdrawnAt = nil
		} else {
			v.Status = "withdrawn"
			at := r.At
			v.WithdrawnAt = &at
		}
	}
	out := make([]ConsentView, 0, len(byPurpose))
	for _, v := range byPurpose {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Purpose < out[j].Purpose })
	return out
}
