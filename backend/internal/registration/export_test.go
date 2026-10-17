package registration

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
)

func TestParseAttended(t *testing.T) {
	cases := map[string]string{"": "", "true": regview.AttendancePresent, "false": regview.AttendanceNone}
	for in, want := range cases {
		if got, ok := parseAttended(in); !ok || got != want {
			t.Errorf("parseAttended(%q) = %q, %v; mau %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"1", "yes", "TRUE", "present", "none"} {
		if _, ok := parseAttended(in); ok {
			t.Errorf("parseAttended(%q) harus ditolak", in)
		}
	}
}

func TestExportFileSlug(t *testing.T) {
	cases := map[string]string{
		"seminar-ai-2026":                     "seminar-ai-2026",
		"0192f0c4-0000-7000-8000-00000000000": "0192f0c4-0000-7000-8000-00000000000",
		`Seminar "AI"; rm -rf /`:              "seminarairm-rf",
		"":                                    "event",
		"///":                                 "event",
		strings.Repeat("a", 100):              strings.Repeat("a", 60),
	}
	for in, want := range cases {
		if got := exportFileSlug(in); got != want {
			t.Errorf("exportFileSlug(%q) = %q, mau %q", in, got, want)
		}
	}
}

func strp(s string) *string { return &s }

func TestWriteExportCSV(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	reg := time.Date(2026, 10, 17, 2, 0, 0, 0, time.UTC)
	hadir := time.Date(2026, 10, 18, 1, 30, 5, 0, time.UTC)
	items := []ExportRow{
		{No: 1, Name: "=HYPERLINK(\"http://x\")", NPM: strp("-2106"), Status: "confirmed", ShortCode: strp("ABCD1234"),
			PaymentMethod: strp("BRIVA"), RegisteredAt: reg, Attended: true, CheckedInAt: &hadir, EntryMethod: strp("panel"),
			CertificateSerial: strp("BEM/2026/0001"), CertificateRevoked: true},
		{No: 2, Name: "José Ramli", Status: "pending_payment", IsFree: true, RegisteredAt: reg},
		{No: 3, Name: "Sari", Status: "status_baru", RegisteredAt: reg, EntryMethod: strp("lain")},
	}

	var withNPM bytes.Buffer
	if err := writeExportCSV(&withNPM, items, true, loc); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(withNPM.String(), "\xEF\xBB\xBF") {
		t.Fatal("CSV wajib diawali BOM UTF-8")
	}
	if !strings.Contains(withNPM.String(), "\r\n") {
		t.Fatal("CSV memakai CRLF")
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(withNPM.String(), csvBOM))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	wantHeader := []string{"No", "Nama di sertifikat", "NPM", "Status", "Kode tiket", "Metode bayar", "Waktu daftar (WIB)", "Hadir",
		"Waktu hadir (WIB)", "Metode masuk", "Nomor sertifikat"}
	if strings.Join(recs[0], "|") != strings.Join(wantHeader, "|") || len(recs) != 4 {
		t.Fatalf("header/baris: %v", recs)
	}
	r1 := recs[1]
	if r1[1] != "'=HYPERLINK(\"http://x\")" || r1[2] != "'-2106" {
		t.Fatalf("formula injection tidak dinetralkan: %q %q", r1[1], r1[2])
	}
	if r1[3] != "Terkonfirmasi" || r1[4] != "ABCD1234" || r1[5] != "BRIVA" || r1[6] != "2026-10-17 09:00:00" ||
		r1[7] != "Ya" || r1[8] != "2026-10-18 08:30:05" || r1[9] != "Panel panitia" || r1[10] != "BEM/2026/0001 (dicabut)" {
		t.Fatalf("baris 1: %q", r1)
	}
	r2 := recs[2]
	if r2[1] != "José Ramli" || r2[2] != "" || r2[3] != "Menunggu pembayaran" || r2[5] != "Gratis" || r2[7] != "Tidak" || r2[8] != "" || r2[10] != "" {
		t.Fatalf("baris 2: %q", r2)
	}
	if r3 := recs[3]; r3[3] != "status_baru" || r3[5] != "" || r3[9] != "lain" {
		t.Fatalf("baris 3 (label tak dikenal tetap kode): %q", r3)
	}

	var noNPM bytes.Buffer
	if err := writeExportCSV(&noNPM, items[:1], false, loc); err != nil {
		t.Fatal(err)
	}
	recs, err = csv.NewReader(strings.NewReader(strings.TrimPrefix(noNPM.String(), csvBOM))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range recs[0] {
		if h == "NPM" {
			t.Fatal("kolom NPM hanya ada bila event mewajibkan NPM")
		}
	}
	if len(recs[0]) != len(wantHeader)-1 || strings.Contains(noNPM.String(), "2106") {
		t.Fatalf("tanpa NPM: %v", recs)
	}
}
