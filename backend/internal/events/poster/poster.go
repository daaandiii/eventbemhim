// Package poster memproses unggahan poster event (BL-51). Masukan hanya JPEG atau
// PNG maksimal 2 MB. Jenis berkas ditentukan dari magic bytes (bukan nama berkas
// atau Content-Type). Dimensi dan perkiraan memori dekode dibaca dari header
// SEBELUM piksel didekode, sehingga gambar yang mengklaim resolusi raksasa (bom
// dekompresi) ditolak tanpa alokasi besar. Gambar lalu dienkode ulang sehingga
// semua metadata (EXIF termasuk GPS, XMP, komentar, profil ICC, chunk teks PNG)
// terbuang; orientasi EXIF JPEG diterapkan ke piksel lebih dulu agar foto ponsel
// tidak tampil miring.
//
// Keluaran: rendisi penuh (sisi terpanjang maks 2048 px; JPEG tetap JPEG, PNG tetap
// PNG) dan rendisi pratinjau tautan (JPEG maks 1200 px, target maks 300 KB agar
// tampil di WhatsApp). WebP dan HEIC/AVIF ditolak: dekodernya tidak ada di pustaka
// standar Go dan dependensi baru tidak ditambahkan.
package poster

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"runtime/debug"

	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
)

const (
	// MaxBytes adalah ukuran berkas unggahan maksimal (2 MB).
	MaxBytes = 2 << 20
	// MinSide adalah panjang minimal setiap sisi poster (piksel).
	MinSide = 300
	// MaxSide adalah panjang maksimal sisi yang mau didekode (piksel).
	MaxSide = 8000
	// MaxAspect: sisi terpanjang paling banyak sekian kali sisi terpendek, agar
	// rendisi pratinjau (maks 1200 px) tetap selebar minimal 300 px.
	MaxAspect = 4
	// FullMaxSide adalah sisi terpanjang rendisi penuh.
	FullMaxSide = 2048
	// OGMaxSide adalah sisi terpanjang rendisi pratinjau tautan.
	OGMaxSide = 1200
	// OGTargetBytes adalah target ukuran rendisi pratinjau tautan (batas WhatsApp).
	OGTargetBytes = 300 << 10

	// decodeBudget membatasi perkiraan memori dekode satu poster. Kontainer api
	// dibatasi 256 MB dan poster diproses satu per satu (slots).
	decodeBudget    = 64 << 20
	fullJPEGQuality = 88
	// ogFallbackSide dipakai bila rendisi pratinjau masih di atas target.
	ogFallbackSide = 800
)

// Kind mengelompokkan penolakan agar pemanggil bisa memetakannya ke status HTTP.
type Kind int

const (
	KindTooBig   Kind = iota + 1 // berkas melebihi MaxBytes (413)
	KindFormat                   // bukan JPEG/PNG (415)
	KindTooSmall                 // sisi di bawah MinSide (422)
	KindTooLarge                 // resolusi atau memori dekode di atas batas (422)
	KindCorrupt                  // berkas rusak atau tidak dapat dibaca (422)
	KindBusy                     // poster lain sedang diproses sampai batas tunggu (503)
	KindAspect                   // perbandingan sisi melebihi MaxAspect (422)
)

// Error adalah penolakan poster dengan pesan untuk pengguna.
type Error struct {
	Kind   Kind
	Detail string
}

func (e *Error) Error() string { return "poster: " + e.Detail }

var (
	errFormat  = &Error{KindFormat, "Format poster harus JPEG atau PNG."}
	errCorrupt = &Error{KindCorrupt, "Berkas poster rusak atau tidak dapat dibaca. Simpan ulang sebagai JPEG atau PNG lalu unggah kembali."}
)

func tooLarge(w, h int) error {
	return &Error{KindTooLarge, fmt.Sprintf("Resolusi poster terlalu besar untuk diproses (%s piksel). "+
		"Perkecil sisi terpanjang menjadi sekitar 2.000 piksel lalu unggah ulang.", dims(w, h))}
}

func dims(w, h int) string { return idfmt.Ribuan(int64(w)) + " × " + idfmt.Ribuan(int64(h)) }

// Result adalah poster yang sudah dienkode ulang tanpa metadata.
type Result struct {
	ContentType string // image/jpeg atau image/png
	Data        []byte
	Width       int
	Height      int
	SHA256      string // hex SHA-256 dari Data
	// Rendisi pratinjau tautan (og:image): selalu JPEG.
	OGData   []byte
	OGWidth  int
	OGHeight int
}

// slots membatasi pemrosesan menjadi satu poster per proses: dekode bisa memakan
// puluhan MB dan kontainer api dibatasi 256 MB.
var slots = make(chan struct{}, 1)

// Process memvalidasi data lalu menghasilkan rendisi penuh dan pratinjau. Bila
// poster lain sedang diproses, Process menunggu sampai ctx selesai (KindBusy).
// Semua penolakan berupa *Error.
func Process(ctx context.Context, data []byte) (*Result, error) {
	if len(data) > MaxBytes {
		return nil, &Error{KindTooBig, "Ukuran poster maksimal 2 MB."}
	}
	h, err := inspect(data)
	if err != nil {
		return nil, err
	}
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return nil, &Error{KindBusy, "Server sedang memproses poster lain. Silakan coba lagi sebentar lagi."}
	}
	defer func() {
		<-slots
		// Unggahan jarang dan batas memori ketat: kembalikan memori dekode ke OS segera.
		debug.FreeOSMemory()
	}()
	return render(data, h)
}

// header adalah hasil pembacaan header berkas tanpa mendekode piksel.
type header struct {
	format      string // "jpeg" | "png"
	width       int
	height      int
	orientation int   // orientasi EXIF 1..8 (JPEG); 1 = apa adanya
	decodeBytes int64 // perkiraan memori dekode
}

// sniff menentukan jenis berkas dari magic bytes.
func sniff(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "jpeg"
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return "png"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		switch string(b[8:12]) {
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1", "avif", "avis":
			return "heif"
		}
	}
	return ""
}

// inspect memeriksa format, dimensi, dan perkiraan memori dekode.
func inspect(data []byte) (header, error) {
	var (
		h   header
		err error
	)
	switch sniff(data) {
	case "jpeg":
		h, err = inspectJPEG(data)
	case "png":
		h, err = inspectPNG(data)
	case "webp":
		return h, &Error{KindFormat, "Format WebP belum didukung. Simpan poster sebagai JPEG atau PNG lalu unggah ulang."}
	case "heif":
		return h, &Error{KindFormat, "Format HEIC/AVIF belum didukung. Simpan poster sebagai JPEG atau PNG lalu unggah ulang."}
	default:
		return h, errFormat
	}
	if err != nil {
		return h, err
	}
	if h.width < MinSide || h.height < MinSide {
		return h, &Error{KindTooSmall, fmt.Sprintf("Poster terlalu kecil (%s piksel). Ukuran minimal %d × %d piksel.",
			dims(h.width, h.height), MinSide, MinSide)}
	}
	if max(h.width, h.height) > MaxAspect*min(h.width, h.height) {
		return h, &Error{KindAspect, fmt.Sprintf("Bentuk poster terlalu memanjang (%s piksel). Sisi terpanjang paling "+
			"banyak %d kali sisi terpendek.", dims(h.width, h.height), MaxAspect)}
	}
	if h.decodeBytes > decodeBudget {
		return h, tooLarge(h.width, h.height)
	}
	return h, nil
}

// isSOF: penanda start-of-frame JPEG (C0..CF kecuali DHT C4, JPG C8, DAC CC).
func isSOF(m byte) bool {
	return m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC
}

// inspectJPEG membaca segmen header JPEG sampai SOS: dimensi dan faktor sampling
// dari SOF, mode progresif, dan orientasi EXIF (APP1).
func inspectJPEG(b []byte) (header, error) {
	h := header{format: "jpeg", orientation: 1}
	var (
		sof         bool
		progressive bool
		comps       [][2]int // faktor sampling (h, v) per komponen
	)
	i := 2 // setelah SOI
scan:
	for i < len(b) {
		// Byte asing di antara segmen dilewati, sama seperti dekoder standar.
		for i < len(b) && b[i] != 0xFF {
			i++
		}
		for i < len(b) && b[i] == 0xFF {
			i++
		}
		if i >= len(b) {
			break
		}
		m := b[i]
		i++
		switch {
		case m == 0xD8 || m == 0x01 || (m >= 0xD0 && m <= 0xD7):
			continue // penanda tanpa panjang
		case m == 0xD9 || m == 0xDA:
			break scan // EOI atau SOS: header selesai
		}
		if i+2 > len(b) {
			return h, errCorrupt
		}
		n := int(binary.BigEndian.Uint16(b[i:]))
		if n < 2 || i+n > len(b) {
			return h, errCorrupt
		}
		seg := b[i+2 : i+n]
		i += n
		switch {
		case m == 0xE1 && h.orientation == 1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")):
			h.orientation = tiffOrientation(seg[6:])
		case isSOF(m):
			if sof || len(seg) < 6 {
				return h, errCorrupt
			}
			sof = true
			progressive = m == 0xC2 || m == 0xC6 || m == 0xCA || m == 0xCE
			h.height = int(binary.BigEndian.Uint16(seg[1:]))
			h.width = int(binary.BigEndian.Uint16(seg[3:]))
			nc := int(seg[5])
			if nc < 1 || nc > 4 || len(seg) < 6+3*nc {
				return h, errCorrupt
			}
			for c := 0; c < nc; c++ {
				hv := seg[6+3*c+1]
				hs, vs := int(hv>>4), int(hv&0x0F)
				if hs < 1 || hs > 4 || vs < 1 || vs > 4 {
					return h, errCorrupt
				}
				comps = append(comps, [2]int{hs, vs})
			}
		}
	}
	if !sof || h.width == 0 || h.height == 0 {
		return h, errCorrupt
	}
	// Pemeriksaan silang dengan dekoder standar yang nanti benar-benar dipakai.
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != h.width || cfg.Height != h.height {
		return h, errCorrupt
	}
	if h.width > MaxSide || h.height > MaxSide {
		return h, tooLarge(h.width, h.height)
	}
	h.decodeBytes = jpegDecodeBytes(h.width, h.height, comps, progressive)
	return h, nil
}

// jpegDecodeBytes memperkirakan alokasi image/jpeg: bidang piksel per komponen
// (dibulatkan ke MCU), koefisien DCT [64]int32 per blok untuk JPEG progresif, dan
// konversi CMYK untuk 4 komponen.
func jpegDecodeBytes(w, h int, comps [][2]int, progressive bool) int64 {
	hmax, vmax := 1, 1
	for _, c := range comps {
		hmax, vmax = max(hmax, c[0]), max(vmax, c[1])
	}
	mxx := int64((w + 8*hmax - 1) / (8 * hmax))
	myy := int64((h + 8*vmax - 1) / (8 * vmax))
	var total int64
	for _, c := range comps {
		blocks := mxx * myy * int64(c[0]*c[1])
		total += blocks * 64
		if progressive {
			total += blocks * 256
		}
	}
	if len(comps) == 4 {
		total += int64(w) * int64(h) * 4
	}
	return total
}

// inspectPNG membaca IHDR: dimensi, kedalaman bit, jenis warna, dan interlace.
func inspectPNG(b []byte) (header, error) {
	h := header{format: "png", orientation: 1}
	if len(b) < 33 || binary.BigEndian.Uint32(b[8:]) != 13 || string(b[12:16]) != "IHDR" {
		return h, errCorrupt
	}
	w, ht := binary.BigEndian.Uint32(b[16:]), binary.BigEndian.Uint32(b[20:])
	depth, ctype, interlace := b[24], b[25], b[28]
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || uint32(cfg.Width) != w || uint32(cfg.Height) != ht {
		return h, errCorrupt
	}
	h.width, h.height = cfg.Width, cfg.Height
	if h.width > MaxSide || h.height > MaxSide {
		return h, tooLarge(h.width, h.height)
	}
	// Byte per piksel hasil dekode image/png (kasus terburuk: abu-abu/RGB dengan
	// tRNS menjadi NRGBA; 16 bit menjadi NRGBA64).
	var bpp int64
	switch ctype {
	case 3:
		bpp = 1
	case 0, 2, 4, 6:
		bpp = 4
		if depth == 16 {
			bpp = 8
		}
	default:
		return h, errCorrupt
	}
	h.decodeBytes = int64(h.width) * int64(h.height) * bpp
	if interlace == 1 {
		h.decodeBytes *= 2 // tiap pass Adam7 didekode ke gambar terpisah lalu digabung
	}
	return h, nil
}

// tiffOrientation membaca tag Orientation (0x0112) IFD0 dari data TIFF EXIF.
// Data rusak atau nilai di luar 1..8 dianggap 1 (apa adanya).
func tiffOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(b[2:]) != 42 {
		return 1
	}
	off := int64(bo.Uint32(b[4:]))
	if off < 8 || off+2 > int64(len(b)) {
		return 1
	}
	n := int(bo.Uint16(b[off:]))
	for i, p := 0, int(off)+2; i < n && p+12 <= len(b); i, p = i+1, p+12 {
		if bo.Uint16(b[p:]) != 0x0112 {
			continue
		}
		if bo.Uint16(b[p+2:]) != 3 || bo.Uint32(b[p+4:]) < 1 {
			return 1
		}
		if v := int(bo.Uint16(b[p+8:])); v >= 1 && v <= 8 {
			return v
		}
		return 1
	}
	return 1
}

// render mendekode lalu mengenkode ulang. Panic dekoder diperlakukan sebagai
// berkas rusak.
func render(data []byte, h header) (res *Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			res, err = nil, errCorrupt
		}
	}()
	var src image.Image
	if h.format == "jpeg" {
		src, err = jpeg.Decode(bytes.NewReader(data))
	} else {
		src, err = png.Decode(bytes.NewReader(data))
	}
	if err != nil || src.Bounds().Dx() != h.width || src.Bounds().Dy() != h.height {
		return nil, errCorrupt
	}
	// Kotak target persegi, jadi skala sebelum dan sesudah rotasi sama: kecilkan
	// dulu (murah), baru putar sesuai orientasi EXIF.
	pw, ph := fit(h.width, h.height, FullMaxSide)
	var full image.Image
	if p, ok := src.(*image.Paletted); ok && pw == h.width && ph == h.height && h.orientation == 1 {
		full = p // PNG berpalet tanpa perubahan ukuran tetap berpalet (berkas kecil)
	} else {
		full = orient(resample(src, pw, ph), h.orientation)
	}
	res = &Result{Width: full.Bounds().Dx(), Height: full.Bounds().Dy()}
	if h.format == "jpeg" {
		res.ContentType = "image/jpeg"
		res.Data, err = encodeJPEG(full, fullJPEGQuality)
	} else {
		res.ContentType = "image/png"
		res.Data, err = encodePNG(full)
	}
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(res.Data)
	res.SHA256 = hex.EncodeToString(sum[:])
	if res.OGData, res.OGWidth, res.OGHeight, err = preview(full); err != nil {
		return nil, err
	}
	return res, nil
}

// preview membuat rendisi pratinjau tautan: JPEG di atas latar putih, sisi
// terpanjang maks OGMaxSide, kualitas diturunkan bertahap sampai <= OGTargetBytes;
// bila masih terlalu besar diperkecil ke ogFallbackSide.
func preview(full image.Image) ([]byte, int, int, error) {
	b := full.Bounds()
	w, h := fit(b.Dx(), b.Dy(), OGMaxSide)
	img := resample(full, w, h)
	flatten(img)
	var out []byte
	for _, q := range []int{82, 72, 62} {
		var err error
		if out, err = encodeJPEG(img, q); err != nil {
			return nil, 0, 0, err
		}
		if len(out) <= OGTargetBytes {
			return out, w, h, nil
		}
	}
	w, h = fit(w, h, ogFallbackSide)
	out, err := encodeJPEG(resample(img, w, h), 70)
	return out, w, h, err
}

// fit mengecilkan (w, h) agar sisi terpanjang <= limit dengan rasio tetap; tidak
// pernah membesarkan.
func fit(w, h, limit int) (int, int) {
	if w <= limit && h <= limit {
		return w, h
	}
	if w >= h {
		return limit, max(1, (h*limit+w/2)/w)
	}
	return max(1, (w*limit+h/2)/h), limit
}

func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
