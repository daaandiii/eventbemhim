package poster

import (
	"image"
	"image/color"
)

// tap adalah kontribusi satu piksel sumber ke satu piksel tujuan (bobot = luas
// tumpang tindih / lebar piksel tujuan, jumlah bobot per piksel tujuan = 1).
type tap struct {
	i int
	w float32
}

// taps menghitung bobot box filter satu sumbu dengan aritmetika bilangan bulat:
// piksel sumber i menempati [i*dst, (i+1)*dst) dan piksel tujuan x menempati
// [x*src, (x+1)*src) dalam satuan yang sama, sehingga tidak ada galat pembulatan
// posisi.
func taps(src, dst int) [][]tap {
	out := make([][]tap, dst)
	for x := 0; x < dst; x++ {
		lo, hi := x*src, (x+1)*src
		for i := lo / dst; i < src && i*dst < hi; i++ {
			if l, r := max(lo, i*dst), min(hi, (i+1)*dst); r > l {
				out[x] = append(out[x], tap{i, float32(r-l) / float32(src)})
			}
		}
	}
	return out
}

// resample mengecilkan src menjadi dw×dh dengan rata-rata luas (box filter) atas
// nilai RGBA premultiplied. Sumber dibaca baris demi baris; memori tambahan hanya
// beberapa baris (selain gambar tujuan). dw/dh dibatasi ke ukuran sumber (tidak
// pernah membesarkan); ukuran sama menghasilkan salinan RGBA apa adanya.
func resample(src image.Image, dw, dh int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh = min(max(dw, 1), sw), min(max(dh, 1), sh)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	read := rowReader(src)
	xt := taps(sw, dw)
	row := make([]uint8, 4*sw)
	hrow := make([]float32, 4*dw)
	// Satu baris sumber menyentuh paling banyak dua baris tujuan (sh >= dh).
	acc := [2][]float32{make([]float32, 4*dw), make([]float32, 4*dw)}
	j := 0 // baris tujuan pertama yang belum lengkap
	for y := 0; y < sh && j < dh; y++ {
		read(b.Min.Y+y, row)
		for x, ts := range xt {
			var r, g, bl, a float32
			for _, t := range ts {
				p := row[4*t.i : 4*t.i+4 : 4*t.i+4]
				r += t.w * float32(p[0])
				g += t.w * float32(p[1])
				bl += t.w * float32(p[2])
				a += t.w * float32(p[3])
			}
			hrow[4*x], hrow[4*x+1], hrow[4*x+2], hrow[4*x+3] = r, g, bl, a
		}
		top, bot := y*dh, (y+1)*dh
		for k := j; k < dh && k <= j+1; k++ {
			lo, hi := max(top, k*sh), min(bot, (k+1)*sh)
			if hi <= lo {
				break
			}
			wt := float32(hi-lo) / float32(sh)
			a := acc[k&1]
			for i, v := range hrow {
				a[i] += wt * v
			}
		}
		for j < dh && (j+1)*sh <= bot {
			emit(dst, j, acc[j&1])
			clear(acc[j&1])
			j++
		}
	}
	return dst
}

// emit menulis satu baris akumulator ke dst dengan pembulatan; kanal warna
// dijaga <= alfa (invarian premultiplied).
func emit(dst *image.RGBA, y int, acc []float32) {
	p := dst.Pix[dst.PixOffset(0, y):]
	for i := 0; i+3 < len(acc); i += 4 {
		a := clamp8(acc[i+3])
		p[i] = min(clamp8(acc[i]), a)
		p[i+1] = min(clamp8(acc[i+1]), a)
		p[i+2] = min(clamp8(acc[i+2]), a)
		p[i+3] = a
	}
}

func clamp8(v float32) uint8 {
	v += 0.5
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	}
	return uint8(v)
}

// rowReader mengembalikan pembaca satu baris src sebagai RGBA8 premultiplied.
// Jenis keluaran dekoder standar punya jalur cepat; selain itu lewat RGBA64At.
func rowReader(src image.Image) func(y int, dst []uint8) {
	b := src.Bounds()
	x0, w := b.Min.X, b.Dx()
	switch s := src.(type) {
	case *image.RGBA:
		return func(y int, dst []uint8) {
			off := s.PixOffset(x0, y)
			copy(dst, s.Pix[off:off+4*w])
		}
	case *image.NRGBA:
		return func(y int, dst []uint8) {
			p := s.Pix[s.PixOffset(x0, y):]
			for i := 0; i < 4*w; i += 4 {
				a := uint32(p[i+3])
				dst[i] = uint8((uint32(p[i])*a + 127) / 255)
				dst[i+1] = uint8((uint32(p[i+1])*a + 127) / 255)
				dst[i+2] = uint8((uint32(p[i+2])*a + 127) / 255)
				dst[i+3] = uint8(a)
			}
		}
	case *image.YCbCr:
		return func(y int, dst []uint8) {
			for x := 0; x < w; x++ {
				yi, ci := s.YOffset(x0+x, y), s.COffset(x0+x, y)
				r, g, bl := color.YCbCrToRGB(s.Y[yi], s.Cb[ci], s.Cr[ci])
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = r, g, bl, 0xFF
			}
		}
	case *image.Gray:
		return func(y int, dst []uint8) {
			p := s.Pix[s.PixOffset(x0, y):]
			for x := 0; x < w; x++ {
				v := p[x]
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = v, v, v, 0xFF
			}
		}
	case *image.Paletted:
		var pal [256][4]uint8 // indeks di luar palet = transparan
		for i, c := range s.Palette {
			if i >= len(pal) {
				break
			}
			r, g, bl, a := c.RGBA()
			pal[i] = [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), uint8(a >> 8)}
		}
		return func(y int, dst []uint8) {
			p := s.Pix[s.PixOffset(x0, y):]
			for x := 0; x < w; x++ {
				copy(dst[4*x:4*x+4], pal[p[x]][:])
			}
		}
	case *image.CMYK:
		return func(y int, dst []uint8) {
			p := s.Pix[s.PixOffset(x0, y):]
			for x := 0; x < w; x++ {
				r, g, bl := color.CMYKToRGB(p[4*x], p[4*x+1], p[4*x+2], p[4*x+3])
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = r, g, bl, 0xFF
			}
		}
	}
	if s, ok := src.(image.RGBA64Image); ok {
		return func(y int, dst []uint8) {
			for x := 0; x < w; x++ {
				c := s.RGBA64At(x0+x, y)
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = uint8(c.R>>8), uint8(c.G>>8), uint8(c.B>>8), uint8(c.A>>8)
			}
		}
	}
	return func(y int, dst []uint8) {
		for x := 0; x < w; x++ {
			r, g, bl, a := src.At(x0+x, y).RGBA()
			dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = uint8(r>>8), uint8(g>>8), uint8(bl>>8), uint8(a>>8)
		}
	}
}

// flatten meratakan gambar premultiplied di atas latar putih (JPEG tanpa alfa).
func flatten(img *image.RGBA) {
	p := img.Pix
	for i := 0; i+3 < len(p); i += 4 {
		if k := 0xFF - p[i+3]; k != 0 {
			p[i] += k
			p[i+1] += k
			p[i+2] += k
			p[i+3] = 0xFF
		}
	}
}

// orient menerapkan orientasi EXIF (1..8) ke piksel. 5..8 menukar lebar dan tinggi.
func orient(src *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2: // cermin horizontal
				sx, sy = w-1-x, y
			case 3: // putar 180°
				sx, sy = w-1-x, h-1-y
			case 4: // cermin vertikal
				sx, sy = x, h-1-y
			case 5: // transpose
				sx, sy = y, x
			case 6: // putar 90° searah jarum jam
				sx, sy = y, h-1-x
			case 7: // transverse
				sx, sy = w-1-y, h-1-x
			case 8: // putar 90° berlawanan jarum jam
				sx, sy = w-1-y, x
			}
			s := src.PixOffset(src.Rect.Min.X+sx, src.Rect.Min.Y+sy)
			d := dst.PixOffset(x, y)
			copy(dst.Pix[d:d+4], src.Pix[s:s+4])
		}
	}
	return dst
}
