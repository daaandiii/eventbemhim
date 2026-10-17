package payment

import (
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Nilai TRIPAY_CALLBACK_VERIFY yang diterima.
const (
	CallbackVerifyOff    = "off"
	CallbackVerifyDetail = "detail"
)

// Batas attempt dan tahan kursi (BL-64).
const (
	DefaultMaxAttempts = 3                // attempt per registrasi (CREATE_FAILED tidak dihitung)
	DefaultMaxHold     = 3 * time.Hour    // total tahan kursi sejak registrasi dibuat
	minMaxHold         = 30 * time.Minute // batas bawah PAYMENT_MAX_HOLD_MINUTES
	maxMaxHold         = 72 * time.Hour   // batas atas PAYMENT_MAX_HOLD_MINUTES
	maxMaxAttempts     = 20               // batas atas PAYMENT_MAX_ATTEMPTS
)

// UnknownChannelExpiry dipakai kanal yang tidak ada di tabel expiryRange: 60 mnt
// adalah satu-satunya nilai di dalam rentang semua kanal yang diketahui (BL-66).
const UnknownChannelExpiry = 60 * time.Minute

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
	// CallbackVerify: "off" atau "detail" (status dikonfirmasi lewat transaction/detail).
	// Kosong = "detail" bila PUBLIC_BASE_URL https publik, selain itu "off". Nilai lain
	// ditolak Validate (tidak lagi diam-diam menjadi "off").
	CallbackVerify      string
	CallbackIPAllowlist []netip.Prefix // kosong = log-only; terisi = callback dari alamat lain ditolak 403
	ChannelsAllowlist   []string
	// ChannelsAllowAll: PAYMENT_CHANNELS_ALLOWLIST="*". Semua kanal yang aktif di Tripay
	// ditampilkan, kecuali yang mewajibkan nomor HP (sampai web menampilkan isian HP).
	ChannelsAllowAll bool
	ShortExpiry      time.Duration // QRIS/QRIS_SHOPEEPAY/DANA/SHOPEEPAY (default 45 mnt)
	LongExpiry       time.Duration // kanal lain yang dikenal (default 120 mnt)
	HoldExtra        time.Duration // hold kursi = max(expires_at) + 15 mnt
	CreateTimeout    time.Duration // HTTP create (15 dtk)
	DetailTimeout    time.Duration // transaction/detail di sweeper (10 dtk)
	// MaxAttempts: attempt per registrasi (PAYMENT_MAX_ATTEMPTS, default 3). Attempt
	// CREATE_FAILED tidak dihitung. 0 = tanpa batas (hanya untuk Config buatan tes).
	MaxAttempts int
	// MaxHold: total tahan kursi sejak registrasi dibuat (PAYMENT_MAX_HOLD_MINUTES,
	// default 180 mnt). Attempt baru kedaluwarsa paling lambat created_at + MaxHold -
	// HoldExtra. 0 = tanpa batas (hanya untuk Config buatan tes).
	MaxHold time.Duration

	invalidVerify bool     // TRIPAY_CALLBACK_VERIFY berisi nilai selain off|detail
	notes         []string // nilai env yang diganti default (dilaporkan Warnings)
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

// intEnv membaca bilangan bulat dalam rentang [lo, hi]. Kosong = def; nilai di luar
// rentang atau bukan angka = def dan dicatat di notes (dilaporkan Warnings).
func intEnv(get platform.Getenv, key string, def, lo, hi int, notes *[]string) int {
	raw := strings.TrimSpace(get(key))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < lo || v > hi {
		*notes = append(*notes, key+" tidak valid (harus "+strconv.Itoa(lo)+" sampai "+strconv.Itoa(hi)+"); memakai bawaan "+strconv.Itoa(def))
		return def
	}
	return v
}

// ConfigFromEnv membaca konfigurasi pembayaran. Nilai TRIPAY_CALLBACK_VERIFY yang
// tidak dikenal tidak lagi diam-diam menjadi "off": Validate menolaknya.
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
	c.MaxAttempts = intEnv(get, "PAYMENT_MAX_ATTEMPTS", DefaultMaxAttempts, 1, maxMaxAttempts, &c.notes)
	c.MaxHold = time.Duration(intEnv(get, "PAYMENT_MAX_HOLD_MINUTES", int(DefaultMaxHold/time.Minute),
		int(minMaxHold/time.Minute), int(maxMaxHold/time.Minute), &c.notes)) * time.Minute
	if c.BaseURL == "" {
		c.BaseURL = tripay.DefaultBaseURL
	}
	if c.CallbackURL == "" && public.String() != "" {
		c.CallbackURL = public.Abs("/api/v1/payments/callback/tripay")
	}
	switch c.CallbackVerify {
	case CallbackVerifyOff, CallbackVerifyDetail:
	case "":
		// Bawaan aman: domain publik berarti cek ulang status ke API Tripay.
		c.CallbackVerify = CallbackVerifyOff
		if PublicHTTPS(public) {
			c.CallbackVerify = CallbackVerifyDetail
		}
	default:
		// Salah ketik (mis. "on", "details") ditolak Validate; sementara itu
		// diperlakukan sebagai detail (gagal tertutup), bukan off.
		c.invalidVerify = true
		c.CallbackVerify = CallbackVerifyDetail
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
			c.CallbackIPAllowlist = append(c.CallbackIPAllowlist, p.Masked())
		} else if a, err := netip.ParseAddr(s); err == nil {
			a = a.Unmap()
			c.CallbackIPAllowlist = append(c.CallbackIPAllowlist, netip.PrefixFrom(a, a.BitLen()))
		} else {
			c.notes = append(c.notes, "TRIPAY_CALLBACK_IP_ALLOWLIST memuat entri yang bukan IP/CIDR; entri itu diabaikan")
		}
	}
	return c
}

// Mode adalah mode pembayaran (sandbox | production) dari TRIPAY_BASE_URL.
func (c Config) Mode() string { return platform.PaymentMode(c.BaseURL) }

// PublicHTTPS melaporkan apakah PUBLIC_BASE_URL berskema https dengan host selain
// loopback (localhost, *.localhost, 127.0.0.0/8, ::1): penanda server publik.
func PublicHTTPS(b platform.BaseURL) bool {
	if !b.Secure() {
		return false
	}
	u, err := url.Parse(b.String())
	if err != nil {
		return false
	}
	h := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return false
	}
	if a, err := netip.ParseAddr(h); err == nil && a.Unmap().IsLoopback() {
		return false
	}
	return true
}

// Validate menolak konfigurasi Tripay yang tidak aman (BL-04): nilai
// TRIPAY_CALLBACK_VERIFY selain off|detail, dan verify bukan detail pada server
// publik (PUBLIC_BASE_URL https non-localhost) dengan kredensial Tripay terisi.
// Dipanggil saat api start; galat berarti api menolak start. Pesan hanya memuat
// nama variabel, tidak pernah nilainya.
func (c Config) Validate() error {
	var errs []error
	if c.invalidVerify {
		errs = append(errs, errors.New("TRIPAY_CALLBACK_VERIFY harus off atau detail"))
	} else if c.Configured() && PublicHTTPS(c.ReturnBase) && c.CallbackVerify != CallbackVerifyDetail {
		errs = append(errs, errors.New("TRIPAY_CALLBACK_VERIFY wajib detail bila PUBLIC_BASE_URL https publik"))
	}
	return errors.Join(errs...)
}

// Warnings mengembalikan peringatan konfigurasi untuk log WARN saat start: mode
// sandbox di domain publik, mode produksi di alamat lokal, dan nilai env yang
// diganti bawaan.
func (c Config) Warnings() []string {
	out := append([]string(nil), c.notes...)
	if c.Configured() {
		switch public := PublicHTTPS(c.ReturnBase); {
		case public && c.Mode() == platform.PaymentModeSandbox:
			out = append(out, "TRIPAY_BASE_URL mode sandbox dipakai di PUBLIC_BASE_URL publik: pembayaran peserta tidak menarik uang sungguhan")
		case !public && c.Mode() == platform.PaymentModeProduction:
			out = append(out, "TRIPAY_BASE_URL mode produksi dipakai dengan PUBLIC_BASE_URL lokal atau http: pastikan disengaja dan callback Tripay bisa mencapai alamat itu")
		}
	}
	return out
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
// QRIS/QRIS_SHOPEEPAY/DANA/SHOPEEPAY, 120 mnt untuk kanal lain yang dikenal, lalu
// dijepit ke rentang resmi kanal. Kanal yang tidak ada di tabel memakai
// UnknownChannelExpiry (60 mnt) agar tidak ditolak Tripay.
func (c Config) ExpiryFor(method string) time.Duration {
	r, ok := expiryRange[method]
	if !ok {
		return UnknownChannelExpiry
	}
	d := c.LongExpiry
	switch method {
	case "QRIS", "QRIS_SHOPEEPAY", "DANA", "SHOPEEPAY":
		d = c.ShortExpiry
	}
	lo, hi := time.Duration(r[0])*time.Minute, time.Duration(r[1])*time.Minute
	return max(lo, min(d, hi))
}

// minExpiryFor adalah expired_time terpendek yang diterima Tripay untuk kanal.
func minExpiryFor(method string) time.Duration {
	if r, ok := expiryRange[method]; ok {
		return time.Duration(r[0]) * time.Minute
	}
	return UnknownChannelExpiry
}
