package mailer

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/auth"
)

func envMap(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestRenderAllTemplates(t *testing.T) {
	data := map[string]any{
		"AppName": "Eventbemhim", "PDPContact": "privasi@contoh.id", "Name": "Budi",
		"Code": "123456", "Jam": "10.15", "Email": "budi@gmail.com", "URLLogin": "http://x/login",
		"URLForgot": "http://x/lupa-password", "GoogleEmail": "budi@gmail.com", "TanggalJam": "Sabtu, 17 Oktober 2026 10.15",
		"Event": "Seminar <AI>", "Tanggal": "Sabtu, 17 Oktober 2026", "JamMulai": "09.00", "Lokasi": "Aula",
		"KodeTiket": "ABCD2345", "URLTiket": "http://x/app/pendaftaran/1", "HasQR": true, "URLEvent": "http://x/events/1",
		"Serial": "BEM-2026-0001", "URLSertifikat": "http://x/app", "URLVerifikasi": "http://x/verify/ABC", "Alasan": "perbaikan nama",
	}
	for _, name := range Templates() {
		r, err := Render(name, data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, part := range []string{r.Subject, r.Text, r.HTML} {
			if part == "" {
				t.Fatalf("%s: bagian kosong", name)
			}
			if strings.ContainsAny(part, "—·") {
				t.Fatalf("%s: mengandung em-dash atau titik tengah", name)
			}
		}
		if !strings.Contains(r.Text, "Jangan membalas email ini") || !strings.Contains(r.HTML, "privasi@contoh.id") {
			t.Fatalf("%s: kaki email hilang", name)
		}
		if strings.Contains(r.Text, "**") {
			t.Fatalf("%s: penanda tebal bocor ke teks", name)
		}
	}
	r, _ := Render(TplVerify, data)
	if !strings.Contains(r.Text, "123456") || !strings.Contains(r.HTML, "123456") || !strings.HasPrefix(r.Text, "Halo Budi,") {
		t.Fatalf("verify: %q", r.Text)
	}
	r, _ = Render(TplTicketReady, data)
	if !strings.Contains(r.HTML, "cid:"+QRContentID) || strings.Contains(r.HTML, "<AI>") {
		t.Fatalf("ticket_ready html tidak aman/QR hilang: %s", r.HTML)
	}
	r, _ = Render(TplErased, map[string]any{"AppName": "E", "TanggalJam": "x"})
	if !strings.HasPrefix(r.Text, "Halo,") {
		t.Fatalf("erased tanpa nama: %q", r.Text)
	}
	if _, err := Render("tidak-ada", nil); err == nil {
		t.Fatal("templat asing harus galat")
	}
}

func TestConfigFromEnv(t *testing.T) {
	c, err := ConfigFromEnv(envMap(map[string]string{
		"MAIL_DELIVERY": "SMTP", "MAIL_SMTP_RECIPIENT_ALLOWLIST": "Admin@Kampus.ac.id, @dandi.biz.id,contoh.id",
		"MAIL_SMTP_MAX_SENDS": "2", "PUBLIC_BASE_URL": "http://localhost:3017",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Delivery != DeliverySMTP || c.MaxSends != 2 || c.SMTPMode != "auto" || len(c.Allowlist) != 3 {
		t.Fatalf("cfg = %+v", c)
	}
	for addr, want := range map[string]bool{
		"admin@kampus.ac.id": true, "lain@kampus.ac.id": false, "x@dandi.biz.id": true, "y@contoh.id": true, "z@gmail.com": false,
	} {
		if got := c.Allowed(addr); got != want {
			t.Errorf("Allowed(%s) = %v", addr, got)
		}
	}
	if got := c.Abs("/login"); got != "http://localhost:3017/login" {
		t.Errorf("Abs = %s", got)
	}
	if _, err := ConfigFromEnv(envMap(map[string]string{"MAIL_DELIVERY": "kirim"})); err == nil || !strings.Contains(err.Error(), "MAIL_DELIVERY") {
		t.Fatalf("err = %v", err)
	}
	if _, err := ConfigFromEnv(envMap(map[string]string{"SMTP_MODE": "tls", "MAIL_SMTP_MAX_SENDS": "-1"})); err == nil {
		t.Fatal("SMTP_MODE/MAX_SENDS tidak valid harus galat")
	}
	d, _ := ConfigFromEnv(envMap(nil))
	if d.Delivery != DeliveryLog || d.MaxSends != 0 || d.PerRecipient24h != DefaultPerRecipient24h || d.GlobalPerHour != DefaultGlobalPerHour ||
		d.AllowAll || d.PaymentMode != "sandbox" {
		t.Fatalf("default = %+v", d)
	}
	// Kuota dari env; 0 berarti tanpa batas, nilai negatif/teks galat (pemanggil gagal-tertutup).
	q, err := ConfigFromEnv(envMap(map[string]string{"MAIL_GLOBAL_PER_HOUR": "500", "MAIL_PER_RECIPIENT_24H": "0",
		"TRIPAY_BASE_URL": "https://tripay.co.id/api", "PDP_CONTROLLER_NAME": "BEM Uji"}))
	if err != nil || q.GlobalPerHour != 500 || q.PerRecipient24h != 0 || q.PaymentMode != "production" || q.Operator != "BEM Uji" {
		t.Fatalf("kuota env = %+v err %v", q, err)
	}
	for _, bad := range []map[string]string{{"MAIL_GLOBAL_PER_HOUR": "-5"}, {"MAIL_PER_RECIPIENT_24H": "banyak"}} {
		for k := range bad {
			if _, err := ConfigFromEnv(envMap(bad)); err == nil || !strings.Contains(err.Error(), k) {
				t.Errorf("%v: err = %v", bad, err)
			}
		}
	}
}

func TestAllowlistOpenMode(t *testing.T) {
	// "*" = mode terbuka eksplisit; kosong tetap gagal-tertutup.
	open, err := ConfigFromEnv(envMap(map[string]string{"MAIL_DELIVERY": "smtp", "MAIL_SMTP_RECIPIENT_ALLOWLIST": " * "}))
	if err != nil || !open.AllowAll || len(open.Allowlist) != 0 {
		t.Fatalf("open = %+v err %v", open, err)
	}
	for _, addr := range []string{"siapa@gmail.com", "x@outlook.com", "mhs@student.kampus.ac.id"} {
		if !open.Allowed(addr) {
			t.Errorf("mode terbuka menolak %s", addr)
		}
	}
	closed, _ := ConfigFromEnv(envMap(map[string]string{"MAIL_DELIVERY": "smtp"}))
	if closed.AllowAll || closed.Allowed("siapa@gmail.com") {
		t.Fatal("allowlist kosong harus menolak semua penerima")
	}
	mixed, _ := ConfigFromEnv(envMap(map[string]string{"MAIL_SMTP_RECIPIENT_ALLOWLIST": "admin@kampus.ac.id,*"}))
	if !mixed.AllowAll || !mixed.Allowed("lain@gmail.com") {
		t.Fatal("* di antara entri lain tetap berarti semua penerima")
	}
}

func TestRecipientLimitsAndQuota(t *testing.T) {
	// OTP selaras auth.CodeSendLimit: mailer tidak menahan kode yang diizinkan auth.
	if OTPPerHour != auth.CodeSendLimit {
		t.Fatalf("OTPPerHour %d != auth.CodeSendLimit %d", OTPPerHour, auth.CodeSendLimit)
	}
	c := Config{PerRecipient24h: 10, GlobalPerHour: 200}
	want := map[string]RecipientLimit{
		TplVerify: {3, 10}, TplReset: {3, 10}, TplAccountExists: {0, 1}, TplGoogleLinked: {0, 1}, TplMailtest: {0, 3},
		TplTicketReady: {}, TplCertificateIssued: {}, TplPaymentExpired: {}, TplErased: {},
	}
	for tpl, w := range want {
		if got := c.RecipientLimit(ClassOf(tpl)); got != w {
			t.Errorf("%s: limit %+v mau %+v", tpl, got, w)
		}
	}
	// Setiap kelas ember sendiri: tidak ada templat yang berbagi kelas.
	for _, cl := range Classes() {
		if tpls := ClassTemplates(cl); len(tpls) != 1 || ClassOf(tpls[0]) != cl {
			t.Errorf("kelas %s = %v", cl, tpls)
		}
	}
	if c.OTPReserve() != 40 || c.QuotaFor(TplVerify) != 200 || c.QuotaFor(TplReset) != 200 || c.QuotaFor(TplCertificateIssued) != 160 ||
		c.QuotaFor(TplAccountExists) != 160 {
		t.Fatalf("kuota: reserve %d verify %d cert %d", c.OTPReserve(), c.QuotaFor(TplVerify), c.QuotaFor(TplCertificateIssued))
	}
	if (Config{}).QuotaFor(TplCertificateIssued) != 0 || (Config{GlobalPerHour: 3}).QuotaFor(TplTicketReady) != 3 {
		t.Fatal("kuota 0 = tanpa kuota; kuota kecil tanpa cadangan")
	}
	if quotaWait(0, false) != time.Minute || quotaWait(50*time.Minute, false) != 50*time.Minute || quotaWait(2*time.Hour, false) != time.Hour ||
		quotaWait(40*time.Minute, true) != time.Minute || quotaWait(10*time.Second, true) != 10*time.Second {
		t.Fatal("quotaWait")
	}
}

func TestModeSummary(t *testing.T) {
	smtp := func(extra map[string]string) Mode {
		env := map[string]string{"MAIL_DELIVERY": "smtp", "SMTP_HOST": "mail.kampus.ac.id", "MAIL_FROM_ADDRESS": "noreply@kampus.ac.id"}
		for k, v := range extra {
			env[k] = v
		}
		c, err := ConfigFromEnv(envMap(env))
		if err != nil {
			t.Fatal(err)
		}
		return c.Mode()
	}
	open := smtp(map[string]string{"MAIL_SMTP_RECIPIENT_ALLOWLIST": "*"})
	if !open.Open() || open.Blocked() || !strings.Contains(open.Summary(), "SMTP terbuka: semua penerima, tanpa batas total") ||
		!strings.Contains(open.Summary(), "kuota 200 email/jam (40 dicadangkan untuk OTP)") {
		t.Fatalf("open = %s", open.Summary())
	}
	limited := smtp(map[string]string{"MAIL_SMTP_RECIPIENT_ALLOWLIST": "admin@kampus.ac.id", "MAIL_SMTP_MAX_SENDS": "2"})
	if limited.Open() || limited.Blocked() || !strings.Contains(limited.Summary(), "hanya 1 entri allowlist, maks 2 kiriman total") ||
		strings.Contains(limited.Summary(), "admin@") {
		t.Fatalf("limited = %s", limited.Summary())
	}
	closed := smtp(nil)
	if !closed.Blocked() || !strings.Contains(closed.Summary(), "allowlist kosong") {
		t.Fatalf("closed = %s", closed.Summary())
	}
	noHost, _ := ConfigFromEnv(envMap(map[string]string{"MAIL_DELIVERY": "smtp", "MAIL_SMTP_RECIPIENT_ALLOWLIST": "*"}))
	if !noHost.Mode().Blocked() || !strings.Contains(noHost.Mode().Summary(), "SMTP_HOST") {
		t.Fatalf("tanpa host = %s", noHost.Mode().Summary())
	}
	logMode, _ := ConfigFromEnv(envMap(nil))
	if logMode.Mode().Blocked() || !strings.HasPrefix(logMode.Mode().Summary(), "Mode log") {
		t.Fatalf("log = %s", logMode.Mode().Summary())
	}
	for _, m := range []Mode{open, limited, closed, logMode.Mode()} {
		if strings.ContainsAny(m.Summary(), "—·") {
			t.Errorf("em-dash/titik tengah: %s", m.Summary())
		}
	}
}

func TestFooterFollowsPaymentMode(t *testing.T) {
	base := map[string]any{"AppName": "Eventbemhim", "PDPContact": "privasi@kampus.ac.id", "Name": "Budi", "Event": "Seminar",
		"Code": "123456", "Jam": "10.15", "HasQR": false}
	render := func(extra map[string]any) Rendered {
		data := map[string]any{}
		for k, v := range base {
			data[k] = v
		}
		for k, v := range extra {
			data[k] = v
		}
		r, err := Render(TplTicketReady, data)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	sandbox := render(nil)
	for _, part := range []string{sandbox.Text, sandbox.HTML} {
		if !strings.Contains(part, "prototipe tugas kuliah dengan pembayaran mode sandbox") {
			t.Fatalf("sandbox tanpa keterangan prototipe: %s", part)
		}
	}
	prod := render(map[string]any{"ModeProduksi": true, "Penyelenggara": "BEM Uji", "KontakPanitia": "panitia@bem.ac.id"})
	for _, part := range []string{prod.Text, prod.HTML} {
		low := strings.ToLower(part)
		if strings.Contains(low, "prototipe") || strings.Contains(low, "sandbox") {
			t.Fatalf("produksi masih menyebut prototipe/sandbox: %s", part)
		}
		for _, want := range []string{"atas nama BEM Uji", "hubungi panitia di panitia@bem.ac.id", "Pertanyaan tentang data pribadi: privasi@kampus.ac.id",
			"Jangan membalas email ini"} {
			if !strings.Contains(part, want) {
				t.Fatalf("produksi tanpa %q: %s", want, part)
			}
		}
	}
	// Kontak panitia default = PDP_CONTACT_EMAIL: satu kalimat, tanpa pengulangan alamat.
	merged := render(map[string]any{"ModeProduksi": true, "Penyelenggara": "BEM Uji"})
	if !strings.Contains(merged.Text, "Pertanyaan tentang acara, pembayaran, atau data pribadi: privasi@kampus.ac.id.") ||
		strings.Count(merged.Text, "privasi@kampus.ac.id") != 1 {
		t.Fatalf("kontak gabungan: %s", merged.Text)
	}
	// Penyelenggara sama dengan nama aplikasi: klausa "atas nama" dilewati.
	if self := render(map[string]any{"ModeProduksi": true, "Penyelenggara": "Eventbemhim"}); strings.Contains(self.Text, "atas nama") {
		t.Fatalf("atas nama diri sendiri: %s", self.Text)
	}
	// Semua templat dirender di kedua mode tanpa galat dan tanpa em-dash.
	for _, mode := range []bool{false, true} {
		for _, name := range Templates() {
			data := map[string]any{"ModeProduksi": mode}
			for k, v := range base {
				data[k] = v
			}
			r, err := Render(name, data)
			if err != nil || strings.ContainsAny(r.Text+r.HTML, "—·") {
				t.Fatalf("%s (produksi=%v): err %v", name, mode, err)
			}
		}
	}
	// Mailer mengisi mode dari Config.PaymentMode.
	if !(Config{PaymentMode: "production"}).baseData()["ModeProduksi"].(bool) || (Config{PaymentMode: "sandbox"}).baseData()["ModeProduksi"].(bool) {
		t.Fatal("baseData ModeProduksi")
	}
}

func TestPaymentExpiredNoRefundPromise(t *testing.T) {
	r, err := Render(TplPaymentExpired, map[string]any{"AppName": "E", "Event": "Seminar", "TanggalJam": "x", "URLEvent": "http://x"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.Text, "dana dikembalikan") || !strings.Contains(r.Text, "ditinjau panitia") {
		t.Fatalf("teks refund: %s", r.Text)
	}
}

func TestRunMailtestArgsValidation(t *testing.T) {
	ctx := t.Context()
	cases := []struct {
		args []string
		env  map[string]string
		want string
	}{
		{[]string{"-x"}, nil, "pemakaian"},
		{[]string{"-to", "bukan-email"}, nil, "alamat -to tidak valid"},
		{[]string{"lebih"}, nil, "argumen tidak dikenal"},
		{nil, map[string]string{}, "ADMIN_EMAILS"},
		{[]string{"-to", "uji@gmail.com"}, map[string]string{}, "DATABASE_URL"},
		{nil, map[string]string{"ADMIN_EMAILS": "admin@kampus.ac.id"}, "DATABASE_URL"},
	}
	for _, c := range cases {
		err := RunMailtestArgs(ctx, c.args, envMap(c.env), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: err = %v, mau mengandung %q", c.args, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "uji@gmail.com") {
			t.Errorf("alamat bocor ke pesan galat: %v", err)
		}
	}
}

func TestReservedDomainAndMask(t *testing.T) {
	for addr, want := range map[string]bool{
		"a@example.com": true, "a@sub.example.org": true, "a@demo.test": true, "a@x.invalid": true,
		"a@localhost": true, "a@foo.example": true, "a@gmail.com": false, "a@exampleX.com": false, "rusak": false,
	} {
		if got := IsReservedDomain(addr); got != want {
			t.Errorf("IsReservedDomain(%s) = %v", addr, got)
		}
	}
	if got := MaskEmail("budi@gmail.com"); got != "b***@gmail.com" {
		t.Errorf("MaskEmail = %s", got)
	}
	if HashEmail("A@B.com") != HashEmail(" a@b.com") {
		t.Error("HashEmail harus case-insensitive")
	}
	if !IsThrottled(TplVerify) || IsThrottled(TplTicketReady) {
		t.Error("kelas throttle salah")
	}
}

func TestQRPNG(t *testing.T) {
	b, err := QRPNG("0123456789ABCDEFGHJKMNPQRSTVWXYZ", 240)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() != 240 {
		t.Fatalf("png tidak valid: %v", err)
	}
}

func TestSanitize(t *testing.T) {
	got := sanitize(errTest("550 mailbox budi@gmail.com tidak ada"))
	if strings.Contains(got, "budi@") {
		t.Fatalf("alamat bocor: %s", got)
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }
