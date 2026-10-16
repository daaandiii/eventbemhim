// Package idfmt memformat angka dan waktu untuk tampilan berbahasa Indonesia.
// Rupiah: "Rp25.000". Tanggal: "Sabtu, 24 Oktober 2026, 09.00 WIB".
package idfmt

import (
	"strconv"
	"time"
)

// WIB adalah zona Waktu Indonesia Barat (UTC+7, tanpa DST). Memakai FixedZone
// supaya tidak bergantung pada tzdata (image distroless static tidak membawanya).
var WIB = time.FixedZone("WIB", 7*60*60)

var hari = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}

var bulan = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// Ribuan memformat bilangan bulat dengan pemisah ribuan titik: 1500000 -> "1.500.000".
func Ribuan(n int64) string {
	neg := n < 0
	var u uint64
	if neg {
		u = uint64(-(n + 1)) + 1 // aman untuk math.MinInt64
	} else {
		u = uint64(n)
	}
	s := strconv.FormatUint(u, 10)
	out := make([]byte, 0, len(s)+len(s)/3+1)
	if neg {
		out = append(out, '-')
	}
	pre := len(s) % 3
	if pre == 0 {
		pre = 3
	}
	out = append(out, s[:pre]...)
	for i := pre; i < len(s); i += 3 {
		out = append(out, '.')
		out = append(out, s[i:i+3]...)
	}
	return string(out)
}

// Rupiah memformat nominal rupiah (BIGINT): 25000 -> "Rp25.000", -5000 -> "-Rp5.000".
func Rupiah(n int64) string {
	if n < 0 {
		return "-Rp" + Ribuan(n)[1:]
	}
	return "Rp" + Ribuan(n)
}

// Hari mengembalikan nama hari dalam WIB: "Sabtu".
func Hari(t time.Time) string { return hari[t.In(WIB).Weekday()] }

// Tanggal memformat tanggal dalam WIB: "Sabtu, 24 Oktober 2026".
func Tanggal(t time.Time) string {
	w := t.In(WIB)
	return hari[w.Weekday()] + ", " + strconv.Itoa(w.Day()) + " " + bulan[w.Month()] + " " + strconv.Itoa(w.Year())
}

// Jam memformat jam dalam WIB: "09.00 WIB".
func Jam(t time.Time) string {
	return t.In(WIB).Format("15.04") + " WIB"
}

// TanggalJam memformat tanggal dan jam dalam WIB: "Sabtu, 24 Oktober 2026, 09.00 WIB".
func TanggalJam(t time.Time) string {
	return Tanggal(t) + ", " + Jam(t)
}

// TanggalPendek memformat tanggal tanpa nama hari: "24 Oktober 2026".
func TanggalPendek(t time.Time) string {
	w := t.In(WIB)
	return strconv.Itoa(w.Day()) + " " + bulan[w.Month()] + " " + strconv.Itoa(w.Year())
}
