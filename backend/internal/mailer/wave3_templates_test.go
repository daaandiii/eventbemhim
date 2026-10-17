package mailer

import (
	"slices"
	"strings"
	"testing"
)

// Templat gelombang 3: pengingat event (BL-43), pengumuman dan promosi (BL-59).
func TestWave3Templates(t *testing.T) {
	for _, tpl := range []string{TplEventReminder, TplAnnouncement, TplPromotion} {
		if !slices.Contains(Templates(), tpl) || TemplateLabel(tpl) == tpl {
			t.Fatalf("%s tidak terdaftar atau tanpa label", tpl)
		}
	}
	rem := render(t, TplEventReminder, prodData(map[string]any{"Kapan": "besok pukul 09.00 WIB", "KodeTiket": "ABCD2345",
		"URLTiket": "https://x/app/pendaftaran/1", "HasQR": true, "QRBayar": false, "Kontak": "Rina (WhatsApp +6281234567890)",
		"GrupLink": "https://chat.whatsapp.com/abc"}))
	if rem.Subject != "Pengingat: Seminar <AI> besok pukul 09.00 WIB" || !strings.Contains(rem.Text, "dimulai besok pukul 09.00 WIB") ||
		!strings.Contains(rem.Text, "Kode tiket: ABCD2345") || !strings.Contains(rem.HTML, "cid:"+QRContentID) ||
		!strings.Contains(rem.Text, "Grup peserta: https://chat.whatsapp.com/abc") || !strings.Contains(rem.Text, "sebelum tiba") {
		t.Fatalf("event_reminder:\n%s\n%s", rem.Subject, rem.Text)
	}

	body := "Ruang pindah ke Aula B.\nBawa KTM.\n\n<script>alert(1)</script> Sampai jumpa!"
	ann := render(t, TplAnnouncement, prodData(map[string]any{"Subjek": "Ruang pindah", "Isi": body}))
	if ann.Subject != "Pengumuman Seminar <AI>: Ruang pindah" ||
		!strings.Contains(ann.Text, "Ruang pindah ke Aula B.\nBawa KTM.\n\n<script>alert(1)</script> Sampai jumpa!") ||
		!strings.Contains(ann.HTML, "<p>Ruang pindah ke Aula B.<br>Bawa KTM.</p><p>&lt;script&gt;alert(1)&lt;/script&gt; Sampai jumpa!</p>") ||
		strings.Contains(ann.HTML, "<script>") || !strings.Contains(ann.Text, "jangan berikan kata sandi") {
		t.Fatalf("announcement:\n%s\n%s\n%s", ann.Subject, ann.Text, ann.HTML)
	}

	promo := render(t, TplPromotion, prodData(map[string]any{"Subjek": "Seminar AI dibuka", "Isi": "Daftar sekarang.", "Org": "BEM Uji",
		"URLEvent": "https://x/events/seminar-ai", "URLBerhenti": "https://x/berhenti-langganan/tok", "URLProfil": "https://x/app/profil"}))
	for _, want := range []string{"menyetujui menerima informasi event dari BEM Uji", "Berhenti menerima email informasi event: https://x/berhenti-langganan/tok",
		"https://x/app/profil", "Detail dan pendaftaran: https://x/events/seminar-ai", "Daftar sekarang."} {
		if !strings.Contains(promo.Text, want) {
			t.Fatalf("event_promotion tanpa %q:\n%s", want, promo.Text)
		}
	}
	if promo.Subject != "Info event dari BEM Uji: Seminar AI dibuka" {
		t.Fatalf("subjek promosi = %q", promo.Subject)
	}
	if noLoc := render(t, TplPromotion, prodData(map[string]any{"Lokasi": "", "Org": "B", "Subjek": "s", "Isi": "i",
		"URLEvent": "u", "URLBerhenti": "u", "URLProfil": "u"})); strings.Contains(noLoc.Text, "Tempat:") {
		t.Fatalf("lokasi kosong tetap tampil:\n%s", noLoc.Text)
	}
	// Tanpa URLBerhenti (halaman web belum rilis): tidak ada tautan kosong, arahan ke Profil.
	noPage := render(t, TplPromotion, prodData(map[string]any{"Org": "B", "Subjek": "s", "Isi": "i",
		"URLEvent": "u", "URLProfil": "https://x/app/profil"}))
	if strings.Contains(noPage.Text, "Berhenti menerima email informasi event:") ||
		!strings.Contains(noPage.Text, `pilih "Tarik persetujuan" pada email informasi event: https://x/app/profil`) {
		t.Fatalf("promosi tanpa URLBerhenti:\n%s", noPage.Text)
	}

	// Reply-To (BalasKePanitia) mengganti "Jangan membalas" di kedua mode.
	for _, mode := range []bool{false, true} {
		r := render(t, TplAnnouncement, prodData(map[string]any{"ModeProduksi": mode, "BalasKePanitia": true, "Subjek": "s", "Isi": "i"}))
		if strings.Contains(r.Text, "Jangan membalas") || !strings.Contains(r.Text, "Balasan email ini diteruskan ke panitia.") {
			t.Fatalf("kaki dengan Reply-To (produksi=%v):\n%s", mode, r.Text)
		}
	}
	if c := (Config{}).RecipientLimit(ClassOf(TplPromotion)); c.Per24h != PromotionPer24h || ClassOf(TplAnnouncement) != "" || ClassOf(TplEventReminder) != "" {
		t.Fatalf("throttle promosi = %+v", c)
	}
	// Promosi memakai separuh kuota global; pengingat dan pengumuman peserta ikut kuota massal (80%).
	q := Config{GlobalPerHour: 200}
	if q.QuotaFor(TplPromotion) != 100 || q.QuotaFor(TplEventReminder) != 160 || q.QuotaFor(TplAnnouncement) != 160 ||
		(Config{GlobalPerHour: 1}).QuotaFor(TplPromotion) != 1 || (Config{}).QuotaFor(TplPromotion) != 0 {
		t.Fatalf("kuota promosi = %d", q.QuotaFor(TplPromotion))
	}
}

func TestDescribeStatusWave3(t *testing.T) {
	cases := []struct {
		status, reason, label, level string
	}{
		{StatusSending, "", "Sedang dikirim", LevelInfo},
		{StatusSuppressed, ReasonRejected, "Alamat ditolak server penerima", LevelWarning},
		{StatusFailed, ReasonSMTPPermanent, "Ditolak server SMTP", LevelWarning},
		{StatusFailed, ReasonInterrupted, "Terputus saat dikirim", LevelWarning},
		{StatusFailed, ReasonDeferExpired, "Penundaan melewati batas", LevelWarning},
		{StatusFailed, "", "Gagal dikirim", LevelWarning},
	}
	for _, c := range cases {
		got := DescribeStatus(c.status, c.reason, true)
		if got.Label != c.label || got.Level != c.level || got.Hint == "" || strings.ContainsAny(got.Label+got.Hint, "—·") {
			t.Errorf("%s/%s = %+v", c.status, c.reason, got)
		}
	}
	if (&DeferredError{Reason: ReasonInFlight}).Error() == (&DeferredError{Reason: ReasonGlobalQuota}).Error() {
		t.Fatal("pesan in_flight harus berbeda dari kuota")
	}
}
