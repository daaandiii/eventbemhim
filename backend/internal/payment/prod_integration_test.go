//go:build integration

package payment

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
)

func (e *env) outbox(typ, aggregateID string) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM outbox WHERE event_type = $1 AND aggregate_id = $2`, typ, aggregateID)
}

// post membuat attempt dengan body bebas dan kunci idempotensi tertentu.
func (e *env) post(user, reg string, body map[string]string, key string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do("POST", "/api/v1/registrations/"+reg+"/payments", user, body, map[string]string{"Idempotency-Key": key})
}

func problemCode(rec *httptest.ResponseRecorder) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

// CreatePendingRefund (API untuk jalur D/E): hanya PAID, idempoten per payment,
// catatan di refunds.reason_note (bukan audit/outbox), audit + outbox refund.created,
// lalu mark-completed mengemisi refund.completed.
func testCreatePendingRefundAPI(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v := e.pay(u, reg, "BRIVA")
	member := e.seedUser()
	actor := PanelActor(member, false)
	create := func(paymentID, reason, note string) (string, error) {
		var id string
		err := e.db.InTx(e.ctx, func(tx *db.Tx) error {
			var err error
			id, err = CreatePendingRefund(e.ctx, tx, paymentID, reason, note, actor)
			return err
		})
		return id, err
	}
	if _, err := create(v.ID, RefundReasonEventCancelled, ""); !errors.Is(err, ErrRefundNotPaid) {
		t.Fatalf("belum PAID: %v", err)
	}
	e.mustOK(e.callback(v.MerchantRef, "PAID", 0))
	for _, c := range []struct {
		id, reason, note string
		want             error
	}{
		{v.ID, RefundReasonProviderRefund, "", ErrRefundReason},
		{v.ID, "permintaan_peserta", "", ErrRefundReason},
		{v.ID, RefundReasonManual, "  ", ErrRefundNote},
		{v.ID, RefundReasonEventCancelled, strings.Repeat("x", MaxRefundNoteRunes+1), ErrRefundNote},
		{uuid.NewV7().String(), RefundReasonEventCancelled, "", ErrRefundPaymentNotFound},
		{"bukan-uuid", RefundReasonEventCancelled, "", ErrRefundPaymentNotFound},
	} {
		if _, err := create(c.id, c.reason, c.note); !errors.Is(err, c.want) {
			t.Fatalf("%s/%s: %v, mau %v", c.id, c.reason, err, c.want)
		}
	}
	// Galat pemanggil setelah CreatePendingRefund: semuanya ikut di-rollback.
	boom := errors.New("pemanggil gagal")
	outboxBefore := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'refund.created'`)
	err := e.db.InTx(e.ctx, func(tx *db.Tx) error {
		if _, err := CreatePendingRefund(e.ctx, tx, v.ID, RefundReasonEventCancelled, "", actor); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) || e.count(`SELECT count(*) FROM refunds WHERE payment_id = $1::uuid`, v.ID) != 0 ||
		e.count(`SELECT count(*) FROM outbox WHERE event_type = 'refund.created'`) != outboxBefore ||
		e.str(`SELECT COALESCE(refund_state, '-') FROM payments WHERE id = $1::uuid`, v.ID) != "-" {
		t.Fatalf("rollback: %v", err)
	}

	note := "Acara dibatalkan karena cuaca buruk"
	id, err := create(v.ID, RefundReasonEventCancelled, note)
	if err != nil {
		t.Fatal(err)
	}
	if e.str(`SELECT status || '|' || reason || '|' || reason_note || '|' || amount FROM refunds WHERE id = $1::uuid`, id) !=
		"pending|event_cancelled|"+note+"|25000" {
		t.Fatal("baris refund")
	}
	if e.str(`SELECT refund_state FROM payments WHERE id = $1::uuid`, v.ID) != "pending" || e.regStatus(reg) != "confirmed" {
		t.Fatal("refund_state pending; status registrasi tidak diubah")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'refund.created' AND entity_id = $1
		AND actor_type = 'user' AND actor_id = $2 AND source_system = 'panel'`, id, member) != 1 || e.outbox("refund.created", id) != 1 {
		t.Fatal("audit/outbox refund.created")
	}
	if p := e.str(`SELECT payload::text FROM outbox WHERE event_type = 'refund.created' AND aggregate_id = $1`, id); p != `{"refund_id": "`+id+`"}` {
		t.Fatalf("payload outbox hanya ID: %s", p)
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%cuaca%'`) != 0 {
		t.Fatal("catatan tidak boleh masuk audit")
	}
	// Idempoten: panggilan ulang (alasan lain) mengembalikan id yang sama tanpa efek baru.
	again, err := create(v.ID, RefundReasonDuplicatePayment, "lain")
	if err != nil || again != id || e.outbox("refund.created", id) != 1 ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'refund.created' AND entity_id = $1`, id) != 1 {
		t.Fatalf("idempoten: %s %v", again, err)
	}
	// Panel: reason_note ikut di daftar; mark-completed mengemisi refund.completed.
	rec := e.do("GET", "/api/v1/orgs/"+f.org+"/refunds?status=pending", member, nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"reason_note":"`+note+`"`) {
		t.Fatalf("daftar refund: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("POST", "/api/v1/orgs/"+f.org+"/refunds/"+id+"/mark-completed", member,
		map[string]string{"note": "Transfer 17/10"}, nil); rec.Code != http.StatusOK || e.outbox("refund.completed", id) != 1 {
		t.Fatalf("mark-completed: %d %s", rec.Code, rec.Body.String())
	}
	// manual wajib catatan; dengan catatan berhasil.
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	v2 := e.pay(u2, r2, "QRIS")
	e.mustOK(e.callback(v2.MerchantRef, "PAID", 0))
	if id2, err := create(v2.ID, RefundReasonManual, "Keputusan rapat panitia"); err != nil || id2 == "" ||
		e.str(`SELECT reason FROM refunds WHERE id = $1::uuid`, id2) != "manual" {
		t.Fatalf("manual: %v", err)
	}
	e.verifyAudit()
}

// Outbox payment.pending (CREATING -> UNPAID), payment.received (PAID yang
// mengonfirmasi, termasuk terlambat), refund.created (ganda/terlambat penuh),
// refund.completed (Tripay REFUND).
func testOutboxPaymentEvents(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(1)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v1 := e.pay(u, reg, "BRIVA")
	if e.outbox("payment.pending", v1.ID) != 1 {
		t.Fatal("payment.pending saat UNPAID")
	}
	if again := e.pay(u, reg, "BRIVA"); again.ID != v1.ID || e.outbox("payment.pending", v1.ID) != 1 {
		t.Fatal("double-click tidak mengemisi ulang")
	}
	v2 := e.pay(u, reg, "QRIS")
	if e.outbox("payment.pending", v2.ID) != 1 {
		t.Fatal("ganti metode: payment.pending untuk attempt baru")
	}
	for range 2 {
		e.mustOK(e.callback(v2.MerchantRef, "PAID", 0))
	}
	if e.outbox("payment.received", v2.ID) != 1 {
		t.Fatal("payment.received sekali untuk PAID yang mengonfirmasi")
	}
	e.mustOK(e.callback(v1.MerchantRef, "PAID", 0))
	dup := e.str(`SELECT id::text FROM refunds WHERE payment_id = $1::uuid`, v1.ID)
	if e.outbox("payment.received", v1.ID) != 0 || e.outbox("refund.created", dup) != 1 {
		t.Fatal("PAID ganda: refund.created, bukan payment.received")
	}
	// Kuota penuh (kapasitas 1 sudah terpakai u): PAID terlambat -> refund, tanpa payment.received.
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	v3 := e.pay(u2, r2, "BRIVA")
	e.exec(`UPDATE registrations SET status = 'expired', expired_at = now(), hold_until = NULL WHERE id = $1::uuid`, r2)
	e.mustOK(e.callback(v3.MerchantRef, "PAID", 0))
	late := e.str(`SELECT id::text FROM refunds WHERE payment_id = $1::uuid AND reason = 'late_payment_full'`, v3.ID)
	if e.outbox("refund.created", late) != 1 || e.outbox("payment.received", v3.ID) != 0 {
		t.Fatal("terlambat penuh")
	}
	// Terlambat tetapi kursi ada: diterima + payment.received.
	f2 := e.seedEvent(10)
	u3 := e.seedUser()
	r3 := e.seedReg(f2, u3)
	v4 := e.pay(u3, r3, "BRIVA")
	e.exec(`UPDATE registrations SET status = 'expired', expired_at = now(), hold_until = NULL WHERE id = $1::uuid`, r3)
	e.mustOK(e.callback(v4.MerchantRef, "PAID", 0))
	if e.regStatus(r3) != "confirmed" || e.outbox("payment.received", v4.ID) != 1 {
		t.Fatal("terlambat diterima")
	}
	// Tripay REFUND -> refund.completed.
	e.mustOK(e.callback(v4.MerchantRef, "REFUND", 0))
	done := e.str(`SELECT id::text FROM refunds WHERE payment_id = $1::uuid`, v4.ID)
	if e.outbox("refund.completed", done) != 1 {
		t.Fatal("refund.completed dari Tripay")
	}
	e.verifyAudit()
}

// BL-02: customer_phone opsional. Kanal tanpa kewajiban HP mengabaikannya (QRIS
// tetap 201 walau isinya bukan nomor); OVO memvalidasi lalu meneruskan ke Tripay
// tanpa menyimpan. Mode "*" tetap menyembunyikan OVO.
func testCustomerPhone(t *testing.T) {
	e := setup(t)
	e.svc.Cfg.ChannelsAllowlist = append(e.svc.Cfg.ChannelsAllowlist, "OVO")
	f := e.seedEvent(10)
	for _, phone := range []string{"0812 3456 7890", "bukan nomor"} {
		u := e.seedUser()
		reg := e.seedReg(f, u)
		rec := e.post(u, reg, map[string]string{"method": "QRIS", "customer_phone": phone}, uuid.NewV7().String())
		if rec.Code != http.StatusCreated || e.fake.LastCustomerPhone() != "" {
			t.Fatalf("QRIS + HP %q: %d %s (diteruskan %q)", phone, rec.Code, rec.Body.String(), e.fake.LastCustomerPhone())
		}
	}
	u := e.seedUser()
	reg := e.seedReg(f, u)
	if rec := e.post(u, reg, map[string]string{"method": "OVO"}, uuid.NewV7().String()); rec.Code != http.StatusUnprocessableEntity ||
		problemCode(rec) != "PHONE_REQUIRED" {
		t.Fatalf("OVO tanpa HP: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.post(u, reg, map[string]string{"method": "OVO", "customer_phone": "021-555-1234"}, uuid.NewV7().String()); rec.Code != http.StatusUnprocessableEntity ||
		problemCode(rec) != "INVALID_PHONE" {
		t.Fatalf("OVO HP salah: %d %s", rec.Code, rec.Body.String())
	}
	rec := e.post(u, reg, map[string]string{"method": "OVO", "customer_phone": "+62 812-3456-7890"}, uuid.NewV7().String())
	if rec.Code != http.StatusCreated || e.fake.LastCustomerPhone() != "081234567890" {
		t.Fatalf("OVO HP valid: %d %s (diteruskan %q)", rec.Code, rec.Body.String(), e.fake.LastCustomerPhone())
	}
	if e.count(`SELECT count(*) FROM payments p WHERE p.registration_id = $1::uuid AND row_to_json(p)::text LIKE '%34567890%'`, reg) != 0 ||
		e.count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%34567890%'`) != 0 ||
		e.count(`SELECT count(*) FROM outbox WHERE payload::text LIKE '%34567890%'`) != 0 {
		t.Fatal("nomor HP tidak boleh tersimpan")
	}
	e.svc.Cfg.ChannelsAllowAll = true
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	if rec := e.post(u2, r2, map[string]string{"method": "OVO", "customer_phone": "081234567890"}, uuid.NewV7().String()); rec.Code != http.StatusUnprocessableEntity ||
		problemCode(rec) != "METHOD_NOT_AVAILABLE" {
		t.Fatalf("mode *: OVO tetap disembunyikan: %d %s", rec.Code, rec.Body.String())
	}
	e.verifyAudit()
}

// BL-63: 401/403 -> 503 PAYMENT_UNAVAILABLE; 429 dicoba ulang lalu 503
// PAYMENT_BUSY; kunci yang sama untuk metode lain atau attempt gagal -> 409.
func testProviderErrorsAndKeyReuse(t *testing.T) {
	e := setup(t)
	old := rateLimitBackoff
	rateLimitBackoff = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}
	t.Cleanup(func() { rateLimitBackoff = old })
	// Fake membalas 429 dengan Retry-After: 1 (dua jeda = 2 dtk): batas create harus
	// lebih panjang agar hasilnya tidak bergantung pada balapan timer dan tenggat.
	e.svc.Cfg.CreateTimeout = 5 * time.Second
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)

	e.fake.SetCreateMode(tripaytest.CreateUnauthorized)
	rec := e.post(u, reg, map[string]string{"method": "BRIVA"}, "k-auth")
	if rec.Code != http.StatusServiceUnavailable || problemCode(rec) != "PAYMENT_UNAVAILABLE" ||
		e.count(`SELECT count(*) FROM payments WHERE registration_id = $1::uuid AND status = 'CREATE_FAILED'
			AND review_reason LIKE 'provider_auth_failed%'`, reg) != 1 {
		t.Fatalf("401: %d %s", rec.Code, rec.Body.String())
	}
	e.fake.SetCreateMode(tripaytest.CreateOK)
	for _, m := range []string{"BRIVA", "QRIS"} {
		if rec := e.post(u, reg, map[string]string{"method": m}, "k-auth"); rec.Code != http.StatusConflict ||
			problemCode(rec) != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("kunci lama %s: %d %s", m, rec.Code, rec.Body.String())
		}
	}
	rec = e.post(u, reg, map[string]string{"method": "BRIVA"}, "k-baru")
	if rec.Code != http.StatusCreated {
		t.Fatalf("kunci baru: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.post(u, reg, map[string]string{"method": "QRIS"}, "k-baru"); rec.Code != http.StatusConflict ||
		problemCode(rec) != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("kunci sukses dipakai metode lain: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.post(u, reg, map[string]string{"method": "BRIVA"}, "k-baru"); rec.Code != http.StatusOK {
		t.Fatalf("replay sah: %d", rec.Code)
	}

	// 429 sekali lalu sukses: dicoba ulang otomatis.
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	before := e.fake.Count("create")
	e.fake.SetRateLimited(1)
	if rec := e.post(u2, r2, map[string]string{"method": "QRIS"}, uuid.NewV7().String()); rec.Code != http.StatusCreated ||
		e.fake.Count("create") != before+2 {
		t.Fatalf("429 sekali: %d %s (%d panggilan)", rec.Code, rec.Body.String(), e.fake.Count("create")-before)
	}
	// 429 terus: 503 PAYMENT_BUSY + Retry-After, attempt CREATE_FAILED (tidak dihitung batas attempt).
	u3 := e.seedUser()
	r3 := e.seedReg(f, u3)
	e.fake.SetRateLimited(100)
	rec = e.post(u3, r3, map[string]string{"method": "QRIS"}, uuid.NewV7().String())
	e.fake.SetRateLimited(0)
	if rec.Code != http.StatusServiceUnavailable || problemCode(rec) != "PAYMENT_BUSY" || rec.Header().Get("Retry-After") != "30" ||
		e.count(`SELECT count(*) FROM payments WHERE registration_id = $1::uuid AND status = 'CREATE_FAILED'
			AND review_reason LIKE 'provider_rate_limited%'`, r3) != 1 {
		t.Fatalf("429 terus: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.post(u3, r3, map[string]string{"method": "QRIS"}, uuid.NewV7().String()); rec.Code != http.StatusCreated {
		t.Fatalf("setelah 429 reda: %d %s", rec.Code, rec.Body.String())
	}
	e.verifyAudit()
}

// BL-64: maksimal 3 attempt per registrasi (CREATE_FAILED tidak dihitung) dan
// total tahan kursi 3 jam sejak daftar.
func testAttemptLimits(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	e.pay(u, reg, "BRIVA")
	e.pay(u, reg, "QRIS")
	v3 := e.pay(u, reg, "BCAVA")
	rec := e.post(u, reg, map[string]string{"method": "BRIVA"}, uuid.NewV7().String())
	if rec.Code != http.StatusConflict || problemCode(rec) != "PAYMENT_ATTEMPTS_EXCEEDED" {
		t.Fatalf("attempt ke-4: %d %s", rec.Code, rec.Body.String())
	}
	if e.count(`SELECT count(*) FROM payments WHERE registration_id = $1::uuid`, reg) != 3 ||
		e.str(`SELECT (superseded_at IS NULL)::text FROM payments WHERE id = $1::uuid`, v3.ID) != "true" {
		t.Fatal("attempt aktif tidak boleh di-supersede saat batas tercapai")
	}
	// Metode sama dengan attempt aktif tetap dijawab (bukan attempt baru).
	if rec := e.post(u, reg, map[string]string{"method": "BCAVA"}, uuid.NewV7().String()); rec.Code != http.StatusOK {
		t.Fatalf("metode aktif: %d", rec.Code)
	}

	// Daftar 125 mnt lalu: sisa 40 mnt sebelum created_at + 2j45m.
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	e.exec(`UPDATE registrations SET created_at = now() - interval '125 minutes' WHERE id = $1::uuid`, r2)
	if rec := e.post(u2, r2, map[string]string{"method": "BRIVA"}, uuid.NewV7().String()); rec.Code != http.StatusConflict ||
		problemCode(rec) != "PAYMENT_WINDOW_TOO_SHORT" {
		t.Fatalf("BRIVA (min 60 mnt): %d %s", rec.Code, rec.Body.String())
	}
	v := e.pay(u2, r2, "QRIS")
	if e.str(`SELECT (p.expires_at <= r.created_at + interval '165 minutes' + interval '1 second'
			AND r.hold_until <= r.created_at + interval '180 minutes' + interval '1 second')::text
		FROM payments p JOIN registrations r ON r.id = p.registration_id WHERE p.id = $1::uuid`, v.ID) != "true" {
		t.Fatal("expires_at dan hold_until harus dipotong ke batas 3 jam")
	}
	// Daftar 170 mnt lalu: waktu habis.
	u3 := e.seedUser()
	r3 := e.seedReg(f, u3)
	e.exec(`UPDATE registrations SET created_at = now() - interval '170 minutes' WHERE id = $1::uuid`, r3)
	if rec := e.post(u3, r3, map[string]string{"method": "QRIS"}, uuid.NewV7().String()); rec.Code != http.StatusConflict ||
		problemCode(rec) != "PAYMENT_WINDOW_ENDED" {
		t.Fatalf("waktu habis: %d %s", rec.Code, rec.Body.String())
	}
	e.verifyAudit()
}

// BL-62: allowlist terisi menolak 403 dengan pencocokan alamat penuh; alamat
// dibaca dari X-Forwarded-For hanya bila datang lewat proxy tepercaya.
func testCallbackIPAllowlist(t *testing.T) {
	e := setup(t)
	e.svc.Cfg.CallbackIPAllowlist = []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32")}
	e.svc.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("172.30.17.0/24")}
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v := e.pay(u, reg, "QRIS")
	ftx, _ := e.fake.ByMerchantRef(v.MerchantRef)
	body, sig := tripaytest.BuildCallback(ftx, "PAID", 0, tripaytest.PrivateKey)
	send := func(remote, xff string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/payments/callback/tripay", bytes.NewReader(body))
		req.RemoteAddr = remote
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Callback-Event", "payment_status")
		req.Header.Set("X-Callback-Signature", sig)
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		return rec
	}
	for _, c := range [][2]string{{"203.0.113.8:4000", ""}, {"203.0.113.8:4000", "203.0.113.7"}, {"172.30.17.2:5000", "203.0.113.7, 198.51.100.1"}} {
		if rec := send(c[0], c[1]); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"success":false`) {
			t.Fatalf("%v: %d %s", c, rec.Code, rec.Body.String())
		}
	}
	if e.payStatus(v.ID) != StatusUnpaid || e.count(`SELECT count(*) FROM payment_callbacks WHERE merchant_ref = $1
		AND outcome = 'rejected' AND error = 'ip_not_allowed'`, v.MerchantRef) != 3 {
		t.Fatal("callback dari alamat lain harus ditolak dan tercatat")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment.callback_rejected' AND details->>'reason' = 'ip_not_allowed'`) < 1 {
		t.Fatal("audit penolakan IP")
	}
	if rec := send("172.30.17.2:5000", "198.51.100.1, 203.0.113.7"); rec.Code != http.StatusOK || e.payStatus(v.ID) != StatusPaid {
		t.Fatalf("lewat gateway tepercaya: %d %s", rec.Code, rec.Body.String())
	}
	e.verifyAudit()
}
