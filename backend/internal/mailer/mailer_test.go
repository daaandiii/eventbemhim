package mailer

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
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
	if d.Delivery != DeliveryLog || d.MaxSends != 0 || d.PerRecipient24h != 3 || d.GlobalPerHour != 200 {
		t.Fatalf("default = %+v", d)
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
