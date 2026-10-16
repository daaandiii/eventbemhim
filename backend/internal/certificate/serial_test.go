package certificate

import (
	"strings"
	"testing"
	"time"
)

func TestRomanMonth(t *testing.T) {
	want := []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}
	for i, w := range want {
		if got := RomanMonth(time.Month(i + 1)); got != w {
			t.Errorf("RomanMonth(%d) = %q, want %q", i+1, got, w)
		}
	}
	if RomanMonth(0) != "" || RomanMonth(13) != "" {
		t.Error("bulan di luar 1..12 harus kosong")
	}
}

func TestFormatSerialJakartaZone(t *testing.T) {
	// 1 Nov 2026 00.30 WIB = 31 Okt 2026 17.30 UTC: harus tercatat bulan XI.
	closed := time.Date(2026, 10, 31, 17, 30, 0, 0, time.UTC)
	if got, want := FormatSerial(7, "bemft", closed), "007/SERT/BEMFT/XI/2026"; got != want {
		t.Fatalf("FormatSerial = %q, want %q", got, want)
	}
	// Pergantian tahun: 1 Jan 2027 00.10 WIB = 31 Des 2026 17.10 UTC.
	ny := time.Date(2026, 12, 31, 17, 10, 0, 0, time.UTC)
	if got, want := FormatSerial(1, "HIMTI", ny), "001/SERT/HIMTI/I/2027"; got != want {
		t.Fatalf("FormatSerial = %q, want %q", got, want)
	}
	if y, m := Period(ny); y != 2027 || m != time.January {
		t.Fatalf("Period = %d %v", y, m)
	}
	if got := FormatSerial(1234, "X1", closed); got != "1234/SERT/X1/XI/2026" {
		t.Fatalf("seq > 999 tidak boleh dipotong: %q", got)
	}
}

func TestVerifyCode(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c, err := NewVerifyCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != VerifyCodeLen {
			t.Fatalf("panjang %d, want %d", len(c), VerifyCodeLen)
		}
		if strings.ContainsAny(c, "ILOU") {
			t.Fatalf("kode memuat huruf terlarang: %s", c)
		}
		if seen[c] {
			t.Fatalf("kode duplikat: %s", c)
		}
		seen[c] = true
		n, ok := NormalizeVerifyCode(strings.ToLower(c[:13]) + "-" + c[13:])
		if !ok || n != c {
			t.Fatalf("normalisasi gagal: %q -> %q %v", c, n, ok)
		}
	}
	if n, ok := NormalizeVerifyCode("o1il" + strings.Repeat("0", 22)); !ok || n != "0111"+strings.Repeat("0", 22) {
		t.Fatalf("substitusi Crockford: %q %v", n, ok)
	}
	for _, bad := range []string{"", "ABC", strings.Repeat("U", 26), strings.Repeat("0", 27), strings.Repeat("#", 26)} {
		if _, ok := NormalizeVerifyCode(bad); ok {
			t.Errorf("kode %q harus ditolak", bad)
		}
	}
}
