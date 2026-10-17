package payment

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// Unit gelombang 2 jalur B: pembayaran manual, versi S&K, label bukti bayar.

func TestManualPaymentNormalize(t *testing.T) {
	m, err := ManualPayment{Method: " CASH ", Proof: "  KW-001   / meja 1 ", Note: "  Dibayar di meja registrasi  "}.Normalize()
	if err != nil || m.Method != ManualCash || m.Proof != "KW-001 / meja 1" || m.Note != "Dibayar di meja registrasi" {
		t.Fatalf("normalisasi: %+v %v", m, err)
	}
	if ManualMethodCode(ManualTransfer) != MethodManualTransfer || ManualMethodCode(ManualCash) != MethodManualCash {
		t.Fatal("kode metode manual")
	}
	cases := []struct {
		in   ManualPayment
		code string
	}{
		{ManualPayment{Method: "qris", Proof: "KW-001", Note: "x"}, "INVALID_METHOD"},
		{ManualPayment{Method: "cash", Proof: "ab", Note: "x"}, "PROOF_REQUIRED"},
		{ManualPayment{Method: "cash", Proof: strings.Repeat("a", 101), Note: "x"}, "PROOF_REQUIRED"},
		{ManualPayment{Method: "cash", Proof: "KW​001", Note: "x"}, "PROOF_REQUIRED"},
		{ManualPayment{Method: "transfer", Proof: "REF-123", Note: "   "}, "NOTE_REQUIRED"},
		{ManualPayment{Method: "transfer", Proof: "REF-123", Note: strings.Repeat("a", 501)}, "NOTE_REQUIRED"},
	}
	for _, tc := range cases {
		_, err := tc.in.Normalize()
		var e *Error
		if !errors.As(err, &e) || e.Status != http.StatusUnprocessableEntity || e.Code != tc.code {
			t.Errorf("%+v: %v, mau %s", tc.in, err, tc.code)
		}
	}
	// Catatan boleh berbaris banyak.
	if _, err := (ManualPayment{Method: "cash", Proof: "KW-9", Note: "baris 1\nbaris 2"}).Normalize(); err != nil {
		t.Fatalf("catatan multi-baris: %v", err)
	}
}

func TestNormalizeTermsVersion(t *testing.T) {
	for in, want := range map[string]string{"": "", " 1.0 ": "1.0", "2026-10": "2026-10"} {
		got, ok := NormalizeTermsVersion(in)
		if !ok || got != want {
			t.Errorf("%q -> %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"1.0 beta", "v1/2", strings.Repeat("1", 33), "<script>"} {
		if _, ok := NormalizeTermsVersion(bad); ok {
			t.Errorf("%q harus ditolak", bad)
		}
	}
}

func TestMethodLabel(t *testing.T) {
	if methodLabel(MethodManualCash) != "Tunai" || methodLabel(MethodManualTransfer) != "Transfer" || methodLabel("BRIVA") != "BRIVA" {
		t.Fatal("label metode")
	}
}
