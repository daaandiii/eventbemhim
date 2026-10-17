//go:build integration

package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/ledger"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

const auditKey = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

type env struct {
	t    *testing.T
	ctx  context.Context
	db   *db.DB
	keys *audit.Keyring
	fake *tripaytest.Server
	svc  *Service
	h    http.Handler
	seq  atomic.Int64
}

// Satu Postgres untuk semua skenario (kontainer mahal): TestPaymentIntegration
// menjalankan subtes berurutan; data tiap subtes terpisah lewat org/event/user baru.
var pgInst *testutil.Postgres

func TestPaymentIntegration(t *testing.T) {
	pgInst = testutil.Start(t)
	t.Run("HappyPathAndReplay3x", testHappyPathAndReplay3x)
	t.Run("CallbackRejectsAndOrphan", testCallbackRejectsAndOrphan)
	t.Run("PaidAfterExpired", testPaidAfterExpired)
	t.Run("TwoPaidSameRegistrationAndMarkCompleted", testTwoPaidSameRegistrationAndMarkCompleted)
	t.Run("CreateTimeoutThenPaidAndLateTx2", testCreateTimeoutThenPaidAndLateTx2)
	t.Run("RefundBeforeAndAfterAttendance", testRefundBeforeAndAfterAttendance)
	t.Run("SweeperWhenTripayDown", testSweeperWhenTripayDown)
	t.Run("ExpiredCallbackThenHoldReemits", testExpiredCallbackThenHoldReemits)
	t.Run("ParallelNoDeadlock", testParallelNoDeadlock)
	// Siap produksi (paket B).
	t.Run("CreatePendingRefundAPI", testCreatePendingRefundAPI)
	t.Run("OutboxPaymentEvents", testOutboxPaymentEvents)
	t.Run("CustomerPhone", testCustomerPhone)
	t.Run("ProviderErrorsAndKeyReuse", testProviderErrorsAndKeyReuse)
	t.Run("AttemptLimits", testAttemptLimits)
	t.Run("CallbackIPAllowlist", testCallbackIPAllowlist)
	// Gelombang 2 paket B: panel refund, S&K, pembayaran manual, laporan keuangan.
	t.Run("RefundPanelDecisions", testRefundPanelDecisions)
	t.Run("TermsConsent", testTermsConsent)
	t.Run("ManualPaymentAndReceipts", testManualPaymentAndReceipts)
	t.Run("FinanceReportsAndPayout", testFinanceReportsAndPayout)
	// Gelombang 3 paket B: antrean perlu ditinjau, cek ulang EXPIRED, rekonsiliasi harian.
	t.Run("ReviewAmountMismatchHeld", testReviewAmountMismatchHeld)
	t.Run("ReviewRefundDismissGuards", testReviewRefundDismissGuards)
	t.Run("RecheckExpiredBackoff", testRecheckExpiredBackoff)
	t.Run("ReconcileDaily", testReconcileDaily)
}

// Callback EXPIRED datang saat hold masih berlaku: registrasi tetap
// pending_payment (peserta boleh membuat attempt baru). Saat hold habis,
// sweeper meng-expire registrasi dan mengemit ulang payment.expired agar
// consumer notify (berbasis state) mengirim email pembayaran kedaluwarsa.
func testExpiredCallbackThenHoldReemits(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v := e.pay(u, reg, "BRIVA")
	e.mustOK(e.callback(v.MerchantRef, "EXPIRED", 0))
	if e.payStatus(v.ID) != StatusExpired || e.regStatus(reg) != "pending_payment" {
		t.Fatalf("callback EXPIRED: %s %s", e.payStatus(v.ID), e.regStatus(reg))
	}
	q := `SELECT count(*) FROM outbox WHERE event_type = 'payment.expired' AND aggregate_id = $1`
	if n := e.count(q, v.ID); n != 1 {
		t.Fatalf("outbox payment.expired setelah callback: %d", n)
	}
	// Sweeper sebelum hold habis: tidak ada perubahan.
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.regStatus(reg) != "pending_payment" || e.count(q, v.ID) != 1 {
		t.Fatalf("sebelum hold habis: %s %d", e.regStatus(reg), e.count(q, v.ID))
	}
	e.exec(`UPDATE registrations SET hold_until = now() - interval '1 minute' WHERE id = $1::uuid`, reg)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.regStatus(reg) != "expired" {
		t.Fatalf("hold habis: %s", e.regStatus(reg))
	}
	if n := e.count(q, v.ID); n != 2 {
		t.Fatalf("outbox payment.expired setelah registrasi expired: %d", n)
	}
	// Registrasi tanpa attempt sama sekali: di-expire tanpa payment.expired.
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	e.exec(`UPDATE registrations SET hold_until = now() - interval '1 minute' WHERE id = $1::uuid`, r2)
	before := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'payment.expired'`)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.regStatus(r2) != "expired" || e.count(`SELECT count(*) FROM outbox WHERE event_type = 'payment.expired'`) != before {
		t.Fatalf("tanpa attempt: %s", e.regStatus(r2))
	}
	e.verifyAudit()
}

func setup(t *testing.T) *env {
	t.Helper()
	log := slog.New(slog.NewTextHandler(testWriter{t}, &slog.HandlerOptions{Level: slog.LevelWarn}))
	kr, err := audit.ParseKeys(auditKey)
	if err != nil {
		t.Fatal(err)
	}
	d := db.New(pgInst.App, audit.NewChain(kr, log), log)
	fake := tripaytest.New()
	t.Cleanup(fake.Close)
	base, _ := platform.ParseBaseURL("http://localhost:3017")
	cfg := ConfigFromEnv(func(string) string { return "" }, base)
	cfg.CreateTimeout, cfg.DetailTimeout = 2*time.Second, 2*time.Second
	cfg.ChannelsAllowlist = []string{"QRIS", "BRIVA", "BCAVA", "BNIVA"}
	svc := &Service{DB: d, Provider: &TripayProvider{C: fake.Client(10 * time.Second)}, Cfg: cfg, Log: log}
	e := &env{t: t, ctx: context.Background(), db: d, keys: kr, fake: fake, svc: svc}
	e.h = newRouter(svc)
	return e
}

func newRouter(s *Service) http.Handler {
	r := chi.NewRouter()
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			id := req.Header.Get("X-Test-User")
			if id == "" {
				httpx.Problem(w, req, http.StatusUnauthorized, "UNAUTHORIZED", "Perlu masuk.")
				return
			}
			req = req.WithContext(authn.WithPrincipal(req.Context(), &authn.Principal{UserID: uuid.MustParse(id)}))
			next.ServeHTTP(w, req)
		})
	}
	reg := httpx.NewRegistrar(r, map[httpx.Policy]httpx.Guard{httpx.Participant: guard, httpx.OrgMember: httpx.KetuaGuard(guard),
		httpx.Admin: guard, httpx.Internal: guard})
	Routes(reg, s)
	ledger.Register(reg, deps.Deps{DB: s.DB, Log: s.Log})
	if err := reg.CheckPolicies(); err != nil {
		panic(err)
	}
	return r
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Pool.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("exec %s: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.Pool.QueryRow(e.ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("count %s: %v", sql, err)
	}
	return n
}

func (e *env) str(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.db.Pool.QueryRow(e.ctx, sql, args...).Scan(&s); err != nil {
		e.t.Fatalf("query %s: %v", sql, err)
	}
	return s
}

type fixture struct {
	org, event string
}

func (e *env) seedEvent(capacity int) fixture {
	n := e.seq.Add(1)
	tag := strings.ReplaceAll(uuid.NewV7().String(), "-", "")[20:]
	var f fixture
	if err := e.db.Pool.QueryRow(e.ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ($1, $2, $3) RETURNING id::text`,
		"org-"+tag, "Org "+tag, fmt.Sprintf("T%s", strings.ToUpper(tag[:6]))).Scan(&f.org); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.Pool.QueryRow(e.ctx, `INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, price_idr, published_at)
		VALUES ($1::uuid, $2, 'published', now() + interval '2 days', now() + interval '2 days 3 hours', $3, 25000, now()) RETURNING id::text`,
		f.org, fmt.Sprintf("Seminar %d", n), capacity).Scan(&f.event); err != nil {
		e.t.Fatal(err)
	}
	return f
}

func (e *env) seedUser() string {
	var id string
	if err := e.db.Pool.QueryRow(e.ctx, `INSERT INTO users (email, full_name, email_verified_at) VALUES ($1, 'Peserta Uji', now()) RETURNING id::text`,
		"u-"+uuid.NewV7().String()+"@example.test").Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) seedReg(f fixture, user string) string {
	var id string
	if err := e.db.Pool.QueryRow(e.ctx, `INSERT INTO registrations (event_id, org_id, user_id, status, hold_until, amount_idr)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'pending_payment', now() + interval '15 minutes', 25000) RETURNING id::text`,
		f.event, f.org, user).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) do(method, path, user string, body any, hdr map[string]string) *httptest.ResponseRecorder {
	e.t.Helper()
	var rdr io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rdr = bytes.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rdr = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) pay(user, reg, method string) View {
	e.t.Helper()
	rec := e.do("POST", "/api/v1/registrations/"+reg+"/payments", user, map[string]string{"method": method},
		map[string]string{"Idempotency-Key": uuid.NewV7().String()})
	if rec.Code != http.StatusCreated && rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		e.t.Fatalf("create payment: %d %s", rec.Code, rec.Body.String())
	}
	var v View
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return v
}

func (e *env) callback(merchantRef, status string, delta int64) *httptest.ResponseRecorder {
	e.t.Helper()
	tx, ok := e.fake.ByMerchantRef(merchantRef)
	if !ok {
		e.t.Fatalf("transaksi %s tidak ada di fake", merchantRef)
	}
	body, sig := tripaytest.BuildCallback(tx, status, delta, tripaytest.PrivateKey)
	return e.do("POST", "/api/v1/payments/callback/tripay", "", body,
		map[string]string{"X-Callback-Event": "payment_status", "X-Callback-Signature": sig})
}

func (e *env) mustOK(rec *httptest.ResponseRecorder) {
	e.t.Helper()
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"success":true`) {
		e.t.Fatalf("callback: %d %s", rec.Code, rec.Body.String())
	}
}

func (e *env) regStatus(id string) string {
	return e.str(`SELECT status FROM registrations WHERE id = $1::uuid`, id)
}

func (e *env) payStatus(id string) string {
	return e.str(`SELECT status FROM payments WHERE id = $1::uuid`, id)
}

func (e *env) verifyAudit() {
	e.t.Helper()
	res, err := audit.Verify(e.ctx, e.db.Pool, e.keys)
	if err != nil {
		e.t.Fatal(err)
	}
	if res.FirstBrokenSeq != 0 {
		e.t.Fatalf("rantai audit rusak: %+v", res)
	}
}

func testHappyPathAndReplay3x(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v := e.pay(u, reg, "BRIVA")
	if v.Status != StatusUnpaid || v.Reference == nil || v.PayCode == nil || *v.TotalAmount != 25000+4250 {
		t.Fatalf("attempt: %+v", v)
	}
	// Idempoten: key sama -> attempt sama; double-click (key lain, metode sama) -> attempt aktif.
	rec := e.do("POST", "/api/v1/registrations/"+reg+"/payments", u, map[string]string{"method": "BRIVA"},
		map[string]string{"Idempotency-Key": "klik-2"})
	var v2 View
	_ = json.Unmarshal(rec.Body.Bytes(), &v2)
	if rec.Code != http.StatusOK || v2.ID != v.ID || e.fake.Count("create") != 1 {
		t.Fatalf("double-click: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("POST", "/api/v1/registrations/"+reg+"/payments", u, map[string]string{"method": "BRIVA"}, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("tanpa Idempotency-Key: %d", rec.Code)
	}
	if rec := e.do("POST", "/api/v1/registrations/"+reg+"/payments", e.seedUser(), map[string]string{"method": "BRIVA"},
		map[string]string{"Idempotency-Key": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("bukan pemilik: %d", rec.Code)
	}
	if e.str(`SELECT (hold_until > now() + interval '120 minutes')::text FROM registrations WHERE id = $1::uuid`, reg) != "true" {
		t.Fatal("hold harus diperpanjang ke expires_at + 15 mnt")
	}

	for range 3 {
		e.mustOK(e.callback(v.MerchantRef, "PAID", 0))
	}
	if e.regStatus(reg) != "confirmed" || e.payStatus(v.ID) != StatusPaid {
		t.Fatalf("status: %s %s", e.regStatus(reg), e.payStatus(v.ID))
	}
	if n := e.count(`SELECT count(*) FROM ledger_entries WHERE source_id = $1 AND kind = 'ticket_income'`, v.ID); n != 1 {
		t.Fatalf("ledger income: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM ledger_entries WHERE source_id = $1 AND kind = 'fee'`, v.ID); n != 0 {
		t.Fatalf("fee_merchant 0 tidak boleh dicatat: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'ticket.requested' AND aggregate_id = $1`, reg); n != 1 {
		t.Fatalf("outbox ticket.requested: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM payment_callbacks WHERE merchant_ref = $1`, v.MerchantRef); n != 3 {
		t.Fatalf("payment_callbacks: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM payment_callbacks WHERE merchant_ref = $1 AND outcome = 'duplicate'`, v.MerchantRef); n != 2 {
		t.Fatalf("duplikat: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment.paid' AND entity_id = $1`, v.ID); n != 1 {
		t.Fatalf("audit payment.paid: %d", n)
	}
	e.verifyAudit()
}

func testCallbackRejectsAndOrphan(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v := e.pay(u, reg, "QRIS")
	tx, _ := e.fake.ByMerchantRef(v.MerchantRef)
	body, _ := tripaytest.BuildCallback(tx, "PAID", 0, tripaytest.PrivateKey)
	rec := e.do("POST", "/api/v1/payments/callback/tripay", "", body,
		map[string]string{"X-Callback-Event": "payment_status", "X-Callback-Signature": strings.Repeat("ab", 32)})
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("signature salah: %d %s", rec.Code, rec.Body.String())
	}
	if e.payStatus(v.ID) != StatusUnpaid {
		t.Fatal("signature salah tidak boleh mengubah status")
	}
	if n := e.count(`SELECT count(*) FROM payment_callbacks WHERE signature_valid = false AND outcome = 'rejected' AND payload = '{}'::jsonb`); n < 1 {
		t.Fatalf("callback invalid harus tercatat: %d", n)
	}
	// Nominal salah: 200 (tidak di-retry), tidak dikonfirmasi, needs_review.
	e.mustOK(e.callback(v.MerchantRef, "PAID", -1000))
	if e.payStatus(v.ID) != StatusUnpaid || e.regStatus(reg) != "pending_payment" ||
		e.str(`SELECT review_reason FROM payments WHERE id = $1::uuid`, v.ID) != "amount_mismatch" {
		t.Fatal("nominal salah harus ditandai, bukan dikonfirmasi")
	}
	// merchant_ref tak dikenal: 200 + orphan.
	orphan := tripaytest.Tx{Reference: "DEV-ORPHAN", MerchantRef: NewMerchantRef(), Method: "QRIS", Price: 25000, FeeCustomer: 925}
	ob, osig := tripaytest.BuildCallback(orphan, "PAID", 0, tripaytest.PrivateKey)
	rec = e.do("POST", "/api/v1/payments/callback/tripay", "", ob, map[string]string{"X-Callback-Event": "payment_status", "X-Callback-Signature": osig})
	e.mustOK(rec)
	if e.str(`SELECT outcome FROM payment_callbacks WHERE merchant_ref = $1`, orphan.MerchantRef) != "orphan" {
		t.Fatal("orphan harus tercatat")
	}
	// Event lain -> 400.
	rec = e.do("POST", "/api/v1/payments/callback/tripay", "", ob, map[string]string{"X-Callback-Event": "other", "X-Callback-Signature": osig})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("event lain: %d", rec.Code)
	}
	e.verifyAudit()
}

// PAID setelah expired: kursi masih ada -> confirmed + payment.late_accepted;
// kursi penuh -> refunds(late_payment_full). Keduanya tetap tercatat di ledger.
func testPaidAfterExpired(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(1)
	u1 := e.seedUser()
	r1 := e.seedReg(f, u1)
	v1 := e.pay(u1, r1, "BRIVA")
	e.exec(`UPDATE payments SET status = 'EXPIRED' WHERE id = $1::uuid`, v1.ID)
	e.exec(`UPDATE registrations SET status = 'expired', expired_at = now(), hold_until = NULL WHERE id = $1::uuid`, r1)
	e.mustOK(e.callback(v1.MerchantRef, "PAID", 0))
	if e.regStatus(r1) != "confirmed" {
		t.Fatalf("kursi ada: %s", e.regStatus(r1))
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment.late_accepted' AND entity_id = $1`, r1); n != 1 {
		t.Fatalf("audit late_accepted: %d", n)
	}

	// Event kedua kapasitas 1: u2 expired, u3 mengambil kursi, lalu PAID u2 -> refund.
	f2 := e.seedEvent(1)
	u2, u3 := e.seedUser(), e.seedUser()
	r2 := e.seedReg(f2, u2)
	v2 := e.pay(u2, r2, "BRIVA")
	e.exec(`UPDATE registrations SET status = 'expired', expired_at = now(), hold_until = NULL WHERE id = $1::uuid`, r2)
	r3 := e.seedReg(f2, u3)
	e.mustOK(e.callback(v2.MerchantRef, "PAID", 0))
	if e.regStatus(r2) != "expired" || e.regStatus(r3) != "pending_payment" {
		t.Fatalf("kursi penuh: %s %s", e.regStatus(r2), e.regStatus(r3))
	}
	if e.str(`SELECT reason FROM refunds WHERE payment_id = $1::uuid`, v2.ID) != "late_payment_full" {
		t.Fatal("refund late_payment_full")
	}
	if e.count(`SELECT count(*) FROM ledger_entries WHERE source_id = $1 AND kind = 'ticket_income'`, v2.ID) != 1 {
		t.Fatal("PAID terverifikasi wajib tercatat di ledger")
	}
	e.verifyAudit()
}

// Dua PAID untuk registrasi yang sama (ganti metode) -> PAID kedua jadi
// refunds(duplicate_payment); lalu panitia menandai refund selesai.
func testTwoPaidSameRegistrationAndMarkCompleted(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v1 := e.pay(u, reg, "BRIVA")
	v2 := e.pay(u, reg, "QRIS") // ganti metode: v1 superseded
	if v2.Warning == "" || e.str(`SELECT (superseded_at IS NOT NULL)::text FROM payments WHERE id = $1::uuid`, v1.ID) != "true" {
		t.Fatalf("ganti metode: %+v", v2)
	}
	e.mustOK(e.callback(v2.MerchantRef, "PAID", 0))
	e.mustOK(e.callback(v1.MerchantRef, "PAID", 0))
	if e.regStatus(reg) != "confirmed" || e.str(`SELECT confirmed_payment_id::text FROM registrations WHERE id = $1::uuid`, reg) != v2.ID {
		t.Fatal("confirmed lewat attempt pertama yang PAID")
	}
	refundID := e.str(`SELECT id::text FROM refunds WHERE payment_id = $1::uuid AND reason = 'duplicate_payment' AND status = 'pending'`, v1.ID)
	if e.count(`SELECT count(*) FROM ledger_entries WHERE kind = 'ticket_income' AND source_id IN ($1, $2)`, v1.ID, v2.ID) != 2 {
		t.Fatal("dua PAID = dua pemasukan")
	}

	// Panel: daftar refund, catatan wajib, tandai selesai -> reversal + audit.
	member := e.seedUser()
	rec := e.do("GET", "/api/v1/orgs/"+f.org+"/refunds?status=pending", member, nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), refundID) {
		t.Fatalf("refunds: %d %s", rec.Code, rec.Body.String())
	}
	path := "/api/v1/orgs/" + f.org + "/refunds/" + refundID + "/mark-completed"
	if rec := e.do("POST", path, member, map[string]string{"note": " "}, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("catatan wajib: %d", rec.Code)
	}
	if rec := e.do("POST", path, member, map[string]string{"note": "Transfer BCA 17/10"}, nil); rec.Code != http.StatusOK {
		t.Fatalf("mark-completed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("POST", path, member, map[string]string{"note": "lagi"}, nil); rec.Code != http.StatusConflict {
		t.Fatalf("mark-completed ulang: %d", rec.Code)
	}
	income := e.str(`SELECT id::text FROM ledger_entries WHERE kind = 'ticket_income' AND source_id = $1`, v1.ID)
	if e.count(`SELECT count(*) FROM ledger_entries WHERE kind = 'refund' AND direction = 'out' AND reverses_entry_id = $1::uuid AND source_id = $2`,
		income, refundID) != 1 {
		t.Fatal("reversal ledger refund")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'refund.completed' AND entity_id = $1`, refundID) != 1 {
		t.Fatal("audit refund.completed")
	}
	// Ringkasan & ekspor CSV.
	rec = e.do("GET", "/api/v1/orgs/"+f.org+"/ledger", member, nil, nil)
	var lr struct {
		Summary ledger.Summary `json:"summary"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &lr)
	if rec.Code != http.StatusOK || lr.Summary.In != 50000 || lr.Summary.Out != 25000 || lr.Summary.Net != 25000 {
		t.Fatalf("ledger: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do("POST", "/api/v1/orgs/"+f.org+"/ledger/expense", member, map[string]any{"amount": 5000, "description": "=cmd|' /C calc'!A0", "event_id": f.event}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expense: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do("GET", "/api/v1/orgs/"+f.org+"/ledger/export", member, nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "'=cmd") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	e.verifyAudit()
}

// Create timeout -> attempt tetap CREATING; PAID datang untuk attempt CREATING
// -> confirmed; tx2 yang terlambat tidak menurunkan status PAID.
func testCreateTimeoutThenPaidAndLateTx2(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	e.svc.Cfg.CreateTimeout = 200 * time.Millisecond
	e.fake.Delay = time.Second
	e.fake.SetCreateMode(tripaytest.CreateTimeout)
	rec := e.do("POST", "/api/v1/registrations/"+reg+"/payments", u, map[string]string{"method": "BRIVA"},
		map[string]string{"Idempotency-Key": "timeout-1"})
	var v View
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	if rec.Code != http.StatusAccepted || v.Status != StatusCreating {
		t.Fatalf("timeout: %d %s", rec.Code, rec.Body.String())
	}
	e.fake.SetCreateMode(tripaytest.CreateOK)
	e.mustOK(e.callback(v.MerchantRef, "PAID", 0))
	if e.payStatus(v.ID) != StatusPaid || e.regStatus(reg) != "confirmed" {
		t.Fatalf("PAID untuk CREATING: %s %s", e.payStatus(v.ID), e.regStatus(reg))
	}
	// tx2 terlambat.
	ftx, _ := e.fake.ByMerchantRef(v.MerchantRef)
	err := e.db.InTx(e.ctx, func(tx *db.Tx) error {
		r, err := lockReg(e.ctx, tx, reg)
		if err != nil {
			return err
		}
		p, err := lockPayment(e.ctx, tx, v.ID)
		if err != nil {
			return err
		}
		return e.svc.storeCreated(e.ctx, tx, r, p, &Txn{Reference: ftx.Reference, Status: StatusUnpaid, PayCode: "123"}, UserActor(u), "create")
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.payStatus(v.ID) != StatusPaid {
		t.Fatalf("tx2 terlambat menurunkan status: %s", e.payStatus(v.ID))
	}
	if e.outbox("payment.pending", v.ID) != 0 || e.outbox("payment.received", v.ID) != 1 {
		t.Fatal("CREATING langsung PAID: tanpa payment.pending, satu payment.received")
	}

	// Rekonsiliasi: CREATING tanpa callback -> sweeper menemukan lewat merchant_ref -> UNPAID.
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	e.fake.SetCreateMode(tripaytest.CreateTimeout)
	rec = e.do("POST", "/api/v1/registrations/"+r2+"/payments", u2, map[string]string{"method": "BCAVA"},
		map[string]string{"Idempotency-Key": "timeout-2"})
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	e.fake.SetCreateMode(tripaytest.CreateOK)
	e.exec(`UPDATE payments SET next_check_at = now() - interval '1 second' WHERE id = $1::uuid`, v.ID)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.payStatus(v.ID) != StatusUnpaid || e.str(`SELECT COALESCE(provider_ref, '') FROM payments WHERE id = $1::uuid`, v.ID) == "" {
		t.Fatalf("rekonsiliasi: %s", e.payStatus(v.ID))
	}
	if e.outbox("payment.pending", v.ID) != 1 {
		t.Fatal("rekonsiliasi CREATING -> UNPAID mengemisi payment.pending")
	}
	// 4xx -> CREATE_FAILED.
	u3 := e.seedUser()
	r3 := e.seedReg(f, u3)
	e.fake.SetCreateMode(tripaytest.CreateReject)
	rec = e.do("POST", "/api/v1/registrations/"+r3+"/payments", u3, map[string]string{"method": "BRIVA"},
		map[string]string{"Idempotency-Key": "reject-1"})
	if rec.Code != http.StatusBadGateway || e.count(`SELECT count(*) FROM payments WHERE registration_id = $1::uuid AND status = 'CREATE_FAILED'`, r3) != 1 {
		t.Fatalf("reject: %d %s", rec.Code, rec.Body.String())
	}
	e.verifyAudit()
}

func (e *env) seedTicket(f fixture, reg, user, status string) string {
	code := strings.Repeat("A", 24) + strings.ToUpper(strings.ReplaceAll(uuid.NewV7().String(), "-", "")[24:32])
	code = strings.Map(func(r rune) rune {
		if strings.ContainsRune("ILOU", r) {
			return 'X'
		}
		return r
	}, code)
	short := code[24:32]
	var id string
	if err := e.db.Pool.QueryRow(e.ctx, `INSERT INTO tickets (registration_id, event_id, org_id, user_id, code, short_code, status, used_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, CASE WHEN $7 = 'used' THEN now() END) RETURNING id::text`,
		reg, f.event, f.org, user, code, short, status).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// REFUND sebelum hadir -> registrasi refunded + tiket void + ticket.revoked;
// sesudah hadir -> registrasi tetap confirmed + needs_review.
func testRefundBeforeAndAfterAttendance(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u1 := e.seedUser()
	r1 := e.seedReg(f, u1)
	v1 := e.pay(u1, r1, "BRIVA")
	e.mustOK(e.callback(v1.MerchantRef, "PAID", 0))
	t1 := e.seedTicket(f, r1, u1, "issued")
	e.mustOK(e.callback(v1.MerchantRef, "REFUND", 0))
	e.mustOK(e.callback(v1.MerchantRef, "REFUND", 0)) // replay REFUND: 1 efek
	if e.regStatus(r1) != "refunded" || e.payStatus(v1.ID) != StatusRefund ||
		e.str(`SELECT status FROM tickets WHERE id = $1::uuid`, t1) != "void" {
		t.Fatalf("refund sebelum hadir: %s %s", e.regStatus(r1), e.payStatus(v1.ID))
	}
	if e.count(`SELECT count(*) FROM outbox WHERE event_type = 'ticket.revoked' AND aggregate_id = $1`, t1) != 1 {
		t.Fatal("outbox ticket.revoked")
	}
	if e.str(`SELECT status FROM refunds WHERE payment_id = $1::uuid`, v1.ID) != "completed" ||
		e.count(`SELECT count(*) FROM ledger_entries WHERE kind = 'refund' AND source_type = 'refund'
			AND reverses_entry_id = (SELECT id FROM ledger_entries WHERE kind = 'ticket_income' AND source_id = $1)`, v1.ID) != 1 {
		t.Fatal("refund completed + reversal ledger")
	}

	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	v2 := e.pay(u2, r2, "BRIVA")
	e.mustOK(e.callback(v2.MerchantRef, "PAID", 0))
	t2 := e.seedTicket(f, r2, u2, "used")
	e.mustOK(e.callback(v2.MerchantRef, "REFUND", 0))
	if e.regStatus(r2) != "confirmed" || e.str(`SELECT status FROM tickets WHERE id = $1::uuid`, t2) != "used" ||
		e.str(`SELECT review_reason FROM payments WHERE id = $1::uuid`, v2.ID) != "refund_after_attendance" {
		t.Fatalf("refund sesudah hadir: %s", e.regStatus(r2))
	}
	e.verifyAudit()
}

// Sweeper saat Tripay down: attempt UNPAID tidak diubah dan registrasi tidak
// di-expire selama masih ada attempt aktif; lewat batas keras -> EXPIRED +
// needs_review, lalu registrasi di-expire.
func testSweeperWhenTripayDown(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v := e.pay(u, reg, "BRIVA")
	e.fake.SetDown(true)
	e.exec(`UPDATE payments SET expires_at = now() - interval '10 minutes', next_check_at = now() - interval '1 second' WHERE id = $1::uuid`, v.ID)
	e.exec(`UPDATE registrations SET hold_until = now() - interval '1 minute' WHERE id = $1::uuid`, reg)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.payStatus(v.ID) != StatusUnpaid || e.regStatus(reg) != "pending_payment" {
		t.Fatalf("Tripay down: %s %s", e.payStatus(v.ID), e.regStatus(reg))
	}
	if e.str(`SELECT (next_check_at > now() + interval '4 minutes')::text FROM payments WHERE id = $1::uuid`, v.ID) != "true" {
		t.Fatal("UNPAID setelah kedaluwarsa dicek lagi 5 mnt")
	}
	e.exec(`UPDATE payments SET expires_at = now() - interval '61 minutes', next_check_at = now() - interval '1 second' WHERE id = $1::uuid`, v.ID)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.payStatus(v.ID) != StatusExpired || e.str(`SELECT review_reason FROM payments WHERE id = $1::uuid`, v.ID) != "provider_unreachable" {
		t.Fatalf("batas keras: %s", e.payStatus(v.ID))
	}
	if e.regStatus(reg) != "expired" {
		t.Fatalf("registrasi tanpa attempt aktif harus expired: %s", e.regStatus(reg))
	}
	// expireHard + ExpireRegistrations (emit ulang agar email berbasis state terkirim; notify dedupe per payment).
	if n := e.count(`SELECT count(*) FROM outbox WHERE event_type = 'payment.expired' AND aggregate_id = $1`, v.ID); n != 2 {
		t.Fatalf("outbox payment.expired: %d", n)
	}
	// Tripay pulih: status EXPIRED dari detail -> diterapkan via sweeper.
	e.fake.SetDown(false)
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	v2 := e.pay(u2, r2, "BRIVA")
	e.fake.SetStatus(*v2.Reference, "EXPIRED")
	e.exec(`UPDATE payments SET next_check_at = now() - interval '1 second' WHERE id = $1::uuid`, v2.ID)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.payStatus(v2.ID) != StatusExpired {
		t.Fatalf("detail EXPIRED: %s", e.payStatus(v2.ID))
	}
	e.verifyAudit()
}

// Callback, cek status, dan sweeper berjalan paralel tanpa deadlock dan tanpa
// efek ganda.
func testParallelNoDeadlock(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(100)
	type att struct {
		user, reg string
		v         View
	}
	var atts []att
	for range 12 {
		u := e.seedUser()
		r := e.seedReg(f, u)
		atts = append(atts, att{u, r, e.pay(u, r, "BRIVA")})
	}
	for _, a := range atts {
		e.fake.SetStatus(*a.v.Reference, "PAID")
	}
	e.exec(`UPDATE payments SET next_check_at = now() - interval '1 second' WHERE event_id = $1::uuid`, f.event)
	var wg sync.WaitGroup
	errs := make(chan string, 200)
	for _, a := range atts {
		for range 3 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if rec := e.callback(a.v.MerchantRef, "PAID", 0); rec.Code != http.StatusOK {
					errs <- fmt.Sprintf("callback %d %s", rec.Code, rec.Body.String())
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.svc.Check(e.ctx, a.user, a.v.ID); err != nil {
				if de, ok := err.(*Error); !ok || de.Status != http.StatusTooManyRequests {
					errs <- "check: " + err.Error()
				}
			}
		}()
	}
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := e.svc.SweepOnce(e.ctx); err != nil {
				errs <- "sweep: " + err.Error()
			}
		}()
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}
	if n := e.count(`SELECT count(*) FROM registrations WHERE event_id = $1::uuid AND status = 'confirmed'`, f.event); n != len(atts) {
		t.Fatalf("confirmed: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM ledger_entries WHERE event_id = $1::uuid AND kind = 'ticket_income'`, f.event); n != len(atts) {
		t.Fatalf("ledger: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM outbox o JOIN registrations r ON r.id::text = o.aggregate_id
		WHERE o.event_type = 'ticket.requested' AND r.event_id = $1::uuid`, f.event); n != len(atts) {
		t.Fatalf("outbox: %d", n)
	}
	e.verifyAudit()
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimSpace(string(p)))
	return len(p), nil
}
