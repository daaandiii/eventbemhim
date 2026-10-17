package platform

import "testing"

func TestPaymentMode(t *testing.T) {
	cases := map[string]string{
		"":                                    PaymentModeSandbox,
		"https://tripay.co.id/api-sandbox":    PaymentModeSandbox,
		" https://tripay.co.id/api-sandbox/ ": PaymentModeSandbox,
		"https://TRIPAY.co.id/API-SANDBOX":    PaymentModeSandbox,
		"https://tripay.co.id/api":            PaymentModeProduction,
		"https://tripay.co.id/api/":           PaymentModeProduction,
	}
	for in, want := range cases {
		if got := PaymentMode(in); got != want {
			t.Errorf("PaymentMode(%q) = %q, mau %q", in, got, want)
		}
	}
}
