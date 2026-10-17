package mailer

// Templat siap produksi (BL-34 refund, BL-42 perubahan event, BL-75 pembayaran,
// BL-43 pengingat event, BL-59 pengumuman panitia dan promosi).
//
// Konstanta sengaja berada di berkas terpisah dari templates.go: pemeriksa DoD D3a
// (scripts/verify-dod.sh) membaca konstanta templat dari templates.go dan mewajibkan
// setiap templat di sana pernah tercatat di email_log lewat e2e M0. Pengingat bayar,
// refund, perubahan/pembatalan event, pengingat event, dan pengumuman belum punya
// skenario e2e, jadi perilakunya dibuktikan tes integrasi paket notify. Begitu
// skenario e2e tersedia (catatan di docs/decisions/prod-C.md), konstanta ini boleh
// dipindah ke templates.go.
const (
	TplPaymentPending  = "payment_pending"
	TplPaymentReminder = "payment_reminder"
	TplPaymentReceived = "payment_received"
	TplRefundPending   = "refund_pending"
	TplRefundCompleted = "refund_completed"
	TplEventChanged    = "event_changed"
	TplEventCancelled  = "event_cancelled"
	TplEventReminder   = "event_reminder"
	TplAnnouncement    = "announcement"
	TplPromotion       = "event_promotion"
)

// payCodeLines: kode bayar (VA) atau QRIS, lalu tautan petunjuk resmi Tripay.
var payCodeLines = []string{
	`?KodeBayar|Kode bayar atau nomor virtual account:`,
	`?KodeBayar|**{{.KodeBayar}}**`,
	`?HasQR|[QR]`,
	`?HasQR|Pindai kode QR di atas dengan aplikasi pembayaran yang mendukung QRIS.`,
	`?URLBayar|Petunjuk pembayaran lengkap: {{.URLBayar}}`,
}

func lines(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var prodSources = map[string]tplSource{
	TplPaymentPending: {
		Subject: `Selesaikan pembayaran untuk {{.Event}}`,
		Lines: lines([]string{greeting,
			`Pendaftaran Anda untuk {{.Event}} menunggu pembayaran. Kursi Anda kami tahan sampai {{.Batas}} WIB.`,
			`Total bayar: {{.Total}}`,
			`Metode: {{.Metode}}`},
			payCodeLines,
			[]string{
				`Bayar tepat sesuai total di atas. Status pendaftaran dan petunjuk bayar selalu bisa Anda buka lagi di {{.URLStatus}}.`,
				`Bila tidak jadi ikut, abaikan email ini. Pendaftaran kedaluwarsa otomatis setelah batas waktu dan kursi dilepas.`,
				`Panitia tidak pernah meminta Anda mentransfer ke rekening pribadi. Bayar hanya lewat petunjuk resmi di email ini.`}),
	},
	TplPaymentReminder: {
		Subject: `Pengingat: batas bayar {{.Event}} pukul {{.JamBatas}} WIB`,
		Lines: lines([]string{greeting,
			`Pembayaran untuk {{.Event}} belum kami terima. Batas waktunya {{.Batas}} WIB, sekitar {{.SisaMenit}} menit lagi. Setelah itu pendaftaran kedaluwarsa dan kursi dilepas.`,
			`Total bayar: {{.Total}}`,
			`Metode: {{.Metode}}`},
			payCodeLines,
			[]string{
				`Petunjuk bayar dan status pendaftaran Anda: {{.URLStatus}}`,
				`Sudah membayar? Abaikan email ini. Status pendaftaran diperbarui otomatis setelah pembayaran terkonfirmasi.`}),
	},
	TplPaymentReceived: {
		Subject: `Pembayaran untuk {{.Event}} sudah diterima`,
		Lines: []string{greeting,
			`Pembayaran Anda untuk {{.Event}} sudah kami terima dan pendaftaran Anda terkonfirmasi.`,
			`Total dibayar: {{.Total}}`,
			`Metode: {{.Metode}}`,
			`Nomor referensi: {{.Referensi}}`,
			`Waktu pembayaran: {{.WaktuBayar}} WIB`,
			`?Uji|Ini transaksi uji (sandbox), bukan pembayaran nyata.`,
			`Tiket dan kode QR kami kirim dalam email terpisah setelah tiket siap dipindai di gerbang. Rincian pendaftaran dan tiket Anda ada di {{.URLStatus}}.`,
			`Simpan email ini sebagai catatan pembayaran Anda.`},
	},
	// refund_pending hanya untuk pengecualian (pembayaran ganda, terlambat saat kuota
	// penuh, event dibatalkan penyelenggara): tidak menjanjikan dana kembali dan tidak
	// meminta data rekening lewat aplikasi (kebijakan refund 17-10).
	TplRefundPending: {
		Subject: `Pembayaran Anda untuk {{.Event}} dicatat untuk ditinjau panitia`,
		Lines: []string{greeting,
			`Pembayaran Anda sebesar {{.Nominal}} untuk {{.Event}} (nomor referensi {{.Referensi}}) dicatat sebagai pengecualian pengembalian dana karena {{.Pengecualian}}.`,
			`Panitia akan meninjau pengecualian ini lalu menghubungi Anda tentang keputusan dan proses pengembalian dana. Anda tidak perlu mengirim data rekening lewat aplikasi atau membalas email ini.`,
			`?Kontak|Kontak panitia: {{.Kontak}}`,
			`!Kontak|Panitia akan menghubungi Anda melalui alamat email akun ini.`,
			`Demi keamanan, panitia tidak akan pernah meminta PIN, kode OTP, atau kata sandi Anda.`,
			`Status pendaftaran Anda: {{.URLStatus}}`},
	},
	// refund_completed memuat keputusan panitia: dikembalikan (metode, tanggal,
	// catatan) atau tidak dikembalikan (alasan).
	TplRefundCompleted: {
		Subject: `{{if .Dikembalikan}}Dana Anda untuk {{.Event}} sudah dikembalikan{{else}}Keputusan panitia atas pembayaran {{.Event}}{{end}}`,
		Lines: []string{greeting,
			`?Dikembalikan|Panitia sudah mengembalikan dana Anda sebesar {{.Nominal}} untuk {{.Event}} (nomor referensi {{.Referensi}}) pada {{.TanggalKeputusan}} WIB.`,
			`?Dikembalikan|Metode pengembalian: {{.Metode}}`,
			`?CatatanPanitia|Catatan panitia: {{.CatatanPanitia}}`,
			`?Dikembalikan|Bila dana belum Anda terima, hubungi panitia dengan menyebutkan nomor referensi di atas.`,
			`!Dikembalikan|Panitia sudah meninjau pembayaran Anda sebesar {{.Nominal}} untuk {{.Event}} (nomor referensi {{.Referensi}}) dan pada {{.TanggalKeputusan}} WIB memutuskan dana tidak dikembalikan.`,
			`?Alasan|Alasan: {{.Alasan}}`,
			`!Dikembalikan|Bila ada pertanyaan tentang keputusan ini, hubungi panitia dengan menyebutkan nomor referensi di atas.`,
			`?Kontak|Kontak panitia: {{.Kontak}}`,
			`Status pendaftaran Anda: {{.URLStatus}}`},
	},
	TplEventChanged: {
		Subject: `Perubahan {{.Perubahan}}: {{.Event}}`,
		Lines: []string{greeting,
			`Panitia mengubah {{.Perubahan}} {{.Event}}. Berikut detail terbaru:`,
			`Waktu: {{.Waktu}}`,
			`Tempat: {{.Lokasi}}`,
			`?Tiket|Tiket dan kode QR Anda tetap berlaku. Anda tidak perlu mendaftar ulang.`,
			`?Menunggu|Pendaftaran Anda masih menunggu pembayaran. Bila tetap ingin ikut dengan detail terbaru ini, selesaikan pembayaran sebelum batas waktunya.`,
			`Detail event dan pendaftaran Anda: {{.URLStatus}}`},
	},
	TplEventCancelled: {
		Subject: `{{.Event}} dibatalkan`,
		Lines: []string{greeting,
			`Penyelenggara membatalkan {{.Event}} yang semula dijadwalkan {{.Waktu}}. Mohon maaf atas ketidaknyamanan ini.`,
			`?Tiket|Tiket Anda untuk event ini tidak berlaku lagi.`,
			`?Dibayar|Pembayaran Anda sebesar {{.Nominal}} dicatat otomatis sebagai pengecualian pengembalian dana karena event dibatalkan penyelenggara. Panitia akan meninjau lalu menghubungi Anda; rinciannya kami kirim dalam email terpisah.`,
			`?Menunggu|Jangan melakukan pembayaran untuk pendaftaran ini. Bila Anda telanjur membayar, pembayaran itu dicatat otomatis sebagai pengecualian dan panitia akan menghubungi Anda.`,
			`?Kontak|Kontak panitia: {{.Kontak}}`,
			`Status pendaftaran Anda: {{.URLStatus}}`},
	},
	// event_reminder: pengingat H-1 dan H-0 untuk pemegang tiket (BL-43). Kapan =
	// "besok pukul 09.00 WIB", "hari ini pukul 09.00 WIB", atau tanggal lengkap.
	TplEventReminder: {
		Subject: `Pengingat: {{.Event}} {{.Kapan}}`,
		Lines: []string{greeting,
			`{{.Event}} dimulai {{.Kapan}}. Berikut detail dan tiket Anda.`,
			`Waktu: {{.Waktu}}`,
			`Tempat: {{.Lokasi}}`,
			`Kode tiket: {{.KodeTiket}}`,
			`[QR]`,
			`Siapkan kode QR ini sebelum tiba agar antrean di gerbang lancar. Tiket juga bisa dibuka di {{.URLTiket}}. Bila QR sulit terbaca, panitia bisa mengetik kode tiket di atas.`,
			`?Kontak|Kontak panitia: {{.Kontak}}`,
			`?GrupLink|Grup peserta: {{.GrupLink}}`},
	},
	// announcement: pengumuman panitia ke peserta satu event (BL-59). Subjek dan Isi
	// ditulis panitia sebagai teks polos (di-escape di HTML).
	TplAnnouncement: {
		Subject: `Pengumuman {{.Event}}: {{.Subjek}}`,
		Lines: []string{greeting,
			`Pengumuman dari panitia {{.Event}}:`,
			`[ISI]`,
			`Waktu event: {{.Waktu}}`,
			`Detail pendaftaran dan tiket Anda: {{.URLStatus}}`,
			`Anda menerima email ini karena terdaftar sebagai peserta {{.Event}}. Demi keamanan, jangan berikan kata sandi, kode OTP, atau PIN kepada siapa pun, termasuk panitia.`},
	},
	// event_promotion: informasi event untuk pemberi consent promotion (promosi lintas
	// event, BL-59). Memuat header List-Unsubscribe dan tautan berhenti berlangganan
	// (halaman web bila URLBerhenti terisi, selain itu halaman Profil).
	TplPromotion: {
		Subject: `Info event dari {{.Org}}: {{.Subjek}}`,
		Lines: []string{greeting,
			`[ISI]`,
			`Event: {{.Event}}`,
			`Waktu: {{.Waktu}}`,
			`?Lokasi|Tempat: {{.Lokasi}}`,
			`Detail dan pendaftaran: {{.URLEvent}}`,
			`Anda menerima email ini karena menyetujui menerima informasi event dari {{.Org}}.`,
			`?URLBerhenti|Berhenti menerima email informasi event: {{.URLBerhenti}}`,
			`?URLBerhenti|Persetujuan ini juga bisa ditarik kapan saja di halaman Profil: {{.URLProfil}}`,
			// Tanpa URLBerhenti (halaman web berhenti berlangganan belum rilis): arahkan ke Profil.
			`!URLBerhenti|Untuk berhenti menerima email informasi event, buka halaman Profil lalu pilih "Tarik persetujuan" pada email informasi event: {{.URLProfil}}`},
	},
}
