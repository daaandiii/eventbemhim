package certificate

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"image/color"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/boombuler/barcode/qr"
	"github.com/signintech/gopdf"

	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
)

//go:embed assets/fonts/*.ttf assets/unipi.png
var assets embed.FS

// Ukuran halaman A4 landscape (pt).
const (
	pageW = 842.0
	pageH = 595.0

	nameMaxWidth = 700.0
	nameMaxSize  = 40.0
	nameMinSize  = 26.0 // satu baris
	name2MaxSize = 32.0 // dua baris
	name2MinSize = 16.0

	qrQuietZone = 4 // modul (ISO/IEC 18004)
	qrSize      = 96.0

	// DefaultTitle adalah judul sertifikat bila events.cert_title kosong.
	DefaultTitle = "Sertifikat Peserta"
	// WatermarkSpecimen dipakai selama CERT_OFFICIAL bukan "true".
	WatermarkSpecimen = "SPESIMEN, PROTOTIPE TUGAS KULIAH AIS"
	// WatermarkPreview dipakai pratinjau panitia.
	WatermarkPreview = "PRATINJAU"
)

// Nama keluarga font di dokumen.
const (
	fontDisplay      = "bricolage-bold"
	fontDisplayHeavy = "bricolage-extrabold"
	fontBody         = "atkinson"
	fontBodyBold     = "atkinson-bold"
	fontMono         = "atkinson-mono"
)

var fontFiles = map[string]string{
	fontDisplay:      "assets/fonts/BricolageGrotesque-Bold.ttf",
	fontDisplayHeavy: "assets/fonts/BricolageGrotesque-ExtraBold.ttf",
	fontBody:         "assets/fonts/AtkinsonHyperlegibleNext-Regular.ttf",
	fontBodyBold:     "assets/fonts/AtkinsonHyperlegibleNext-Bold.ttf",
	fontMono:         "assets/fonts/AtkinsonHyperlegibleMono-Regular.ttf",
}

// Signatory adalah penandatangan teks (maksimal 2 per event).
type Signatory struct {
	Name string `json:"name"`
	Role string `json:"role"`
	// Title adalah nama field jabatan di skema event (events.Signatory);
	// dipakai bila Role kosong.
	Title string `json:"title,omitempty"`
}

// Data adalah isi satu sertifikat.
type Data struct {
	Title         string // judul sertifikat; kosong = DefaultTitle
	RecipientName string
	EventTitle    string
	OrgName       string
	EventDate     time.Time
	Venue         string
	Serial        string
	VerifyURL     string
	Signatories   []Signatory
	Watermark     string // kosong = tanpa watermark
	IssuedAt      time.Time
}

// Warna (RGB).
var (
	colInk    = [3]uint8{17, 24, 39}
	colMuted  = [3]uint8{75, 85, 99}
	colAccent = [3]uint8{30, 58, 138}
	colWater  = [3]uint8{228, 231, 236}
	colRule   = [3]uint8{203, 213, 225}
)

// ErrEmptyName dikembalikan bila nama penerima kosong.
var ErrEmptyName = errors.New("certificate: nama penerima kosong")

func newDoc() (*gopdf.GoPdf, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: pageW, H: pageH}, Unit: gopdf.UnitPT})
	for fam, path := range fontFiles {
		data, err := assets.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("certificate: font %s: %w", fam, err)
		}
		if err := pdf.AddTTFFontDataWithOption(fam, data, gopdf.TtfOption{
			UseKerning:                true,
			OnGlyphNotFoundSubstitute: func(rune) rune { return '?' },
		}); err != nil {
			return nil, fmt.Errorf("certificate: muat font %s: %w", fam, err)
		}
	}
	return pdf, nil
}

func setColor(pdf *gopdf.GoPdf, c [3]uint8) { pdf.SetTextColor(c[0], c[1], c[2]) }

// centered menulis satu baris teks di tengah halaman dengan top = y.
func centered(pdf *gopdf.GoPdf, family string, size float64, c [3]uint8, y float64, text string) error {
	if err := pdf.SetFont(family, "", size); err != nil {
		return err
	}
	setColor(pdf, c)
	pdf.SetXY(0, y)
	return pdf.CellWithOption(&gopdf.Rect{W: pageW, H: size * 1.25}, text, gopdf.CellOption{Align: gopdf.Center | gopdf.Middle})
}

// measureFunc mengukur lebar teks pada ukuran font tertentu.
type measureFunc func(size float64, text string) (float64, error)

func pdfMeasure(pdf *gopdf.GoPdf, family string) measureFunc {
	return func(size float64, text string) (float64, error) {
		if err := pdf.SetFont(family, "", size); err != nil {
			return 0, err
		}
		return pdf.MeasureTextWidth(text)
	}
}

// fitName memilih ukuran font terbesar agar nama muat dalam maxWidth: satu
// baris (nameMaxSize..nameMinSize), lalu maksimal dua baris
// (name2MaxSize..name2MinSize). Kata yang terlalu panjang dipecah per karakter.
func fitName(measure measureFunc, name string, maxWidth float64) (float64, []string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return 0, nil, ErrEmptyName
	}
	for size := nameMaxSize; size >= nameMinSize; size-- {
		w, err := measure(size, name)
		if err != nil {
			return 0, nil, err
		}
		if w <= maxWidth {
			return size, []string{name}, nil
		}
	}
	var lines []string
	for size := name2MaxSize; size >= name2MinSize; size-- {
		var err error
		lines, err = wrapText(measure, size, name, maxWidth)
		if err != nil {
			return 0, nil, err
		}
		if len(lines) <= 2 {
			return size, lines, nil
		}
	}
	// Tidak mungkin terjadi untuk nama <= 80 karakter; potong ke dua baris.
	return name2MinSize, lines[:2], nil
}

// wrapText membungkus teks secara greedy per kata pada ukuran tertentu.
func wrapText(measure measureFunc, size float64, text string, maxWidth float64) ([]string, error) {
	var lines []string
	cur := ""
	for _, word := range strings.Fields(text) {
		cand := word
		if cur != "" {
			cand = cur + " " + word
		}
		w, err := measure(size, cand)
		if err != nil {
			return nil, err
		}
		if w <= maxWidth {
			cur = cand
			continue
		}
		if cur != "" {
			lines = append(lines, cur)
		}
		// Kata tunggal yang lebih lebar dari baris: pecah per karakter.
		cur = ""
		for _, r := range word {
			c2 := cur + string(r)
			w, err := measure(size, c2)
			if err != nil {
				return nil, err
			}
			if w > maxWidth && cur != "" {
				lines = append(lines, cur)
				c2 = string(r)
			}
			cur = c2
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines, nil
}

// Render membuat PDF sertifikat A4 landscape. Nama diperkecil otomatis
// (maksimal dua baris), QR berisi VerifyURL dengan quiet zone 4 modul.
func Render(d Data) ([]byte, error) {
	if strings.TrimSpace(d.RecipientName) == "" {
		return nil, ErrEmptyName
	}
	pdf, err := newDoc()
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(d.Title)
	if title == "" {
		title = DefaultTitle
	}
	issued := d.IssuedAt
	if issued.IsZero() {
		issued = time.Now()
	}
	pdf.SetInfo(gopdf.PdfInfo{
		Title:        title + " " + d.Serial,
		Author:       d.OrgName,
		Subject:      d.EventTitle,
		Creator:      "Eventbemhim",
		Producer:     "Eventbemhim (gopdf)",
		CreationDate: issued,
	})
	pdf.AddPage()

	// Bingkai.
	pdf.SetStrokeColor(colRule[0], colRule[1], colRule[2])
	pdf.SetLineWidth(1.2)
	pdf.RectFromUpperLeftWithStyle(22, 22, pageW-44, pageH-44, "D")
	pdf.SetStrokeColor(colAccent[0], colAccent[1], colAccent[2])
	pdf.SetLineWidth(2.4)
	pdf.Line(22, 22, pageW-22, 22)

	if wm := strings.TrimSpace(d.Watermark); wm != "" {
		if err := drawWatermark(pdf, wm); err != nil {
			return nil, err
		}
	}

	// Logo dan nama org.
	if logo, err := assets.ReadFile("assets/unipi.png"); err == nil {
		if h, err := gopdf.ImageHolderByBytes(logo); err == nil {
			_ = pdf.ImageByHolder(h, pageW/2-30, 40, &gopdf.Rect{W: 60, H: 60})
		}
	}
	if d.OrgName != "" {
		if err := centered(pdf, fontBodyBold, 11, colMuted, 106, strings.ToUpper(d.OrgName)); err != nil {
			return nil, err
		}
	}
	if err := centered(pdf, fontDisplayHeavy, 34, colAccent, 128, title); err != nil {
		return nil, err
	}
	if err := centered(pdf, fontBody, 13, colMuted, 186, "Diberikan kepada"); err != nil {
		return nil, err
	}

	size, lines, err := fitName(pdfMeasure(pdf, fontDisplay), d.RecipientName, nameMaxWidth)
	if err != nil {
		return nil, err
	}
	y := 210.0
	if len(lines) == 1 {
		y += (nameMaxSize - size) / 2
	}
	for _, ln := range lines {
		if err := centered(pdf, fontDisplay, size, colInk, y, ln); err != nil {
			return nil, err
		}
		y += size * 1.15
	}
	// Garis di bawah nama.
	ruleY := 270.0
	if len(lines) > 1 {
		ruleY = y + 6
	}
	pdf.SetStrokeColor(colRule[0], colRule[1], colRule[2])
	pdf.SetLineWidth(0.8)
	pdf.Line(pageW/2-180, ruleY, pageW/2+180, ruleY)

	y = ruleY + 12
	if err := centered(pdf, fontBody, 13, colMuted, y, "atas partisipasinya sebagai peserta dalam"); err != nil {
		return nil, err
	}
	y += 24
	evLines, err := wrapText(pdfMeasure(pdf, fontBodyBold), 18, d.EventTitle, 680)
	if err != nil {
		return nil, err
	}
	if len(evLines) > 2 {
		evLines = evLines[:2]
		evLines[1] = strings.TrimSpace(evLines[1]) + "..."
	}
	for _, ln := range evLines {
		if err := centered(pdf, fontBodyBold, 18, colInk, y, ln); err != nil {
			return nil, err
		}
		y += 23
	}
	when := ""
	if !d.EventDate.IsZero() {
		when = idfmt.Tanggal(d.EventDate)
	}
	if v := strings.TrimSpace(d.Venue); v != "" {
		if when != "" {
			when += ", "
		}
		when += v
	}
	if when != "" {
		if err := centered(pdf, fontBody, 12, colMuted, y+4, when); err != nil {
			return nil, err
		}
	}

	if err := drawSignatories(pdf, d.Signatories); err != nil {
		return nil, err
	}
	if d.VerifyURL != "" {
		if err := drawQR(pdf, d.VerifyURL, pageW-40-qrSize, pageH-40-qrSize, qrSize); err != nil {
			return nil, err
		}
	}
	// Nomor seri dan tautan verifikasi.
	if err := pdf.SetFont(fontMono, "", 9); err != nil {
		return nil, err
	}
	setColor(pdf, colMuted)
	pdf.SetXY(44, pageH-74)
	if err := pdf.CellWithOption(&gopdf.Rect{W: 600, H: 12}, "No. "+d.Serial, gopdf.CellOption{Align: gopdf.Left | gopdf.Middle}); err != nil {
		return nil, err
	}
	if d.VerifyURL != "" {
		pdf.SetXY(44, pageH-60)
		if err := pdf.CellWithOption(&gopdf.Rect{W: 600, H: 12}, "Verifikasi: "+d.VerifyURL, gopdf.CellOption{Align: gopdf.Left | gopdf.Middle}); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("certificate: tulis pdf: %w", err)
	}
	return buf.Bytes(), nil
}

func drawWatermark(pdf *gopdf.GoPdf, text string) error {
	size := 40.0
	measure := pdfMeasure(pdf, fontDisplayHeavy)
	for ; size > 16; size-- {
		w, err := measure(size, text)
		if err != nil {
			return err
		}
		if w <= 760 {
			break
		}
	}
	if err := pdf.SetFont(fontDisplayHeavy, "", size); err != nil {
		return err
	}
	setColor(pdf, colWater)
	pdf.Rotate(18, pageW/2, pageH/2)
	pdf.SetXY(0, pageH/2-size*0.6)
	err := pdf.CellWithOption(&gopdf.Rect{W: pageW, H: size * 1.2}, text, gopdf.CellOption{Align: gopdf.Center | gopdf.Middle})
	pdf.RotateReset()
	return err
}

func drawSignatories(pdf *gopdf.GoPdf, sigs []Signatory) error {
	if len(sigs) > 2 {
		sigs = sigs[:2]
	}
	var centers []float64
	switch len(sigs) {
	case 0:
		return nil
	case 1:
		centers = []float64{pageW / 2}
	default:
		centers = []float64{250, 520}
	}
	const lineY = 470.0
	for i, s := range sigs {
		cx := centers[i]
		pdf.SetStrokeColor(colInk[0], colInk[1], colInk[2])
		pdf.SetLineWidth(0.8)
		pdf.Line(cx-95, lineY, cx+95, lineY)
		if err := pdf.SetFont(fontBodyBold, "", 11.5); err != nil {
			return err
		}
		setColor(pdf, colInk)
		pdf.SetXY(cx-120, lineY+5)
		if err := pdf.CellWithOption(&gopdf.Rect{W: 240, H: 15}, truncateRunes(s.Name, 48), gopdf.CellOption{Align: gopdf.Center | gopdf.Middle}); err != nil {
			return err
		}
		if err := pdf.SetFont(fontBody, "", 10); err != nil {
			return err
		}
		setColor(pdf, colMuted)
		pdf.SetXY(cx-120, lineY+21)
		if err := pdf.CellWithOption(&gopdf.Rect{W: 240, H: 13}, truncateRunes(s.Role, 56), gopdf.CellOption{Align: gopdf.Center | gopdf.Middle}); err != nil {
			return err
		}
	}
	return nil
}

func truncateRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-3]) + "..."
}

// qrModules mengembalikan matriks modul QR (true = gelap) tanpa quiet zone.
func qrModules(content string) ([][]bool, error) {
	code, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		return nil, fmt.Errorf("certificate: qr: %w", err)
	}
	b := code.Bounds()
	n := b.Dx()
	m := make([][]bool, n)
	for y := range n {
		m[y] = make([]bool, n)
		for x := range n {
			g := color.GrayModel.Convert(code.At(b.Min.X+x, b.Min.Y+y)).(color.Gray)
			m[y][x] = g.Y < 128
		}
	}
	return m, nil
}

// drawQR menggambar QR sebagai vektor dengan latar putih dan quiet zone 4 modul.
func drawQR(pdf *gopdf.GoPdf, content string, x, y, size float64) error {
	m, err := qrModules(content)
	if err != nil {
		return err
	}
	n := len(m)
	mod := size / float64(n+2*qrQuietZone)
	pdf.SetFillColor(255, 255, 255)
	pdf.RectFromUpperLeftWithStyle(x, y, size, size, "F")
	pdf.SetFillColor(0, 0, 0)
	for row := range n {
		for col := 0; col < n; {
			if !m[row][col] {
				col++
				continue
			}
			start := col
			for col < n && m[row][col] {
				col++
			}
			pdf.RectFromUpperLeftWithStyle(x+float64(qrQuietZone+start)*mod, y+float64(qrQuietZone+row)*mod,
				float64(col-start)*mod, mod, "F")
		}
	}
	return nil
}
