//go:build integration

package notify_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
	"github.com/daaandiii/eventbemhim/backend/internal/ticketing"
)

// prodEnv adalah fixture tes integrasi notifikasi siap produksi (BL-34, BL-41, BL-42, BL-75).
type prodEnv struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	d    *db.DB
	tr   *fakeTransport
	ns   *notify.Service
	cfg  mailer.Config
	log  *slog.Logger
	n    int
}

func newProdEnv(t *testing.T) *prodEnv {
	pg := testutil.Start(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	keys, err := audit.ParseKeys("k1:" + strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	e := &prodEnv{t: t, ctx: context.Background(), pool: pg.App, d: db.New(pg.App, audit.NewChain(keys, log), log), log: log}
	e.cfg = mailer.Config{Delivery: mailer.DeliverySink, FromName: "Eventbemhim", FromAddress: "noreply@kampus.ac.id",
		AppName: "Eventbemhim", PDPContact: "privasi@kampus.ac.id", PaymentMode: platform.PaymentModeSandbox, PerRecipient24h: 10}
	e.cfg.BaseURL, _ = platform.ParseBaseURL("https://bemhim.example.id")
	e.ns, e.tr = e.service(e.cfg)
	return e
}

func (e *prodEnv) service(cfg mailer.Config) (*notify.Service, *fakeTransport) {
	tr := &fakeTransport{}
	m := mailer.New(cfg, e.pool, e.log)
	m.Transport = tr
	return &notify.Service{Pool: e.pool, Mail: m, Cfg: cfg, Log: e.log, Now: time.Now}, tr
}

func (e *prodEnv) one(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(e.ctx, sql, args...).Scan(&s); err != nil {
		e.t.Fatalf("%v\n%s", err, sql)
	}
	return s
}

func (e *prodEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("%v\n%s", err, sql)
	}
}

func (e *prodEnv) count(sql string, args ...any) int {
	e.t.Helper()
	return countP(e.t, e.pool, sql, args...)
}

// uniq memberi akhiran unik untuk slug/email/kode.
func (e *prodEnv) uniq() int { e.n++; return e.n }

func (e *prodEnv) org(name string) string {
	n := e.uniq()
	return e.one(`INSERT INTO organizations (slug, name, short_code) VALUES ($1, $2, $3) RETURNING id::text`,
		"org-uji-"+strconv.Itoa(n), name, "OU"+strconv.Itoa(n))
}

func (e *prodEnv) event(org, title, status string) string {
	return e.one(`INSERT INTO events (org_id, title, venue, status, starts_at, ends_at, capacity, price_idr, published_at)
		VALUES ($1::uuid, $2, 'Aula A', $3, now() + interval '2 days', now() + interval '2 days 3 hours', 100, 25000, now())
		RETURNING id::text`, org, title, status)
}

func (e *prodEnv) user(name string) string {
	return e.one(`INSERT INTO users (email, full_name, email_verified_at) VALUES ($1, $2, now()) RETURNING id::text`,
		"peserta"+strconv.Itoa(e.uniq())+"@kampus.ac.id", name)
}

func (e *prodEnv) reg(event, org, user, status string) string {
	confirmed := "NULL"
	if status == "confirmed" {
		confirmed = "now()"
	}
	return e.one(`INSERT INTO registrations (event_id, org_id, user_id, status, amount_idr, confirmed_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 25000, `+confirmed+`) RETURNING id::text`, event, org, user, status)
}

// pay membuat attempt pembayaran Tripay; extra = kolom tambahan "kolom = nilai SQL".
func (e *prodEnv) pay(reg, event, org, status, method string, extra string) string {
	ref := "EBH-" + strings.ReplaceAll(uuid.New().String(), "-", "")
	id := e.one(`INSERT INTO payments (registration_id, event_id, org_id, merchant_ref, method, status, amount, fee_customer,
			total_amount, expires_at, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, 25000, 1500, 26500, now() + interval '60 minutes',
			now() - interval '15 minutes') RETURNING id::text`, reg, event, org, ref, method, status)
	if extra != "" {
		e.exec(`UPDATE payments SET `+extra+` WHERE id = $1::uuid`, id)
	}
	return id
}

func (e *prodEnv) handle(typ string, payload map[string]any) error {
	return e.handleWith(e.ns, typ, payload)
}

func (e *prodEnv) handleWith(ns *notify.Service, typ string, payload map[string]any) error {
	return ns.Handle(e.ctx, mq.Message{ID: uuid.NewV7().String(), Type: typ, Payload: payload})
}

// mustHandle memproses event dengan id pesan UUIDv7 berumur 2 menit (lewat jeda tenang).
func (e *prodEnv) mustHandle(typ string, payload map[string]any) {
	e.t.Helper()
	if err := e.ns.Handle(e.ctx, mq.Message{ID: oldV7(2 * time.Minute), Type: typ, Payload: payload}); err != nil {
		e.t.Fatalf("%s: %v", typ, err)
	}
}

// drain memproses semua baris outbox bertipe typ (seperti relay + consumer) dan
// mengembalikan payload-nya.
func (e *prodEnv) drain(typ string) []map[string]any {
	e.t.Helper()
	rows, err := e.pool.Query(e.ctx, `SELECT id::text, payload FROM outbox WHERE event_type = $1 AND published_at IS NULL
		ORDER BY created_at, id`, typ)
	if err != nil {
		e.t.Fatal(err)
	}
	type rec struct {
		id      string
		payload map[string]any
	}
	recs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rec, error) {
		var x rec
		var raw []byte
		err := r.Scan(&x.id, &raw)
		if err == nil {
			err = json.Unmarshal(raw, &x.payload)
		}
		return x, err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []map[string]any
	for _, r := range recs {
		if err := e.ns.Handle(e.ctx, mq.Message{ID: r.id, Type: typ, Payload: r.payload}); err != nil {
			e.t.Fatalf("%s %s: %v", typ, r.id, err)
		}
		e.exec(`UPDATE outbox SET published_at = now() WHERE id = $1::uuid`, r.id)
		out = append(out, r.payload)
	}
	return out
}

// sent mengembalikan email terkirim terakhir (MIME, baris lunak QP disatukan).
func sentText(tr *fakeTransport, i int) string {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if i < 0 {
		i += len(tr.sent)
	}
	if i < 0 || i >= len(tr.sent) {
		return ""
	}
	return strings.ReplaceAll(strings.ReplaceAll(tr.sent[i], "=\r\n", ""), "=\n", "")
}

func sentCount(tr *fakeTransport) int {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return len(tr.sent)
}

// oldV7 membuat UUIDv7 dengan stempel waktu d yang lalu (id outbox lama).
func oldV7(d time.Duration) string {
	u := uuid.NewV7()
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(time.Now().Add(-d).UnixMilli()))
	copy(u[:6], b[2:])
	return u.String()
}

func TestProductionNotifications(t *testing.T) {
	e := newProdEnv(t)
	t.Run("pembayaran", e.testPaymentEmails)
	t.Run("pengingat", e.testPaymentReminder)
	t.Run("refund", e.testRefundEmails)
	t.Run("perubahan_event", e.testEventChanged)
	t.Run("pembatalan_event", e.testEventCancelled)
	t.Run("status_dan_kirim_ulang", e.testStatusAndResend)
}

func (e *prodEnv) testPaymentEmails(t *testing.T) {
	e.t = t
	org := e.org("BEM Bayar")
	ev := e.event(org, "Seminar Bayar", "published")
	u1 := e.user("Budi Bayar")
	r1 := e.reg(ev, org, u1, "pending_payment")
	p1 := e.pay(r1, ev, org, "UNPAID", "BRIVA", `pay_code = '8808123456789012', checkout_url = 'https://tripay.co.id/checkout/DEV-T1'`)

	before := sentCount(e.tr)
	for range 2 {
		if err := e.handle(outbox.PaymentPending, map[string]any{"payment_id": p1}); err != nil {
			t.Fatal(err)
		}
	}
	if sentCount(e.tr) != before+1 {
		t.Fatalf("instruksi bayar harus tepat satu (dedupe), terkirim %d", sentCount(e.tr)-before)
	}
	mail := sentText(e.tr, -1)
	for _, want := range []string{"8808123456789012", "Rp26.500", "BRI Virtual Account", "https://tripay.co.id/checkout/DEV-T1",
		"https://bemhim.example.id/app/pendaftaran/" + r1} {
		if !strings.Contains(mail, want) {
			t.Fatalf("instruksi bayar tanpa %q:\n%s", want, mail)
		}
	}
	if e.count(`SELECT count(*) FROM email_log WHERE dedupe_key = $1 AND template = 'payment_pending' AND status = 'sent'
		AND registration_id = $2::uuid`, p1+":payment_pending", r1) != 1 {
		t.Fatal("email_log payment_pending tanpa registration_id")
	}

	// QRIS: gambar QR pembayaran inline dengan Content-ID khusus.
	r2 := e.reg(ev, org, e.user("Sari QRIS"), "pending_payment")
	p2 := e.pay(r2, ev, org, "UNPAID", "QRIS", `qr_string = '00020101021226670016COM.NOBUBANK.WWW01189360050300000898240214545001000000000303UMI51440014ID.CO.QRIS.WWW0215ID20232000000000303UMI5204541153033605405265005802ID5909TRIPAY QR6007Jakarta61051234562070703A016304ABCD'`)
	if err := e.handle(outbox.PaymentPending, map[string]any{"payment_id": p2}); err != nil {
		t.Fatal(err)
	}
	cidRe := regexp.MustCompile(`(?i)content-id:\s*<?` + regexp.QuoteMeta(mailer.QRPaymentContentID))
	if q := sentText(e.tr, -1); !strings.Contains(q, "cid:"+mailer.QRPaymentContentID) || !cidRe.MatchString(q) ||
		strings.Contains(q, "Kode bayar atau nomor virtual account") {
		t.Fatalf("instruksi QRIS:\n%s", q)
	}

	// Attempt yang sudah diganti attempt baru, atau MAIL_PAYMENT_PENDING=off: tanpa email.
	r3 := e.reg(ev, org, e.user("Tono Ganti"), "pending_payment")
	p3 := e.pay(r3, ev, org, "UNPAID", "BRIVA", `superseded_at = now()`)
	before = sentCount(e.tr)
	if err := e.handle(outbox.PaymentPending, map[string]any{"payment_id": p3}); err != nil {
		t.Fatal(err)
	}
	off, offTr := e.service(e.cfg)
	off.NoPaymentPending = true
	r4 := e.reg(ev, org, e.user("Wati Mati"), "pending_payment")
	p4 := e.pay(r4, ev, org, "UNPAID", "BRIVA", "")
	if err := e.handleWith(off, outbox.PaymentPending, map[string]any{"payment_id": p4}); err != nil {
		t.Fatal(err)
	}
	if sentCount(e.tr) != before || sentCount(offTr) != 0 {
		t.Fatal("attempt superseded / MAIL_PAYMENT_PENDING=off tidak boleh dikirimi instruksi")
	}

	// Pembayaran diterima: hanya PAID yang mengonfirmasi pendaftaran.
	e.exec(`UPDATE payments SET status = 'PAID', paid_at = now() WHERE id = $1::uuid`, p1)
	e.exec(`UPDATE registrations SET status = 'confirmed', confirmed_payment_id = $2::uuid, confirmed_at = now() WHERE id = $1::uuid`, r1, p1)
	if err := e.handle(outbox.PaymentReceived, map[string]any{"payment_id": p1}); err != nil {
		t.Fatal(err)
	}
	rec := sentText(e.tr, -1)
	ref := e.one(`SELECT merchant_ref FROM payments WHERE id = $1::uuid`, p1)
	if !strings.Contains(rec, "Nomor referensi: "+ref) || !strings.Contains(rec, "Total dibayar: Rp26.500") ||
		!strings.Contains(rec, "transaksi uji (sandbox)") || !strings.Contains(rec, "email terpisah") {
		t.Fatalf("pembayaran diterima:\n%s", rec)
	}
	// PAID ganda (pendaftaran sudah lunas lewat p1): tidak ada email "pembayaran diterima".
	dup := e.pay(r1, ev, org, "PAID", "BRIVA", `paid_at = now()`)
	before = sentCount(e.tr)
	if err := e.handle(outbox.PaymentReceived, map[string]any{"payment_id": dup}); err != nil {
		t.Fatal(err)
	}
	if sentCount(e.tr) != before {
		t.Fatal("PAID ganda tidak boleh mendapat email pembayaran diterima")
	}
	// Mode produksi: tanpa keterangan transaksi uji.
	prodCfg := e.cfg
	prodCfg.PaymentMode = platform.PaymentModeProduction
	prod, prodTr := e.service(prodCfg)
	e.exec(`DELETE FROM email_log WHERE dedupe_key = $1`, p1+":payment_received")
	if err := e.handleWith(prod, outbox.PaymentReceived, map[string]any{"payment_id": p1}); err != nil {
		t.Fatal(err)
	}
	if p := sentText(prodTr, -1); p == "" || strings.Contains(p, "transaksi uji") || strings.Contains(strings.ToLower(p), "sandbox") {
		t.Fatalf("pembayaran diterima produksi:\n%s", p)
	}
}

func (e *prodEnv) testPaymentReminder(t *testing.T) {
	e.t = t
	org := e.org("BEM Ingat")
	ev := e.event(org, "Seminar Ingat", "published")
	due := e.pay(e.reg(ev, org, e.user("Ani Ingat"), "pending_payment"), ev, org, "UNPAID", "BRIVA",
		`pay_code = '8808999', expires_at = now() + interval '25 minutes'`)
	young := e.pay(e.reg(ev, org, e.user("Baru Buat"), "pending_payment"), ev, org, "UNPAID", "BRIVA",
		`expires_at = now() + interval '25 minutes', created_at = now() - interval '2 minutes'`)
	late := e.pay(e.reg(ev, org, e.user("Hampir Habis"), "pending_payment"), ev, org, "UNPAID", "BRIVA",
		`expires_at = now() + interval '3 minutes'`)
	sim := e.pay(e.reg(ev, org, e.user("Demo Simulasi"), "pending_payment"), ev, org, "UNPAID", "BRIVA",
		`expires_at = now() + interval '25 minutes', simulated = true`)
	far := e.pay(e.reg(ev, org, e.user("Masih Lama"), "pending_payment"), ev, org, "UNPAID", "BRIVA",
		`expires_at = now() + interval '50 minutes'`)

	n, err := notify.EmitDueReminders(e.ctx, e.d, notify.DefaultReminderBefore, 100)
	if err != nil || n != 1 {
		t.Fatalf("pengingat dijadwalkan %d (err %v), mau 1", n, err)
	}
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'payment.reminder_due' AND payload->>'payment_id' = $1`, due) != 1 {
		t.Fatal("outbox payment.reminder_due tidak tepat untuk attempt yang jatuh tempo")
	}
	for _, id := range []string{young, late, sim, far} {
		if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'payment.reminder_due' AND payload->>'payment_id' = $1`, id) != 0 {
			t.Fatalf("attempt %s tidak boleh diingatkan", id)
		}
	}
	if n, err := notify.EmitDueReminders(e.ctx, e.d, notify.DefaultReminderBefore, 100); err != nil || n != 0 {
		t.Fatalf("pengingat kedua kali: %d %v", n, err)
	}
	before := sentCount(e.tr)
	e.drain(outbox.PaymentReminderDue)
	if sentCount(e.tr) != before+1 {
		t.Fatal("email pengingat tidak terkirim")
	}
	if m := sentText(e.tr, -1); !strings.Contains(m, "Pengingat: batas bayar") || !strings.Contains(m, "menit lagi") || !strings.Contains(m, "8808999") {
		t.Fatalf("email pengingat:\n%s", m)
	}
	// Sudah dibayar saat pengingat diproses: tidak dikirim.
	paid := e.pay(e.reg(ev, org, e.user("Cepat Bayar"), "pending_payment"), ev, org, "UNPAID", "BRIVA", `expires_at = now() + interval '20 minutes'`)
	if n, _ := notify.EmitDueReminders(e.ctx, e.d, notify.DefaultReminderBefore, 100); n != 1 {
		t.Fatalf("pengingat attempt kedua: %d", n)
	}
	e.exec(`UPDATE payments SET status = 'PAID' WHERE id = $1::uuid`, paid)
	before = sentCount(e.tr)
	e.drain(outbox.PaymentReminderDue)
	if sentCount(e.tr) != before {
		t.Fatal("pengingat untuk attempt yang sudah dibayar tidak boleh dikirim")
	}
	// Pengingat mati (0 menit).
	if n, err := notify.EmitDueReminders(e.ctx, e.d, 0, 100); err != nil || n != 0 {
		t.Fatalf("pengingat mati: %d %v", n, err)
	}
}

func (e *prodEnv) testRefundEmails(t *testing.T) {
	e.t = t
	org := e.org("BEM Refund")
	ev := e.event(org, "Seminar Refund", "published")
	e.exec(`UPDATE events SET contact_name = 'Rina', contact_whatsapp = '+6281234567890' WHERE id = $1::uuid`, ev)
	u := e.user("Dewi Refund")
	r := e.reg(ev, org, u, "confirmed")
	p1 := e.pay(r, ev, org, "PAID", "BRIVA", `paid_at = now()`)
	e.exec(`UPDATE registrations SET confirmed_payment_id = $2::uuid WHERE id = $1::uuid`, r, p1)
	refund := func(reason string) string {
		p := e.pay(r, ev, org, "PAID", "BRIVA", `paid_at = now()`)
		return e.one(`INSERT INTO refunds (payment_id, registration_id, event_id, org_id, amount, reason)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 25000, $5) RETURNING id::text`, p, r, ev, org, reason)
	}
	dup := refund("duplicate_payment")
	before := sentCount(e.tr)
	for range 2 {
		if err := e.handle(outbox.RefundCreated, map[string]any{"refund_id": dup}); err != nil {
			t.Fatal(err)
		}
	}
	if sentCount(e.tr) != before+1 {
		t.Fatal("refund_pending harus tepat satu")
	}
	m := sentText(e.tr, -1)
	for _, want := range []string{"pembayaran ganda", "Rp25.000", "Kontak panitia: Rina (WhatsApp +6281234567890)",
		"tidak perlu mengirim data rekening", "Panitia akan meninjau"} {
		if !strings.Contains(m, want) {
			t.Fatalf("refund_pending tanpa %q:\n%s", want, m)
		}
	}
	if strings.Contains(m, "akan dikembalikan") {
		t.Fatalf("refund_pending tidak boleh menjanjikan dana kembali:\n%s", m)
	}
	// Alasan manual (keputusan panitia, bukan pengecualian peserta): tanpa refund_pending.
	manual := refund("manual")
	before = sentCount(e.tr)
	if err := e.handle(outbox.RefundCreated, map[string]any{"refund_id": manual}); err != nil {
		t.Fatal(err)
	}
	if sentCount(e.tr) != before {
		t.Fatal("refund manual tidak mendapat refund_pending")
	}

	// Keputusan: dikembalikan.
	e.exec(`UPDATE refunds SET status = 'completed', method = 'manual_transfer', note = 'Ditransfer ke rekening asal',
		completed_at = now(), decided_at = now() WHERE id = $1::uuid`, dup)
	for range 2 {
		if err := e.handle(outbox.RefundCompleted, map[string]any{"refund_id": dup}); err != nil {
			t.Fatal(err)
		}
	}
	if sentCount(e.tr) != before+1 {
		t.Fatal("refund_completed harus tepat satu")
	}
	if m := sentText(e.tr, -1); !strings.Contains(m, "sudah dikembalikan") || !strings.Contains(m, "transfer manual oleh panitia") ||
		!strings.Contains(m, "Catatan panitia: Ditransfer ke rekening asal") {
		t.Fatalf("refund_completed dikembalikan:\n%s", m)
	}
	// refund.created yang baru diproses setelah keputusan: tidak ada email "dicatat untuk ditinjau".
	e.exec(`DELETE FROM email_log WHERE dedupe_key = $1`, dup+":refund_pending")
	before = sentCount(e.tr)
	if err := e.handle(outbox.RefundCreated, map[string]any{"refund_id": dup}); err != nil {
		t.Fatal(err)
	}
	if sentCount(e.tr) != before {
		t.Fatal("refund_pending basi tidak boleh dikirim")
	}

	// Keputusan: tidak dikembalikan (status declined, alasan di note; migrasi 00091 jalur B).
	late := refund("late_payment_full")
	e.exec(`UPDATE refunds SET status = 'declined', note = 'Peserta memilih memakai pembayaran untuk event berikutnya.',
		decided_at = now() WHERE id = $1::uuid`, late)
	if err := e.handle("refund.declined", map[string]any{"refund_id": late}); err != nil {
		t.Fatal(err)
	}
	if m := sentText(e.tr, -1); !strings.Contains(m, "memutuskan dana tidak dikembalikan") ||
		!strings.Contains(m, "Alasan: Peserta memilih memakai pembayaran") || strings.Contains(m, "Metode pengembalian") {
		t.Fatalf("refund_completed tidak dikembalikan:\n%s", m)
	}
	if e.count(`SELECT count(*) FROM email_log WHERE registration_id = $1::uuid AND template IN ('refund_pending', 'refund_completed')`, r) != 2 {
		t.Fatal("email refund tidak terhubung ke pendaftaran")
	}
}

func (e *prodEnv) testEventChanged(t *testing.T) {
	e.t = t
	org := e.org("BEM Ubah")
	ev := e.event(org, "Seminar Ubah", "published")
	rc := e.reg(ev, org, e.user("Ika Tiket"), "confirmed")
	if err := e.d.InTx(e.ctx, func(tx *db.Tx) error { _, err := ticketing.Issue(e.ctx, tx, uuid.MustParse(rc)); return err }); err != nil {
		t.Fatal(err)
	}
	rp := e.reg(ev, org, e.user("Joko Pending"), "pending_payment")
	cancelled := e.reg(ev, org, e.user("Kiki Batal"), "cancelled")
	e.exec(`UPDATE events SET venue = 'Aula B', starts_at = starts_at + interval '1 hour', ends_at = ends_at + interval '1 hour',
		version = 2 WHERE id = $1::uuid`, ev)
	emit := func(event, typ string, version int) {
		if err := e.d.InTx(e.ctx, func(tx *db.Tx) error {
			return tx.Emit(outbox.Event{Type: typ, AggregateType: "event", AggregateID: event,
				Payload: map[string]any{"event_id": event, "version": version}})
		}); err != nil {
			t.Fatal(err)
		}
	}
	emit(ev, outbox.EventRescheduled, 2)
	emit(ev, outbox.EventVenueChanged, 2)

	// Pesan baru: ditunda jeda tenang (tanpa fan-out).
	err := e.handle(outbox.EventRescheduled, map[string]any{"event_id": ev, "version": float64(2)})
	if w, ok := mq.DeferWait(err); !ok || w <= 0 || w > notify.ChangeSettle {
		t.Fatalf("perubahan baru harus ditunda jeda tenang: %v", err)
	}
	e.mustHandle(outbox.EventRescheduled, map[string]any{"event_id": ev, "version": float64(2)})
	e.mustHandle(outbox.EventVenueChanged, map[string]any{"event_id": ev, "version": float64(2)})
	if n := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'notify.event_changed' AND payload->>'event_id' = $1`, ev); n != 2 {
		t.Fatalf("fan-out perubahan = %d baris, mau 2 (aktif saja, satu per versi)", n)
	}
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'notify.event_changed' AND payload->>'registration_id' = $1`, cancelled) != 0 {
		t.Fatal("pendaftaran batal tidak boleh dikabari")
	}
	before := sentCount(e.tr)
	payloads := e.drain(outbox.NotifyEventChanged)
	if len(payloads) != 2 || sentCount(e.tr) != before+2 {
		t.Fatalf("email perubahan: %d pesan, %d email", len(payloads), sentCount(e.tr)-before)
	}
	for _, p := range payloads {
		ch, _ := p["changes"].([]any)
		if len(ch) != 2 {
			t.Fatalf("changes = %v, mau jadwal dan lokasi", p["changes"])
		}
	}
	var withTicket, pending string
	for i := before; i < before+2; i++ {
		m := sentText(e.tr, i)
		if !strings.Contains(m, "Perubahan jadwal dan lokasi") || !strings.Contains(m, "Tempat: Aula B") {
			t.Fatalf("email perubahan:\n%s", m)
		}
		if strings.Contains(m, rc) {
			withTicket = m
		}
		if strings.Contains(m, rp) {
			pending = m
		}
	}
	if !strings.Contains(withTicket, "tetap berlaku") || !strings.Contains(pending, "masih menunggu pembayaran") {
		t.Fatalf("varian email perubahan salah:\n%s\n---\n%s", withTicket, pending)
	}
	if e.count(`SELECT count(*) FROM email_log WHERE dedupe_key = $1 AND registration_id = $2::uuid`, rc+":event_changed:v2", rc) != 1 {
		t.Fatal("dedupe per versi/registration_id event_changed")
	}

	// Suntingan beruntun: v3 (lokasi) tergantikan v4 (jadwal) sebelum dikabarkan; v4 menggabungkan keduanya.
	emit(ev, outbox.EventVenueChanged, 3)
	emit(ev, outbox.EventRescheduled, 4)
	e.mustHandle(outbox.EventVenueChanged, map[string]any{"event_id": ev, "version": float64(3)})
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'notify.event_changed' AND published_at IS NULL`) != 0 {
		t.Fatal("versi yang tergantikan tidak boleh di-fan-out")
	}
	e.mustHandle(outbox.EventRescheduled, map[string]any{"event_id": ev, "version": float64(4)})
	got := e.drain(outbox.NotifyEventChanged)
	if len(got) != 2 {
		t.Fatalf("fan-out v4 = %d", len(got))
	}
	if ch, _ := got[0]["changes"].([]any); len(ch) != 2 {
		t.Fatalf("v4 harus menggabungkan lokasi (v3) dan jadwal (v4): %v", got[0]["changes"])
	}
	// v5 setelah v4 dikabarkan: hanya perubahannya sendiri.
	emit(ev, outbox.EventVenueChanged, 5)
	e.mustHandle(outbox.EventVenueChanged, map[string]any{"event_id": ev, "version": float64(5)})
	got = e.drain(outbox.NotifyEventChanged)
	if ch, _ := got[0]["changes"].([]any); len(ch) != 1 || ch[0] != notify.ChangeVenue {
		t.Fatalf("v5 = %v, mau hanya lokasi", got[0]["changes"])
	}
	if m := sentText(e.tr, -1); !strings.Contains(m, "Perubahan lokasi:") {
		t.Fatalf("subjek v5:\n%s", m)
	}

	// Event dibatalkan sebelum perubahan dikabarkan: tanpa fan-out.
	ev2 := e.event(org, "Seminar Batal Ubah", "cancelled")
	e.reg(ev2, org, e.user("Lia Batal"), "confirmed")
	emit(ev2, outbox.EventRescheduled, 2)
	e.mustHandle(outbox.EventRescheduled, map[string]any{"event_id": ev2, "version": float64(2)})
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'notify.event_changed' AND payload->>'event_id' = $1`, ev2) != 0 {
		t.Fatal("event batal tidak boleh dikabari perubahan")
	}
	if err := e.handle(outbox.EventRescheduled, map[string]any{"event_id": ev2}); !mq.IsPermanent(err) {
		t.Fatalf("tanpa version harus permanen: %v", err)
	}
}

func (e *prodEnv) testEventCancelled(t *testing.T) {
	e.t = t
	org := e.org("BEM Batal")
	ev := e.event(org, "Seminar Batal", "published")
	e.exec(`UPDATE events SET contact_email = 'panitia@bem-batal.ac.id' WHERE id = $1::uuid`, ev)
	rp := e.reg(ev, org, e.user("Mira Pending"), "pending_payment")
	rf := e.reg(ev, org, e.user("Nana Gratis"), "confirmed")
	rpaid := e.reg(ev, org, e.user("Oki Lunas"), "confirmed")
	pPaid := e.pay(rpaid, ev, org, "PAID", "BRIVA", `paid_at = now()`)
	e.exec(`UPDATE registrations SET confirmed_payment_id = $2::uuid WHERE id = $1::uuid`, rpaid, pPaid)
	ruser := e.reg(ev, org, e.user("Putri Mundur"), "cancelled")
	e.exec(`UPDATE registrations SET cancel_reason = 'user_cancelled' WHERE id = $1::uuid`, ruser)
	// Pembatalan seperti jalur D/BL-25: semua pendaftaran aktif -> cancelled(event_cancelled), refund untuk yang lunas.
	e.exec(`UPDATE registrations SET status = 'cancelled', cancel_reason = 'event_cancelled', cancelled_at = now()
		WHERE event_id = $1::uuid AND status IN ('pending_payment', 'confirmed')`, ev)
	e.exec(`INSERT INTO refunds (payment_id, registration_id, event_id, org_id, amount, reason)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 25000, 'event_cancelled')`, pPaid, rpaid, ev, org)
	e.exec(`UPDATE events SET status = 'cancelled', cancelled_at = now() WHERE id = $1::uuid`, ev)

	for range 2 {
		e.mustHandle(outbox.EventCancelled, map[string]any{"event_id": ev})
	}
	if n := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'notify.event_cancelled' AND payload->>'event_id' = $1`, ev); n != 3 {
		t.Fatalf("fan-out pembatalan = %d, mau 3 (tanpa yang mundur sendiri)", n)
	}
	before := sentCount(e.tr)
	e.drain(outbox.NotifyEventCancelled)
	if sentCount(e.tr) != before+3 {
		t.Fatalf("email pembatalan = %d", sentCount(e.tr)-before)
	}
	byReg := map[string]string{}
	for i := before; i < before+3; i++ {
		m := sentText(e.tr, i)
		for _, id := range []string{rp, rf, rpaid} {
			if strings.Contains(m, id) {
				byReg[id] = m
			}
		}
		if !strings.Contains(m, "Seminar Batal dibatalkan") || !strings.Contains(m, "Kontak panitia: panitia@bem-batal.ac.id") ||
			strings.Contains(m, "akan dikembalikan") {
			t.Fatalf("email pembatalan:\n%s", m)
		}
	}
	if !strings.Contains(byReg[rp], "Jangan melakukan pembayaran") || strings.Contains(byReg[rp], "tidak berlaku lagi") {
		t.Fatalf("pendaftar pending:\n%s", byReg[rp])
	}
	if !strings.Contains(byReg[rf], "tidak berlaku lagi") || strings.Contains(byReg[rf], "Pembayaran Anda sebesar") {
		t.Fatalf("peserta gratis:\n%s", byReg[rf])
	}
	if !strings.Contains(byReg[rpaid], "Pembayaran Anda sebesar Rp25.000 dicatat otomatis sebagai pengecualian") {
		t.Fatalf("peserta lunas:\n%s", byReg[rpaid])
	}
	// event.cancelled untuk event yang tidak batal: diabaikan.
	live := e.event(org, "Seminar Jalan", "published")
	e.reg(live, org, e.user("Rudi Jalan"), "confirmed")
	e.mustHandle(outbox.EventCancelled, map[string]any{"event_id": live})
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'notify.event_cancelled' AND payload->>'event_id' = $1`, live) != 0 {
		t.Fatal("event yang tidak batal tidak boleh di-fan-out")
	}
}

func (e *prodEnv) testStatusAndResend(t *testing.T) {
	e.t = t
	orgA, orgB := e.org("BEM Status"), e.org("HIM Lain")
	ev := e.event(orgA, "Seminar Status", "published")
	user := e.user("Sinta Status")
	reg := e.reg(ev, orgA, user, "confirmed")
	var ticket string
	if err := e.d.InTx(e.ctx, func(tx *db.Tx) (err error) { ticket, err = ticketing.Issue(e.ctx, tx, uuid.MustParse(reg)); return err }); err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE tickets SET pass_registered_at = now(), absensi_synced_version = version WHERE id = $1::uuid`, ticket)
	// Baris lama sebelum migrasi 00101 (tanpa registration_id): email tiket tertahan allowlist.
	e.exec(`INSERT INTO email_log (id, dedupe_key, template, to_masked, to_hash, status, suppress_reason)
		VALUES ($1::uuid, $2, 'ticket_ready', 's***@kampus.ac.id', 'h', 'suppressed', 'not_allowlisted')`,
		uuid.NewV7().String(), ticket+":ticket_ready")
	panitia := e.user("Panitia Status")
	p := &authn.Principal{UserID: uuid.MustParse(panitia), Role: "participant", Verified: true}
	inject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	rr := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.OrgMember: httpx.KetuaGuard(inject), httpx.Participant: inject,
		httpx.Admin: inject, httpx.Internal: inject})
	notify.Register(rr, deps.Deps{DB: e.d, Log: e.log, Clock: deps.SystemClock{}})
	call := func(method, path string) (int, map[string]any, http.Header) {
		t.Helper()
		rec := httptest.NewRecorder()
		rr.Router().ServeHTTP(rec, httptest.NewRequest(method, "/api/v1"+path, nil))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out, rec.Header()
	}
	base := "/orgs/" + orgA + "/registrations/" + reg + "/emails"
	code, out, _ := call("GET", base)
	tk, _ := out["ticket"].(map[string]any)
	rs, _ := out["ticket_resend"].(map[string]any)
	items, _ := out["items"].([]any)
	if code != 200 || tk["state"] != "suppressed" || tk["label"] != "Di luar allowlist SMTP" || tk["level"] != "warning" ||
		rs["allowed"] != true || len(items) != 1 {
		t.Fatalf("status awal: %d %v", code, out)
	}
	if it := items[0].(map[string]any); it["template"] != "ticket_ready" || it["to_masked"] != "s***@kampus.ac.id" || it["resend"] != false {
		t.Fatalf("item lama: %v", it)
	}
	if code, _, _ := call("GET", "/orgs/"+orgB+"/registrations/"+reg+"/emails"); code != 404 {
		t.Fatalf("org lain harus 404, dapat %d", code)
	}
	if code, _, _ := call("POST", "/orgs/"+orgB+"/registrations/"+reg+"/emails/ticket/resend"); code != 404 {
		t.Fatalf("kirim ulang org lain harus 404, dapat %d", code)
	}

	code, out, _ = call("POST", base+"/ticket/resend")
	if code != 202 || out["status"] != "queued" || out["used_24h"] != float64(1) || out["remaining_24h"] != float64(2) {
		t.Fatalf("kirim ulang: %d %v", code, out)
	}
	resendID, _ := out["resend_id"].(string)
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'notify.ticket_resend' AND payload->>'ticket_id' = $1
		AND payload->>'resend_id' = $2 AND payload->>'registration_id' = $3`, ticket, resendID, reg) != 1 {
		t.Fatal("outbox notify.ticket_resend tidak tepat")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = $1 AND entity_type = 'ticket' AND entity_id = $2
		AND org_id = $3::uuid AND subject_user_id = $4::uuid AND details->>'registration_id' = $5
		AND details_text NOT LIKE '%@%'`, notify.ActionTicketResend, ticket, orgA, user, reg) != 1 {
		t.Fatal("audit kirim ulang tidak tepat atau memuat PII")
	}
	code, out, hdr := call("POST", base+"/ticket/resend")
	if code != 429 || out["code"] != notify.ResendTooSoon || hdr.Get("Retry-After") == "" {
		t.Fatalf("kirim ulang beruntun harus 429: %d %v", code, out)
	}

	before := sentCount(e.tr)
	e.drain(outbox.NotifyTicketResend)
	if sentCount(e.tr) != before+1 {
		t.Fatal("email kirim ulang tidak terkirim")
	}
	if m := sentText(e.tr, -1); !strings.Contains(m, "Kirim ulang: Tiket Anda untuk Seminar Status") || !strings.Contains(m, "cid:"+mailer.QRContentID) {
		t.Fatalf("email kirim ulang:\n%s", m)
	}
	if e.count(`SELECT count(*) FROM email_log WHERE dedupe_key = $1 AND registration_id = $2::uuid AND status = 'sent'`,
		notify.ResendDedupeKey(ticket, resendID), reg) != 1 {
		t.Fatal("email_log kirim ulang")
	}
	code, out, _ = call("GET", base)
	tk, _ = out["ticket"].(map[string]any)
	rs, _ = out["ticket_resend"].(map[string]any)
	items, _ = out["items"].([]any)
	if code != 200 || tk["state"] != "sent" || rs["allowed"] != false || rs["code"] != notify.ResendTooSoon || rs["used_24h"] != float64(1) ||
		len(items) != 2 || items[0].(map[string]any)["resend"] != true {
		t.Fatalf("status setelah kirim ulang: %v", out)
	}

	// Tiket belum siap di gerbang dan pendaftaran tanpa tiket: 409.
	reg2 := e.reg(ev, orgA, e.user("Tari Belum"), "confirmed")
	if err := e.d.InTx(e.ctx, func(tx *db.Tx) error { _, err := ticketing.Issue(e.ctx, tx, uuid.MustParse(reg2)); return err }); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := call("POST", "/orgs/"+orgA+"/registrations/"+reg2+"/emails/ticket/resend"); code != 409 || out["code"] != notify.ResendTicketNotReady {
		t.Fatalf("tiket belum siap: %d %v", code, out)
	}
	reg3 := e.reg(ev, orgA, e.user("Umar Pending"), "pending_payment")
	if code, out, _ := call("POST", "/orgs/"+orgA+"/registrations/"+reg3+"/emails/ticket/resend"); code != 409 || out["code"] != notify.ResendNoTicket {
		t.Fatalf("tanpa tiket: %d %v", code, out)
	}
	code, out, _ = call("GET", "/orgs/"+orgA+"/registrations/"+reg2+"/emails")
	if tk, _ := out["ticket"].(map[string]any); code != 200 || tk["state"] != "waiting" {
		t.Fatalf("status tiket belum siap: %d %v", code, out)
	}
	if code, _, _ := call("GET", "/orgs/"+orgA+"/registrations/bukan-uuid/emails"); code != 404 {
		t.Fatalf("id rusak harus 404, dapat %d", code)
	}

	// Hapus akun (PDP): email_log tidak lagi terkait ke pendaftaran dan riwayat tidak ditampilkan.
	e.exec(`UPDATE users SET erased_at = now() WHERE id = $1::uuid`, user)
	if err := e.handle(outbox.UserErased, map[string]any{"user_id": user}); err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM email_log WHERE registration_id = $1::uuid`, reg) != 0 {
		t.Fatal("email_log masih terkait ke pendaftaran akun yang dihapus")
	}
	code, out, _ = call("GET", base)
	tk, _ = out["ticket"].(map[string]any)
	rs, _ = out["ticket_resend"].(map[string]any)
	items, _ = out["items"].([]any)
	if code != 200 || tk["state"] != "erased" || len(items) != 0 || rs["allowed"] != false || rs["code"] != notify.ResendErased {
		t.Fatalf("status setelah hapus akun: %d %v", code, out)
	}
}
