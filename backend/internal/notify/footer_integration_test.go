//go:build integration

package notify_test

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
	"github.com/daaandiii/eventbemhim/backend/internal/ticketing"
)

// BL-05: kaki email tiket mengikuti mode pembayaran. Produksi: nama organisasi event
// dan kontak panitia (event, cadangan org, lalu PDP_CONTACT_EMAIL), tanpa kata
// prototipe/sandbox. Sandbox: tetap menyebut prototipe tugas kuliah.
func TestTicketEmailFooterFollowsPaymentMode(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	keys, err := audit.ParseKeys("k1:" + strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	d := db.New(pg.App, audit.NewChain(keys, log), log)
	org, ev := uuid.New().String(), uuid.New().String()
	for _, s := range []string{
		`INSERT INTO organizations (id, slug, name, short_code) VALUES ('` + org + `', 'bem-prod', 'BEM Produksi', 'BEMP')`,
		`INSERT INTO events (id, org_id, title, venue, status, starts_at, ends_at, capacity) VALUES ('` + ev + `', '` + org +
			`', 'Seminar Produksi', 'Aula', 'published', now() + interval '1 day', now() + interval '1 day 2 hours', 100)`,
	} {
		if _, err := pg.App.Exec(ctx, s); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	// issue membuat peserta + pendaftaran terkonfirmasi + tiket, lalu mengembalikan id tiket.
	issue := func(email string) string {
		t.Helper()
		user, reg := uuid.New().String(), uuid.New()
		if _, err := pg.App.Exec(ctx, `INSERT INTO users (id, email, full_name, email_verified_at) VALUES ($1::uuid, $2, 'Peserta', now())`, user, email); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.App.Exec(ctx, `INSERT INTO registrations (id, event_id, org_id, user_id, status, confirmed_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'confirmed', now())`, reg.String(), ev, org, user); err != nil {
			t.Fatal(err)
		}
		var id string
		if err := d.InTx(ctx, func(tx *db.Tx) (err error) { id, err = ticketing.Issue(ctx, tx, reg); return err }); err != nil {
			t.Fatal(err)
		}
		return id
	}
	send := func(mode, email string) string {
		t.Helper()
		cfg := mailer.Config{Delivery: mailer.DeliverySink, FromName: "Eventbemhim", FromAddress: "noreply@kampus.ac.id",
			AppName: "Eventbemhim", PDPContact: "privasi@kampus.ac.id", PaymentMode: mode, Operator: "BEM Kampus",
			PerRecipient24h: 10, GlobalPerHour: 200}
		cfg.BaseURL, _ = platform.ParseBaseURL("https://bemhim.example.id")
		tr := &fakeTransport{}
		m := mailer.New(cfg, pg.App, log)
		m.Transport = tr
		ns := &notify.Service{Pool: pg.App, Mail: m, Cfg: cfg, Log: log, Now: time.Now}
		ticket := issue(email)
		if err := ns.Handle(ctx, mq.Message{ID: "m-" + ticket, Type: outbox.PassRegistered, Payload: map[string]any{"ticket_id": ticket}}); err != nil {
			t.Fatal(err)
		}
		if len(tr.sent) != 1 {
			t.Fatalf("%s: terkirim %d email", mode, len(tr.sent))
		}
		// Badan MIME bisa quoted-printable: satukan baris lunak agar frasa bisa dicari.
		return strings.ReplaceAll(strings.ReplaceAll(tr.sent[0], "=\r\n", ""), "=\n", "")
	}

	sandbox := send(platform.PaymentModeSandbox, "a@kampus.ac.id")
	if !strings.Contains(sandbox, "prototipe tugas kuliah dengan pembayaran mode sandbox") {
		t.Fatal("kaki sandbox harus menyebut prototipe")
	}

	// Produksi tanpa kontak event/org: kontak panitia = PDP_CONTACT_EMAIL (satu kalimat gabungan).
	prod := send(platform.PaymentModeProduction, "b@kampus.ac.id")
	if strings.Contains(strings.ToLower(prod), "prototipe") || strings.Contains(strings.ToLower(prod), "sandbox") ||
		!strings.Contains(prod, "atas nama BEM Produksi") || !strings.Contains(prod, "Pertanyaan tentang acara, pembayaran, atau data pribadi: privasi@kampus.ac.id") {
		t.Fatalf("kaki produksi tanpa kontak salah:\n%s", prod)
	}

	// Kontak org (BL-29, migrasi 00110) dipakai bila event tidak punya narahubung.
	if _, err := pg.App.Exec(ctx, `UPDATE organizations SET contact_email = 'humas@bem-produksi.ac.id' WHERE id = $1::uuid`, org); err != nil {
		t.Fatal(err)
	}
	withOrg := send(platform.PaymentModeProduction, "c@kampus.ac.id")
	if !strings.Contains(withOrg, "hubungi panitia di humas@bem-produksi.ac.id") || !strings.Contains(withOrg, "Pertanyaan tentang data pribadi: privasi@kampus.ac.id") {
		t.Fatalf("kontak org tidak dipakai:\n%s", withOrg)
	}
	// BL-74: email kontak panitia menjadi Reply-To dan nama pengirim memuat org (mode produksi saja).
	if !strings.Contains(withOrg, "Reply-To: <humas@bem-produksi.ac.id>") || !strings.Contains(withOrg, `From: "BEM Produksi via Eventbemhim"`) ||
		!strings.Contains(withOrg, "Balasan email ini diteruskan ke panitia.") || strings.Contains(withOrg, "Jangan membalas") {
		t.Fatalf("Reply-To/nama pengirim produksi:\n%s", withOrg)
	}
	if strings.Contains(sandbox, "Reply-To:") || !strings.Contains(sandbox, `From: "Eventbemhim"`) || !strings.Contains(sandbox, "Jangan membalas") {
		t.Fatalf("sandbox tidak boleh memakai Reply-To/nama org:\n%s", sandbox)
	}
	// Narahubung event (WhatsApp saja) menang atas org dan tidak dicampur dengan email org.
	if _, err := pg.App.Exec(ctx, `UPDATE events SET contact_name = 'Rina', contact_whatsapp = '+6281234567890' WHERE id = $1::uuid`, ev); err != nil {
		t.Fatal(err)
	}
	withEvent := send(platform.PaymentModeProduction, "d@kampus.ac.id")
	if !strings.Contains(withEvent, "hubungi panitia di WhatsApp +6281234567890") || strings.Contains(withEvent, "humas@bem-produksi.ac.id") ||
		strings.Contains(withEvent, "Reply-To:") {
		t.Fatalf("kontak event tidak dipakai (WhatsApp saja: tanpa Reply-To):\n%s", withEvent)
	}
}
