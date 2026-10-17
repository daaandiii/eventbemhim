package mailer

// Tingkat rincian status email untuk panel Integrasi dan view 360 (BL-41).
const (
	LevelInfo    = "info"    // normal atau bukan masalah sistem
	LevelWarning = "warning" // email peserta tidak sampai karena konfigurasi atau gangguan
)

// StatusInfo menjelaskan satu kombinasi status/suppress_reason email_log dalam
// bahasa panitia: label singkat, saran tindakan, dan tingkat peringatan.
type StatusInfo struct {
	Label string `json:"label"`
	Hint  string `json:"hint,omitempty"`
	Level string `json:"level"`
}

// DescribeStatus menerjemahkan status email_log (sent, queued, sending,
// deferred, suppressed, failed) beserta suppress_reason. production = mode pembayaran
// produksi (platform.PaymentMode): mode log hanya dianggap masalah di produksi,
// karena di demo dan sandbox memang disengaja.
func DescribeStatus(status, reason string, production bool) StatusInfo {
	switch status {
	case StatusSent:
		return StatusInfo{Label: "Terkirim", Level: LevelInfo}
	case StatusQueued:
		return StatusInfo{Label: "Sedang diproses",
			Hint: "Email sedang dikirim worker. Periksa lagi beberapa menit lagi.", Level: LevelInfo}
	case StatusSending:
		return StatusInfo{Label: "Sedang dikirim",
			Hint: "Email sedang diserahkan ke server SMTP. Periksa lagi beberapa menit lagi.", Level: LevelInfo}
	case StatusFailed:
		switch reason {
		case ReasonSMTPPermanent:
			return StatusInfo{Label: "Ditolak server SMTP",
				Hint:  "Server SMTP menolak pengiriman (kode 5xx), mis. kuota penyedia habis atau alamat pengirim ditolak. Email tidak dicoba ulang otomatis: bereskan penyebabnya lalu kirim ulang pesan dari DLQ di panel Antrean.",
				Level: LevelWarning}
		case ReasonDeferExpired:
			return StatusInfo{Label: "Penundaan melewati batas",
				Hint:  "Email tertunda kuota lebih dari sehari lalu dihentikan. Periksa DLQ di panel Antrean dan kirim ulang setelah kuota atau MAIL_SMTP_MAX_SENDS dibereskan.",
				Level: LevelWarning}
		case ReasonInterrupted:
			return StatusInfo{Label: "Terputus saat dikirim",
				Hint:  "Worker berhenti saat mengirim email ini, jadi tidak pasti apakah email sampai. Kirim ulang bila peserta belum menerimanya.",
				Level: LevelWarning}
		}
		return StatusInfo{Label: "Gagal dikirim",
			Hint:  "Server SMTP tidak bisa dihubungi atau menolak sementara. Worker mencoba lagi otomatis sampai beberapa jam; bila tetap gagal, periksa kesehatan SMTP dan log worker.",
			Level: LevelWarning}
	case StatusDeferred:
		if reason == ReasonMaxSends {
			return StatusInfo{Label: "Menunggu batas total kiriman",
				Hint:  "MAIL_SMTP_MAX_SENDS sudah tercapai. Setel 0 (tanpa batas) agar email ini terkirim otomatis.",
				Level: LevelWarning}
		}
		return StatusInfo{Label: "Menunggu kuota per jam",
			Hint: "Kuota MAIL_GLOBAL_PER_HOUR sedang penuh. Email terkirim otomatis begitu kuota tersedia.", Level: LevelInfo}
	}
	switch reason {
	case ReasonReservedDomain:
		return StatusInfo{Label: "Domain contoh atau uji",
			Hint: "Alamat memakai domain contoh atau uji (mis. example.com), jadi email tidak dikirim.", Level: LevelInfo}
	case ReasonInvalidAddress:
		return StatusInfo{Label: "Alamat tidak valid",
			Hint: "Alamat email peserta tidak valid. Minta peserta memperbarui email akunnya.", Level: LevelWarning}
	case ReasonDeliveryLog:
		if production {
			return StatusInfo{Label: "Mode log",
				Hint:  "MAIL_DELIVERY=log di mode produksi: email hanya dicatat, tidak dikirim. Ubah ke smtp lalu kirim ulang email yang perlu.",
				Level: LevelWarning}
		}
		return StatusInfo{Label: "Mode log", Hint: "MAIL_DELIVERY=log: email hanya dicatat, tidak dikirim (disengaja di demo).", Level: LevelInfo}
	case ReasonNotAllowlisted:
		return StatusInfo{Label: "Di luar allowlist SMTP",
			Hint:  "Penerima tidak ada di MAIL_SMTP_RECIPIENT_ALLOWLIST. Isi * untuk semua penerima, lalu kirim ulang email tiket dari view 360.",
			Level: LevelWarning}
	case ReasonThrottled:
		return StatusInfo{Label: "Batas per penerima",
			Hint: "Batas kirim per penerima untuk jenis email ini tercapai (perlindungan dari spam).", Level: LevelInfo}
	case ReasonNotConfigured:
		return StatusInfo{Label: "SMTP belum lengkap",
			Hint: "SMTP_HOST atau MAIL_FROM_ADDRESS kosong, jadi email tidak dikirim.", Level: LevelWarning}
	case ReasonStale:
		return StatusInfo{Label: "Tidak relevan lagi",
			Hint: "Email sempat tertunda lalu tidak dikirim karena datanya sudah tidak berlaku (mis. tiket dibatalkan atau kode kedaluwarsa).", Level: LevelInfo}
	case ReasonRejected:
		return StatusInfo{Label: "Alamat ditolak server penerima",
			Hint:  "Server email penerima menolak alamat ini (mis. alamat tidak ada atau kotak surat nonaktif), jadi email tidak dicoba ulang. Minta peserta memeriksa atau memperbarui email akunnya.",
			Level: LevelWarning}
	case ReasonGlobalQuota, ReasonMaxSends:
		// Baris lama sebelum status deferred (migrasi 00100).
		return StatusInfo{Label: "Tertahan kuota", Hint: "Email lama yang tertahan kuota sebelum penundaan otomatis berlaku.", Level: LevelWarning}
	}
	return StatusInfo{Label: "Tidak dikirim", Level: LevelInfo}
}

// templateLabels adalah nama jenis email untuk panitia.
var templateLabels = map[string]string{
	TplVerify:              "Kode verifikasi email",
	TplReset:               "Kode atur ulang kata sandi",
	TplAccountExists:       "Pemberitahuan akun sudah ada",
	TplGoogleLinked:        "Akun Google ditautkan",
	TplTicketReady:         "Email tiket",
	TplPaymentExpired:      "Pembayaran kedaluwarsa",
	TplCertificateIssued:   "Sertifikat terbit",
	TplCertificateReissued: "Sertifikat diterbitkan ulang",
	TplErased:              "Konfirmasi hapus data",
	TplMailtest:            "Email uji",
	TplPaymentPending:      "Instruksi pembayaran",
	TplPaymentReminder:     "Pengingat pembayaran",
	TplPaymentReceived:     "Pembayaran diterima",
	TplRefundPending:       "Pengecualian pengembalian dana dicatat",
	TplRefundCompleted:     "Keputusan pengembalian dana",
	TplEventChanged:        "Perubahan jadwal atau lokasi",
	TplEventCancelled:      "Event dibatalkan",
	TplEventReminder:       "Pengingat event",
	TplAnnouncement:        "Pengumuman panitia",
	TplPromotion:           "Informasi event (promosi)",
}

// TemplateLabel mengembalikan nama jenis email untuk tampilan (nama templat bila tidak dikenal).
func TemplateLabel(tpl string) string {
	if l, ok := templateLabels[tpl]; ok {
		return l
	}
	return tpl
}
