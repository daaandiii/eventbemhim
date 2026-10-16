package certificate

import (
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
)

// crockford adalah alfabet Crockford base32 (tanpa I, L, O, U), sama dengan kode tiket.
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var verifyEncoding = base32.NewEncoding(crockford).WithPadding(base32.NoPadding)

// VerifyCodeLen adalah panjang verify_code: 128 bit acak = 26 karakter base32.
const VerifyCodeLen = 26

var romans = [...]string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}

// RomanMonth mengembalikan bulan dalam angka Romawi (I..XII).
func RomanMonth(m time.Month) string {
	if m < time.January || m > time.December {
		return ""
	}
	return romans[m-1]
}

// Period mengembalikan tahun dan bulan t dalam zona Asia/Jakarta (WIB, tanpa DST).
func Period(t time.Time) (int, time.Month) {
	w := t.In(idfmt.WIB)
	return w.Year(), w.Month()
}

// FormatSerial menyusun nomor seri {seq:03}/SERT/{ORG}/{bulan_romawi}/{tahun};
// bulan dan tahun dihitung dalam zona Asia/Jakarta.
func FormatSerial(seq int, orgCode string, t time.Time) string {
	y, m := Period(t)
	return fmt.Sprintf("%03d/SERT/%s/%s/%d", seq, strings.ToUpper(orgCode), RomanMonth(m), y)
}

// nextSeqSQL menaikkan counter per (org, tahun) secara atomik di tx yang sama.
const nextSeqSQL = `INSERT INTO certificate_counters (org_id, year, last_seq)
	VALUES ($1::uuid, $2, 1)
	ON CONFLICT (org_id, year) DO UPDATE SET last_seq = certificate_counters.last_seq + 1
	RETURNING last_seq`

// NewVerifyCode membuat kode verifikasi acak 128 bit (26 karakter Crockford base32),
// terpisah dari nomor seri.
func NewVerifyCode() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return verifyEncoding.EncodeToString(b[:]), nil
}

// NormalizeVerifyCode menormalkan input pengguna: huruf besar, buang spasi/strip,
// O→0, I/L→1. Mengembalikan false bila format tidak valid (termasuk huruf U).
func NormalizeVerifyCode(s string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch {
		case r == ' ' || r == '-' || r == '\t':
			continue
		case r == 'O':
			r = '0'
		case r == 'I' || r == 'L':
			r = '1'
		}
		if !strings.ContainsRune(crockford, r) {
			return "", false
		}
		b.WriteRune(r)
	}
	out := b.String()
	if len(out) != VerifyCodeLen {
		return "", false
	}
	return out, true
}
