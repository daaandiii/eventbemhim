package mailer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"regexp"
	"strings"
	"testing"

	gomail "github.com/wneessen/go-mail"

	"github.com/daaandiii/eventbemhim/backend/internal/mailer/smtptest"
)

func transportMailer() *Mailer {
	cfg := Config{Delivery: DeliverySink, FromName: "Eventbemhim", FromAddress: "noreply@Dandi.Biz.ID", AppName: "Eventbemhim",
		PDPContact: "privasi@kampus.ac.id"}
	return &Mailer{Cfg: cfg, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// sendVia merakit email lalu mengirimnya lewat transport polos ke server palsu.
func sendVia(t *testing.T, addr string, e Email) (*gomail.Msg, error) {
	t.Helper()
	m := transportMailer()
	data := m.Cfg.baseData()
	data["BalasKePanitia"] = CleanAddress(e.ReplyTo) != ""
	r, err := Render(TplMailtest, data)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := m.build("peserta@kampus.ac.id", r, e, CleanAddress(e.ReplyTo))
	if err != nil {
		t.Fatal(err)
	}
	return msg, NewSinkTransport(addr, m.Cfg.SenderDomain()).Send(context.Background(), msg)
}

func TestSMTPHeadersHELOAndAttachments(t *testing.T) {
	srv := smtptest.Start(t)
	ics := ICS(CalendarEvent{UID: "event-1@x", Summary: "Seminar"})
	msg, err := sendVia(t, srv.Addr, Email{ReplyTo: "panitia@bem.ac.id", FromName: "BEM Uji via Eventbemhim",
		Unsubscribe: "https://bemhim.example.id/api/v1/email/unsubscribe/tok",
		Attach:      []Attachment{{Name: ICSFileName, ContentType: ICSContentType, Data: ics}}})
	if err != nil || !msg.IsDelivered() {
		t.Fatalf("kirim: %v", err)
	}
	if h := srv.Helos(); len(h) == 0 || h[0] != "dandi.biz.id" {
		t.Fatalf("HELO = %v, mau domain MAIL_FROM_ADDRESS", h)
	}
	got := srv.Messages()
	if len(got) != 1 || got[0].From != "noreply@Dandi.Biz.ID" || len(got[0].To) != 1 || got[0].To[0] != "peserta@kampus.ac.id" {
		t.Fatalf("pesan = %+v", got)
	}
	data := got[0].Data
	for _, re := range []string{
		`(?m)^Message-ID: <[0-9a-f]{32}@dandi\.biz\.id>\r$`,
		`(?m)^Reply-To: <panitia@bem\.ac\.id>\r$`,
		`(?m)^From: "BEM Uji via Eventbemhim" <noreply@Dandi\.Biz\.ID>\r$`,
		`(?m)^List-Unsubscribe: <https://bemhim\.example\.id/api/v1/email/unsubscribe/tok>\r$`,
		`(?m)^List-Unsubscribe-Post: List-Unsubscribe=One-Click\r$`,
		`(?m)^Content-Type: text/calendar; charset=utf-8; method=PUBLISH; name="jadwal-event\.ics"\r$`,
		`(?m)^Content-Disposition: attachment; filename="jadwal-event\.ics"\r$`,
	} {
		if !regexp.MustCompile(re).MatchString(data) {
			t.Errorf("header tidak cocok %s:\n%s", re, data)
		}
	}
	if !strings.Contains(data, "Balasan email ini diteruskan ke panitia.") || strings.Contains(data, "Jangan membalas email ini") {
		t.Errorf("kaki email dengan Reply-To harus menyebut balasan ke panitia:\n%s", data)
	}

	// Tanpa Reply-To/nama/promosi: header opsional tidak ada, kaki email lama tetap.
	if _, err := sendVia(t, srv.Addr, Email{ReplyTo: "bukan alamat", Unsubscribe: "http://localhost:3017/api/v1/email/unsubscribe/t"}); err != nil {
		t.Fatal(err)
	}
	plain := srv.Messages()[1].Data
	if strings.Contains(plain, "Reply-To:") || strings.Contains(plain, "List-Unsubscribe-Post") ||
		!strings.Contains(plain, "List-Unsubscribe: <http://localhost:3017/api/v1/email/unsubscribe/t>") ||
		!strings.Contains(plain, `From: "Eventbemhim" <noreply@Dandi.Biz.ID>`) || !strings.Contains(plain, "Jangan membalas email ini") {
		t.Fatalf("pesan polos:\n%s", plain)
	}
}

func TestSMTPFailureClassification(t *testing.T) {
	cases := []struct {
		name, stage, reply string
		enhanced           bool
		want               failKind
	}{
		{"alamat tidak ada", "RCPT", "550 5.1.1 <x@kampus.ac.id>: User unknown", true, failRejected},
		{"kotak surat nonaktif", "RCPT", "550 5.2.1 Mailbox disabled", true, failRejected},
		{"alamat ditolak setelah DATA", "DATA", "550 5.1.1 Recipient address rejected", true, failRejected},
		{"relay ditolak", "RCPT", "554 5.7.1 Relay access denied", true, failPermanent},
		{"kuota penyedia", "RCPT", "550 5.4.5 Daily sending quota exceeded", true, failPermanent},
		{"pengirim ditolak", "MAIL", "550 5.1.8 Sender address rejected", true, failPermanent},
		{"spam", "DATA", "554 5.7.1 Message rejected as spam", true, failPermanent},
		{"tanpa kode lanjutan", "RCPT", "550 No such user here", false, failPermanent},
		{"sementara", "RCPT", "450 4.2.1 Mailbox busy", true, failTemporary},
		{"sementara DATA", "DATA", "451 4.3.0 Try again later", true, failTemporary},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := smtptest.Start(t)
			srv.SetEnhanced(c.enhanced)
			srv.Reject(c.stage, c.reply)
			_, err := sendVia(t, srv.Addr, Email{})
			if err == nil {
				t.Fatal("harus gagal")
			}
			kind, f := classifySend(err)
			if kind != c.want {
				t.Fatalf("klasifikasi = %v (%s), mau %v; err %v", kind, f.summary(), c.want, err)
			}
			if s := sanitize(err); strings.Contains(s, "x@kampus") || strings.Contains(s, "peserta@") {
				t.Fatalf("alamat bocor ke kolom error: %s", s)
			}
		})
	}
	// Server tidak bisa dihubungi: bukan SendError, sementara (retry).
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	_, err = sendVia(t, addr, Email{})
	if kind, _ := classifySend(err); err == nil || kind != failTemporary {
		t.Fatalf("tanpa server: %v %v", kind, err)
	}
	if kind, _ := classifySend(errors.New("550 bukan SendError")); kind != failTemporary {
		t.Fatal("galat polos selalu sementara")
	}
}

func TestSenderHelpers(t *testing.T) {
	for in, want := range map[string]string{"noreply@Dandi.Biz.ID": "dandi.biz.id", "": "eventbemhim.test", "rusak": "localhost.localdomain"} {
		if got := (Config{FromAddress: in}).SenderDomain(); got != want {
			t.Errorf("SenderDomain(%q) = %q, mau %q", in, got, want)
		}
	}
	if id := messageID("dandi.biz.id"); !regexp.MustCompile(`^[0-9a-f]{32}@dandi\.biz\.id$`).MatchString(id) || id == messageID("dandi.biz.id") {
		t.Fatalf("messageID = %s", id)
	}
	for in, want := range map[string]string{"panitia@bem.ac.id": "panitia@bem.ac.id", " humas@bem.ac.id ": "humas@bem.ac.id",
		"Rina <r@bem.ac.id>": "", "r@bem\r\nBcc: x@y.id": "", "tanpa-at": "", "a@lokal": ""} {
		if got := CleanAddress(in); got != want {
			t.Errorf("CleanAddress(%q) = %q, mau %q", in, got, want)
		}
	}
	if got := cleanHeaderText(" BEM\r\nBcc: x \u200b via  App "); got != "BEM Bcc: x via App" {
		t.Errorf("cleanHeaderText = %q", got)
	}
	if got := cleanHeaderText(strings.Repeat("é", 200)); len([]rune(got)) != 120 {
		t.Errorf("cleanHeaderText panjang = %d", len([]rune(got)))
	}
}
