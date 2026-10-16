package certificate

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func sampleData(name string) Data {
	return Data{
		Title:         "",
		RecipientName: name,
		EventTitle:    "Seminar Nasional Integrasi Sistem dan Arsitektur Event-Driven untuk Organisasi Mahasiswa",
		OrgName:       "BEM Fakultas Teknik",
		EventDate:     time.Date(2026, 10, 31, 2, 0, 0, 0, time.UTC),
		Venue:         "Aula Utama",
		Serial:        "001/SERT/BEMFT/XI/2026",
		VerifyURL:     "https://bemhim.dandi.biz.id/verify/" + strings.Repeat("A", 26),
		Signatories:   []Signatory{{Name: "Ketua BEM", Role: "Ketua"}, {Name: "Pembina", Role: "Dosen Pembina"}},
		Watermark:     WatermarkSpecimen,
		IssuedAt:      time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
	}
}

func TestRenderPDF(t *testing.T) {
	pdf, err := Render(sampleData("Siti Nurhaliza Rahmawati"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("bukan PDF: %q", pdf[:min(8, len(pdf))])
	}
	if !bytes.Contains(pdf, []byte("%%EOF")) {
		t.Fatal("PDF tidak diakhiri penanda EOF")
	}
	if len(pdf) < 10_000 {
		t.Fatalf("PDF terlalu kecil (%d byte), font/logo tidak tertanam?", len(pdf))
	}
}

func TestRenderNoWatermarkAndOneSignatory(t *testing.T) {
	d := sampleData("Budi")
	d.Watermark = ""
	d.Signatories = d.Signatories[:1]
	d.VerifyURL = ""
	if _, err := Render(d); err != nil {
		t.Fatal(err)
	}
	d.RecipientName = "  "
	if _, err := Render(d); err != ErrEmptyName {
		t.Fatalf("nama kosong harus ErrEmptyName, dapat %v", err)
	}
}

func TestName80CharsFits(t *testing.T) {
	pdf, err := newDoc()
	if err != nil {
		t.Fatal(err)
	}
	pdf.AddPage()
	measure := pdfMeasure(pdf, fontDisplay)
	cases := []string{
		strings.Repeat("Muhammad Abdurrahman ", 4)[:80],                                   // banyak kata
		strings.Repeat("W", 80),                                                           // satu kata, glyph lebar
		"Raden Ajeng Kartini Djojoadhiningrat Sosroningrat Purwodiningrat Hadiningrat II", // 80 karakter
		"Ana",
	}
	for _, name := range cases {
		size, lines, err := fitName(measure, name, nameMaxWidth)
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) == 0 || len(lines) > 2 {
			t.Fatalf("%q: %d baris", name, len(lines))
		}
		if strings.ReplaceAll(strings.Join(lines, ""), " ", "") != strings.ReplaceAll(name, " ", "") {
			t.Fatalf("%q: isi nama berubah/terpotong: %q", name, lines)
		}
		for _, ln := range lines {
			w, err := measure(size, ln)
			if err != nil {
				t.Fatal(err)
			}
			if w > nameMaxWidth {
				t.Fatalf("%q: baris %q lebar %.1f > %.1f pada %.0fpt", name, ln, w, nameMaxWidth, size)
			}
		}
		if size < name2MinSize {
			t.Fatalf("%q: ukuran %.0f terlalu kecil", name, size)
		}
		// Render penuh juga harus berhasil.
		if _, err := Render(sampleData(name)); err != nil {
			t.Fatalf("%q: render: %v", name, err)
		}
	}
	if s, lines, _ := fitName(measure, "Ana", nameMaxWidth); s != nameMaxSize || len(lines) != 1 {
		t.Fatalf("nama pendek harus ukuran maksimum satu baris, dapat %.0f %d", s, len(lines))
	}
}

func TestQRModulesQuietZoneLayout(t *testing.T) {
	m, err := qrModules("https://bemhim.dandi.biz.id/verify/" + strings.Repeat("Z", 26))
	if err != nil {
		t.Fatal(err)
	}
	n := len(m)
	if n < 21 || (n-17)%4 != 0 {
		t.Fatalf("ukuran QR tidak valid: %d", n)
	}
	// Pola finder: sudut kiri atas gelap.
	if !m[0][0] || !m[0][6] || !m[6][0] {
		t.Fatal("pola finder tidak ditemukan")
	}
}

func TestParseSignatoriesTitleFallback(t *testing.T) {
	got := parseSignatories([]byte(`[{"name":"A","title":"Ketua"},{"name":"B","role":"Pembina","title":"x"},{"name":"C","role":"Lain"}]`))
	if len(got) != 2 || got[0].Role != "Ketua" || got[1].Role != "Pembina" {
		t.Fatalf("parseSignatories = %+v", got)
	}
}
