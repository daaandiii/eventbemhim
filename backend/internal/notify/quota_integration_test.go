//go:build integration

package notify_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// seedCertificates membuat satu event tertutup dengan n peserta hadir bersertifikat
// (email peserta-<i>@kampus.ac.id) dan mengembalikan id sertifikat.
func seedCertificates(t *testing.T, pool *pgxpool.Pool, n int) []string {
	t.Helper()
	ctx := context.Background()
	org, ev := uuid.New().String(), uuid.New().String()
	stmts := []string{
		`INSERT INTO organizations (id, slug, name, short_code) VALUES ('` + org + `', 'bem-kuota', 'BEM Kuota', 'BEMQ')`,
		`INSERT INTO events (id, org_id, title, venue, status, starts_at, ends_at, capacity, closed_at)
			VALUES ('` + ev + `', '` + org + `', 'Seminar Massal', 'Aula', 'closed', now() - interval '1 day',
			now() - interval '20 hours', 1000, now() - interval '1 hour')`,
		`INSERT INTO users (id, email, full_name, email_verified_at)
			SELECT gen_random_uuid(), 'peserta-' || i || '@kampus.ac.id', 'Peserta ' || i, now() FROM generate_series(1, ` + fmt.Sprint(n) + `) i`,
		`INSERT INTO registrations (id, event_id, org_id, user_id, status, confirmed_at)
			SELECT gen_random_uuid(), '` + ev + `', '` + org + `', u.id, 'confirmed', now() FROM users u WHERE u.email::text LIKE 'peserta-%@kampus.ac.id'`,
		`INSERT INTO certificates (registration_id, event_id, org_id, user_id, serial, verify_code, recipient_name)
			SELECT r.id, r.event_id, r.org_id, r.user_id, 'BEMQ-2026-' || lpad(row_number() OVER ()::text, 4, '0'),
			md5(r.id::text), u.full_name FROM registrations r JOIN users u ON u.id = r.user_id WHERE r.event_id = '` + ev + `'`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(ctx, s); err != nil {
			t.Fatalf("seed: %v (%s)", err, s)
		}
	}
	rows, err := pool.Query(ctx, `SELECT id::text FROM certificates WHERE event_id = $1::uuid ORDER BY serial`, ev)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if len(ids) != n {
		t.Fatalf("sertifikat = %d, mau %d", len(ids), n)
	}
	return ids
}

func quotaService(t *testing.T, pool *pgxpool.Pool, perHour int) (*notify.Service, *fakeTransport, []byte) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	cfg := mailer.Config{Delivery: mailer.DeliverySink, FromName: "Eventbemhim", FromAddress: "noreply@kampus.ac.id",
		AppName: "Eventbemhim", PDPContact: "privasi@kampus.ac.id", PerRecipient24h: 10, GlobalPerHour: perHour}
	cfg.BaseURL, _ = platform.ParseBaseURL("http://localhost:3017")
	tr := &fakeTransport{}
	m := mailer.New(cfg, pool, log)
	m.Transport = tr
	key := []byte(strings.Repeat("k", 32))
	return &notify.Service{Pool: pool, Mail: m, Cfg: cfg, AuthKey: key, Log: log, Now: time.Now}, tr, key
}

// passHour mensimulasikan satu jam berlalu: semua kiriman keluar dari jendela kuota.
func passHour(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE email_log SET sent_at = sent_at - interval '61 minutes',
		created_at = created_at - interval '61 minutes' WHERE status = 'sent'`); err != nil {
		t.Fatal(err)
	}
}

// BL-16: 300 email sertifikat dengan kuota 100/jam (80 untuk email massal, 20 cadangan OTP)
// akhirnya terkirim semua lewat penundaan, tanpa memakan jatah percobaan, dan OTP tetap
// lolos saat email massal tertahan kuota.
func TestQuotaDefersBulkAndAllCertificatesEventuallySent(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	ids := seedCertificates(t, pg.App, 300)
	ns, tr, key := quotaService(t, pg.App, 100)

	pending := make([]mq.Message, 0, len(ids))
	for i, id := range ids {
		pending = append(pending, mq.Message{ID: fmt.Sprintf("cert-%d", i), Type: outbox.CertificateIssued,
			Payload: map[string]any{"certificate_id": id}})
	}
	var perRound []int
	for round := 0; len(pending) > 0; round++ {
		if round > 6 {
			t.Fatalf("belum selesai setelah %d putaran: sisa %d", round, len(pending))
		}
		var next []mq.Message
		sent := 0
		for _, msg := range pending {
			err := ns.Handle(ctx, msg)
			switch mq.Decide(err, msg.Attempt) {
			case mq.OutcomeAck:
				sent++
			case mq.OutcomeDefer:
				wait, _ := mq.DeferWait(err)
				if wait < 50*time.Minute || wait > time.Hour {
					t.Fatalf("jeda tunda %s, mau mendekati sisa jendela 1 jam", wait)
				}
				if line := mq.DelayFor(mq.DelayLines(mq.DefaultRetryTiers(), mq.DefaultDeferTiers()), wait); line.Name != "1h" {
					t.Fatalf("antrean tunda %s, mau 1h", line.Name)
				}
				next = append(next, msg) // eb-attempt tetap (msg.Attempt tidak naik)
			default:
				t.Fatalf("pesan %s: hasil bukan kirim/tunda: %v", msg.ID, err)
			}
		}
		perRound = append(perRound, sent)
		if round == 0 {
			if sent != 80 || countP(t, pg.App, `SELECT count(*) FROM email_log WHERE status = 'deferred' AND suppress_reason = 'global_quota'`) != 220 {
				t.Fatalf("putaran pertama: terkirim %d (mau 80), deferred salah", sent)
			}
			// OTP di tengah kuota massal penuh: memakai cadangan 20/jam.
			var userID string
			if err := pg.App.QueryRow(ctx, `SELECT id::text FROM users WHERE email = 'peserta-1@kampus.ac.id'`).Scan(&userID); err != nil {
				t.Fatal(err)
			}
			codeID := uuid.New()
			sealed, _ := authn.SealCode(key, codeID, "731905")
			if _, err := pg.App.Exec(ctx, `INSERT INTO auth_codes (id, user_id, purpose, code_mac, code_enc, expires_at)
				VALUES ($1::uuid, $2::uuid, 'verify', '\x00', $3, now() + interval '10 minutes')`, codeID.String(), userID, sealed); err != nil {
				t.Fatal(err)
			}
			if err := ns.Handle(ctx, mq.Message{ID: "otp-1", Type: outbox.AuthVerificationReqd,
				Payload: map[string]any{"auth_code_id": codeID.String()}}); err != nil {
				t.Fatalf("OTP harus lolos memakai cadangan: %v", err)
			}
		}
		pending = next
		passHour(t, pg.App)
	}
	if fmt.Sprint(perRound) != "[80 80 80 60]" {
		t.Fatalf("terkirim per putaran = %v", perRound)
	}
	if n := countP(t, pg.App, `SELECT count(DISTINCT to_hash) FROM email_log WHERE template = 'certificate_issued' AND status = 'sent'`); n != 300 {
		t.Fatalf("penerima sertifikat terkirim = %d, mau 300", n)
	}
	if n := countP(t, pg.App, `SELECT count(*) FROM email_log WHERE status <> 'sent'`); n != 0 {
		t.Fatalf("masih ada %d email belum terkirim", n)
	}
	certs, otps := 0, 0
	for _, raw := range tr.sent {
		switch {
		case strings.Contains(raw, "731905"):
			otps++
		case strings.Contains(raw, "Seminar Massal"):
			certs++
		}
	}
	if certs != 300 || otps != 1 {
		t.Fatalf("transport: sertifikat %d, OTP %d", certs, otps)
	}
}

// OTP yang ditunda karena kuota penuh lalu kedaluwarsa ditutup sebagai stale, bukan
// tercatat "ditunda" selamanya; code_enc dipertahankan selama masih ditunda.
func TestOTPDeferredThenStale(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	ns, tr, key := quotaService(t, pg.App, 5)
	// Jendela 1 jam penuh oleh 5 kiriman lain.
	if _, err := pg.App.Exec(ctx, `INSERT INTO email_log (id, template, status, created_at, sent_at)
		SELECT gen_random_uuid(), 'ticket_ready', 'sent', now(), now() - (i || ' minutes')::interval FROM generate_series(1, 5) i`); err != nil {
		t.Fatal(err)
	}
	user, codeID := uuid.New(), uuid.New()
	if _, err := pg.App.Exec(ctx, `INSERT INTO users (id, email, full_name) VALUES ($1::uuid, 'baru@kampus.ac.id', 'Baru')`, user.String()); err != nil {
		t.Fatal(err)
	}
	sealed, _ := authn.SealCode(key, codeID, "551177")
	if _, err := pg.App.Exec(ctx, `INSERT INTO auth_codes (id, user_id, purpose, code_mac, code_enc, expires_at)
		VALUES ($1::uuid, $2::uuid, 'verify', '\x00', $3, now() + interval '10 minutes')`, codeID.String(), user.String(), sealed); err != nil {
		t.Fatal(err)
	}
	msg := mq.Message{ID: "otp-x", Type: outbox.AuthVerificationReqd, Payload: map[string]any{"auth_code_id": codeID.String()}}
	err := ns.Handle(ctx, msg)
	wait, ok := mq.DeferWait(err)
	if !ok || wait > time.Minute || mq.Decide(err, mq.MaxAttempts) != mq.OutcomeDefer {
		t.Fatalf("OTP saat kuota penuh harus ditunda singkat: %v %v", wait, err)
	}
	if countP(t, pg.App, `SELECT count(*) FROM auth_codes WHERE id = $1::uuid AND code_enc IS NOT NULL`, codeID.String()) != 1 {
		t.Fatal("code_enc harus dipertahankan selama ditunda")
	}
	if countP(t, pg.App, `SELECT count(*) FROM email_log WHERE dedupe_key = $1 AND status = 'deferred'`, codeID.String()+":verify") != 1 {
		t.Fatal("email_log OTP harus deferred")
	}
	if _, err := pg.App.Exec(ctx, `UPDATE auth_codes SET expires_at = now() - interval '1 minute' WHERE id = $1::uuid`, codeID.String()); err != nil {
		t.Fatal(err)
	}
	if err := ns.Handle(ctx, msg); err != nil {
		t.Fatalf("OTP kedaluwarsa harus dilewati: %v", err)
	}
	if countP(t, pg.App, `SELECT count(*) FROM email_log WHERE dedupe_key = $1 AND status = 'suppressed' AND suppress_reason = 'stale'`,
		codeID.String()+":verify") != 1 || len(tr.sent) != 0 {
		t.Fatal("OTP basi harus ditutup stale tanpa dikirim")
	}
}

// account_exists dan google_linked: dedupe per hari (WIB) + ember 1/24 jam sendiri.
func TestAccountExistsDailyDedupe(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	ns, tr, _ := quotaService(t, pg.App, 200)
	user := uuid.New()
	if _, err := pg.App.Exec(ctx, `INSERT INTO users (id, email, full_name, email_verified_at) VALUES ($1::uuid, 'korban@kampus.ac.id', 'Korban', now())`,
		user.String()); err != nil {
		t.Fatal(err)
	}
	for i := range 5 { // register berulang dengan email korban
		if err := ns.Handle(ctx, mq.Message{ID: fmt.Sprintf("ae-%d", i), Type: outbox.AuthAccountExists,
			Payload: map[string]any{"user_id": user.String()}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(tr.sent) != 1 || countP(t, pg.App, `SELECT count(*) FROM email_log WHERE template = 'account_exists'`) != 1 {
		t.Fatalf("account_exists terkirim %d kali, mau 1 (dedupe harian)", len(tr.sent))
	}
	// Hari berikutnya tetapi masih dalam 24 jam: throttle kelas yang menahan.
	ns.Now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if err := ns.Handle(ctx, mq.Message{ID: "ae-besok", Type: outbox.AuthAccountExists, Payload: map[string]any{"user_id": user.String()}}); err != nil {
		t.Fatal(err)
	}
	if len(tr.sent) != 1 || countP(t, pg.App, `SELECT count(*) FROM email_log WHERE template = 'account_exists' AND suppress_reason = 'throttled'`) != 1 {
		t.Fatal("account_exists kedua dalam 24 jam harus throttled")
	}
	// Ember reset tidak tersentuh spam account_exists.
	res, err := ns.Mail.Send(ctx, mailer.Email{Template: mailer.TplReset, To: "korban@kampus.ac.id", DedupeKey: "rst-korban",
		Data: map[string]any{"Code": "123456", "Jam": "10.00"}})
	if err != nil || res.Status != mailer.StatusSent {
		t.Fatalf("reset korban harus tetap terkirim: %+v %v", res, err)
	}
}

func countP(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// fillHour mengisi jendela kuota 1 jam dengan n kiriman lain.
func fillHour(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO email_log (id, template, status, created_at, sent_at)
		SELECT gen_random_uuid(), 'ticket_ready', 'sent', now(), now() - (i || ' minutes')::interval FROM generate_series(1, $1::int) i`, n); err != nil {
		t.Fatal(err)
	}
}

// account_exists yang ditunda kuota sebelum tengah malam WIB dan diproses ulang
// sesudahnya memakai kunci dedupe tanggal pembuatan pesan: baris deferred yang
// sama diselesaikan, tidak ada baris deferred yang tertinggal.
func TestAccountExistsDeferredAcrossMidnightReusesKey(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	ns, tr, _ := quotaService(t, pg.App, 5)
	fillHour(t, pg.App, 5)
	user := uuid.New()
	if _, err := pg.App.Exec(ctx, `INSERT INTO users (id, email, full_name, email_verified_at) VALUES ($1::uuid, 'malam@kampus.ac.id', 'Malam', now())`,
		user.String()); err != nil {
		t.Fatal(err)
	}
	msg := mq.Message{ID: uuid.NewV7().String(), Type: outbox.AuthAccountExists, Payload: map[string]any{"user_id": user.String()}}
	if err := ns.Handle(ctx, msg); mq.Decide(err, mq.MaxAttempts) != mq.OutcomeDefer {
		t.Fatalf("account_exists saat kuota penuh harus ditunda: %v", err)
	}
	// Diproses ulang "keesokan hari" setelah kuota kosong.
	if _, err := pg.App.Exec(ctx, `DELETE FROM email_log WHERE template = 'ticket_ready'`); err != nil {
		t.Fatal(err)
	}
	ns.Now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if err := ns.Handle(ctx, msg); err != nil {
		t.Fatal(err)
	}
	if len(tr.sent) != 1 || countP(t, pg.App, `SELECT count(*) FROM email_log WHERE template = 'account_exists'`) != 1 ||
		countP(t, pg.App, `SELECT count(*) FROM email_log WHERE status = 'deferred'`) != 0 {
		t.Fatalf("account_exists: terkirim %d, baris deferred harus diselesaikan dengan kunci yang sama", len(tr.sent))
	}
}

// Jalur keluar awal (akun dihapus) menutup baris deferred-nya sebagai stale.
func TestAccountExistsErasedClosesDeferred(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	ns, tr, _ := quotaService(t, pg.App, 5)
	fillHour(t, pg.App, 5)
	user := uuid.New()
	if _, err := pg.App.Exec(ctx, `INSERT INTO users (id, email, full_name, email_verified_at) VALUES ($1::uuid, 'hapus@kampus.ac.id', 'Hapus', now())`,
		user.String()); err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{outbox.AuthAccountExists, outbox.AuthGoogleLinked} {
		if typ == outbox.AuthGoogleLinked {
			if _, err := pg.App.Exec(ctx, `INSERT INTO identities (user_id, provider, subject, email) VALUES ($1::uuid, 'google', 'sub-hapus', 'hapus@kampus.ac.id')`,
				user.String()); err != nil {
				t.Fatal(err)
			}
		}
		msg := mq.Message{ID: uuid.NewV7().String(), Type: typ, Payload: map[string]any{"user_id": user.String()}}
		if err := ns.Handle(ctx, msg); mq.Decide(err, mq.MaxAttempts) != mq.OutcomeDefer {
			t.Fatalf("%s saat kuota penuh harus ditunda: %v", typ, err)
		}
	}
	if _, err := pg.App.Exec(ctx, `UPDATE users SET erased_at = now() WHERE id = $1::uuid`, user.String()); err != nil {
		t.Fatal(err)
	}
	rows, err := pg.App.Query(ctx, `SELECT dedupe_key FROM email_log WHERE status = 'deferred'`)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		keys = append(keys, k)
	}
	rows.Close()
	if len(keys) != 2 {
		t.Fatalf("baris deferred = %v, mau 2", keys)
	}
	for _, typ := range []string{outbox.AuthAccountExists, outbox.AuthGoogleLinked} {
		// Pesan yang sama kembali dari antrean tunda; id lama tidak disimpan, jadi
		// cukup dibuat ulang dengan waktu yang sama (hari WIB sama).
		if err := ns.Handle(ctx, mq.Message{ID: uuid.NewV7().String(), Type: typ, Payload: map[string]any{"user_id": user.String()}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(tr.sent) != 0 || countP(t, pg.App, `SELECT count(*) FROM email_log WHERE status = 'deferred'`) != 0 ||
		countP(t, pg.App, `SELECT count(*) FROM email_log WHERE status = 'suppressed' AND suppress_reason = 'stale'`) != 2 {
		t.Fatal("akun yang dihapus: baris deferred harus ditutup stale tanpa dikirim")
	}
}

// ExpireDeferred menutup baris deferred yang melewati batas penundaan (pesan di
// DLQ) menjadi failed/defer_expired; baris yang masih baru dibiarkan, dan pesan
// yang dikirim ulang dari DLQ tetap terkirim.
func TestExpireDeferred(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	ns, tr, _ := quotaService(t, pg.App, 200)
	if _, err := pg.App.Exec(ctx, `INSERT INTO email_log (id, dedupe_key, template, to_masked, to_hash, status, suppress_reason, created_at) VALUES
		(gen_random_uuid(), 'lama', 'mailtest', 'x', 'x', 'deferred', 'max_sends', now() - interval '26 hours'),
		(gen_random_uuid(), 'baru', 'mailtest', 'x', 'x', 'deferred', 'global_quota', now() - interval '2 hours')`); err != nil {
		t.Fatal(err)
	}
	n, err := mailer.ExpireDeferred(ctx, pg.App, notify.DeferredExpireAfter)
	if err != nil || n != 1 {
		t.Fatalf("ExpireDeferred = %d %v, mau 1", n, err)
	}
	if countP(t, pg.App, `SELECT count(*) FROM email_log WHERE dedupe_key = 'lama' AND status = 'failed' AND suppress_reason = 'defer_expired'`) != 1 ||
		countP(t, pg.App, `SELECT count(*) FROM email_log WHERE dedupe_key = 'baru' AND status = 'deferred'`) != 1 {
		t.Fatal("hanya baris deferred yang melewati batas yang ditutup")
	}
	res, err := ns.Mail.Send(ctx, mailer.Email{Template: mailer.TplMailtest, To: "uji@kampus.ac.id", DedupeKey: "lama"})
	if err != nil || res.Status != mailer.StatusSent || len(tr.sent) != 1 {
		t.Fatalf("pesan dari DLQ setelah defer_expired harus terkirim: %+v %v", res, err)
	}
}

// mailtest saat kuota penuh menutup baris deferred-nya (kunci unik yang tidak
// pernah diulang) agar tidak dihitung email bermasalah selamanya.
func TestMailtestDeferredClosesRow(t *testing.T) {
	pg := testutil.Start(t)
	fillHour(t, pg.App, 5)
	env := map[string]string{"DATABASE_URL": pg.AppDSN, "MAIL_DELIVERY": "sink", "MAIL_SINK_ADDR": "127.0.0.1:1",
		"MAIL_FROM_ADDRESS": "noreply@kampus.ac.id", "MAIL_GLOBAL_PER_HOUR": "5", "PUBLIC_BASE_URL": "http://localhost:3017"}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	err := mailer.RunMailtestArgs(context.Background(), []string{"-to", "uji@kampus.ac.id"}, func(k string) string { return env[k] }, log)
	if err == nil || !strings.Contains(err.Error(), "ditunda") {
		t.Fatalf("mailtest saat kuota penuh harus melapor ditunda: %v", err)
	}
	if countP(t, pg.App, `SELECT count(*) FROM email_log WHERE template = 'mailtest' AND status = 'deferred'`) != 0 ||
		countP(t, pg.App, `SELECT count(*) FROM email_log WHERE template = 'mailtest' AND status = 'suppressed' AND suppress_reason = 'stale'`) != 1 {
		t.Fatal("baris mailtest yang ditunda harus ditutup")
	}
}
