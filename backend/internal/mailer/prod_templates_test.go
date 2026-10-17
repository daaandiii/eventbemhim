package mailer

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// prodData mengisi semua field templat siap produksi (BL-34, BL-42, BL-75).
func prodData(extra map[string]any) map[string]any {
	d := map[string]any{
		"AppName": "Eventbemhim", "PDPContact": "privasi@kampus.ac.id", "Name": "Budi", "Event": "Seminar <AI>",
		"Batas": "Sabtu, 24 Oktober 2026, 10.15", "JamBatas": "10.15", "Total": "Rp26.500", "Metode": "BRI Virtual Account",
		"KodeBayar": "8808123456789012", "URLBayar": "https://tripay.co.id/checkout/T123", "URLStatus": "https://x/app/pendaftaran/1",
		"HasQR": false, "QRBayar": true, "SisaMenit": 30, "Referensi": "EBH-0123", "WaktuBayar": "Sabtu, 24 Oktober 2026, 09.15",
		"Uji": false, "Nominal": "Rp25.000", "Pengecualian": "event dibatalkan oleh penyelenggara", "Kontak": "Rina (WhatsApp +6281234567890)",
		"Dikembalikan": true, "TanggalKeputusan": "Senin, 26 Oktober 2026, 13.00", "CatatanPanitia": "Transfer ke rekening asal",
		"Alasan": "", "Perubahan": "jadwal dan lokasi", "Waktu": "Sabtu, 24 Oktober 2026, 09.00 sampai 12.00 WIB", "Lokasi": "Aula B",
		"Tiket": true, "Menunggu": false, "Dibayar": false,
	}
	for k, v := range extra {
		d[k] = v
	}
	return d
}

func render(t *testing.T, tpl string, data map[string]any) Rendered {
	t.Helper()
	r, err := Render(tpl, data)
	if err != nil {
		t.Fatalf("%s: %v", tpl, err)
	}
	for _, part := range []string{r.Subject, r.Text, r.HTML} {
		if strings.Contains(part, "<no value>") || strings.ContainsAny(part, "—·") {
			t.Fatalf("%s: field hilang atau em-dash:\n%s", tpl, part)
		}
	}
	if strings.Contains(r.HTML, "<AI>") {
		t.Fatalf("%s: HTML tidak di-escape", tpl)
	}
	if strings.Contains(r.Text, "**") || strings.Contains(r.Text, "{{") {
		t.Fatalf("%s: penanda bocor ke teks: %s", tpl, r.Text)
	}
	return r
}

func TestProdTemplatesRenderBothModes(t *testing.T) {
	prod := []string{TplPaymentPending, TplPaymentReminder, TplPaymentReceived, TplRefundPending, TplRefundCompleted,
		TplEventChanged, TplEventCancelled}
	all := Templates()
	for _, tpl := range prod {
		if !slices.Contains(all, tpl) {
			t.Fatalf("%s tidak terdaftar di Templates()", tpl)
		}
		for _, mode := range []bool{false, true} {
			r := render(t, tpl, prodData(map[string]any{"ModeProduksi": mode, "Penyelenggara": "BEM Uji"}))
			if !strings.Contains(r.Text, "Halo Budi,") || !strings.Contains(r.Text, "Jangan membalas email ini") {
				t.Fatalf("%s: sapaan/kaki hilang: %s", tpl, r.Text)
			}
		}
	}
}

func TestPaymentTemplates(t *testing.T) {
	r := render(t, TplPaymentPending, prodData(nil))
	for _, want := range []string{"Rp26.500", "BRI Virtual Account", "8808123456789012", "Sabtu, 24 Oktober 2026, 10.15 WIB",
		"https://tripay.co.id/checkout/T123", "https://x/app/pendaftaran/1", "rekening pribadi"} {
		if !strings.Contains(r.Text, want) {
			t.Fatalf("payment_pending tanpa %q:\n%s", want, r.Text)
		}
	}
	if strings.Contains(r.HTML, "cid:") {
		t.Fatal("tanpa QRIS tidak boleh ada gambar QR")
	}
	// QRIS: tanpa kode VA, dengan gambar QR pembayaran (Content-ID khusus).
	q := render(t, TplPaymentPending, prodData(map[string]any{"KodeBayar": "", "HasQR": true, "URLBayar": ""}))
	if strings.Contains(q.Text, "Kode bayar") || strings.Contains(q.Text, "Petunjuk pembayaran lengkap") ||
		!strings.Contains(q.HTML, "cid:"+QRPaymentContentID) || !strings.Contains(q.HTML, "Kode QR pembayaran QRIS") ||
		strings.Contains(q.HTML, "cid:"+QRContentID) || !strings.Contains(q.Text, "QRIS") {
		t.Fatalf("payment_pending QRIS:\n%s\n%s", q.Text, q.HTML)
	}
	rem := render(t, TplPaymentReminder, prodData(nil))
	if !strings.Contains(rem.Subject, "pukul 10.15 WIB") || !strings.Contains(rem.Text, "sekitar 30 menit lagi") ||
		!strings.Contains(rem.Text, "Sudah membayar? Abaikan email ini") {
		t.Fatalf("payment_reminder:\n%s\n%s", rem.Subject, rem.Text)
	}
	rec := render(t, TplPaymentReceived, prodData(nil))
	if !strings.Contains(rec.Text, "Nomor referensi: EBH-0123") || !strings.Contains(rec.Text, "Waktu pembayaran: Sabtu, 24 Oktober 2026, 09.15 WIB") ||
		strings.Contains(rec.Text, "transaksi uji") || !strings.Contains(rec.Text, "email terpisah") {
		t.Fatalf("payment_received:\n%s", rec.Text)
	}
	if uji := render(t, TplPaymentReceived, prodData(map[string]any{"Uji": true})); !strings.Contains(uji.Text, "transaksi uji (sandbox)") {
		t.Fatalf("payment_received sandbox: %s", uji.Text)
	}
}

func TestRefundTemplatesFollowPolicy(t *testing.T) {
	r := render(t, TplRefundPending, prodData(nil))
	for _, want := range []string{"Rp25.000", "EBH-0123", "karena event dibatalkan oleh penyelenggara", "Kontak panitia: Rina",
		"tidak perlu mengirim data rekening", "tidak akan pernah meminta PIN"} {
		if !strings.Contains(r.Text, want) {
			t.Fatalf("refund_pending tanpa %q:\n%s", want, r.Text)
		}
	}
	// Tanpa janji dana pasti kembali (keputusan ada di panitia).
	for _, bad := range []string{"akan dikembalikan", "pasti", "dalam 3 hari", "isi formulir"} {
		if strings.Contains(strings.ToLower(r.Text), bad) {
			t.Fatalf("refund_pending menjanjikan/meminta %q:\n%s", bad, r.Text)
		}
	}
	noContact := render(t, TplRefundPending, prodData(map[string]any{"Kontak": ""}))
	if strings.Contains(noContact.Text, "Kontak panitia:") || !strings.Contains(noContact.Text, "melalui alamat email akun ini") {
		t.Fatalf("refund_pending tanpa kontak:\n%s", noContact.Text)
	}
	done := render(t, TplRefundCompleted, prodData(map[string]any{"Metode": "transfer manual oleh panitia"}))
	if !strings.Contains(done.Subject, "sudah dikembalikan") || !strings.Contains(done.Text, "Metode pengembalian: transfer manual oleh panitia") ||
		!strings.Contains(done.Text, "Catatan panitia: Transfer ke rekening asal") || strings.Contains(done.Text, "tidak dikembalikan") ||
		strings.Contains(done.Text, "Alasan:") {
		t.Fatalf("refund_completed dikembalikan:\n%s\n%s", done.Subject, done.Text)
	}
	declined := render(t, TplRefundCompleted, prodData(map[string]any{"Dikembalikan": false, "CatatanPanitia": "",
		"Alasan": "Pembayaran ganda sudah dipakai untuk tiket kedua atas permintaan peserta.", "Metode": ""}))
	if !strings.Contains(declined.Subject, "Keputusan panitia") || !strings.Contains(declined.Text, "memutuskan dana tidak dikembalikan") ||
		!strings.Contains(declined.Text, "Alasan: Pembayaran ganda") || strings.Contains(declined.Text, "Metode pengembalian") ||
		strings.Contains(declined.Text, "sudah mengembalikan") {
		t.Fatalf("refund_completed tidak dikembalikan:\n%s\n%s", declined.Subject, declined.Text)
	}
}

func TestEventTemplates(t *testing.T) {
	c := render(t, TplEventChanged, prodData(nil))
	if !strings.Contains(c.Subject, "Perubahan jadwal dan lokasi") || !strings.Contains(c.Text, "Tempat: Aula B") ||
		!strings.Contains(c.Text, "tetap berlaku") || strings.Contains(c.Text, "menunggu pembayaran") {
		t.Fatalf("event_changed tiket:\n%s", c.Text)
	}
	p := render(t, TplEventChanged, prodData(map[string]any{"Tiket": false, "Menunggu": true, "Perubahan": "lokasi"}))
	if strings.Contains(p.Text, "tetap berlaku") || !strings.Contains(p.Text, "masih menunggu pembayaran") {
		t.Fatalf("event_changed pending:\n%s", p.Text)
	}
	paid := render(t, TplEventCancelled, prodData(map[string]any{"Dibayar": true}))
	if !strings.Contains(paid.Subject, "dibatalkan") || !strings.Contains(paid.Text, "Rp25.000 dicatat otomatis sebagai pengecualian") ||
		!strings.Contains(paid.Text, "tidak berlaku lagi") || strings.Contains(paid.Text, "Jangan melakukan pembayaran") ||
		strings.Contains(paid.Text, "akan dikembalikan") {
		t.Fatalf("event_cancelled lunas:\n%s", paid.Text)
	}
	pend := render(t, TplEventCancelled, prodData(map[string]any{"Tiket": false, "Menunggu": true}))
	if !strings.Contains(pend.Text, "Jangan melakukan pembayaran") || strings.Contains(pend.Text, "tidak berlaku lagi") ||
		strings.Contains(pend.Text, "dicatat otomatis sebagai pengecualian pengembalian") {
		t.Fatalf("event_cancelled pending:\n%s", pend.Text)
	}
}

func TestTicketResendMarker(t *testing.T) {
	base := map[string]any{"AppName": "E", "PDPContact": "p@k.id", "Name": "Budi", "Event": "Seminar", "Tanggal": "x", "JamMulai": "09.00",
		"Lokasi": "Aula", "KodeTiket": "ABCD2345", "URLTiket": "http://x", "HasQR": true}
	r := render(t, TplTicketReady, base)
	if strings.Contains(r.Subject, "Kirim ulang") || strings.Contains(r.Text, "kiriman ulang") || !strings.Contains(r.HTML, "cid:"+QRContentID) ||
		!strings.Contains(r.HTML, `alt="Kode QR tiket"`) {
		t.Fatalf("ticket_ready biasa:\n%s\n%s", r.Subject, r.HTML)
	}
	base["Ulang"] = true
	u := render(t, TplTicketReady, base)
	if !strings.HasPrefix(u.Subject, "Kirim ulang: Tiket Anda") || !strings.Contains(u.Text, "kiriman ulang email tiket atas permintaan panitia") {
		t.Fatalf("ticket_ready kirim ulang:\n%s\n%s", u.Subject, u.Text)
	}
}

func TestCompileLine(t *testing.T) {
	h, tx := compileLine("?Kode|**{{.Kode}}**")
	if h != `{{if .Kode}}<p style="font-size:24px;font-weight:bold;letter-spacing:4px">{{.Kode}}</p>{{end}}` || tx != "{{if .Kode}}{{.Kode}}\n\n{{end}}" {
		t.Fatalf("bersyarat tebal: %q %q", h, tx)
	}
	if h, tx = compileLine("!Kontak|Tanpa kontak."); h != "{{if not .Kontak}}<p>Tanpa kontak.</p>{{end}}" || tx != "{{if not .Kontak}}Tanpa kontak.\n\n{{end}}" {
		t.Fatalf("negasi: %q %q", h, tx)
	}
	if _, tx = compileLine("{{if .HasQR}}[QR]{{end}}"); tx != "" {
		t.Fatalf("QR tidak boleh ke teks: %q", tx)
	}
	// Baris biasa yang kebetulan berisi tanda tanya tidak dianggap bersyarat.
	if h, _ = compileLine("Sudah membayar? Abaikan."); h != "<p>Sudah membayar? Abaikan.</p>" {
		t.Fatalf("baris biasa: %q", h)
	}
}

// D3a (scripts/verify-dod.sh) membaca konstanta templat dari templates.go saja dan mewajibkan
// semuanya tercatat lewat e2e M0. Templat siap produksi berada di templates_prod.go sampai
// skenario e2e-nya tersedia, agar make dod tidak gagal karena templat tanpa e2e.
func TestD3aTemplateScope(t *testing.T) {
	b, err := os.ReadFile("templates.go")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`Tpl[A-Za-z]+ += "([a-z_]+)"`)
	var got []string
	for _, m := range re.FindAllStringSubmatch(string(b), -1) {
		got = append(got, m[1])
	}
	slices.Sort(got)
	want := []string{"account_exists", "certificate_issued", "certificate_reissued", "erased", "google_linked", "mailtest",
		"payment_expired", "reset", "ticket_ready", "verify"}
	if !slices.Equal(got, want) {
		t.Fatalf("konstanta templat D3a = %v, mau %v (templat baru tanpa e2e: taruh di templates_prod.go)", got, want)
	}
}

func TestDescribeStatus(t *testing.T) {
	cases := []struct {
		status, reason string
		prod           bool
		level, label   string
	}{
		{StatusSent, "", false, LevelInfo, "Terkirim"},
		{StatusQueued, "", false, LevelInfo, "Sedang diproses"},
		{StatusFailed, "", false, LevelWarning, "Gagal dikirim"},
		{StatusDeferred, ReasonGlobalQuota, false, LevelInfo, "Menunggu kuota per jam"},
		{StatusDeferred, ReasonMaxSends, false, LevelWarning, "Menunggu batas total kiriman"},
		{StatusSuppressed, ReasonNotAllowlisted, false, LevelWarning, "Di luar allowlist SMTP"},
		{StatusSuppressed, ReasonDeliveryLog, false, LevelInfo, "Mode log"},
		{StatusSuppressed, ReasonDeliveryLog, true, LevelWarning, "Mode log"},
		{StatusSuppressed, ReasonReservedDomain, true, LevelInfo, "Domain contoh atau uji"},
		{StatusSuppressed, ReasonThrottled, true, LevelInfo, "Batas per penerima"},
		{StatusSuppressed, ReasonNotConfigured, false, LevelWarning, "SMTP belum lengkap"},
		{StatusSuppressed, ReasonStale, false, LevelInfo, "Tidak relevan lagi"},
		{StatusSuppressed, "lain", false, LevelInfo, "Tidak dikirim"},
	}
	for _, c := range cases {
		got := DescribeStatus(c.status, c.reason, c.prod)
		if got.Level != c.level || got.Label != c.label || strings.ContainsAny(got.Label+got.Hint, "—·") {
			t.Errorf("%s/%s prod=%v = %+v", c.status, c.reason, c.prod, got)
		}
	}
	for _, tpl := range Templates() {
		if TemplateLabel(tpl) == tpl {
			t.Errorf("templat %s tanpa label", tpl)
		}
	}
}

func TestConfigHealth(t *testing.T) {
	cfg := func(env map[string]string) Config {
		c, err := ConfigFromEnv(envMap(env))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	smtp := map[string]string{"MAIL_DELIVERY": "smtp", "SMTP_HOST": "mail.kampus.ac.id", "MAIL_FROM_ADDRESS": "noreply@kampus.ac.id"}
	with := func(base map[string]string, kv ...string) map[string]string {
		out := map[string]string{}
		for k, v := range base {
			out[k] = v
		}
		for i := 0; i+1 < len(kv); i += 2 {
			out[kv[i]] = kv[i+1]
		}
		return out
	}
	prodURL := "https://tripay.co.id/api"
	cases := []struct {
		name string
		env  map[string]string
		ok   bool
		want string
	}{
		{"sandbox log", nil, true, "Mode log"},
		{"sandbox terbatas", with(smtp, "MAIL_SMTP_RECIPIENT_ALLOWLIST", "admin@kampus.ac.id", "MAIL_SMTP_MAX_SENDS", "2"), true, "SMTP terbatas"},
		{"produksi log", map[string]string{"TRIPAY_BASE_URL": prodURL}, false, "MAIL_DELIVERY=log"},
		{"produksi sink", map[string]string{"TRIPAY_BASE_URL": prodURL, "MAIL_DELIVERY": "sink"}, false, "MAIL_DELIVERY=sink"},
		{"produksi allowlist", with(smtp, "TRIPAY_BASE_URL", prodURL, "MAIL_SMTP_RECIPIENT_ALLOWLIST", "admin@kampus.ac.id"), false, "allowlist SMTP masih terbatas (1 entri)"},
		{"produksi max_sends", with(smtp, "TRIPAY_BASE_URL", prodURL, "MAIL_SMTP_RECIPIENT_ALLOWLIST", "*", "MAIL_SMTP_MAX_SENDS", "2"), false, "MAIL_SMTP_MAX_SENDS=2"},
		{"produksi terbuka", with(smtp, "TRIPAY_BASE_URL", prodURL, "MAIL_SMTP_RECIPIENT_ALLOWLIST", "*"), true, "SMTP terbuka"},
		{"tertutup", with(smtp), false, "allowlist kosong"},
	}
	for _, c := range cases {
		ok, detail := cfg(c.env).Health()
		if ok != c.ok || !strings.Contains(detail, c.want) || strings.Contains(detail, "admin@") {
			t.Errorf("%s: ok=%v detail=%q", c.name, ok, detail)
		}
	}
}
