package poster

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"strings"
	"testing"
)

// ---- pembuat berkas uji ----

func encJPEG(t *testing.T, img image.Image, q int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func solid(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

// segment membuat segmen JPEG (penanda + panjang + isi).
func segment(marker byte, body []byte) []byte {
	out := []byte{0xFF, marker, 0, 0}
	binary.BigEndian.PutUint16(out[2:], uint16(len(body)+2))
	return append(out, body...)
}

// withSegments menyisipkan segmen tepat setelah SOI.
func withSegments(j []byte, segs ...[]byte) []byte {
	out := append([]byte{}, j[:2]...)
	for _, s := range segs {
		out = append(out, s...)
	}
	return append(out, j[2:]...)
}

// exifTIFF membuat data TIFF dengan IFD0 berisi Orientation (dan teks ekor
// sebagai tiruan tag GPS/kamera).
func exifTIFF(orientation uint16, big bool, tail string) []byte {
	var bo binary.AppendByteOrder = binary.LittleEndian
	b := []byte("II")
	if big {
		bo, b = binary.BigEndian, []byte("MM")
	}
	b = bo.AppendUint16(b, 42)
	b = bo.AppendUint32(b, 8)
	b = bo.AppendUint16(b, 1)      // satu entri
	b = bo.AppendUint16(b, 0x0112) // Orientation
	b = bo.AppendUint16(b, 3)      // SHORT
	b = bo.AppendUint32(b, 1)
	b = bo.AppendUint16(b, orientation)
	b = bo.AppendUint16(b, 0)
	b = bo.AppendUint32(b, 0) // IFD berikutnya
	return append(b, tail...)
}

func app1Exif(orientation uint16, big bool, tail string) []byte {
	return segment(0xE1, append([]byte("Exif\x00\x00"), exifTIFF(orientation, big, tail)...))
}

// pngChunk membuat chunk PNG lengkap dengan CRC.
func pngChunk(typ string, data []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	out = append(out, typ...)
	out = append(out, data...)
	crc := crc32.ChecksumIEEE(append([]byte(typ), data...))
	return binary.BigEndian.AppendUint32(out, crc)
}

// withPNGChunk menyisipkan chunk setelah IHDR (offset 33).
func withPNGChunk(p []byte, chunk []byte) []byte {
	out := append([]byte{}, p[:33]...)
	out = append(out, chunk...)
	return append(out, p[33:]...)
}

// pngHeader membuat PNG berisi IHDR saja (cukup untuk DecodeConfig).
func pngHeader(w, h uint32, depth, ctype, interlace byte) []byte {
	ihdr := binary.BigEndian.AppendUint32(nil, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	ihdr = append(ihdr, depth, ctype, 0, 0, interlace)
	out := append([]byte("\x89PNG\r\n\x1a\n"), pngChunk("IHDR", ihdr)...)
	return append(out, pngChunk("IEND", nil)...)
}

// jpegSOF membuat JPEG berisi SOF dan SOS kosong (cukup untuk DecodeConfig, yang
// berhenti di SOS; dekode penuh gagal karena tabel dan data scan tidak ada).
func jpegSOF(marker byte, w, h uint16, sampling ...byte) []byte {
	body := []byte{8, 0, 0, 0, 0, byte(len(sampling))}
	binary.BigEndian.PutUint16(body[1:], h)
	binary.BigEndian.PutUint16(body[3:], w)
	for i, s := range sampling {
		body = append(body, byte(i+1), s, 0)
	}
	out := append([]byte{0xFF, 0xD8}, segment(marker, body)...)
	out = append(out, segment(0xDA, []byte{1, 1, 0, 0, 63, 0})...)
	return append(out, 0xFF, 0xD9)
}

func kindOf(err error) Kind {
	var pe *Error
	if errors.As(err, &pe) {
		return pe.Kind
	}
	return 0
}

func near(a, b uint8, tol int) bool {
	d := int(a) - int(b)
	return d >= -tol && d <= tol
}

// ---- tes ----

func TestSniff(t *testing.T) {
	cases := map[string]string{
		"\xFF\xD8\xFF\xE0":                 "jpeg",
		"\x89PNG\r\n\x1a\nxxxx":            "png",
		"RIFF\x10\x00\x00\x00WEBPVP8 ":     "webp",
		"\x00\x00\x00\x18ftypheic\x00\x00": "heif",
		"\x00\x00\x00\x18ftypavif\x00\x00": "heif",
		"\x00\x00\x00\x18ftypisom\x00\x00": "",
		"GIF89a\x01\x00\x01\x00":           "",
		"<svg xmlns='x'/>":                 "",
		"%PDF-1.7":                         "",
		"":                                 "",
	}
	for in, want := range cases {
		if got := sniff([]byte(in)); got != want {
			t.Errorf("sniff(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestProcessMenolak(t *testing.T) {
	ctx := context.Background()
	small := encJPEG(t, solid(200, 400, color.White), 80)
	valid := encJPEG(t, solid(400, 400, color.White), 80)
	oversize := append(append([]byte{}, valid...), make([]byte, MaxBytes)...)
	cases := []struct {
		name   string
		data   []byte
		kind   Kind
		detail string
	}{
		{"terlalu besar", oversize, KindTooBig, "2 MB"},
		{"gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00"), KindFormat, "JPEG atau PNG"},
		{"webp", []byte("RIFF\x10\x00\x00\x00WEBPVP8 \x00\x00\x00\x00"), KindFormat, "WebP"},
		{"heic", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), KindFormat, "HEIC"},
		{"svg", []byte("<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"), KindFormat, "JPEG atau PNG"},
		{"kosong", nil, KindFormat, "JPEG atau PNG"},
		{"terlalu kecil", small, KindTooSmall, "200 × 400"},
		{"terlalu memanjang", pngHeader(1300, 300, 8, 6, 0), KindAspect, "1.300 × 300"},
		{"sisi raksasa", pngHeader(9000, 500, 8, 6, 0), KindTooLarge, "9.000 × 500"},
		{"bom RGBA", pngHeader(5000, 5000, 8, 6, 0), KindTooLarge, "5.000 × 5.000"},
		{"bom 16 bit", pngHeader(3000, 3000, 16, 2, 0), KindTooLarge, ""},
		{"bom interlace", pngHeader(4000, 4000, 8, 6, 1), KindTooLarge, ""},
		{"jpeg progresif 4:4:4", jpegSOF(0xC2, 3000, 4000, 0x11, 0x11, 0x11), KindTooLarge, ""},
		{"ihdr rusak", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 40)...), KindCorrupt, ""},
		{"jpeg terpotong", valid[:len(valid)/2], KindCorrupt, ""},
		{"jpeg tanpa scan", jpegSOF(0xC0, 3000, 4000, 0x22, 0x11, 0x11), KindCorrupt, ""},
		{"jpeg tanpa SOF", append([]byte{0xFF, 0xD8}, 0xFF, 0xD9), KindCorrupt, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Process(ctx, tc.data)
			if res != nil || kindOf(err) != tc.kind {
				t.Fatalf("Process = %v, %v; mau jenis %d", res, err, tc.kind)
			}
			if !strings.Contains(err.Error(), tc.detail) || strings.Contains(err.Error(), "—") {
				t.Fatalf("pesan %q harus memuat %q tanpa em-dash", err.Error(), tc.detail)
			}
		})
	}
}

func TestInspectPerkiraanMemori(t *testing.T) {
	// JPEG baseline 4:2:0 12 MP: ~1,5 byte/piksel, lolos anggaran.
	h, err := inspect(jpegSOF(0xC0, 4032, 3024, 0x22, 0x11, 0x11))
	if err != nil {
		t.Fatalf("inspect baseline: %v", err)
	}
	px := int64(4032 * 3024)
	if h.decodeBytes < px*3/2 || h.decodeBytes > px*3/2+px/50 {
		t.Fatalf("perkiraan baseline = %d, mau sekitar %d", h.decodeBytes, px*3/2)
	}
	// Progresif 4:2:0 menambah koefisien DCT ~6 byte/piksel.
	h, err = inspect(jpegSOF(0xC2, 2000, 2500, 0x22, 0x11, 0x11))
	if err != nil || h.decodeBytes < 2000*2500*7 {
		t.Fatalf("inspect progresif = %d, %v", h.decodeBytes, err)
	}
	// Rasio tepat 4:1 masih diterima.
	if _, err := inspect(pngHeader(1200, 300, 8, 6, 0)); err != nil {
		t.Fatalf("inspect 4:1: %v", err)
	}
	// PNG berpalet: 1 byte/piksel (DecodeConfig berpalet membaca sampai PLTE lalu IDAT).
	paletted := withPNGChunk(pngHeader(4000, 4000, 8, 3, 0), pngChunk("IDAT", nil))
	h, err = inspect(withPNGChunk(paletted, pngChunk("PLTE", []byte{0, 0, 0, 255, 255, 255})))
	if err != nil || h.decodeBytes != 4000*4000 {
		t.Fatalf("inspect berpalet = %d, %v", h.decodeBytes, err)
	}
}

// TestJPEGOrientasiDanMetadata: orientasi EXIF diterapkan ke piksel, lalu EXIF,
// komentar, dan teks lain dibuang.
func TestJPEGOrientasiDanMetadata(t *testing.T) {
	stored := solid(640, 400, color.White)
	for y := 0; y < 60; y++ {
		for x := 0; x < 60; x++ {
			stored.Set(x, y, color.RGBA{255, 0, 0, 255}) // kiri atas (tersimpan)
		}
	}
	base := encJPEG(t, stored, 95)
	cases := []struct {
		name       string
		exif       []byte
		w, h       int
		redX, redY int // posisi blok merah setelah orientasi
	}{
		{"tanpa exif", nil, 640, 400, 20, 20},
		{"6 little-endian", app1Exif(6, false, "GPS-RAHASIA -7.250445,112.768845"), 400, 640, 400 - 20, 20},
		{"8 big-endian", app1Exif(8, true, "Kamera-RAHASIA"), 400, 640, 20, 640 - 20},
		{"3", app1Exif(3, false, ""), 640, 400, 640 - 20, 400 - 20},
		{"2", app1Exif(2, true, ""), 640, 400, 640 - 20, 20},
		{"nilai asing", app1Exif(42, false, ""), 640, 400, 20, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := base
			if tc.exif != nil {
				data = withSegments(base, tc.exif, segment(0xFE, []byte("KOMENTAR-RAHASIA")))
			}
			res, err := Process(context.Background(), data)
			if err != nil {
				t.Fatal(err)
			}
			if res.ContentType != "image/jpeg" || res.Width != tc.w || res.Height != tc.h || len(res.SHA256) != 64 {
				t.Fatalf("hasil = %s %dx%d sha %q", res.ContentType, res.Width, res.Height, res.SHA256)
			}
			for _, leak := range []string{"RAHASIA", "Exif"} {
				if bytes.Contains(res.Data, []byte(leak)) || bytes.Contains(res.OGData, []byte(leak)) {
					t.Fatalf("keluaran masih memuat %q", leak)
				}
			}
			img, err := jpeg.Decode(bytes.NewReader(res.Data))
			if err != nil {
				t.Fatal(err)
			}
			if b := img.Bounds(); b.Dx() != tc.w || b.Dy() != tc.h {
				t.Fatalf("dimensi dekode %v", b)
			}
			r, g, bl, _ := img.At(tc.redX, tc.redY).RGBA()
			if r>>8 < 200 || g>>8 > 80 || bl>>8 > 80 {
				t.Fatalf("blok merah tidak di (%d,%d): %d %d %d", tc.redX, tc.redY, r>>8, g>>8, bl>>8)
			}
			og, err := jpeg.Decode(bytes.NewReader(res.OGData))
			if err != nil || og.Bounds().Dx() != res.OGWidth || og.Bounds().Dy() != res.OGHeight || len(res.OGData) > OGTargetBytes {
				t.Fatalf("og: %v %v %d byte", err, og.Bounds(), len(res.OGData))
			}
		})
	}
}

// TestPNGAlfaDanChunkTeks: PNG tetap PNG dengan alfa, chunk teks dibuang, dan
// pratinjau JPEG diratakan di atas putih.
func TestPNGAlfaDanChunkTeks(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 500, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 250; x++ {
			src.SetNRGBA(x, y, color.NRGBA{0, 0, 255, 255})
		}
	}
	data := encPNG(t, src)
	data = withPNGChunk(data, pngChunk("tEXt", []byte("Comment\x00RAHASIA")))
	data = withPNGChunk(data, pngChunk("eXIf", exifTIFF(6, false, "GPS-RAHASIA")))
	res, err := Process(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	// eXIf PNG tidak diterapkan (peramban umumnya mengabaikannya): ukuran tetap.
	if res.ContentType != "image/png" || res.Width != 500 || res.Height != 400 {
		t.Fatalf("hasil = %s %dx%d", res.ContentType, res.Width, res.Height)
	}
	for _, leak := range []string{"RAHASIA", "tEXt", "eXIf"} {
		if bytes.Contains(res.Data, []byte(leak)) {
			t.Fatalf("keluaran masih memuat %q", leak)
		}
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(450, 200).RGBA(); a != 0 {
		t.Fatalf("piksel transparan menjadi alfa %d", a>>8)
	}
	if r, g, b, a := img.At(50, 200).RGBA(); r != 0 || g != 0 || b>>8 != 255 || a>>8 != 255 {
		t.Fatalf("piksel biru = %d %d %d %d", r>>8, g>>8, b>>8, a>>8)
	}
	og, err := jpeg.Decode(bytes.NewReader(res.OGData))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := og.At(450, 200).RGBA(); r>>8 < 245 || g>>8 < 245 || b>>8 < 245 {
		t.Fatalf("latar pratinjau bukan putih: %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestPNGBerpaletTetapBerpalet(t *testing.T) {
	pal := color.Palette{color.RGBA{0, 0, 0, 255}, color.RGBA{255, 200, 0, 255}, color.RGBA{0, 0, 0, 0}}
	src := image.NewPaletted(image.Rect(0, 0, 400, 300), pal)
	for i := range src.Pix {
		src.Pix[i] = uint8(i % 3)
	}
	res, err := Process(context.Background(), encPNG(t, src))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := img.(*image.Paletted); !ok {
		t.Fatalf("PNG berpalet menjadi %T", img)
	}
}

func TestPengecilanBesar(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3000, 1500))
	for y := 0; y < 1500; y++ {
		for x := 0; x < 3000; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(x * 255 / 2999), uint8(y * 255 / 1499), 128, 255})
		}
	}
	data := encJPEG(t, src, 85)
	if len(data) > MaxBytes {
		t.Fatalf("berkas uji %d byte melebihi batas", len(data))
	}
	res, err := Process(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 2048 || res.Height != 1024 || res.OGWidth != 1200 || res.OGHeight != 600 {
		t.Fatalf("dimensi = %dx%d og %dx%d", res.Width, res.Height, res.OGWidth, res.OGHeight)
	}
	img, err := jpeg.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	// Gradien tetap: tengah gambar ~ (128, 128, 128).
	if r, g, b, _ := img.At(1024, 512).RGBA(); !near(uint8(r>>8), 128, 6) || !near(uint8(g>>8), 128, 6) || !near(uint8(b>>8), 128, 6) {
		t.Fatalf("tengah gradien = %d %d %d", r>>8, g>>8, b>>8)
	}
	if len(res.OGData) > OGTargetBytes {
		t.Fatalf("og %d byte melebihi target", len(res.OGData))
	}
}

// TestPratinjauTanggaTurun: gambar berisik (kasus terburuk) tetap menghasilkan
// pratinjau yang bisa didekode; bila masih di atas target, diperkecil ke 800 px.
func TestPratinjauTanggaTurun(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	src := image.NewRGBA(image.Rect(0, 0, 1600, 1600))
	for i := range src.Pix {
		src.Pix[i] = uint8(rng.IntN(256))
		if i%4 == 3 {
			src.Pix[i] = 255
		}
	}
	data, w, h, err := preview(src)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		t.Fatalf("pratinjau: %v %v (%dx%d)", err, img.Bounds(), w, h)
	}
	if len(data) > OGTargetBytes && max(w, h) > ogFallbackSide {
		t.Fatalf("pratinjau %d byte tetapi tidak diperkecil (%dx%d)", len(data), w, h)
	}
}

func TestResample(t *testing.T) {
	t.Run("papan catur 2:1 menjadi abu-abu", func(t *testing.T) {
		src := image.NewRGBA(image.Rect(0, 0, 4, 4))
		for y := 0; y < 4; y++ {
			for x := 0; x < 4; x++ {
				v := uint8(255 * ((x + y) % 2))
				src.SetRGBA(x, y, color.RGBA{v, v, v, 255})
			}
		}
		dst := resample(src, 2, 2)
		for _, p := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			c := dst.RGBAAt(p[0], p[1])
			if !near(c.R, 128, 1) || c.A != 255 {
				t.Fatalf("piksel %v = %v", p, c)
			}
		}
	})
	t.Run("rasio pecahan", func(t *testing.T) {
		src := image.NewGray(image.Rect(0, 0, 5, 1))
		copy(src.Pix, []uint8{0, 255, 0, 255, 0})
		dst := resample(src, 2, 1)
		// tujuan 0 = (0 + 255 + 0*0,5) / 2,5 = 102; tujuan 1 simetris.
		if c0, c1 := dst.RGBAAt(0, 0), dst.RGBAAt(1, 0); c0.R != 102 || c1.R != 102 {
			t.Fatalf("hasil = %v %v", c0, c1)
		}
	})
	t.Run("warna rata tetap", func(t *testing.T) {
		dst := resample(solid(1000, 777, color.RGBA{77, 150, 200, 255}), 333, 259)
		for y := 0; y < 259; y += 37 {
			for x := 0; x < 333; x += 41 {
				if c := dst.RGBAAt(x, y); c != (color.RGBA{77, 150, 200, 255}) {
					t.Fatalf("(%d,%d) = %v", x, y, c)
				}
			}
		}
	})
	t.Run("ukuran sama = salinan", func(t *testing.T) {
		rng := rand.New(rand.NewPCG(3, 4))
		src := image.NewRGBA(image.Rect(0, 0, 37, 23))
		for i := range src.Pix {
			src.Pix[i] = uint8(rng.IntN(256))
			if i%4 == 3 {
				src.Pix[i] = 255
			}
		}
		if dst := resample(src, 37, 23); !bytes.Equal(dst.Pix, src.Pix) {
			t.Fatal("resample ukuran sama mengubah piksel")
		}
	})
}

// custom memaksa jalur generik rowReader (bukan tipe gambar standar).
type custom struct{ image.Image }

func TestRowReaderSemuaJenis(t *testing.T) {
	r := image.Rect(0, 0, 6, 4)
	rng := rand.New(rand.NewPCG(5, 6))
	nrgba := image.NewNRGBA(r)
	gray := image.NewGray(r)
	cmyk := image.NewCMYK(r)
	rgba64 := image.NewRGBA64(r)
	gray16 := image.NewGray16(r)
	ycc := image.NewYCbCr(r, image.YCbCrSubsampleRatio420)
	pal := image.NewPaletted(r, color.Palette{color.RGBA{10, 20, 30, 255}, color.NRGBA{200, 100, 50, 128}})
	for _, p := range [][]uint8{nrgba.Pix, gray.Pix, cmyk.Pix, rgba64.Pix, gray16.Pix, ycc.Y, ycc.Cb, ycc.Cr} {
		for i := range p {
			p[i] = uint8(rng.IntN(256))
		}
	}
	for i := range pal.Pix {
		pal.Pix[i] = uint8(i % 2)
	}
	for i := 0; i < len(rgba64.Pix); i += 8 { // jaga invarian premultiplied
		a := rgba64.Pix[i+6]
		for k := 0; k < 6; k += 2 {
			rgba64.Pix[i+k] = min(rgba64.Pix[i+k], a)
		}
	}
	imgs := map[string]image.Image{"nrgba": nrgba, "gray": gray, "cmyk": cmyk, "rgba64": rgba64, "gray16": gray16,
		"ycbcr": ycc, "paletted": pal, "generik": custom{nrgba}}
	for name, img := range imgs {
		dst := resample(img, 6, 4)
		for y := 0; y < 4; y++ {
			for x := 0; x < 6; x++ {
				wr, wg, wb, wa := img.At(x, y).RGBA()
				c := dst.RGBAAt(x, y)
				if !near(c.R, uint8(wr>>8), 1) || !near(c.G, uint8(wg>>8), 1) || !near(c.B, uint8(wb>>8), 1) || !near(c.A, uint8(wa>>8), 1) {
					t.Fatalf("%s (%d,%d) = %v, mau %d %d %d %d", name, x, y, c, wr>>8, wg>>8, wb>>8, wa>>8)
				}
			}
		}
	}
}

func TestOrient(t *testing.T) {
	// 3x2, setiap piksel unik: nilai R = 10*y + x.
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(10*y + x), 0, 0, 255})
		}
	}
	// Baris hasil (nilai R) per orientasi.
	want := map[int][][]uint8{
		1: {{0, 1, 2}, {10, 11, 12}},
		2: {{2, 1, 0}, {12, 11, 10}},
		3: {{12, 11, 10}, {2, 1, 0}},
		4: {{10, 11, 12}, {0, 1, 2}},
		5: {{0, 10}, {1, 11}, {2, 12}},
		6: {{10, 0}, {11, 1}, {12, 2}},
		7: {{12, 2}, {11, 1}, {10, 0}},
		8: {{2, 12}, {1, 11}, {0, 10}},
	}
	for o, rows := range want {
		dst := orient(src, o)
		if dst.Rect.Dy() != len(rows) || dst.Rect.Dx() != len(rows[0]) {
			t.Fatalf("orientasi %d: dimensi %v", o, dst.Rect)
		}
		for y, row := range rows {
			for x, v := range row {
				if got := dst.RGBAAt(x, y).R; got != v {
					t.Fatalf("orientasi %d (%d,%d) = %d, mau %d", o, x, y, got, v)
				}
			}
		}
	}
}

func TestTiffOrientation(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want int
	}{
		{"le 6", exifTIFF(6, false, ""), 6},
		{"be 8", exifTIFF(8, true, ""), 8},
		{"nilai 0", exifTIFF(0, false, ""), 1},
		{"nilai 9", exifTIFF(9, true, ""), 1},
		{"terlalu pendek", []byte("II*\x00"), 1},
		{"magic salah", append([]byte("II\x2B\x00"), exifTIFF(6, false, "")[4:]...), 1},
		{"offset di luar", append([]byte("II*\x00\xFF\xFF\x00\x00"), make([]byte, 20)...), 1},
		{"tipe bukan SHORT", func() []byte { b := exifTIFF(6, false, ""); b[12] = 4; return b }(), 1},
		{"entri terpotong", exifTIFF(6, false, "")[:16], 1},
	}
	for _, tc := range cases {
		if got := tiffOrientation(tc.data); got != tc.want {
			t.Errorf("%s: %d, mau %d", tc.name, got, tc.want)
		}
	}
}

func TestProcessSibuk(t *testing.T) {
	data := encJPEG(t, solid(400, 400, color.White), 80)
	slots <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Process(ctx, data)
	<-slots
	if kindOf(err) != KindBusy {
		t.Fatalf("Process saat slot penuh = %v", err)
	}
	if _, err := Process(context.Background(), data); err != nil {
		t.Fatalf("Process setelah slot bebas: %v", err)
	}
}

func TestFit(t *testing.T) {
	cases := [][5]int{
		{1000, 800, 2048, 1000, 800},
		{4000, 3000, 2048, 2048, 1536},
		{3000, 4000, 2048, 1536, 2048},
		{2048, 2048, 1200, 1200, 1200},
		{8000, 300, 1200, 1200, 45},
		{300, 9000, 1200, 40, 1200},
	}
	for _, c := range cases {
		if w, h := fit(c[0], c[1], c[2]); w != c[3] || h != c[4] {
			t.Errorf("fit(%d,%d,%d) = %d,%d; mau %d,%d", c[0], c[1], c[2], w, h, c[3], c[4])
		}
	}
}
