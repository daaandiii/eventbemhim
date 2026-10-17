package mailer

import (
	"bytes"
	"fmt"
	htmltemplate "html/template"
	"regexp"
	"sort"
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

// Kelas throttle per penerima (BL-28): templat yang bisa dipicu pihak lain
// (register, lupa sandi, kirim ulang) punya ember sendiri-sendiri, sehingga
// spam "akun sudah ada" tidak mengunci email atur ulang sandi. Email
// transaksional ber-dedupe (tiket, pembayaran, sertifikat, hapus data) tidak
// di-throttle per penerima.
const (
	ClassVerify        = "verify"
	ClassReset         = "reset"
	ClassAccountExists = "account_exists"
	ClassGoogleLinked  = "google_linked"
	ClassMailtest      = "mailtest"
	// ClassPromotion: email informasi event lain (promosi lintas event, BL-59),
	// hanya untuk pemberi consent promotion; dibatasi per penerima agar promosi
	// dari banyak penyelenggara tidak membanjiri kotak masuk.
	ClassPromotion = "event_promotion"
)

var templateClass = map[string]string{
	TplVerify: ClassVerify, TplReset: ClassReset, TplAccountExists: ClassAccountExists,
	TplGoogleLinked: ClassGoogleLinked, TplMailtest: ClassMailtest, TplPromotion: ClassPromotion,
}

// PromotionPer24h adalah batas email promosi per penerima per 24 jam.
const PromotionPer24h = 2

// OTPPerHour selaras auth.CodeSendLimit (3 kode per jam per alamat per
// purpose): mailer tidak menahan kode yang sudah diizinkan auth.
const OTPPerHour = 3

// ClassOf mengembalikan kelas throttle templat ("" = tidak di-throttle).
func ClassOf(tpl string) string { return templateClass[tpl] }

// Classes mengembalikan semua kelas throttle (urut, untuk metrik dan tes).
func Classes() []string {
	return []string{ClassVerify, ClassReset, ClassAccountExists, ClassGoogleLinked, ClassMailtest, ClassPromotion}
}

// ClassTemplates mengembalikan templat anggota satu kelas.
func ClassTemplates(class string) []string {
	var out []string
	for tpl, c := range templateClass {
		if c == class {
			out = append(out, tpl)
		}
	}
	sort.Strings(out)
	return out
}

// IsThrottled melaporkan apakah templat terkena throttle per penerima.
func IsThrottled(tpl string) bool { return ClassOf(tpl) != "" }

// RecipientLimit adalah batas kirim per penerima satu kelas (0 = tanpa batas).
type RecipientLimit struct{ PerHour, Per24h int }

// RecipientLimit: verify dan reset masing-masing OTPPerHour per jam dan
// MAIL_PER_RECIPIENT_24H per 24 jam; account_exists dan google_linked 1 per
// 24 jam (ditambah dedupe per hari di notify); mailtest 3 per 24 jam; promosi
// PromotionPer24h per 24 jam.
func (c Config) RecipientLimit(class string) RecipientLimit {
	switch class {
	case ClassVerify, ClassReset:
		return RecipientLimit{PerHour: OTPPerHour, Per24h: c.PerRecipient24h}
	case ClassAccountExists, ClassGoogleLinked:
		return RecipientLimit{Per24h: 1}
	case ClassMailtest:
		return RecipientLimit{Per24h: 3}
	case ClassPromotion:
		return RecipientLimit{Per24h: PromotionPer24h}
	}
	return RecipientLimit{}
}

// IsPriority: OTP (verify, reset) boleh memakai seluruh kuota global;
// email lain berhenti sebelum cadangan OTP.
func IsPriority(tpl string) bool { return tpl == TplVerify || tpl == TplReset }

// OTPReserve adalah porsi kuota global per jam yang dicadangkan untuk OTP (20%).
func (c Config) OTPReserve() int {
	if c.GlobalPerHour <= 0 {
		return 0
	}
	return c.GlobalPerHour / 5
}

// QuotaFor mengembalikan kuota global per jam untuk templat (0 = tanpa kuota).
// Promosi berhenti di separuh kuota (minimal 1) agar blast promosi tidak
// menghabiskan slot email tiket, pembayaran, dan pengingat.
func (c Config) QuotaFor(tpl string) int {
	if c.GlobalPerHour <= 0 {
		return 0
	}
	if IsPriority(tpl) {
		return c.GlobalPerHour
	}
	if tpl == TplPromotion {
		return max(c.GlobalPerHour/2, 1)
	}
	return c.GlobalPerHour - c.OTPReserve()
}

// tplSource adalah sumber satu templat. Setiap baris Lines menjadi satu paragraf:
//
//	"**x**"           baris kode tebal (teks biasa tanpa penanda)
//	"[QR]"            gambar QR inline bila HasQR: cid:QRContentID (tiket), atau
//	                  cid:QRPaymentContentID bila QRBayar (QRIS); bentuk lama
//	                  "{{if .HasQR}}[QR]{{end}}" tetap dikenali
//	"[ISI]"           teks polos panitia (.Isi): paragraf dipisah baris kosong,
//	                  baris tunggal menjadi <br> di HTML (di-escape html/template)
//	"?Field|isi"      baris hanya tampil bila .Field terisi
//	"!Field|isi"      baris hanya tampil bila .Field kosong
type tplSource struct {
	Subject string
	Lines   []string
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
		Subject: `{{if .Ulang}}Kirim ulang: {{end}}Tiket Anda untuk {{.Event}} sudah siap`,
		Lines: []string{greeting,
			`?Ulang|Ini kiriman ulang email tiket atas permintaan panitia. Tiket dan kode QR Anda tetap sama.`,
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
			`Bila Anda sudah membayar, jangan bayar ulang. Pembayaran yang masuk terlambat tetap tercatat: tiket diterbitkan bila kursi masih ada. Bila kuota sudah penuh, pembayaran itu dicatat sebagai pengecualian untuk ditinjau panitia, yang akan menghubungi Anda.`},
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

// Kaki email mengikuti platform.PaymentMode (field ModeProduksi, BL-05).
// Sandbox: tetap menyebut prototipe tugas kuliah. Produksi: tanpa kata
// prototipe/sandbox, memuat penyelenggara (org event atau PDP_CONTROLLER_NAME)
// dan kontak panitia (KontakPanitia, default PDP_CONTACT_EMAIL).
//
// BalasKePanitia (Mailer.Send, Email.ReplyTo terisi): "Jangan membalas email
// ini" diganti kalimat bahwa balasan diteruskan ke panitia (Reply-To, BL-74).
const (
	footerBalas    = `{{if .BalasKePanitia}}Balasan email ini diteruskan ke panitia.{{else}}Jangan membalas email ini.{{end}}`
	footerSandbox  = `Email ini dikirim otomatis oleh {{.AppName}}, prototipe tugas kuliah dengan pembayaran mode sandbox. ` + footerBalas + ` Pertanyaan tentang data pribadi: {{.PDPContact}}.`
	footerProduksi = `Email ini dikirim otomatis oleh {{.AppName}}{{if .Penyelenggara}} atas nama {{.Penyelenggara}}{{end}}. ` + footerBalas +
		`{{if .KontakSama}} Pertanyaan tentang acara, pembayaran, atau data pribadi: {{.PDPContact}}.` +
		`{{else}}{{if .KontakPanitia}} Pertanyaan tentang acara atau pembayaran: hubungi panitia di {{.KontakPanitia}}.{{end}}` +
		`{{if .PDPContact}} Pertanyaan tentang data pribadi: {{.PDPContact}}.{{end}}{{end}}`
	footer = `{{if .ModeProduksi}}` + footerProduksi + `{{else}}` + footerSandbox + `{{end}}`
)

type compiled struct {
	subject *texttemplate.Template
	text    *texttemplate.Template
	html    *htmltemplate.Template
}

var templates = mustCompile()

// condLine: "?Field|isi" (tampil bila Field terisi) atau "!Field|isi" (bila kosong).
var condLine = regexp.MustCompile(`^([?!])([A-Za-z][A-Za-z0-9]*)\|(.*)$`)

// compileLine menerjemahkan satu baris sumber ke potongan HTML dan teks biasa
// (lihat tplSource). Teks biasa tanpa penanda tebal dan tanpa gambar QR.
func compileLine(l string) (html, text string) {
	open, close := "", ""
	if m := condLine.FindStringSubmatch(l); m != nil {
		open, close, l = "{{if ."+m[2]+"}}", "{{end}}", m[3]
		if m[1] == "!" {
			open = "{{if not ." + m[2] + "}}"
		}
	}
	switch {
	case l == "[ISI]":
		html = `{{range .IsiParagraf}}<p>{{range $i, $l := .}}{{if $i}}<br>{{end}}{{$l}}{{end}}</p>{{end}}`
		return open + html + close, open + "{{with .Isi}}{{.}}\n\n{{end}}" + close
	case l == "[QR]" || l == `{{if .HasQR}}[QR]{{end}}`:
		// Content-ID literal di templat (bukan keluaran aksi) agar skema cid: tidak disaring html/template.
		html = `{{if .HasQR}}<p><img src="{{if .QRBayar}}cid:` + QRPaymentContentID + `{{else}}cid:` + QRContentID +
			`{{end}}" alt="{{if .QRBayar}}Kode QR pembayaran QRIS{{else}}Kode QR tiket{{end}}" width="240" height="240"></p>{{end}}`
		return open + html + close, ""
	case len(l) > 4 && strings.HasPrefix(l, "**") && strings.HasSuffix(l, "**"):
		inner := l[2 : len(l)-2]
		html = `<p style="font-size:24px;font-weight:bold;letter-spacing:4px">` + inner + `</p>`
		text = inner
	default:
		html, text = "<p>"+l+"</p>", l
	}
	return open + html + close, open + text + "\n\n" + close
}

func mustCompile() map[string]compiled {
	out := map[string]compiled{}
	all := make(map[string]tplSource, len(sources)+len(prodSources))
	for _, m := range []map[string]tplSource{sources, prodSources} {
		for name, src := range m {
			if _, dup := all[name]; dup {
				panic("mailer: templat ganda " + name)
			}
			all[name] = src
		}
	}
	for name, src := range all {
		var text, html strings.Builder
		html.WriteString(`<!doctype html><html lang="id"><body style="font-family:Arial,Helvetica,sans-serif;font-size:15px;line-height:1.5;color:#1a1a1a;max-width:560px;margin:0 auto;padding:16px">`)
		for _, l := range src.Lines {
			h, tx := compileLine(l)
			html.WriteString(h)
			text.WriteString(tx)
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

// Render merender templat name dengan data (map). AppName, PDPContact,
// ModeProduksi, Penyelenggara, dan KontakPanitia diisi pemanggil
// (Mailer.Send mengisinya dari Config; notify menimpa Penyelenggara dengan
// nama organisasi event).
func Render(name string, data map[string]any) (Rendered, error) {
	t, ok := templates[name]
	if !ok {
		return Rendered{}, fmt.Errorf("templat email tidak dikenal: %s", name)
	}
	data = footerData(data)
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

// footerData menyalin data lalu menurunkan field kaki email: Penyelenggara
// dikosongkan bila sama dengan AppName (klausa "atas nama" dilewati),
// KontakPanitia default PDPContact, KontakSama bila keduanya sama. Teks polos
// panitia (Isi) dirapikan dan dipecah menjadi IsiParagraf untuk baris [ISI].
func footerData(data map[string]any) map[string]any {
	out := make(map[string]any, len(data)+4)
	for k, v := range data {
		out[k] = v
	}
	str := func(k string) string {
		s, _ := out[k].(string)
		return strings.TrimSpace(s)
	}
	if isi, ok := out["Isi"].(string); ok {
		out["Isi"], out["IsiParagraf"] = PlainParagraphs(isi)
	}
	if p := str("Penyelenggara"); p == "" || strings.EqualFold(p, str("AppName")) {
		out["Penyelenggara"] = ""
	}
	kontak := str("KontakPanitia")
	if kontak == "" {
		kontak = str("PDPContact")
	}
	out["KontakPanitia"] = kontak
	out["KontakSama"] = kontak != "" && strings.EqualFold(kontak, str("PDPContact"))
	return out
}

// PlainParagraphs merapikan teks polos panitia: CRLF menjadi LF, spasi di ujung
// baris dibuang, baris kosong beruntun menjadi satu. Mengembalikan teks rapi
// (bagian teks biasa email) dan paragrafnya (dipisah baris kosong), masing-
// masing berisi baris-baris (bagian HTML).
func PlainParagraphs(s string) (string, [][]string) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	var paras [][]string
	var cur []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			if len(cur) > 0 {
				paras = append(paras, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		paras = append(paras, cur)
	}
	parts := make([]string, len(paras))
	for i, p := range paras {
		parts[i] = strings.Join(p, "\n")
	}
	return strings.Join(parts, "\n\n"), paras
}

// Templates mengembalikan nama semua templat (untuk tes), termasuk templat
// siap produksi di templates_prod.go.
func Templates() []string {
	out := make([]string, 0, len(templates))
	for k := range templates {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
