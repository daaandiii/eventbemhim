//go:build integration

package notify_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	gomail "github.com/wneessen/go-mail"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/absensisync"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
	"github.com/daaandiii/eventbemhim/backend/internal/ticketing"
)

type fakePub struct{ recs []outbox.Record }

func (f *fakePub) PublishOutbox(_ context.Context, r outbox.Record) error {
	f.recs = append(f.recs, r)
	return nil
}
func (f *fakePub) Blocked() bool { return false }

type fakeAbsensi struct {
	mu   sync.Mutex
	puts []absensiclient.PassUpsert
	fail error
}

func (f *fakeAbsensi) PutPass(_ context.Context, _ string, in absensiclient.PassUpsert) (*absensiclient.PassUpsertResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, f.fail
	}
	f.puts = append(f.puts, in)
	return &absensiclient.PassUpsertResult{Pass: absensiclient.Pass{Version: in.Version}, Applied: true}, nil
}

type fakeTransport struct {
	mu   sync.Mutex
	sent []string
}

func (f *fakeTransport) Send(_ context.Context, m *gomail.Msg) error {
	var buf bytes.Buffer
	if _, err := m.WriteTo(&buf); err != nil {
		return err
	}
	f.mu.Lock()
	f.sent = append(f.sent, buf.String())
	f.mu.Unlock()
	return nil
}

func count(t *testing.T, d *db.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func TestTicketToPassToEmailFlow(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	keys, err := audit.ParseKeys("k1:" + strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	d := db.New(pg.App, audit.NewChain(keys, log), log)

	org, user, ev, reg := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	seed := []string{
		`INSERT INTO organizations (id, slug, name, short_code) VALUES ('` + org.String() + `', 'bem-uji', 'BEM Uji', 'BEM')`,
		`INSERT INTO users (id, email, full_name, email_verified_at) VALUES ('` + user.String() + `', 'peserta@kampus.ac.id', 'Budi Peserta', now())`,
		`INSERT INTO events (id, org_id, title, venue, status, starts_at, ends_at, capacity) VALUES ('` + ev.String() + `', '` + org.String() +
			`', 'Seminar Uji', 'Aula', 'published', now() + interval '1 day', now() + interval '1 day 2 hours', 100)`,
		`INSERT INTO registrations (id, event_id, org_id, user_id, status, confirmed_at) VALUES ('` + reg.String() + `', '` + ev.String() +
			`', '` + org.String() + `', '` + user.String() + `', 'confirmed', now())`,
	}
	for _, s := range seed {
		if _, err := pg.App.Exec(ctx, s); err != nil {
			t.Fatalf("seed: %v (%s)", err, s)
		}
	}

	// 1. Terbitkan tiket (idempoten).
	var ticketID string
	for range 2 {
		if err := d.InTx(ctx, func(tx *db.Tx) error {
			id, err := ticketing.Issue(ctx, tx, reg)
			if ticketID != "" && id != ticketID {
				t.Fatalf("tiket kedua berbeda: %s vs %s", id, ticketID)
			}
			ticketID = id
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if count(t, d, `SELECT count(*) FROM tickets WHERE registration_id = $1::uuid`, reg.String()) != 1 ||
		count(t, d, `SELECT count(*) FROM outbox WHERE event_type = 'ticket.issued'`) != 1 ||
		count(t, d, `SELECT count(*) FROM audit_log WHERE action = 'ticket.issued'`) != 1 {
		t.Fatal("tiket/outbox/audit tidak tepat satu")
	}

	// 2. Relay: publish lalu tandai.
	pub := &fakePub{}
	relay := &outbox.Relay{Pool: pg.App, Pub: pub, Log: log}
	if n, err := relay.RelayOnce(ctx); err != nil || n != 1 || pub.recs[0].Type != outbox.TicketIssued ||
		pub.recs[0].CorrelationID != reg.String() || !strings.Contains(string(pub.recs[0].Payload), ticketID) {
		t.Fatalf("relay n=%d err=%v recs=%+v", n, err, pub.recs)
	}
	if n, _ := relay.RelayOnce(ctx); n != 0 {
		t.Fatal("baris yang sudah dipublish terkirim ulang")
	}

	// 3. Sinkron pass: pertama kali emit pass.registered tepat sekali.
	fa := &fakeAbsensi{}
	sync := &absensisync.Service{DB: d, Client: fa, Log: log, GateOpenBefore: 3 * time.Hour}
	for range 2 {
		if err := sync.SyncTicket(ctx, ticketID); err != nil {
			t.Fatal(err)
		}
	}
	if len(fa.puts) != 1 || fa.puts[0].Status != absensiclient.PassActive || fa.puts[0].Version != 1 ||
		fa.puts[0].PassCode == nil || len(*fa.puts[0].PassCode) != 32 {
		t.Fatalf("puts = %+v", fa.puts)
	}
	if count(t, d, `SELECT count(*) FROM outbox WHERE event_type = 'pass.registered'`) != 1 ||
		count(t, d, `SELECT absensi_synced_version FROM tickets WHERE id = $1::uuid`, ticketID) != 1 {
		t.Fatal("pass.registered/synced_version salah")
	}

	// 4. Email tiket siap lewat notify (QR inline, dedupe).
	cfg := mailer.Config{Delivery: mailer.DeliverySink, FromName: "Eventbemhim", FromAddress: "noreply@kampus.ac.id",
		AppName: "Eventbemhim", PDPContact: "privasi@kampus.ac.id", PerRecipient24h: 10, GlobalPerHour: 200}
	cfg.BaseURL, _ = platform.ParseBaseURL("http://localhost:3017")
	tr := &fakeTransport{}
	m := mailer.New(cfg, pg.App, log)
	m.Transport = tr
	authKey := []byte(strings.Repeat("k", 32))
	ns := &notify.Service{Pool: pg.App, Mail: m, Cfg: cfg, AuthKey: authKey, Log: log, Now: time.Now}
	msg := mq.Message{ID: "m1", Type: outbox.PassRegistered, Payload: map[string]any{"ticket_id": ticketID}}
	for range 2 {
		if err := ns.Handle(ctx, msg); err != nil {
			t.Fatal(err)
		}
	}
	cidRe := regexp.MustCompile(`(?i)content-id:\s*<?` + regexp.QuoteMeta(mailer.QRContentID))
	if len(tr.sent) != 1 || !cidRe.MatchString(tr.sent[0]) || !strings.Contains(tr.sent[0], "cid:"+mailer.QRContentID) {
		for _, l := range strings.Split(tr.sent[0], "\n") {
			if strings.Contains(strings.ToLower(l), "qr-tiket") {
				t.Log(l)
			}
		}
		t.Fatalf("email tiket: %d terkirim, QR inline tidak lengkap", len(tr.sent))
	}
	if strings.Contains(tr.sent[0], "peserta@kampus.ac.id") == false {
		t.Fatal("penerima salah")
	}
	if count(t, d, `SELECT count(*) FROM email_log WHERE dedupe_key = $1 AND status = 'sent' AND to_masked = 'p***@kampus.ac.id'`,
		ticketID+":ticket_ready") != 1 {
		t.Fatal("email_log ticket_ready salah")
	}

	// 5. Void: versi naik -> PUT revoked, pass.registered tidak dikirim lagi.
	if _, err := pg.App.Exec(ctx, `UPDATE tickets SET status = 'void', version = version + 1 WHERE id = $1::uuid`, ticketID); err != nil {
		t.Fatal(err)
	}
	if err := sync.SyncTicket(ctx, ticketID); err != nil {
		t.Fatal(err)
	}
	if len(fa.puts) != 2 || fa.puts[1].Status != absensiclient.PassRevoked || fa.puts[1].Version != 2 ||
		count(t, d, `SELECT count(*) FROM outbox WHERE event_type = 'pass.registered'`) != 1 {
		t.Fatalf("revoke: puts=%+v", fa.puts)
	}
	// Absensi mati: galat transien tercatat, sweeper memulihkan.
	if _, err := pg.App.Exec(ctx, `UPDATE tickets SET version = version + 1 WHERE id = $1::uuid`, ticketID); err != nil {
		t.Fatal(err)
	}
	fa.fail = &absensiclient.TransportError{Op: "PutPass", Err: errors.New("connection refused")}
	if err := sync.SyncTicket(ctx, ticketID); err == nil || mq.IsPermanent(err) {
		t.Fatalf("mau galat transien, got %v", err)
	}
	if count(t, d, `SELECT count(*) FROM tickets WHERE id = $1::uuid AND last_sync_error IS NOT NULL`, ticketID) != 1 {
		t.Fatal("last_sync_error tidak tercatat")
	}
	fa.fail = nil
	if _, err := pg.App.Exec(ctx, `UPDATE tickets SET last_sync_attempt_at = now() - interval '1 minute' WHERE id = $1::uuid`, ticketID); err != nil {
		t.Fatal(err)
	}
	if n, err := sync.SweepOnce(ctx, 10); err != nil || n != 1 {
		t.Fatalf("sweeper n=%d err=%v", n, err)
	}

	// 6. OTP: code_enc dibuka, email berisi kode, lalu code_enc dikosongkan.
	codeID := uuid.New()
	sealed, _ := authn.SealCode(authKey, codeID, "482913")
	if _, err := pg.App.Exec(ctx, `INSERT INTO auth_codes (id, user_id, purpose, code_mac, code_enc, expires_at)
		VALUES ($1::uuid, $2::uuid, 'verify', '\x00', $3, now() + interval '10 minutes')`, codeID.String(), user.String(), sealed); err != nil {
		t.Fatal(err)
	}
	if err := ns.Handle(ctx, mq.Message{ID: "m2", Type: outbox.AuthVerificationReqd, Payload: map[string]any{"auth_code_id": codeID.String()}}); err != nil {
		t.Fatal(err)
	}
	if len(tr.sent) != 2 || !strings.Contains(tr.sent[1], "482913") {
		t.Fatal("email OTP tidak berisi kode")
	}
	if count(t, d, `SELECT count(*) FROM auth_codes WHERE id = $1::uuid AND code_enc IS NULL AND sent_at IS NOT NULL`, codeID.String()) != 1 {
		t.Fatal("code_enc belum dikosongkan")
	}
	if count(t, d, `SELECT count(*) FROM email_log WHERE error LIKE '%482913%'`) != 0 {
		t.Fatal("kode bocor ke email_log")
	}

	// 7. Aturan suppress mailer.
	send := func(mm *mailer.Mailer, tpl, to, key string) mailer.Result {
		t.Helper()
		res, err := mm.Send(ctx, mailer.Email{Template: tpl, To: to, DedupeKey: key, Data: map[string]any{"Code": "111111", "Jam": "10.00"}})
		if err != nil {
			t.Fatalf("send %s: %v", key, err)
		}
		return res
	}
	if r := send(m, mailer.TplVerify, "a@example.com", "rsv"); r.Reason != mailer.ReasonReservedDomain {
		t.Fatalf("reserved: %+v", r)
	}
	// Throttle per kelas (BL-28): spam "akun sudah ada" tidak mengunci reset/verify.
	if r := send(m, mailer.TplAccountExists, "peserta@kampus.ac.id", "ae-1"); r.Status != "sent" {
		t.Fatalf("account_exists pertama: %+v", r)
	}
	if r := send(m, mailer.TplAccountExists, "peserta@kampus.ac.id", "ae-2"); r.Reason != mailer.ReasonThrottled {
		t.Fatalf("account_exists kedua harus throttled (1/24 jam): %+v", r)
	}
	for i := range 3 {
		if r := send(m, mailer.TplReset, "peserta@kampus.ac.id", "rst-"+string(rune('a'+i))); r.Status != "sent" {
			t.Fatalf("reset %d: %+v", i, r)
		}
	}
	if r := send(m, mailer.TplReset, "peserta@kampus.ac.id", "rst-z"); r.Reason != mailer.ReasonThrottled {
		t.Fatalf("reset ke-4 dalam sejam harus throttled: %+v", r)
	}
	for i := range 2 { // verify langkah 6 sudah 1 terkirim ke alamat ini
		if r := send(m, mailer.TplVerify, "peserta@kampus.ac.id", "vrf-"+string(rune('a'+i))); r.Status != "sent" {
			t.Fatalf("verify %d: %+v", i, r)
		}
	}
	if r := send(m, mailer.TplVerify, "peserta@kampus.ac.id", "vrf-z"); r.Reason != mailer.ReasonThrottled {
		t.Fatalf("verify ke-4 dalam sejam harus throttled: %+v", r)
	}
	if r := send(m, mailer.TplGoogleLinked, "peserta@kampus.ac.id", "gl-1"); r.Status != "sent" {
		t.Fatalf("google_linked punya ember sendiri: %+v", r)
	}
	// Batas 24 jam (MAIL_PER_RECIPIENT_24H) terpisah dari batas per jam.
	dayCfg := cfg
	dayCfg.PerRecipient24h = 4
	dm := mailer.New(dayCfg, pg.App, log)
	dm.Transport = tr
	backdate := func(tpl string) {
		t.Helper()
		if _, err := pg.App.Exec(ctx, `UPDATE email_log SET sent_at = sent_at - interval '2 hours', created_at = created_at - interval '2 hours'
			WHERE template = $1 AND status = 'sent'`, tpl); err != nil {
			t.Fatal(err)
		}
	}
	backdate(mailer.TplVerify) // 3 verify kini di luar jendela 1 jam, masih di dalam 24 jam
	if r := send(dm, mailer.TplVerify, "peserta@kampus.ac.id", "vrf-day-1"); r.Status != "sent" {
		t.Fatalf("verify ke-4 dalam 24 jam: %+v", r)
	}
	backdate(mailer.TplVerify)
	if r := send(dm, mailer.TplVerify, "peserta@kampus.ac.id", "vrf-day-2"); r.Reason != mailer.ReasonThrottled {
		t.Fatalf("verify ke-5 dalam 24 jam harus throttled: %+v", r)
	}
	logCfg := cfg
	logCfg.Delivery = mailer.DeliveryLog
	if r := send(mailer.New(logCfg, pg.App, log), mailer.TplMailtest, "admin@kampus.ac.id", "logmode"); r.Reason != mailer.ReasonDeliveryLog {
		t.Fatalf("log mode: %+v", r)
	}
	smtpCfg := cfg
	smtpCfg.Delivery, smtpCfg.SMTPHost = mailer.DeliverySMTP, "smtp.kampus.ac.id"
	smtpCfg.Allowlist = []string{"admin@kampus.ac.id"}
	sent := count(t, d, `SELECT count(*) FROM email_log WHERE status = 'sent'`)
	smtpCfg.MaxSends = sent + 1
	sm := mailer.New(smtpCfg, pg.App, log)
	sm.Transport = tr
	if r := send(sm, mailer.TplMailtest, "lain@kampus.ac.id", "smtp-a"); r.Reason != mailer.ReasonNotAllowlisted {
		t.Fatalf("allowlist: %+v", r)
	}
	if r := send(sm, mailer.TplMailtest, "admin@kampus.ac.id", "smtp-b"); r.Status != "sent" {
		t.Fatalf("smtp pertama: %+v", r)
	}
	// MAIL_SMTP_MAX_SENDS tercapai: ditunda (bukan dibuang) sampai operator membuka batas.
	res, err := sm.Send(ctx, mailer.Email{Template: mailer.TplCertificateIssued, To: "admin@kampus.ac.id", DedupeKey: "smtp-c"})
	var de *mailer.DeferredError
	if !errors.As(err, &de) || de.Reason != mailer.ReasonMaxSends || de.Wait != mailer.MaxSendsWait || res.Status != mailer.StatusDeferred {
		t.Fatalf("max sends harus ditunda: %+v err %v", res, err)
	}
	if count(t, d, `SELECT count(*) FROM email_log WHERE dedupe_key = 'smtp-c' AND status = 'deferred' AND suppress_reason = 'max_sends'`) != 1 {
		t.Fatal("email_log smtp-c bukan deferred/max_sends")
	}
	if r := send(sm, mailer.TplMailtest, "admin@kampus.ac.id", "smtp-b"); !r.Duplicate {
		t.Fatalf("dedupe: %+v", r)
	}
	// Mode terbuka eksplisit (BL-03): allowlist "*" + MAX_SENDS=0 (tanpa batas).
	openCfg := smtpCfg
	openCfg.Allowlist, openCfg.AllowAll, openCfg.MaxSends = nil, true, 0
	om := mailer.New(openCfg, pg.App, log)
	om.Transport = tr
	if r := send(om, mailer.TplCertificateIssued, "admin@kampus.ac.id", "smtp-c"); r.Status != "sent" || r.Duplicate {
		t.Fatalf("email tertunda harus terkirim setelah batas dibuka: %+v", r)
	}
	for i, to := range []string{"siapa@gmail.com", "mhs@student.kampus-lain.ac.id", "x@outlook.com"} {
		if r := send(om, mailer.TplCertificateIssued, to, "open-"+string(rune('a'+i))); r.Status != "sent" {
			t.Fatalf("mode terbuka ke %s: %+v", to, r)
		}
	}
	if r := send(om, mailer.TplMailtest, "x@example.com", "open-reserved"); r.Reason != mailer.ReasonReservedDomain {
		t.Fatalf("domain cadangan tetap suppressed di mode terbuka: %+v", r)
	}
	if r := send(mailer.New(func() mailer.Config { c := smtpCfg; c.Allowlist = nil; return c }(), pg.App, log),
		mailer.TplMailtest, "admin@kampus.ac.id", "closed"); r.Reason != mailer.ReasonNotAllowlisted {
		t.Fatalf("allowlist kosong tetap gagal-tertutup: %+v", r)
	}

	// 8. Semua jalur notify dengan ID tak dikenal: SQL valid, tidak ada email.
	before := len(tr.sent)
	for typ, key := range map[string]string{
		outbox.PaymentExpired: "payment_id", outbox.CertificateIssued: "certificate_id", outbox.CertificateReissued: "certificate_id",
		outbox.AuthResetRequested: "auth_code_id", outbox.AuthAccountExists: "user_id", outbox.AuthGoogleLinked: "user_id",
	} {
		if err := ns.Handle(ctx, mq.Message{ID: "x-" + typ, Type: typ, Payload: map[string]any{key: uuid.New().String()}}); err != nil {
			t.Errorf("%s: %v", typ, err)
		}
	}
	enc, _ := notify.SealErasedEmail(authKey, user, "hapus@kampus.ac.id")
	if err := ns.Handle(ctx, mq.Message{ID: "x-erase", Type: outbox.UserErased, Payload: map[string]any{"user_id": user.String(), "email_enc": enc}}); err != nil {
		t.Fatal(err)
	}
	if len(tr.sent) != before+1 || !strings.Contains(tr.sent[len(tr.sent)-1], "hapus@kampus.ac.id") {
		t.Fatalf("email hapus data: %d -> %d", before, len(tr.sent))
	}
}
