package mailer

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
)

// Lampiran kalender (BL-43): berkas iCalendar RFC 5545 METHOD:PUBLISH di email
// tiket dan email perubahan jadwal, agar peserta bisa menambahkan event ke
// kalender. UID stabil per event (bukan per tiket) dan SEQUENCE mengikuti versi
// event, sehingga mengimpor berkas dari email perubahan memperbarui entri lama.
const (
	// ICSContentType adalah Content-Type lampiran .ics.
	ICSContentType = "text/calendar; charset=utf-8; method=PUBLISH"
	// ICSFileName adalah nama berkas lampiran .ics.
	ICSFileName = "jadwal-event.ics"
	// ICSTimezone adalah TZID waktu event (WIB, UTC+7 tanpa DST).
	ICSTimezone   = "Asia/Jakarta"
	icsFoldOctets = 75
)

// CalendarEvent adalah isi satu VEVENT.
type CalendarEvent struct {
	UID         string // stabil per event, lihat CalendarUID
	Sequence    int    // naik setiap event berubah (versi event - 1)
	Start, End  time.Time
	Summary     string
	Location    string // kosong = tanpa LOCATION
	Description string
	URL         string // http/https; kosong = tanpa URL
	Stamp       time.Time
}

// CalendarUID membentuk UID stabil "event-<id>@<host>" (host dari
// PUBLIC_BASE_URL; kosong = "eventbemhim").
func CalendarUID(eventID, host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		host = "eventbemhim"
	}
	return "event-" + eventID + "@" + host
}

// ICS menghasilkan berkas iCalendar satu event: baris CRLF, dilipat pada 75
// oktet tanpa memotong karakter UTF-8, teks di-escape (\ ; , baris baru), dan
// waktu lokal WIB dengan TZID Asia/Jakarta beserta VTIMEZONE-nya.
func ICS(ev CalendarEvent) []byte {
	end := ev.End
	if !end.After(ev.Start) {
		end = ev.Start.Add(time.Hour)
	}
	stamp := ev.Stamp
	if stamp.IsZero() {
		stamp = time.Now()
	}
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Eventbemhim//Tiket Event//ID",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"BEGIN:VTIMEZONE",
		"TZID:" + ICSTimezone,
		"BEGIN:STANDARD",
		"DTSTART:19700101T000000",
		"TZOFFSETFROM:+0700",
		"TZOFFSETTO:+0700",
		"TZNAME:WIB",
		"END:STANDARD",
		"END:VTIMEZONE",
		"BEGIN:VEVENT",
		"UID:" + icsText(ev.UID),
		"DTSTAMP:" + stamp.UTC().Format("20060102T150405Z"),
		fmt.Sprintf("SEQUENCE:%d", max(ev.Sequence, 0)),
		"DTSTART;TZID=" + ICSTimezone + ":" + icsLocal(ev.Start),
		"DTEND;TZID=" + ICSTimezone + ":" + icsLocal(end),
		"SUMMARY:" + icsText(ev.Summary),
	}
	if loc := strings.TrimSpace(ev.Location); loc != "" {
		lines = append(lines, "LOCATION:"+icsText(loc))
	}
	if d := strings.TrimSpace(ev.Description); d != "" {
		lines = append(lines, "DESCRIPTION:"+icsText(d))
	}
	if u := strings.TrimSpace(ev.URL); strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
		lines = append(lines, "URL:"+icsURI(u))
	}
	lines = append(lines,
		"STATUS:CONFIRMED",
		"TRANSP:OPAQUE",
		"BEGIN:VALARM",
		"ACTION:DISPLAY",
		"TRIGGER:-PT1H",
		"DESCRIPTION:"+icsText("Pengingat: "+ev.Summary),
		"END:VALARM",
		"END:VEVENT",
		"END:VCALENDAR",
	)
	var b bytes.Buffer
	for _, l := range lines {
		b.WriteString(icsFold(l))
		b.WriteString("\r\n")
	}
	return b.Bytes()
}

// icsLocal memformat waktu sebagai waktu lokal WIB (DATE-TIME bentuk 2 RFC 5545).
func icsLocal(t time.Time) string { return t.In(idfmt.WIB).Format("20060102T150405") }

// icsText meng-escape nilai TEXT (RFC 5545 §3.3.11): \ ; , dan baris baru;
// karakter kontrol lain dibuang.
func icsText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == ';':
			b.WriteString(`\;`)
		case r == ',':
			b.WriteString(`\,`)
		case r == '\n':
			b.WriteString(`\n`)
		case r < 0x20 || r == 0x7f:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// icsURI membuang karakter kontrol dan spasi dari nilai URI (tanpa escape TEXT).
func icsURI(s string) string {
	return strings.Map(func(r rune) rune {
		if r <= 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// icsFold melipat satu baris konten menjadi potongan maksimal 75 oktet
// (lanjutan diawali satu spasi) tanpa memotong urutan UTF-8.
func icsFold(line string) string {
	if len(line) <= icsFoldOctets {
		return line
	}
	var b strings.Builder
	width := 0
	for _, r := range line {
		n := utf8.RuneLen(r)
		if width+n > icsFoldOctets {
			b.WriteString("\r\n ")
			width = 1 // spasi awal baris lanjutan ikut dihitung
		}
		b.WriteRune(r)
		width += n
	}
	return b.String()
}
