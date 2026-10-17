package mailer

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
)

// QRContentID adalah nama/Content-ID gambar QR inline di email tiket.
const QRContentID = "qr-tiket.png"

// QRPaymentContentID adalah nama/Content-ID gambar QRIS inline di email
// pembayaran (data templat QRBayar = true).
const QRPaymentContentID = "qr-pembayaran.png"

// QRPNG membuat PNG kode QR (koreksi galat M) berukuran size piksel dengan
// quiet zone putih 4 modul (kira-kira).
func QRPNG(content string, size int) ([]byte, error) {
	bc, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		return nil, err
	}
	modules := bc.Bounds().Dx()
	quiet := size * 4 / (modules + 8)
	inner := size - 2*quiet
	scaled, err := barcode.Scale(bc, inner, inner)
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(quiet, quiet, quiet+inner, quiet+inner), scaled, scaled.Bounds().Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
