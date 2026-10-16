package mailer

import (
	"bytes"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
)

// Nama templat email (docs/design/MICROCOPY.md §20).
const (
	TplVerify              = "verify"
	TplReset               = "reset"
	TplAccountExists       = "account_exists"
	TplGoogleLinked        = "google_linked"
	TplTicketReady         = "ticket_ready"
	TplPaymentExpired      = "payment_expired"
	TplCertificateIssued   = "certificate_issued"
	TplCertificateReissued = "certificate_reissued"
	TplErased              = "erased"
	TplMailtest            = "mailtest"
)

// throttledTemplates: templat yang bisa dipicu pihak lain (register, lupa
// sandi) dibatasi 3 per penerima per 24 jam (dihitung bersama).
var throttledTemplates = map[string]bool{
	TplVerify: true, TplReset: true, TplAccountExists: true, TplGoogleLinked: true, TplMailtest: true,
}

// IsThrottled melaporkan apakah templat terkena throttle per penerima.
func IsThrottled(tpl string) bool { return throttledTemplates[tpl] }

type tplSource struct {
	Subject string
	Lines   []string // paragraf; "**x**" = baris kode tebal
}

const greeting = `Halo{{if .Name}} {{.Name}}{{end}},`

var sources = map[string]tplSource{
	TplVerify: {
		Subject: `Kode verifikasi email {{.AppName}}`,
		Lines: []string{greeting,
			`Masukkan kode berikut untuk memverifikasi email Anda:`,
			`**{{.Code}}**`,
			`Kode berlaku 10 menit, sampai {{.Jam}} WIB. Jangan berikan kode ini kepada siapa pun, termasuk panitia.`,
			`Bila Anda tidak membuat akun di {{.AppName}}, abaikan email ini. Akun yang tidak diverifikasi dihapus otomatis setelah 7 hari.`},
	},
	TplReset: {
		Subject: `Kode atur ulang kata sandi {{.AppName}}`,
		Lines: []string{greeting,
			`Kami menerima permintaan untuk mengatur ulang kata sandi akun {{.Email}}. Masukkan kode berikut di halaman atur ulang kata sandi:`,
			`**{{.Code}}**`,
			`Kode berlaku 10 menit, sampai {{.Jam}} WIB. Setelah kata sandi diganti, semua sesi Anda di perangkat lain diakhiri.`,
			`Bila Anda tidak meminta ini, abaikan email ini. Kata sandi Anda tidak berubah.`},
	},
	TplAccountExists: {
		Subject: `Anda sudah punya akun {{.AppName}}`,
		Lines: []string{`Halo,`,
			`Ada yang mencoba membuat akun baru dengan email {{.Email}}. Email ini sudah terdaftar, jadi tidak ada akun baru yang dibuat dan akun Anda tidak berubah.`,
			`Masuk di {{.URLLogin}}. Lupa kata sandi? Atur ulang di {{.URLForgot}}. Bila biasanya Anda masuk dengan Google, pilih "Lanjutkan dengan Google".`,
			`Bila bukan Anda yang mencoba, abaikan email ini.`},
	},
	TplGoogleLinked: {
		Subject: `Akun Google ditautkan ke {{.AppName}}`,
		Lines: []string{greeting,
			`Akun Google {{.GoogleEmail}} sekarang tertaut ke akun {{.AppName}} Anda sejak {{.TanggalJam}} WIB. Mulai sekarang Anda bisa masuk dengan Google.`,
			`Bila bukan Anda yang menautkan, segera atur ulang kata sandi di {{.URLForgot}} dan hubungi {{.PDPContact}}.`},
	},
	TplTicketReady: {
		Subject: `Tiket Anda untuk {{.Event}} sudah siap`,
		Lines: []string{greeting,
			`Pendaftaran Anda sudah terkonfirmasi dan tiket sudah terbit.`,
			`Event: {{.Event}}`,
			`Waktu: {{.Tanggal}}, {{.JamMulai}} WIB`,
			`Tempat: {{.Lokasi}}`,
			`Kode tiket: {{.KodeTiket}}`,
			`{{if .HasQR}}[QR]{{end}}`,
			`Buka tiket dan kode QR Anda di {{.URLTiket}}, lalu tunjukkan di gerbang. Bila QR sulit terbaca, panitia bisa mengetik kode tiket di atas.`},
	},
	TplPaymentExpired: {
		Subject: `Batas waktu pembayaran {{.Event}} sudah lewat`,
		Lines: []string{greeting,
			`Pembayaran untuk {{.Event}} tidak kami terima sampai {{.TanggalJam}} WIB, jadi pendaftaran Anda kedaluwarsa dan kursi dilepas. Kode pembayaran lama tidak berlaku lagi.`,
			`Masih ingin ikut? Daftar lagi selama kuota masih ada: {{.URLEvent}}.`,
			`Bila Anda sudah membayar, jangan bayar ulang. Pembayaran yang masuk terlambat tetap tercatat: tiket diterbitkan bila kursi masih ada, atau dana dikembalikan bila kuota sudah penuh.`},
	},
	TplCertificateIssued: {
		Subject: `Sertifikat {{.Event}} sudah terbit`,
		Lines: []string{greeting,
			`Terima kasih sudah hadir di {{.Event}}. Sertifikat Anda sudah terbit.`,
			`Nomor sertifikat: {{.Serial}}`,
			`Unduh sertifikat di {{.URLSertifikat}}. Siapa pun bisa memeriksa keasliannya di {{.URLVerifikasi}}.`},
	},
	TplCertificateReissued: {
		Subject: `Sertifikat {{.Event}} diterbitkan ulang`,
		Lines: []string{greeting,
			`Sertifikat Anda diterbitkan ulang karena {{.Alasan}}. Nomor sertifikat dan kode verifikasi tetap sama. Unduh versi terbaru di {{.URLSertifikat}}.`},
	},
	TplErased: {
		Subject: `Akun dan data pribadi Anda di {{.AppName}} sudah dihapus`,
		Lines: []string{`Halo,`,
			`Sesuai permintaan Anda pada {{.TanggalJam}} WIB, akun {{.AppName}} untuk alamat ini sudah dihapus:`,
			`1. Nama, email, dan NPM dihapus atau dianonimkan.`,
			`2. Tiket yang belum dipakai dibatalkan, termasuk di sistem absensi mitra.`,
			`3. Berkas sertifikat dihapus dan tautan verifikasinya kini menampilkan "tidak tersedia".`,
			`Catatan keuangan dan jejak audit tetap disimpan tanpa data pribadi. Ini email terakhir dari kami ke alamat ini.`,
			`Bila Anda tidak meminta penghapusan ini, hubungi {{.PDPContact}}.`},
	},
	TplMailtest: {
		Subject: `Email uji {{.AppName}}`,
		Lines: []string{`Halo,`,
			`Ini email uji dari {{.AppName}} untuk memastikan pengiriman email berjalan. Anda tidak perlu melakukan apa pun.`},
	},
}

const footer = `Email ini dikirim otomatis oleh {{.AppName}}, prototipe tugas kuliah dengan pembayaran mode sandbox. Jangan membalas email ini. Pertanyaan tentang data pribadi: {{.PDPContact}}.`

type compiled struct {
	subject *texttemplate.Template
	text    *texttemplate.Template
	html    *htmltemplate.Template
}

var templates = mustCompile()

func mustCompile() map[string]compiled {
	out := map[string]compiled{}
	for name, src := range sources {
		var text, html strings.Builder
		html.WriteString(`<!doctype html><html lang="id"><body style="font-family:Arial,Helvetica,sans-serif;font-size:15px;line-height:1.5;color:#1a1a1a;max-width:560px;margin:0 auto;padding:16px">`)
		for _, l := range src.Lines {
			if l == `{{if .HasQR}}[QR]{{end}}` {
				html.WriteString(`{{if .HasQR}}<p><img src="cid:` + QRContentID + `" alt="Kode QR tiket" width="240" height="240"></p>{{end}}`)
				continue
			}
			if strings.HasPrefix(l, "**") && strings.HasSuffix(l, "**") {
				inner := strings.TrimSuffix(strings.TrimPrefix(l, "**"), "**")
				html.WriteString(`<p style="font-size:24px;font-weight:bold;letter-spacing:4px">` + inner + `</p>`)
				continue
			}
			html.WriteString("<p>" + l + "</p>")
		}
		// Teks biasa: tanpa penanda tebal dan tanpa gambar QR.
		for _, l := range src.Lines {
			if l == `{{if .HasQR}}[QR]{{end}}` {
				continue
			}
			text.WriteString(strings.TrimSuffix(strings.TrimPrefix(l, "**"), "**") + "\n\n")
		}
		text.WriteString("--\n" + footer + "\n")
		html.WriteString(`<hr style="border:none;border-top:1px solid #ddd;margin:24px 0"><p style="font-size:12px;color:#555">` + footer + `</p></body></html>`)
		out[name] = compiled{
			subject: texttemplate.Must(texttemplate.New(name + ".subject").Option("missingkey=zero").Parse(src.Subject)),
			text:    texttemplate.Must(texttemplate.New(name + ".txt").Option("missingkey=zero").Parse(text.String())),
			html:    htmltemplate.Must(htmltemplate.New(name + ".html").Option("missingkey=zero").Parse(html.String())),
		}
	}
	return out
}

// Rendered adalah hasil render templat.
type Rendered struct {
	Subject, Text, HTML string
}

// Render merender templat name dengan data (map). AppName dan PDPContact
// diisi pemanggil (Mailer.Send mengisinya dari Config).
func Render(name string, data map[string]any) (Rendered, error) {
	t, ok := templates[name]
	if !ok {
		return Rendered{}, fmt.Errorf("templat email tidak dikenal: %s", name)
	}
	var subj, text, html bytes.Buffer
	if err := t.subject.Execute(&subj, data); err != nil {
		return Rendered{}, err
	}
	if err := t.text.Execute(&text, data); err != nil {
		return Rendered{}, err
	}
	if err := t.html.Execute(&html, data); err != nil {
		return Rendered{}, err
	}
	return Rendered{Subject: strings.TrimSpace(subj.String()), Text: text.String(), HTML: html.String()}, nil
}

// Templates mengembalikan nama semua templat (untuk tes).
func Templates() []string {
	out := make([]string, 0, len(sources))
	for k := range sources {
		out = append(out, k)
	}
	return out
}
