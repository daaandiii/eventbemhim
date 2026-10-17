package mailer

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// unfold membalik pelipatan baris RFC 5545 (CRLF + spasi).
func unfold(s string) string { return strings.ReplaceAll(s, "\r\n ", "") }

func TestICS(t *testing.T) {
	start := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC) // 09.00 WIB
	ev := CalendarEvent{
		UID:      CalendarUID("0192f0aa-1111-7222-8333-944455556666", "BemHim.Dandi.biz.id"),
		Sequence: 2, Start: start, End: start.Add(3 * time.Hour),
		Summary:     `Seminar, AI; Data\Sains`,
		Location:    "Aula B\nGedung Rektorat",
		Description: strings.Repeat("Bawa KTM dan tiba lebih awal ", 6) + "ÄÖÜ ✓ 日本語",
		URL:         "https://bemhim.dandi.biz.id/app/pendaftaran/1",
		Stamp:       time.Date(2026, 10, 17, 1, 2, 3, 0, time.UTC),
	}
	raw := string(ICS(ev))
	if !strings.HasSuffix(raw, "END:VCALENDAR\r\n") || strings.Contains(strings.ReplaceAll(raw, "\r\n", ""), "\n") {
		t.Fatalf("baris harus CRLF:\n%q", raw)
	}
	for _, l := range strings.Split(strings.TrimSuffix(raw, "\r\n"), "\r\n") {
		if len(l) > 75 {
			t.Errorf("baris %d oktet > 75: %q", len(l), l)
		}
		if !utf8.ValidString(l) {
			t.Errorf("lipatan memotong UTF-8: %q", l)
		}
	}
	text := unfold(raw)
	for _, want := range []string{
		"METHOD:PUBLISH", "TZID:Asia/Jakarta", "TZOFFSETTO:+0700",
		"UID:event-0192f0aa-1111-7222-8333-944455556666@bemhim.dandi.biz.id",
		"DTSTAMP:20261017T010203Z", "SEQUENCE:2",
		"DTSTART;TZID=Asia/Jakarta:20261024T090000", "DTEND;TZID=Asia/Jakarta:20261024T120000",
		`SUMMARY:Seminar\, AI\; Data\\Sains`, `LOCATION:Aula B\nGedung Rektorat`,
		"URL:https://bemhim.dandi.biz.id/app/pendaftaran/1", "ÄÖÜ ✓ 日本語", "TRIGGER:-PT1H",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("ICS tanpa %q:\n%s", want, text)
		}
	}
	// Selesai tidak setelah mulai: durasi 1 jam; URL non-http dibuang; lokasi kosong tidak ditulis.
	bad := unfold(string(ICS(CalendarEvent{UID: "u", Start: start, End: start, Summary: "x", URL: "javascript:alert(1)"})))
	if !strings.Contains(bad, "DTEND;TZID=Asia/Jakarta:20261024T100000") || strings.Contains(bad, "URL:") || strings.Contains(bad, "LOCATION") {
		t.Fatalf("ICS tepi:\n%s", bad)
	}
	if CalendarUID("e1", "") != "event-e1@eventbemhim" {
		t.Fatal("CalendarUID tanpa host")
	}
}

func TestPlainParagraphs(t *testing.T) {
	text, paras := PlainParagraphs("Halo semua,\r\nRuang pindah ke Aula B.  \r\n\r\n\r\n\nBawa KTM.\n")
	if text != "Halo semua,\nRuang pindah ke Aula B.\n\nBawa KTM." || len(paras) != 2 || len(paras[0]) != 2 || paras[1][0] != "Bawa KTM." {
		t.Fatalf("PlainParagraphs = %q %v", text, paras)
	}
	if text, paras := PlainParagraphs("  \n "); text != "" || len(paras) != 0 {
		t.Fatalf("kosong = %q %v", text, paras)
	}
}
