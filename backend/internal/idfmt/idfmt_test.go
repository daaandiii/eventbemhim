package idfmt

import (
	"math"
	"testing"
	"time"
)

func TestRupiah(t *testing.T) {
	cases := map[int64]string{
		0:             "Rp0",
		5:             "Rp5",
		999:           "Rp999",
		1000:          "Rp1.000",
		10000:         "Rp10.000",
		25000:         "Rp25.000",
		150000:        "Rp150.000",
		1500000:       "Rp1.500.000",
		1234567890:    "Rp1.234.567.890",
		-5000:         "-Rp5.000",
		math.MaxInt64: "Rp9.223.372.036.854.775.807",
		math.MinInt64: "-Rp9.223.372.036.854.775.808",
	}
	for in, want := range cases {
		if got := Rupiah(in); got != want {
			t.Errorf("Rupiah(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestRibuan(t *testing.T) {
	if got := Ribuan(-1234); got != "-1.234" {
		t.Fatalf("Ribuan(-1234) = %q", got)
	}
	if got := Ribuan(100); got != "100" {
		t.Fatalf("Ribuan(100) = %q", got)
	}
}

func TestTanggalJam(t *testing.T) {
	// 02:00 UTC = 09:00 WIB.
	ts := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC)
	if got, want := TanggalJam(ts), "Sabtu, 24 Oktober 2026, 09.00 WIB"; got != want {
		t.Fatalf("TanggalJam = %q, want %q", got, want)
	}
	if got, want := Tanggal(ts), "Sabtu, 24 Oktober 2026"; got != want {
		t.Fatalf("Tanggal = %q, want %q", got, want)
	}
	if got, want := Jam(ts), "09.00 WIB"; got != want {
		t.Fatalf("Jam = %q, want %q", got, want)
	}
	if got, want := TanggalPendek(ts), "24 Oktober 2026"; got != want {
		t.Fatalf("TanggalPendek = %q, want %q", got, want)
	}
}

func TestTanggalLintasHari(t *testing.T) {
	// 18:30 UTC Jumat 23 Okt = 01.30 WIB Sabtu 24 Okt.
	ts := time.Date(2026, 10, 23, 18, 30, 0, 0, time.UTC)
	if got, want := TanggalJam(ts), "Sabtu, 24 Oktober 2026, 01.30 WIB"; got != want {
		t.Fatalf("TanggalJam = %q, want %q", got, want)
	}
	if got := Hari(time.Date(2026, 1, 4, 12, 0, 0, 0, WIB)); got != "Minggu" {
		t.Fatalf("Hari = %q, want Minggu", got)
	}
	if got := TanggalJam(time.Date(2026, 8, 17, 23, 59, 0, 0, WIB)); got != "Senin, 17 Agustus 2026, 23.59 WIB" {
		t.Fatalf("TanggalJam = %q", got)
	}
}
