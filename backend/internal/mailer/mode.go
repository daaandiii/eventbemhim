package mailer

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Penerima SMTP efektif (Mode.Recipients).
const (
	RecipientsAll       = "all"       // MAIL_SMTP_RECIPIENT_ALLOWLIST=*
	RecipientsAllowlist = "allowlist" // daftar alamat/domain
	RecipientsNone      = "none"      // allowlist kosong: tidak ada email terkirim
)

// Mode adalah ringkasan mode email efektif (tanpa alamat dan tanpa rahasia)
// untuk log start worker dan panel kesehatan admin (BL-03).
type Mode struct {
	Delivery        string
	Recipients      string // hanya mode smtp
	AllowlistSize   int
	MaxSends        int // 0 = tanpa batas total
	GlobalPerHour   int // 0 = tanpa kuota global
	OTPReserve      int
	PerRecipient24h int
	PaymentMode     string
	SMTPReady       bool // SMTP_HOST dan MAIL_FROM_ADDRESS terisi
}

// Mode meringkas konfigurasi efektif.
func (c Config) Mode() Mode {
	m := Mode{Delivery: c.Delivery, AllowlistSize: len(c.Allowlist), MaxSends: c.MaxSends, GlobalPerHour: c.GlobalPerHour,
		OTPReserve: c.OTPReserve(), PerRecipient24h: c.PerRecipient24h, PaymentMode: c.PaymentMode,
		SMTPReady: c.SMTPHost != "" && c.FromAddress != ""}
	if c.Delivery == DeliverySMTP {
		switch {
		case c.AllowAll:
			m.Recipients = RecipientsAll
		case len(c.Allowlist) > 0:
			m.Recipients = RecipientsAllowlist
		default:
			m.Recipients = RecipientsNone
		}
	}
	return m
}

// Open melaporkan mode terbuka eksplisit: smtp ke semua penerima.
func (m Mode) Open() bool { return m.Delivery == DeliverySMTP && m.Recipients == RecipientsAll }

// Blocked melaporkan konfigurasi smtp yang membuat tidak ada email terkirim.
func (m Mode) Blocked() bool {
	return m.Delivery == DeliverySMTP && (!m.SMTPReady || m.Recipients == RecipientsNone)
}

func (m Mode) quotaText() string {
	var parts []string
	if m.GlobalPerHour > 0 {
		parts = append(parts, fmt.Sprintf("kuota %d email/jam (%d dicadangkan untuk OTP)", m.GlobalPerHour, m.OTPReserve))
	} else {
		parts = append(parts, "tanpa kuota global per jam")
	}
	otp := fmt.Sprintf("kode verifikasi dan atur ulang sandi maks %d/jam", OTPPerHour)
	if m.PerRecipient24h > 0 {
		otp += fmt.Sprintf(" dan %d/24 jam", m.PerRecipient24h)
	}
	parts = append(parts, otp+" per penerima")
	return strings.Join(parts, ", ")
}

// Summary adalah satu kalimat Indonesia untuk log dan panel kesehatan.
func (m Mode) Summary() string {
	switch m.Delivery {
	case DeliveryLog:
		return "Mode log: email tidak dikirim, hanya dicatat."
	case DeliverySink:
		return "Mode sink (pengembangan): email ditangkap Mailpit; " + m.quotaText() + "."
	}
	if !m.SMTPReady {
		return "SMTP belum lengkap: SMTP_HOST atau MAIL_FROM_ADDRESS kosong, tidak ada email terkirim."
	}
	total := "tanpa batas total"
	if m.MaxSends > 0 {
		total = fmt.Sprintf("maks %d kiriman total", m.MaxSends)
	}
	switch m.Recipients {
	case RecipientsAll:
		return "SMTP terbuka: semua penerima, " + total + "; " + m.quotaText() + "."
	case RecipientsAllowlist:
		return fmt.Sprintf("SMTP terbatas: hanya %d entri allowlist, %s; %s.", m.AllowlistSize, total, m.quotaText())
	}
	return "SMTP tertutup: allowlist kosong, tidak ada email terkirim. Isi MAIL_SMTP_RECIPIENT_ALLOWLIST=* untuk semua penerima."
}

// Health menilai mode email efektif untuk panel kesehatan (BL-03, BL-41).
// Tidak sehat bila mode smtp tidak bisa mengirim ke siapa pun, atau bila
// pembayaran sudah mode produksi (platform.PaymentMode) tetapi email peserta
// masih dibatasi: MAIL_DELIVERY bukan smtp, allowlist terbatas, atau
// MAIL_SMTP_MAX_SENDS masih membatasi kiriman total. Detail tanpa alamat.
func (c Config) Health() (ok bool, detail string) {
	m := c.Mode()
	if m.Blocked() {
		return false, m.Summary()
	}
	if c.PaymentMode != platform.PaymentModeProduction {
		return true, m.Summary()
	}
	const prefix = "Pembayaran sudah mode produksi, tetapi "
	switch {
	case m.Delivery == DeliveryLog:
		return false, prefix + "MAIL_DELIVERY=log: email peserta tidak dikirim. Ubah ke smtp."
	case m.Delivery == DeliverySink:
		return false, prefix + "MAIL_DELIVERY=sink: email hanya ditangkap Mailpit. Ubah ke smtp."
	case m.Recipients == RecipientsAllowlist:
		return false, fmt.Sprintf(prefix+"allowlist SMTP masih terbatas (%d entri): peserta di luar allowlist tidak menerima email. "+
			"Isi MAIL_SMTP_RECIPIENT_ALLOWLIST=*.", m.AllowlistSize)
	case m.MaxSends > 0:
		return false, fmt.Sprintf(prefix+"MAIL_SMTP_MAX_SENDS=%d masih membatasi kiriman total. Setel 0 (tanpa batas).", m.MaxSends)
	}
	return true, m.Summary()
}

// LogMode mencatat mode email efektif sebagai WARN agar selalu terlihat di
// log start (mis. mode terbatas yang lupa dibuka saat go-live).
func LogMode(log *slog.Logger, c Config) {
	if log == nil {
		log = slog.Default()
	}
	m := c.Mode()
	log.Warn("mode email efektif", slog.String("summary", m.Summary()), slog.String("delivery", m.Delivery),
		slog.String("recipients", m.Recipients), slog.Int("allowlist_entries", m.AllowlistSize),
		slog.Int("max_sends", m.MaxSends), slog.Int("global_per_hour", m.GlobalPerHour),
		slog.Int("per_recipient_24h", m.PerRecipient24h), slog.String("payment_mode", m.PaymentMode))
	if ok, detail := c.Health(); !ok {
		log.Error("mode email belum siap: email peserta tidak semuanya terkirim", slog.String("detail", detail))
	}
}
