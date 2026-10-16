package codes

import (
	"bytes"
	"errors"
	"testing"
)

func TestNormalizeShortCode(t *testing.T) {
	ok := map[string]string{
		"AB12CD34":    "AB12CD34",
		"ab12cd34":    "AB12CD34",
		"ab12-cd34":   "AB12CD34",
		" AB12 CD34 ": "AB12CD34",
		"OOOOIIII":    "00001111",
		"oillOILL":    "01110111",
		"abcd_efgh":   "ABCDEFGH",
	}
	for in, want := range ok {
		got, err := NormalizeShortCode(in)
		if err != nil || got != want {
			t.Errorf("NormalizeShortCode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"", "AB12CD3", "AB12CD345", "AB12CDU4", "uuuuuuuu", "AB12CD3!", "AB12CD3é", "ABCDEFGHJ"}
	for _, in := range bad {
		if got, err := NormalizeShortCode(in); !errors.Is(err, ErrInvalidFormat) {
			t.Errorf("NormalizeShortCode(%q) = %q, %v; want ErrInvalidFormat", in, got, err)
		}
	}
}

func TestNewShortCode(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		c, err := NewShortCode()
		if err != nil {
			t.Fatal(err)
		}
		if !IsShortCode(c) {
			t.Fatalf("kode %q bukan Crockford 8 karakter", c)
		}
		n, err := NormalizeShortCode(c)
		if err != nil || n != c {
			t.Fatalf("kode %q tidak stabil saat dinormalkan: %q %v", c, n, err)
		}
		seen[c] = true
	}
	if len(seen) < 195 {
		t.Fatalf("kode acak terlalu sering sama: %d unik", len(seen))
	}
}

func TestValidPassCode(t *testing.T) {
	cases := map[string]bool{
		"0123456789abcdef":                     true,
		"0123456789abcde":                      false,
		"0123456789 abcdef":                    false,
		string(bytes.Repeat([]byte("a"), 128)): true,
		string(bytes.Repeat([]byte("a"), 129)): false,
		"0123456789abcdef\n":                   false,
	}
	for in, want := range cases {
		if got := ValidPassCode(in); got != want {
			t.Errorf("ValidPassCode(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestTokenRoundTrip(t *testing.T) {
	s, raw, err := NewToken(32)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 43 {
		t.Fatalf("panjang token base64url = %d, want 43", len(s))
	}
	got, err := DecodeToken(s, 32)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("DecodeToken gagal: %v", err)
	}
	if _, err := DecodeToken(s[:40], 32); err == nil {
		t.Fatal("token terpotong seharusnya ditolak")
	}
	if _, err := DecodeToken("!!!", 32); err == nil {
		t.Fatal("token rusak seharusnya ditolak")
	}
	if len(Hash(raw)) != 32 || bytes.Equal(Hash(raw), HashString("x")) {
		t.Fatal("hash tidak sesuai")
	}
}
