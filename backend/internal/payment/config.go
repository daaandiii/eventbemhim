package payment

import (
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// DefaultChannelsAllowlist dipakai bila PAYMENT_CHANNELS_ALLOWLIST kosong.
var DefaultChannelsAllowlist = []string{"QRIS", "BRIVA", "BNIVA", "MANDIRIVA", "BCAVA", "DANA", "SHOPEEPAY"}

// ChannelsAllowAllValue adalah nilai PAYMENT_CHANNELS_ALLOWLIST yang menyerahkan
// pilihan kanal sepenuhnya ke dasbor Tripay (semua kanal aktif ditampilkan).
const ChannelsAllowAllValue = "*"

// Config adalah konfigurasi pembayaran dari env (docs/PLAN.md §4a).
type Config struct {
	BaseURL      string
	MerchantCode string
	APIKey       platform.Secret
	PrivateKey   platform.Secret
	// CallbackURL default ${PUBLIC_BASE_URL}/api/v1/payments/callback/tripay.
	CallbackURL string
	// ReturnBase = PUBLIC_BASE_URL; return_url = ReturnBase/app/pendaftaran/{id}.
	ReturnBase platform.BaseURL
	// CallbackVerify: "off" (default) atau "detail" (status dikonfirmasi lewat transaction/detail).
	CallbackVerify      string
	CallbackIPAllowlist []netip.Prefix // kosong = log-only
	ChannelsAllowlist   []string
	// ChannelsAllowAll: PAYMENT_CHANNELS_ALLOWLIST="*". Semua kanal yang aktif di Tripay
	// ditampilkan, kecuali yang mewajibkan nomor HP (aplikasi belum memintanya).
	ChannelsAllowAll bool
	ShortExpiry      time.Duration // QRIS/QRIS_SHOPEEPAY/DANA/SHOPEEPAY (default 45 mnt)
	LongExpiry       time.Duration // kanal lain (default 120 mnt)
	HoldExtra        time.Duration // hold kursi = max(expires_at) + 15 mnt
	CreateTimeout    time.Duration // HTTP create (15 dtk)
	DetailTimeout    time.Duration // transaction/detail di sweeper (10 dtk)
}

// Configured melaporkan apakah kredensial Tripay lengkap.
func (c Config) Configured() bool {
	return c.MerchantCode != "" && !c.APIKey.IsZero() && !c.PrivateKey.IsZero()
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if p = strings.ToUpper(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func minutesEnv(get platform.Getenv, key string, def time.Duration) time.Duration {
	if v, err := strconv.Atoi(strings.TrimSpace(get(key))); err == nil && v > 0 {
		return time.Duration(v) * time.Minute
	}
	return def
}

// ConfigFromEnv membaca konfigurasi pembayaran.
func ConfigFromEnv(get platform.Getenv, public platform.BaseURL) Config {
	c := Config{
		BaseURL:        strings.TrimSpace(get("TRIPAY_BASE_URL")),
		MerchantCode:   strings.TrimSpace(get("TRIPAY_MERCHANT_CODE")),
		APIKey:         platform.Secret(strings.TrimSpace(get("TRIPAY_API_KEY"))),
		PrivateKey:     platform.Secret(strings.TrimSpace(get("TRIPAY_PRIVATE_KEY"))),
		CallbackURL:    strings.TrimSpace(get("TRIPAY_CALLBACK_URL")),
		ReturnBase:     public,
		CallbackVerify: strings.ToLower(strings.TrimSpace(get("TRIPAY_CALLBACK_VERIFY"))),
		ShortExpiry:    minutesEnv(get, "PAYMENT_EXPIRY_SHORT_MINUTES", 45*time.Minute),
		LongExpiry:     minutesEnv(get, "PAYMENT_EXPIRY_MINUTES", 120*time.Minute),
		HoldExtra:      15 * time.Minute,
		CreateTimeout:  15 * time.Second,
		DetailTimeout:  10 * time.Second,
	}
	if c.BaseURL == "" {
		c.BaseURL = tripay.DefaultBaseURL
	}
	if c.CallbackURL == "" && public.String() != "" {
		c.CallbackURL = public.Abs("/api/v1/payments/callback/tripay")
	}
	if c.CallbackVerify != "detail" {
		c.CallbackVerify = "off"
	}
	if raw := strings.TrimSpace(get("PAYMENT_CHANNELS_ALLOWLIST")); raw == ChannelsAllowAllValue {
		c.ChannelsAllowAll = true
	} else {
		c.ChannelsAllowlist = splitList(raw)
		if len(c.ChannelsAllowlist) == 0 {
			c.ChannelsAllowlist = DefaultChannelsAllowlist
		}
	}
	for _, s := range splitList(get("TRIPAY_CALLBACK_IP_ALLOWLIST")) {
		if p, err := netip.ParsePrefix(s); err == nil {
			c.CallbackIPAllowlist = append(c.CallbackIPAllowlist, p)
		} else if a, err := netip.ParseAddr(s); err == nil {
			c.CallbackIPAllowlist = append(c.CallbackIPAllowlist, netip.PrefixFrom(a, a.BitLen()))
		}
	}
	return c
}

// NewTripayProvider membuat adapter Tripay dari Config (nil bila belum dikonfigurasi).
func NewTripayProvider(c Config) Provider {
	if !c.Configured() {
		return nil
	}
	hc := &http.Client{Timeout: c.CreateTimeout}
	return &TripayProvider{C: tripay.New(c.BaseURL, c.MerchantCode, c.APIKey.Reveal(), c.PrivateKey.Reveal(), hc)}
}

// expiryRange adalah rentang expired_time per kanal dalam menit (§16; API kanal
// tidak mengembalikannya).
var expiryRange = map[string][2]int{
	"QRIS": {10, 60}, "QRIS_SHOPEEPAY": {10, 60},
	"DANA": {15, 60}, "SHOPEEPAY": {15, 60},
	"QRISC": {10, 1440}, "QRIS2": {10, 1440},
	"BRIVA": {60, 4320}, "MANDIRIVA": {60, 4320}, "PERMATAVA": {60, 4320},
	"BNIVA": {15, 1440}, "OTHERBANKVA": {15, 1440},
	"BCAVA": {15, 4320}, "CIMBVA": {15, 4320}, "OCBCVA": {15, 4320}, "DANAMONVA": {15, 4320},
	"MUAMALATVA": {60, 180}, "BSIVA": {60, 180},
	"ALFAMART": {60, 1440}, "ALFAMIDI": {60, 1440},
	"INDOMARET": {15, 4320}, "OVO": {15, 4320},
}

// ExpiryFor mengembalikan durasi kedaluwarsa attempt untuk kanal: 45 mnt untuk
// QRIS/QRIS_SHOPEEPAY/DANA/SHOPEEPAY, 120 mnt untuk lainnya, lalu dijepit ke
// rentang resmi kanal.
func (c Config) ExpiryFor(method string) time.Duration {
	d := c.LongExpiry
	switch method {
	case "QRIS", "QRIS_SHOPEEPAY", "DANA", "SHOPEEPAY":
		d = c.ShortExpiry
	}
	if r, ok := expiryRange[method]; ok {
		lo, hi := time.Duration(r[0])*time.Minute, time.Duration(r[1])*time.Minute
		d = max(lo, min(d, hi))
	}
	return d
}
