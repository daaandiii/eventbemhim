package payment

import "github.com/daaandiii/eventbemhim/backend/internal/platform"

// ModeHealth melaporkan mode pembayaran untuk panel kesehatan admin (cek
// payment_mode di paket ops, BL-11). ok false bila konfigurasi callback tidak
// aman (Config.Validate) atau mode sandbox dipakai di domain publik. Detail
// berbahasa Indonesia dan tidak pernah memuat nilai rahasia.
func ModeHealth(get platform.Getenv) (ok bool, detail string) {
	base, _ := platform.ParseBaseURL(get("PUBLIC_BASE_URL"))
	c := ConfigFromEnv(get, base)
	label := "mode sandbox"
	if c.Mode() == platform.PaymentModeProduction {
		label = "mode produksi"
	}
	if !c.Configured() {
		return true, label + ", kredensial Tripay belum lengkap"
	}
	if err := c.Validate(); err != nil {
		return false, label + ", " + err.Error()
	}
	if c.Mode() == platform.PaymentModeSandbox && PublicHTTPS(base) {
		return false, label + " di domain publik: pembayaran peserta tidak menarik uang sungguhan"
	}
	return true, label
}
