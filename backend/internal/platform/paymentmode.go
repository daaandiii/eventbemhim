package platform

import "strings"

// Mode pembayaran yang dilaporkan ke web, email, dan health.
const (
	PaymentModeSandbox    = "sandbox"
	PaymentModeProduction = "production"
)

// PaymentMode menurunkan mode pembayaran dari TRIPAY_BASE_URL. Kosong berarti
// adapter memakai URL bawaan (sandbox); endpoint api-sandbox juga sandbox; selain
// itu production. Satu sumber untuk banner, footer email, dan health.
func PaymentMode(tripayBaseURL string) string {
	u := strings.ToLower(strings.TrimSpace(tripayBaseURL))
	if u == "" || strings.Contains(u, "api-sandbox") {
		return PaymentModeSandbox
	}
	return PaymentModeProduction
}
