package contact

import (
	"strings"
	"testing"
)

func sp(s string) *string { return &s }

func TestNormalizeWhatsApp(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"081234567890", "+6281234567890", true},
		{"0812-3456-7890", "+6281234567890", true},
		{"+62 812 3456 7890", "+6281234567890", true},
		{"62812345678", "+62812345678", true},
		{"(0812) 345.678", "+62812345678", true},
		{"0812345678", "+62812345678", true},       // 9 digit setelah 0: batas bawah
		{"0812345678901", "+62812345678901", true}, // 12 digit: batas atas
		{"081234567", "", false},                   // terlalu pendek
		{"08123456789012", "", false},              // terlalu panjang
		{"021345678", "", false},                   // telepon rumah, bukan seluler
		{"+0812345678", "", false},                 // + wajib diikuti 62
		{"+1 202 555 0100", "", false},             // bukan Indonesia
		{"6208123456789", "", false},               // 0 setelah 62
		{"0812x3456789", "", false},                // huruf
		{"", "", false},
		{"08 12+34567890", "", false}, // + di tengah
	}
	for _, tc := range tests {
		got, ok := NormalizeWhatsApp(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeWhatsApp(%q) = %q, %v; mau %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	for _, s := range []string{"panitia@bem.unipi.ac.id", " humas.bem+seminar@gmail.com ", "a@b.co"} {
		if got, ok := NormalizeEmail(s); !ok || got != strings.TrimSpace(s) {
			t.Errorf("NormalizeEmail(%q) = %q, %v; mau valid", s, got, ok)
		}
	}
	for _, s := range []string{"", "panitia", "panitia@localhost", "Budi <budi@x.id>", "a b@x.id", "@x.id",
		"budi@x.id.", "budi@.x.id", strings.Repeat("a", 250) + "@x.id"} {
		if got, ok := NormalizeEmail(s); ok {
			t.Errorf("NormalizeEmail(%q) = %q, mau ditolak", s, got)
		}
	}
}

func TestNormalizeGroupLink(t *testing.T) {
	ok := map[string]string{
		"https://chat.whatsapp.com/AbCdEf123":  "https://chat.whatsapp.com/AbCdEf123",
		" HTTPS://t.me/+abcdef ":               "https://t.me/+abcdef",
		"https://discord.gg/xyz?event=seminar": "https://discord.gg/xyz?event=seminar",
	}
	for in, want := range ok {
		if got, valid := NormalizeGroupLink(in); !valid || got != want {
			t.Errorf("NormalizeGroupLink(%q) = %q, %v; mau %q", in, got, valid, want)
		}
	}
	for _, s := range []string{"", "http://chat.whatsapp.com/x", "javascript:alert(1)", "https://", "https://localhost/x",
		"https://user:pass@chat.whatsapp.com/x", "https://chat.whatsapp.com/a b", "chat.whatsapp.com/abc",
		"https://" + strings.Repeat("a", 300) + ".com", "https://x.com/<script>"} {
		if got, valid := NormalizeGroupLink(s); valid {
			t.Errorf("NormalizeGroupLink(%q) = %q, mau ditolak", s, got)
		}
	}
}

func TestNormalizeName(t *testing.T) {
	if got, ok := NormalizeName("  Rina   Wulandari "); !ok || got != "Rina Wulandari" {
		t.Fatalf("NormalizeName = %q, %v", got, ok)
	}
	for _, s := range []string{"", "R", "Rina​Wulan", "Rina\x07", strings.Repeat("a", 81), "\xff\xfe"} {
		if got, ok := NormalizeName(s); ok {
			t.Errorf("NormalizeName(%q) = %q, mau ditolak", s, got)
		}
	}
}

func TestResolve(t *testing.T) {
	org := Fields{Name: sp("Sekretariat BEM"), WhatsApp: sp("+6281111111111"), Email: sp("bem@unipi.ac.id"),
		GroupLink: sp("https://chat.whatsapp.com/org")}

	if c := Resolve(Fields{}, Fields{}); c != nil {
		t.Fatalf("kontak kosong harus nil, dapat %+v", c)
	}
	// Event kosong: seluruhnya dari org.
	c := Resolve(Fields{}, org)
	if c == nil || *c.Name != "Sekretariat BEM" || *c.Email != "bem@unipi.ac.id" || *c.GroupLink != "https://chat.whatsapp.com/org" ||
		c.WhatsAppURL == nil || *c.WhatsAppURL != "https://wa.me/6281111111111" {
		t.Fatalf("cadangan org salah: %+v", c)
	}
	// Narahubung event menggantikan narahubung org secara utuh (tidak dicampur).
	c = Resolve(Fields{WhatsApp: sp("+6282222222222")}, org)
	if c.Name != nil || c.Email != nil || *c.WhatsApp != "+6282222222222" || *c.GroupLink != "https://chat.whatsapp.com/org" {
		t.Fatalf("narahubung event harus utuh, tautan grup cadangan org: %+v", c)
	}
	// Hanya tautan grup di event: narahubung tetap dari org, tautan dari event.
	c = Resolve(Fields{GroupLink: sp("https://chat.whatsapp.com/event")}, org)
	if *c.Name != "Sekretariat BEM" || *c.GroupLink != "https://chat.whatsapp.com/event" {
		t.Fatalf("tautan grup event: %+v", c)
	}
	// Tanpa WhatsApp tidak ada whatsapp_url.
	c = Resolve(Fields{Email: sp("cp@x.id")}, Fields{})
	if c.WhatsAppURL != nil || c.WhatsApp != nil || *c.Email != "cp@x.id" {
		t.Fatalf("tanpa WhatsApp: %+v", c)
	}
}

func TestColumnsDestSejajar(t *testing.T) {
	cols := strings.Split(Columns("e", "o"), ",")
	var ev, org Fields
	if len(cols) != len(Dest(&ev, &org)) || len(cols) != 8 {
		t.Fatalf("Columns (%d) dan Dest (%d) harus sejajar", len(cols), len(Dest(&ev, &org)))
	}
	if !strings.Contains(cols[0], "e.contact_name") || !strings.Contains(cols[7], "o.group_link") {
		t.Fatalf("urutan kolom: %v", cols)
	}
}
