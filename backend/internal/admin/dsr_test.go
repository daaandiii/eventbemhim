package admin

import (
	"strings"
	"testing"
	"time"
)

func TestDSRTransitions(t *testing.T) {
	ok := [][2]string{
		{dsrReceived, dsrReceived}, {dsrReceived, dsrInProgress}, {dsrReceived, dsrCompleted}, {dsrReceived, dsrRejected},
		{dsrInProgress, dsrInProgress}, {dsrInProgress, dsrCompleted}, {dsrInProgress, dsrRejected},
	}
	bad := [][2]string{
		{dsrInProgress, dsrReceived}, {dsrCompleted, dsrCompleted}, {dsrCompleted, dsrInProgress}, {dsrRejected, dsrReceived},
		{dsrRejected, dsrRejected}, {dsrReceived, "bogus"}, {dsrReceived, ""},
	}
	for _, c := range ok {
		if !dsrTransitionOK(c[0], c[1]) {
			t.Errorf("%s -> %s harus diizinkan", c[0], c[1])
		}
	}
	for _, c := range bad {
		if dsrTransitionOK(c[0], c[1]) {
			t.Errorf("%s -> %s harus ditolak", c[0], c[1])
		}
	}
	if !dsrOpen(dsrReceived) || !dsrOpen(dsrInProgress) || dsrOpen(dsrCompleted) || dsrOpen(dsrRejected) {
		t.Fatal("dsrOpen salah")
	}
}

func TestCleanDSRNote(t *testing.T) {
	if n, ok := cleanDSRNote("  Diminta lewat email.\nDiteruskan ke ketua.  "); !ok || n != "Diminta lewat email.\nDiteruskan ke ketua." {
		t.Fatalf("catatan = %q %v", n, ok)
	}
	if n, ok := cleanDSRNote("   "); !ok || n != "" {
		t.Fatalf("catatan kosong = %q %v", n, ok)
	}
	if _, ok := cleanDSRNote(strings.Repeat("a", maxDSRNote+1)); ok {
		t.Fatal("catatan > 1000 karakter harus ditolak")
	}
	if _, ok := cleanDSRNote("ok\x00"); ok {
		t.Fatal("karakter kontrol harus ditolak")
	}
	if _, ok := cleanDSRNote(strings.Repeat("é", maxDSRNote)); !ok {
		t.Fatal("1000 karakter multibyte harus diterima")
	}
}

func TestDSRDeadline(t *testing.T) {
	if DSRDeadline != 72*time.Hour {
		t.Fatalf("tenggat = %v, mau 3 x 24 jam", DSRDeadline)
	}
	for k := range dsrKinds {
		if k == "" || strings.ToLower(k) != k {
			t.Fatalf("jenis %q tidak valid", k)
		}
	}
	if len(dsrKinds) != 7 || !dsrKinds["erasure"] || !dsrKinds["access"] {
		t.Fatalf("jenis DSR = %v", dsrKinds)
	}
}
