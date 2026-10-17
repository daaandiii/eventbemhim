package registration

import (
	"errors"
	"net/http"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/payment"
)

func wkStr(s string) *string { return &s }

func TestNormalizeWalkin(t *testing.T) {
	in, err := normalizeWalkin(walkinReq{Email: wkStr("  Budi@Example.COM "), NPM: wkStr(" 2210631170001 "), FullName: wkStr("  Budi   Santoso "),
		CertificateName: wkStr(" Budi  Santoso, S.T. "), AdultConfirmed: true, PrivacyNoticeVersion: " 1.0 ", TermsVersion: wkStr("1.0"),
		Payment: &payment.ManualPayment{Method: "Cash", Proof: "KW-01", Note: "meja 1"}})
	if err != nil {
		t.Fatal(err)
	}
	if in.Email != "budi@example.com" || in.NPM != "2210631170001" || in.FullName != "Budi Santoso" ||
		in.CertificateName == nil || *in.CertificateName != "Budi Santoso, S.T." || in.NoticeVersion != "1.0" ||
		in.TermsVersion != "1.0" || in.Payment == nil || in.Payment.Method != payment.ManualCash {
		t.Fatalf("normalisasi: %+v", in)
	}
	cases := []struct {
		req  walkinReq
		code string
	}{
		{walkinReq{Email: wkStr("budi@example.com")}, "CONSENT_REQUIRED"},
		{walkinReq{PrivacyNoticeVersion: "1.0"}, "IDENTITY_REQUIRED"},
		{walkinReq{Email: wkStr("  "), NPM: wkStr(""), PrivacyNoticeVersion: "1.0"}, "IDENTITY_REQUIRED"},
		{walkinReq{Email: wkStr("bukan-email"), PrivacyNoticeVersion: "1.0"}, "INVALID_EMAIL"},
		{walkinReq{NPM: wkStr("12"), PrivacyNoticeVersion: "1.0"}, "INVALID_NPM"},
		{walkinReq{Email: wkStr("a@b.co"), FullName: wkStr("X"), PrivacyNoticeVersion: "1.0"}, "INVALID_NAME"},
		{walkinReq{Email: wkStr("a@b.co"), CertificateName: wkStr("Al"), PrivacyNoticeVersion: "1.0"}, "INVALID_CERTIFICATE_NAME"},
		{walkinReq{Email: wkStr("a@b.co"), TermsVersion: wkStr("1 0"), PrivacyNoticeVersion: "1.0"}, "INVALID_TERMS_VERSION"},
	}
	for _, tc := range cases {
		_, err := normalizeWalkin(tc.req)
		var pe *problemError
		if !errors.As(err, &pe) || pe.code != tc.code {
			t.Errorf("%+v: %v, mau %s", tc.req, err, tc.code)
		}
	}
	// Galat pembayaran manual diteruskan sebagai *payment.Error 422.
	_, err = normalizeWalkin(walkinReq{Email: wkStr("a@b.co"), PrivacyNoticeVersion: "1.0", Payment: &payment.ManualPayment{Method: "cash"}})
	var pe *payment.Error
	if !errors.As(err, &pe) || pe.Status != http.StatusUnprocessableEntity || pe.Code != "PROOF_REQUIRED" {
		t.Fatalf("pembayaran manual tidak valid: %v", err)
	}
	// NPM saja cukup untuk mencari akun.
	if in, err := normalizeWalkin(walkinReq{NPM: wkStr("2210631170001"), PrivacyNoticeVersion: "1.0"}); err != nil || in.Email != "" {
		t.Fatalf("NPM saja: %+v %v", in, err)
	}
}
