package events

// Halaman pratinjau tautan per event (BL-51). Crawler pratinjau (WhatsApp,
// facebookexternalhit, Telegram, X/Twitter, Discord, LinkedIn, Slack) tidak
// menjalankan JavaScript, jadi tag OG di index.html SPA sama untuk semua event.
// Gateway meneruskan permintaan /events/{slug} ber-UA crawler ke
// GET /api/v1/events/{slug}/og yang merender HTML kecil ber-OG di sini; pengunjung
// biasa tetap mendapat SPA. Semua URL absolut dari PUBLIC_BASE_URL.

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

const (
	ogSiteName = "EventBEMHIM"
	// Gambar cadangan bila event belum punya poster: logo di aset statis web
	// (web/public/brand/unipi.png, 825 × 825, < 300 KB).
	ogFallbackImage  = "/brand/unipi.png"
	ogFallbackWidth  = 825
	ogFallbackHeight = 825
	ogDescMax        = 300
	// ogCSP: halaman hanya berisi teks dan tautan (tanpa skrip, gaya, atau gambar).
	ogCSP = "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
)

// ogPage adalah data templat halaman OG.
type ogPage struct {
	SiteName    string
	Title       string
	Description string
	URL         string
	Image       string
	ImageType   string
	ImageWidth  int
	ImageHeight int
	ImageAlt    string
	Card        string
	Lines       []string
}

var ogTmpl = template.Must(template.New("og").Parse(`<!doctype html>
<html lang="id">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · {{.SiteName}}</title>
<meta name="description" content="{{.Description}}">
<link rel="canonical" href="{{.URL}}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="{{.SiteName}}">
<meta property="og:locale" content="id_ID">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
<meta property="og:url" content="{{.URL}}">
<meta property="og:image" content="{{.Image}}">
<meta property="og:image:type" content="{{.ImageType}}">
<meta property="og:image:width" content="{{.ImageWidth}}">
<meta property="og:image:height" content="{{.ImageHeight}}">
<meta property="og:image:alt" content="{{.ImageAlt}}">
<meta name="twitter:card" content="{{.Card}}">
<meta name="twitter:title" content="{{.Title}}">
<meta name="twitter:description" content="{{.Description}}">
<meta name="twitter:image" content="{{.Image}}">
<meta name="twitter:image:alt" content="{{.ImageAlt}}">
</head>
<body>
<main>
<h1>{{.Title}}</h1>
{{range .Lines}}<p>{{.}}</p>
{{end}}<p><a href="{{.URL}}">Buka halaman event</a></p>
</main>
</body>
</html>
`))

var ogNotFoundTmpl = template.Must(template.New("og404").Parse(`<!doctype html>
<html lang="id">
<head>
<meta charset="utf-8">
<meta name="robots" content="noindex">
<title>Event tidak ditemukan · {{.SiteName}}</title>
<meta property="og:site_name" content="{{.SiteName}}">
<meta property="og:title" content="Event tidak ditemukan">
</head>
<body>
<main>
<h1>Event tidak ditemukan</h1>
<p>Tautan event ini tidak berlaku atau event belum dipublikasikan.</p>
<p><a href="{{.Home}}">Lihat event lain</a></p>
</main>
</body>
</html>
`))

// ogPageHandler: GET /events/{slug}/og. Event yang tidak terlihat publik = 404.
func (h *handler) ogPageHandler(w http.ResponseWriter, r *http.Request) {
	base := h.d.Cfg.PublicBaseURL
	cond, arg, ok := h.refCond(chi.URLParam(r, "slug"))
	if !ok {
		ogNotFound(w, base)
		return
	}
	e, err := scanRow(h.d.DB.Pool.QueryRow(r.Context(), h.selectSQL()+" WHERE "+cond+" AND "+publicVisibleSQL, arg))
	if errors.Is(err, pgx.ErrNoRows) {
		ogNotFound(w, base)
		return
	}
	if err != nil {
		h.internalError(w, r, "og", err)
		return
	}
	var buf bytes.Buffer
	if err := ogTmpl.Execute(&buf, buildOGPage(e, base, h.d.Clock.Now())); err != nil {
		h.internalError(w, r, "og render", err)
		return
	}
	writeHTML(w, http.StatusOK, "private, max-age=300", buf.Bytes())
}

func ogNotFound(w http.ResponseWriter, base platform.BaseURL) {
	var buf bytes.Buffer
	_ = ogNotFoundTmpl.Execute(&buf, map[string]string{"SiteName": ogSiteName, "Home": base.Abs("/")})
	writeHTML(w, http.StatusNotFound, "no-store", buf.Bytes())
}

// writeHTML menulis halaman OG. Isi bergantung pada User-Agent di gateway (SPA
// untuk manusia, halaman ini untuk crawler), jadi private + Vary: User-Agent
// agar cache bersama tidak pernah menyajikannya ke pengunjung biasa.
func writeHTML(w http.ResponseWriter, status int, cache string, body []byte) {
	hd := w.Header()
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", cache)
	hd.Set("Vary", "User-Agent")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", ogCSP)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// buildOGPage menyusun judul, deskripsi (tanggal WIB, tempat, harga, penyelenggara,
// ringkasan), dan og:image absolut.
func buildOGPage(e row, base platform.BaseURL, now time.Time) ogPage {
	title := e.Title
	if e.Status == "cancelled" {
		title = "Dibatalkan: " + title
	}
	p := ogPage{SiteName: ogSiteName, Title: title, URL: base.Abs("/events/" + url.PathEscape(e.Slug)),
		ImageAlt: "Poster " + e.Title}
	when := ogSchedule(e.StartsAt, e.EndsAt)
	venue := oneLine(e.Venue)
	ended := e.Status == "closed" || !e.EndsAt.After(now)
	open := e.Status == "published" && !ended
	facts := []string{when}
	if venue != "" {
		facts = append(facts, venue)
	}
	if open {
		facts = append(facts, ogPrice(e.PriceIDR))
	}
	facts = append(facts, oneLine(e.Org.Name))
	desc, lead := strings.Join(facts, " · "), ""
	switch {
	case e.Status == "cancelled":
		lead = "Event ini dibatalkan penyelenggara."
		desc = lead + " Jadwal semula " + desc
	case ended:
		lead = "Event ini sudah selesai."
		desc = lead + " " + desc
	}
	summary := ""
	if e.Summary != nil {
		summary = oneLine(*e.Summary)
	}
	if summary != "" {
		desc += ". " + summary
	}
	p.Description = truncateRunes(desc, ogDescMax)
	if lead != "" {
		p.Lines = append(p.Lines, lead)
	}
	p.Lines = append(p.Lines, "Waktu: "+when)
	if venue != "" {
		p.Lines = append(p.Lines, "Tempat: "+venue)
	}
	if open {
		p.Lines = append(p.Lines, "Harga: "+ogPrice(e.PriceIDR))
	}
	p.Lines = append(p.Lines, "Penyelenggara: "+oneLine(e.Org.Name))
	if summary != "" {
		p.Lines = append(p.Lines, summary)
	}
	if e.Poster != nil {
		p.Image, p.ImageType = base.Abs(e.Poster.OGURL), "image/jpeg"
		p.ImageWidth, p.ImageHeight, p.Card = e.Poster.ogWidth, e.Poster.ogHeight, "summary_large_image"
	} else {
		p.Image, p.ImageType = base.Abs(ogFallbackImage), "image/png"
		p.ImageWidth, p.ImageHeight, p.Card = ogFallbackWidth, ogFallbackHeight, "summary"
	}
	return p
}

// ogSchedule: "Sabtu, 24 Oktober 2026, 09.00-12.00 WIB" (satu hari WIB) atau
// "Sabtu, 24 Oktober 2026, 09.00 WIB s.d. Minggu, 25 Oktober 2026, 15.00 WIB".
func ogSchedule(start, end time.Time) string {
	s, e := start.In(idfmt.WIB), end.In(idfmt.WIB)
	if s.Year() == e.Year() && s.YearDay() == e.YearDay() {
		return idfmt.Tanggal(start) + ", " + s.Format("15.04") + "-" + idfmt.Jam(end)
	}
	return idfmt.TanggalJam(start) + " s.d. " + idfmt.TanggalJam(end)
}

func ogPrice(p int64) string {
	if p == 0 {
		return "Gratis"
	}
	return idfmt.Rupiah(p)
}

// oneLine merapatkan spasi dan baris baru menjadi satu spasi.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
