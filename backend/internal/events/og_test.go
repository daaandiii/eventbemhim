package events

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

func ogBase(t *testing.T) platform.BaseURL {
	t.Helper()
	b, err := platform.ParseBaseURL("https://bemhim.dandi.biz.id/")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ogRow() row {
	sum := "Bedah karier\ndi industri  data."
	// 02:00-05:00 UTC = 09.00-12.00 WIB, Sabtu 24 Oktober 2026.
	return row{ID: "0192f0c8-0000-7000-8000-000000000001", Slug: "seminar-data", Title: "Seminar Data",
		Summary: &sum, Venue: " Aula\nUtama ", Status: "published", PriceIDR: 25000,
		StartsAt: time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 10, 24, 5, 0, 0, 0, time.UTC),
		Org: OrgRef{Name: "BEM Fakultas Teknik"}}
}

func TestBuildOGPage(t *testing.T) {
	base := ogBase(t)
	before := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)

	e := ogRow()
	e.Poster = newPoster("0192f0c8-0000-7000-8000-0000000000aa", "image/png", 1080, 1350, 900000, 960, 1200, before)
	p := buildOGPage(e, base, before)
	if p.Title != "Seminar Data" || p.URL != "https://bemhim.dandi.biz.id/events/seminar-data" {
		t.Fatalf("judul/url = %q %q", p.Title, p.URL)
	}
	wantDesc := "Sabtu, 24 Oktober 2026, 09.00-12.00 WIB · Aula Utama · Rp25.000 · BEM Fakultas Teknik. Bedah karier di industri data."
	if p.Description != wantDesc {
		t.Fatalf("deskripsi = %q\nmau        %q", p.Description, wantDesc)
	}
	if p.Image != "https://bemhim.dandi.biz.id/api/v1/posters/0192f0c8-0000-7000-8000-0000000000aa/og" ||
		p.ImageType != "image/jpeg" || p.ImageWidth != 960 || p.ImageHeight != 1200 || p.Card != "summary_large_image" {
		t.Fatalf("gambar = %+v", p)
	}

	// Tanpa poster: logo cadangan absolut.
	e = ogRow()
	p = buildOGPage(e, base, before)
	if p.Image != "https://bemhim.dandi.biz.id/brand/unipi.png" || p.Card != "summary" || p.ImageWidth != ogFallbackWidth {
		t.Fatalf("gambar cadangan = %+v", p)
	}

	// Gratis, lintas hari.
	e = ogRow()
	e.PriceIDR, e.Summary = 0, nil
	e.EndsAt = time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)
	p = buildOGPage(e, base, before)
	if want := "Sabtu, 24 Oktober 2026, 09.00 WIB s.d. Minggu, 25 Oktober 2026, 15.00 WIB · Aula Utama · Gratis · BEM Fakultas Teknik"; p.Description != want {
		t.Fatalf("deskripsi gratis = %q", p.Description)
	}

	// Dibatalkan: judul diberi tanda, tanpa harga.
	e = ogRow()
	e.Status = "cancelled"
	p = buildOGPage(e, base, before)
	if p.Title != "Dibatalkan: Seminar Data" || !strings.HasPrefix(p.Description, "Event ini dibatalkan penyelenggara. Jadwal semula Sabtu") ||
		strings.Contains(p.Description, "Rp") {
		t.Fatalf("batal = %q / %q", p.Title, p.Description)
	}

	// Sudah lewat: tanpa harga.
	e = ogRow()
	p = buildOGPage(e, base, e.EndsAt.Add(time.Minute))
	if !strings.HasPrefix(p.Description, "Event ini sudah selesai. ") || strings.Contains(p.Description, "Rp") {
		t.Fatalf("selesai = %q", p.Description)
	}

	// Ringkasan panjang dipotong.
	e = ogRow()
	long := strings.Repeat("ringkasan panjang ", 40)
	e.Summary = &long
	p = buildOGPage(e, base, before)
	if n := utf8.RuneCountInString(p.Description); n > ogDescMax || !strings.HasSuffix(p.Description, "…") {
		t.Fatalf("deskripsi %d rune: %q", n, p.Description)
	}
	for _, s := range append(p.Lines, p.Title, p.Description) {
		if strings.Contains(s, "—") {
			t.Fatalf("teks memuat em-dash: %q", s)
		}
	}
}

func TestOGTemplateEscape(t *testing.T) {
	e := ogRow()
	e.Title = `Seminar <script>alert("x")</script> & "AI"`
	e.Venue = `Aula "B" <i>`
	var buf bytes.Buffer
	if err := ogTmpl.Execute(&buf, buildOGPage(e, ogBase(t), e.StartsAt.Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if strings.Contains(html, "<script>") || strings.Contains(html, "<i>") {
		t.Fatalf("HTML tidak di-escape:\n%s", html)
	}
	for _, want := range []string{
		`<meta property="og:title" content="Seminar &lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt; &amp; &#34;AI&#34;">`,
		`<meta property="og:url" content="https://bemhim.dandi.biz.id/events/seminar-data">`,
		`<link rel="canonical" href="https://bemhim.dandi.biz.id/events/seminar-data">`,
		`<meta property="og:image" content="https://bemhim.dandi.biz.id/brand/unipi.png">`,
		`<meta property="og:locale" content="id_ID">`,
		`<meta name="twitter:card" content="summary">`,
		`<p>Harga: Rp25.000</p>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HTML tidak memuat %s\n%s", want, html)
		}
	}
}

func TestOGNotFoundHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	ogNotFound(rec, ogBase(t))
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Vary") != "User-Agent" ||
		rec.Header().Get("Content-Security-Policy") != ogCSP || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("404 OG: %d %v", rec.Code, rec.Header())
	}
	if body := rec.Body.String(); !strings.Contains(body, "Event tidak ditemukan") || !strings.Contains(body, `href="https://bemhim.dandi.biz.id/"`) {
		t.Fatalf("badan 404: %s", body)
	}
}

func TestOGSchedule(t *testing.T) {
	// Lintas tengah malam WIB walau tanggal UTC sama: 16:00-18:00 UTC = 23.00 s.d. 01.00 WIB.
	s := time.Date(2026, 10, 24, 16, 0, 0, 0, time.UTC)
	if got := ogSchedule(s, s.Add(2*time.Hour)); got != "Sabtu, 24 Oktober 2026, 23.00 WIB s.d. Minggu, 25 Oktober 2026, 01.00 WIB" {
		t.Fatalf("ogSchedule = %q", got)
	}
}
