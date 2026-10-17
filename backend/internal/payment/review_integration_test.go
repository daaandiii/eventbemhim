//go:build integration

package payment

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
)

// Gelombang 3 paket B (BL-58, BL-65): antrean pembayaran perlu ditinjau, cek
// ulang EXPIRED dengan backoff, dan rekonsiliasi harian terhadap fake Tripay.

func (e *env) reviewAction(org, paymentID, user, action, note string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do("POST", "/api/v1/orgs/"+org+"/payments/"+paymentID+"/review", user,
		map[string]string{"action": action, "note": note}, nil)
}

func (e *env) reviewList(path, user string) []ReviewItem {
	e.t.Helper()
	rec := e.do("GET", path, user, nil, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
	}
	var out struct {
		Items      []ReviewItem `json:"items"`
		Pagination struct {
			Total int `json:"total"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.t.Fatal(err)
	}
	return out.Items
}

func findReview(items []ReviewItem, paymentID string) *ReviewItem {
	for i := range items {
		if items[i].PaymentID == paymentID {
			return &items[i]
		}
	}
	return nil
}

func reviewResult(t *testing.T, rec *httptest.ResponseRecorder) ReviewResult {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("review: %d %s", rec.Code, rec.Body.String())
	}
	var res ReviewResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

// Nominal tidak cocok: ditandai sekali (audit dan outbox sekali), tidak dipolling
// lagi, kursi tetap ditahan, kode bayar baru ditolak; panitia menerima setelah
// Tripay memastikan lunas.
func testReviewAmountMismatchHeld(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v := e.pay(u, reg, "BRIVA")
	audits := func() int {
		return e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment.amount_mismatch' AND entity_id = $1`, v.ID)
	}
	e.mustOK(e.callback(v.MerchantRef, "PAID", -1000))
	e.mustOK(e.callback(v.MerchantRef, "PAID", -1000))
	if audits() != 1 || e.outbox("payment.needs_review", v.ID) != 1 {
		t.Fatalf("callback berulang: audit %d, outbox %d", audits(), e.outbox("payment.needs_review", v.ID))
	}
	// Tripay melaporkan PAID dengan nominal salah lewat detail: attempt ditahan, tidak dipolling.
	e.fake.SetStatus(*v.Reference, "PAID")
	e.fake.SetTotalDelta(*v.Reference, -1000)
	e.exec(`UPDATE payments SET next_check_at = now() - interval '1 second', expires_at = now() - interval '2 hours' WHERE id = $1::uuid`, v.ID)
	e.exec(`UPDATE registrations SET hold_until = now() - interval '1 minute' WHERE id = $1::uuid`, reg)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	// Tidak diklaim sweeper (klaim menggeser next_check_at ke depan) dan tidak di-expire.
	if e.str(`SELECT (next_check_at < now())::text FROM payments WHERE id = $1::uuid`, v.ID) != "true" ||
		e.payStatus(v.ID) != StatusUnpaid || audits() != 1 {
		t.Fatalf("ditahan: status %s, audit %d", e.payStatus(v.ID), audits())
	}
	if e.regStatus(reg) != "pending_payment" {
		t.Fatalf("kursi harus tetap ditahan selama ditinjau: %s", e.regStatus(reg))
	}
	// Cek status peserta: tidak menulis audit lagi, terlihat sedang ditinjau.
	cv, err := e.svc.Check(e.ctx, u, v.ID)
	if err != nil || !cv.UnderReview || cv.Status != StatusUnpaid || audits() != 1 {
		t.Fatalf("cek status: %v %+v audit %d", err, cv, audits())
	}
	// Kode bayar baru ditolak agar tidak membayar dua kali.
	rec := e.post(u, reg, map[string]string{"method": "QRIS"}, uuid.NewV7().String())
	if rec.Code != http.StatusConflict || problemCode(rec) != "PAYMENT_UNDER_REVIEW" {
		t.Fatalf("attempt baru: %d %s", rec.Code, rec.Body.String())
	}

	member := e.seedUser()
	email := e.str(`SELECT email::text FROM users WHERE id = $1::uuid`, u)
	it := findReview(e.reviewList("/api/v1/orgs/"+f.org+"/payments/review", member), v.ID)
	if it == nil || !it.ReviewOpen || it.ReviewReason != ReviewAmountMismatch || it.ReviewReasonLabel == "" || it.FlaggedAt == nil ||
		!strings.Contains(strings.Join(it.AllowedActions, ","), "accept") || it.ParticipantEmailMasked == "" ||
		it.ParticipantEmailMasked == email {
		t.Fatalf("antrean: %+v", it)
	}
	// Org lain tidak melihat dan tidak bisa bertindak (404).
	f2 := e.seedEvent(10)
	if findReview(e.reviewList("/api/v1/orgs/"+f2.org+"/payments/review", member), v.ID) != nil {
		t.Fatal("bocor ke org lain")
	}
	if rec := e.reviewAction(f2.org, v.ID, member, "recheck", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("org lain: %d", rec.Code)
	}
	if rec := e.reviewAction(f.org, v.ID, member, "accept", " "); rec.Code != http.StatusUnprocessableEntity || problemCode(rec) != "NOTE_REQUIRED" {
		t.Fatalf("tanpa catatan: %d %s", rec.Code, rec.Body.String())
	}
	note := "Selisih Rp1.000 sudah dicek di dasbor Tripay"
	res := reviewResult(t, e.reviewAction(f.org, v.ID, member, "accept", note))
	if res.ReviewOpen || res.ProviderStatus == nil || *res.ProviderStatus != StatusPaid || res.Item == nil ||
		res.Item.Resolution == nil || *res.Item.Resolution != ResolutionAccepted || res.Item.ReviewNote == nil || *res.Item.ReviewNote != note {
		t.Fatalf("terima: %+v", res)
	}
	if e.payStatus(v.ID) != StatusPaid || e.regStatus(reg) != "confirmed" ||
		e.count(`SELECT count(*) FROM ledger_entries WHERE source_id = $1 AND kind = 'ticket_income'`, v.ID) != 1 ||
		e.outbox("payment.received", v.ID) != 1 {
		t.Fatalf("setelah terima: %s %s", e.payStatus(v.ID), e.regStatus(reg))
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_review.accepted' AND entity_id = $1
			AND actor_id = $2 AND source_system = 'panel'`, v.ID, member) != 1 {
		t.Fatal("audit payment_review.accepted")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%dasbor Tripay%'`) != 0 {
		t.Fatal("catatan keputusan tidak boleh masuk audit")
	}
	if rec := e.reviewAction(f.org, v.ID, member, "dismiss", "lagi"); rec.Code != http.StatusConflict || problemCode(rec) != "REVIEW_NOT_OPEN" {
		t.Fatalf("sudah diputuskan: %d %s", rec.Code, rec.Body.String())
	}
	if findReview(e.reviewList("/api/v1/orgs/"+f.org+"/payments/review?state=resolved", member), v.ID) == nil {
		t.Fatal("riwayat keputusan")
	}
	e.verifyAudit()
}

// Catat sebagai refund (lunas tanpa konfirmasi + pengecualian manual), refund
// tak terduga dari Tripay yang ditahan lalu ditandai selesai, serta penjaga aksi.
func testReviewRefundDismissGuards(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	member := e.seedUser()

	u1 := e.seedUser()
	r1 := e.seedReg(f, u1)
	v1 := e.pay(u1, r1, "BRIVA")
	e.mustOK(e.callback(v1.MerchantRef, "PAID", 500))
	// Tripay belum melaporkan lunas: gagal tertutup.
	if rec := e.reviewAction(f.org, v1.ID, member, "refund", "Kembalikan seluruh dana"); rec.Code != http.StatusConflict ||
		problemCode(rec) != "PROVIDER_NOT_PAID" {
		t.Fatalf("Tripay belum lunas: %d %s", rec.Code, rec.Body.String())
	}
	e.fake.SetStatus(*v1.Reference, "PAID")
	e.fake.SetTotalDelta(*v1.Reference, 500)
	res := reviewResult(t, e.reviewAction(f.org, v1.ID, member, "refund", "Kembalikan seluruh dana"))
	if res.RefundID == nil || res.ReviewOpen || res.Item.Resolution == nil || *res.Item.Resolution != ResolutionRefund {
		t.Fatalf("refund: %+v", res)
	}
	if e.payStatus(v1.ID) != StatusPaid || e.regStatus(r1) != "pending_payment" ||
		e.str(`SELECT reason || '|' || reason_note || '|' || status FROM refunds WHERE id = $1::uuid`, *res.RefundID) != "manual|Kembalikan seluruh dana|pending" ||
		e.str(`SELECT refund_state FROM payments WHERE id = $1::uuid`, v1.ID) != "pending" ||
		e.outbox("refund.created", *res.RefundID) != 1 ||
		e.count(`SELECT count(*) FROM ledger_entries WHERE source_id = $1 AND kind = 'ticket_income'`, v1.ID) != 1 {
		t.Fatalf("setelah refund: %s %s", e.payStatus(v1.ID), e.regStatus(r1))
	}

	// Refund dari Tripay untuk attempt yang belum lunas: ditahan dan diaudit sekali.
	u2 := e.seedUser()
	r2 := e.seedReg(f, u2)
	v2 := e.pay(u2, r2, "BRIVA")
	e.mustOK(e.callback(v2.MerchantRef, "REFUND", 0))
	e.mustOK(e.callback(v2.MerchantRef, "REFUND", 0))
	if e.str(`SELECT review_reason FROM payments WHERE id = $1::uuid`, v2.ID) != ReviewRefundWithoutPaid ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment.refund_unexpected' AND entity_id = $1`, v2.ID) != 1 ||
		e.outbox("payment.needs_review", v2.ID) != 1 {
		t.Fatal("refund tanpa lunas")
	}
	e.fake.SetStatus(*v2.Reference, "PAID")
	if rec := e.reviewAction(f.org, v2.ID, member, "dismiss", "dicek"); rec.Code != http.StatusConflict || problemCode(rec) != "PROVIDER_PAID" {
		t.Fatalf("dismiss saat Tripay lunas: %d %s", rec.Code, rec.Body.String())
	}
	e.fake.SetStatus(*v2.Reference, "UNPAID")
	if res := reviewResult(t, e.reviewAction(f.org, v2.ID, member, "dismiss", "Sudah dicek: tidak ada dana masuk")); res.ReviewOpen {
		t.Fatalf("dismiss: %+v", res)
	}
	// Setelah ditutup, sweeper memolling attempt itu lagi (klaim menggeser next_check_at).
	e.exec(`UPDATE payments SET next_check_at = now() - interval '1 second' WHERE id = $1::uuid`, v2.ID)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.str(`SELECT (next_check_at > now())::text FROM payments WHERE id = $1::uuid`, v2.ID) != "true" {
		t.Fatal("attempt yang sudah ditinjau harus dipolling lagi")
	}

	// Lunas lalu direfund Tripay setelah hadir: hanya cek ulang atau tandai selesai.
	u3 := e.seedUser()
	r3 := e.seedReg(f, u3)
	v3 := e.pay(u3, r3, "BRIVA")
	e.mustOK(e.callback(v3.MerchantRef, "PAID", 0))
	e.seedTicket(f, r3, u3, "used")
	e.mustOK(e.callback(v3.MerchantRef, "REFUND", 0))
	if rec := e.reviewAction(f.org, v3.ID, member, "accept", "x"); rec.Code != http.StatusConflict || problemCode(rec) != "REVIEW_ALREADY_PAID" {
		t.Fatalf("terima pembayaran REFUND: %d %s", rec.Code, rec.Body.String())
	}
	e.fake.SetStatus(*v3.Reference, "REFUND")
	res = reviewResult(t, e.reviewAction(f.org, v3.ID, member, "recheck", ""))
	if res.ProviderStatus == nil || *res.ProviderStatus != StatusRefund || !res.ReviewOpen ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_review.rechecked' AND entity_id = $1`, v3.ID) != 1 {
		t.Fatalf("cek ulang: %+v", res)
	}
	if rec := e.reviewAction(f.org, v3.ID, member, "recheck", ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("throttle cek ulang: %d", rec.Code)
	}
	reviewResult(t, e.reviewAction(f.org, v3.ID, member, "dismiss", "Peserta sudah hadir; dana dikembalikan Tripay"))

	// Tidak sedang ditinjau, id tidak dikenal, aksi tidak dikenal.
	u4 := e.seedUser()
	v4 := e.pay(u4, e.seedReg(f, u4), "BRIVA")
	if rec := e.reviewAction(f.org, v4.ID, member, "recheck", ""); rec.Code != http.StatusConflict || problemCode(rec) != "REVIEW_NOT_OPEN" {
		t.Fatalf("tidak ditinjau: %d", rec.Code)
	}
	if rec := e.reviewAction(f.org, uuid.NewV7().String(), member, "recheck", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("tidak dikenal: %d", rec.Code)
	}
	if rec := e.reviewAction(f.org, v4.ID, member, "hapus", "x"); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("aksi tidak dikenal: %d", rec.Code)
	}
	e.verifyAudit()
}

// EXPIRED karena Tripay tidak bisa dihubungi: dicek ulang dengan backoff;
// lunas = diterapkan dan tanda ditutup; kedaluwarsa = ditutup; 72 jam habis =
// berhenti dan diumumkan sekali.
func testRecheckExpiredBackoff(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	expireHard := func(v View, age string) {
		t.Helper()
		e.fake.SetDown(true)
		e.exec(`UPDATE payments SET expires_at = now() - $2::interval, next_check_at = now() - interval '1 second' WHERE id = $1::uuid`, v.ID, age)
		if err := e.svc.SweepOnce(e.ctx); err != nil {
			t.Fatal(err)
		}
		if e.payStatus(v.ID) != StatusExpired || e.str(`SELECT review_reason FROM payments WHERE id = $1::uuid`, v.ID) != ReviewProviderUnreachable {
			t.Fatalf("batas keras: %s", e.payStatus(v.ID))
		}
	}
	due := func(v View) {
		e.exec(`UPDATE payments SET next_check_at = now() - interval '1 second' WHERE id = $1::uuid`, v.ID)
	}

	u1 := e.seedUser()
	r1 := e.seedReg(f, u1)
	v1 := e.pay(u1, r1, "BRIVA")
	expireHard(v1, "61 minutes")
	if e.str(`SELECT (next_check_at BETWEEN now() + interval '4 minutes' AND now() + interval '6 minutes')::text FROM payments WHERE id = $1::uuid`, v1.ID) != "true" ||
		e.outbox("payment.needs_review", v1.ID) != 0 {
		t.Fatal("cek ulang pertama 5 mnt, belum diumumkan")
	}
	// Masih tidak bisa dihubungi: dijadwalkan lagi dengan backoff.
	due(v1)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.str(`SELECT (review_checks = 1 AND next_check_at > now() + interval '15 minutes')::text FROM payments WHERE id = $1::uuid`, v1.ID) != "true" {
		t.Fatal("backoff cek ulang")
	}
	// Tripay pulih dan melaporkan lunas: mesin status menerapkan, tanda ditutup.
	e.fake.SetDown(false)
	e.fake.SetStatus(*v1.Reference, "PAID")
	due(v1)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.payStatus(v1.ID) != StatusPaid || e.regStatus(r1) != "confirmed" ||
		e.str(`SELECT (NOT needs_review)::text || '|' || review_resolution FROM payments WHERE id = $1::uuid`, v1.ID) != "true|provider_paid" ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_review.resolved' AND entity_id = $1`, v1.ID) != 1 {
		t.Fatalf("lunas saat cek ulang: %s %s", e.payStatus(v1.ID), e.regStatus(r1))
	}

	// Tripay memastikan kedaluwarsa.
	u2 := e.seedUser()
	v2 := e.pay(u2, e.seedReg(f, u2), "BRIVA")
	expireHard(v2, "61 minutes")
	e.fake.SetDown(false)
	e.fake.SetStatus(*v2.Reference, "EXPIRED")
	due(v2)
	if err := e.svc.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.payStatus(v2.ID) != StatusExpired ||
		e.str(`SELECT (NOT needs_review)::text || '|' || review_resolution FROM payments WHERE id = $1::uuid`, v2.ID) != "true|provider_expired" {
		t.Fatal("kedaluwarsa dipastikan Tripay")
	}

	// 72 jam habis tanpa kepastian: berhenti, diumumkan dan diaudit sekali.
	u3 := e.seedUser()
	v3 := e.pay(u3, e.seedReg(f, u3), "BRIVA")
	expireHard(v3, "73 hours")
	due(v3)
	for range 2 {
		if err := e.svc.SweepOnce(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	if e.str(`SELECT (needs_review AND next_check_at IS NULL)::text FROM payments WHERE id = $1::uuid`, v3.ID) != "true" ||
		e.outbox("payment.needs_review", v3.ID) != 1 ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_review.recheck_exhausted' AND entity_id = $1`, v3.ID) != 1 {
		t.Fatal("cek ulang habis")
	}
	e.fake.SetDown(false)
	it := findReview(e.reviewList("/api/v1/orgs/"+f.org+"/payments/review", e.seedUser()), v3.ID)
	if it == nil || it.NextRecheckAt != nil || it.RecheckCount != 1 || it.Status != StatusExpired {
		t.Fatalf("antrean setelah 72 jam: %+v", it)
	}
	e.verifyAudit()
}

// namedProvider memberi nama provider tersendiri agar rekonsiliasi di tes hanya
// melihat pembayaran subtes ini (Postgres dipakai bersama subtes lain).
type namedProvider struct {
	*TripayProvider
	name string
}

func (p namedProvider) Name() string { return p.name }

func reconItem(rep *ReconReport, merchantRef string) *ReconItem {
	for i := range rep.Items {
		if rep.Items[i].MerchantRef == merchantRef {
			return &rep.Items[i]
		}
	}
	return nil
}

// Rekonsiliasi harian terhadap fake Tripay: lunas terlewat dan refund terlewat
// diterapkan, selisih nominal/status ditandai, callback simulasi dan merchant_ref
// asing hanya dicatat; laporan, audit, outbox, endpoint admin, dan jadwal.
func testReconcileDaily(t *testing.T) {
	e := setup(t)
	prevGap := reconcileCallGap
	reconcileCallGap = 0
	t.Cleanup(func() { reconcileCallGap = prevGap })
	e.svc.Provider = namedProvider{TripayProvider: &TripayProvider{C: e.fake.Client(10 * time.Second)}, name: "tripay-rekon"}
	e.h = newRouter(e.svc)
	f := e.seedEvent(20)
	pay := func() (string, View) {
		u := e.seedUser()
		r := e.seedReg(f, u)
		return r, e.pay(u, r, "BRIVA")
	}
	ra, va := pay() // callback hilang: lunas di Tripay, UNPAID di sistem
	e.fake.SetStatus(*va.Reference, "PAID")
	_, vb := pay() // cocok
	e.fake.SetStatus(*vb.Reference, "PAID")
	e.mustOK(e.callback(vb.MerchantRef, "PAID", 0))
	_, vc := pay() // lunas di sistem (callback tanpa verifikasi), tidak lunas di Tripay
	e.mustOK(e.callback(vc.MerchantRef, "PAID", 0))
	_, vd := pay() // sama, dari callback simulasi tripaysim
	e.mustOK(e.callback(vd.MerchantRef, "PAID", 0))
	e.exec(`UPDATE payment_callbacks SET payload = jsonb_set(payload, '{note}', '"SIMULATED-tripaysim"') WHERE payment_id = $1::uuid`, vd.ID)
	_, ve := pay() // nominal berbeda dengan Tripay
	e.fake.SetStatus(*ve.Reference, "PAID")
	e.mustOK(e.callback(ve.MerchantRef, "PAID", 0))
	e.fake.SetTotalDelta(*ve.Reference, 700)
	rf, vf := pay() // refund dari Tripay yang callbacknya hilang
	e.fake.SetStatus(*vf.Reference, "PAID")
	e.mustOK(e.callback(vf.MerchantRef, "PAID", 0))
	e.fake.SetStatus(*vf.Reference, "REFUND")
	unknown := NewMerchantRef()
	e.fake.Inject(tripaytest.Tx{MerchantRef: unknown, Price: 25000, FeeCustomer: 4250, Status: "PAID"})
	e.fake.Inject(tripaytest.Tx{MerchantRef: "INV-toko-lain", Price: 10000, Status: "PAID"})

	rep, err := e.svc.Reconcile(e.ctx, ReconcileOptions{Days: 3})
	if err != nil {
		t.Fatal(err)
	}
	sm := rep.Summary
	if rep.Status != ReconDifferences || rep.ID == "" || sm.ProviderPaid != 4 || sm.Foreign != 1 || sm.LocalPaid != 6 ||
		sm.Matched != 1 || sm.Differences != 4 || sm.Info != 2 || sm.Applied != 2 || sm.Flagged != 2 || sm.Verified != 4 || sm.Truncated {
		t.Fatalf("ringkasan: %s %+v", rep.Status, sm)
	}
	want := map[string][3]string{
		va.MerchantRef: {ReconMissedPaid, ReconSeverityDifference, ReconActionApplied},
		vc.MerchantRef: {ReconStatusDiff, ReconSeverityDifference, ReconActionFlagged},
		vd.MerchantRef: {ReconSimulatedCallback, ReconSeverityInfo, ReconActionReported},
		ve.MerchantRef: {ReconAmountDiff, ReconSeverityDifference, ReconActionFlagged},
		vf.MerchantRef: {ReconMissedRefund, ReconSeverityDifference, ReconActionApplied},
		unknown:        {ReconProviderPaidUnknown, ReconSeverityInfo, ReconActionReported},
	}
	for ref, w := range want {
		it := reconItem(rep, ref)
		if it == nil || it.Kind != w[0] || it.Severity != w[1] || it.Action != w[2] || it.KindLabel == "" {
			t.Errorf("item %s: %+v, mau %v", ref, it, w)
		}
	}
	if e.payStatus(va.ID) != StatusPaid || e.regStatus(ra) != "confirmed" || e.payStatus(vf.ID) != StatusRefund || e.regStatus(rf) != "refunded" {
		t.Fatalf("diterapkan: %s %s %s %s", e.payStatus(va.ID), e.regStatus(ra), e.payStatus(vf.ID), e.regStatus(rf))
	}
	if e.str(`SELECT review_reason FROM payments WHERE id = $1::uuid AND needs_review`, vc.ID) != ReviewReconcileStatusDiff ||
		e.str(`SELECT review_reason FROM payments WHERE id = $1::uuid AND needs_review`, ve.ID) != ReviewReconcileAmountDiff ||
		e.count(`SELECT count(*) FROM payments WHERE id = $1::uuid AND needs_review`, vd.ID) != 0 ||
		e.outbox("payment.needs_review", vc.ID) != 0 {
		t.Fatal("tanda rekonsiliasi")
	}
	if e.outbox("payment.reconcile_differences", rep.ID) != 1 ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_reconciliation.completed' AND entity_id = $1`, rep.ID) != 1 ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_review.flagged' AND entity_id IN ($1, $2)`, vc.ID, ve.ID) != 2 {
		t.Fatal("audit/outbox rekonsiliasi")
	}
	// Putaran kedua di mode produksi: merchant_ref aplikasi yang tidak dikenal menjadi selisih;
	// tanda yang sudah terbuka tidak ditulis ulang.
	// Baris uji diperlakukan sebagai pembayaran mode produksi.
	e.exec(`UPDATE payments SET sandbox = false WHERE provider = 'tripay-rekon'`)
	e.svc.Cfg.BaseURL = "https://tripay.co.id/api"
	rep2, err := e.svc.Reconcile(e.ctx, ReconcileOptions{Days: 3, Source: ReconSourceManual})
	if err != nil {
		t.Fatal(err)
	}
	e.svc.Cfg.BaseURL = ""
	if it := reconItem(rep2, unknown); rep2.PaymentMode != "production" || it == nil || it.Severity != ReconSeverityDifference {
		t.Fatalf("produksi: %+v", it)
	}
	if it := reconItem(rep2, ve.MerchantRef); it == nil || it.Action != ReconActionHeld || rep2.Summary.Flagged != 0 ||
		rep2.Summary.Matched != 2 || rep2.Summary.OtherMode != 0 {
		t.Fatalf("putaran kedua: %+v %+v", it, rep2.Summary)
	}

	// Peralihan sandbox -> produksi: pembayaran sandbox lama (sandbox true atau NULL)
	// tidak dicek ke API produksi, tidak ditandai, dan tidak memakai kuota cek detail.
	e.exec(`UPDATE payments SET sandbox = NULL WHERE provider = 'tripay-rekon'`)
	e.exec(`UPDATE payments SET sandbox = true WHERE id = $1::uuid`, vc.ID)
	e.exec(`UPDATE payments SET needs_review = false, review_reason = NULL WHERE id = $1::uuid`, vc.ID)
	e.svc.Cfg.BaseURL = "https://tripay.co.id/api"
	rep3, err := e.svc.Reconcile(e.ctx, ReconcileOptions{Days: 3, Source: ReconSourceManual})
	e.svc.Cfg.BaseURL = ""
	if err != nil {
		t.Fatal(err)
	}
	if sm := rep3.Summary; sm.Verified != 0 || sm.Flagged != 0 || sm.LocalPaid != 0 || sm.Matched != 0 || sm.OtherMode != 5 || sm.Unverified != 0 {
		t.Fatalf("peralihan mode: %+v", sm)
	}
	for _, ref := range []string{va.MerchantRef, vb.MerchantRef, ve.MerchantRef} {
		if it := reconItem(rep3, ref); it == nil || it.Kind != ReconOtherMode || it.Severity != ReconSeverityInfo || it.Action != ReconActionReported {
			t.Errorf("peralihan mode %s: %+v", ref, it)
		}
	}
	if reconItem(rep3, vc.MerchantRef) != nil || e.count(`SELECT count(*) FROM payments WHERE id = ANY($1::uuid[]) AND needs_review`,
		[]string{va.ID, vb.ID, vc.ID}) != 0 {
		t.Fatal("peralihan mode: pembayaran sandbox ditandai")
	}

	// Endpoint admin: daftar laporan, jalankan sekarang, dan 409 saat putaran lain berjalan.
	admin := e.seedUser()
	rec := e.do("GET", "/api/v1/admin/payments/reconciliations?limit=5", admin, nil, nil)
	var list struct {
		Items []ReconReport `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != http.StatusOK || len(list.Items) < 2 || list.Items[0].ID != rep3.ID || list.Items[1].ID != rep2.ID || len(list.Items[1].Items) == 0 {
		t.Fatalf("daftar laporan: %d %s", rec.Code, rec.Body.String())
	}
	conn, err := e.db.Pool.Acquire(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(e.ctx, `SELECT pg_advisory_lock($1)`, ReconcileLockKey); err != nil {
		t.Fatal(err)
	}
	if rec := e.do("POST", "/api/v1/admin/payments/reconciliations", admin, nil, nil); rec.Code != http.StatusConflict || problemCode(rec) != "RECONCILE_RUNNING" {
		t.Fatalf("putaran ganda: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := conn.Exec(e.ctx, `SELECT pg_advisory_unlock($1)`, ReconcileLockKey); err != nil {
		t.Fatal(err)
	}
	conn.Release()
	manualBefore := e.count(`SELECT count(*) FROM payment_reconciliations WHERE source = 'manual' AND requested_by = $1::uuid`, admin)
	if rec := e.do("POST", "/api/v1/admin/payments/reconciliations?days=2", admin, nil, nil); rec.Code != http.StatusAccepted {
		t.Fatalf("jalankan sekarang: %d %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(15 * time.Second)
	for e.count(`SELECT count(*) FROM payment_reconciliations WHERE source = 'manual' AND requested_by = $1::uuid`, admin) == manualBefore {
		if time.Now().After(deadline) {
			t.Fatal("putaran manual tidak selesai")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Permintaan admin diaudit sekali (putaran yang ditolak 409 tidak tercatat).
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_reconciliation.requested' AND actor_id = $1`, admin) != 1 ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_reconciliation.completed' AND actor_id = $1`, admin) != 1 {
		t.Fatal("audit putaran manual")
	}
	if rec := e.do("POST", "/api/v1/admin/payments/reconciliations?days=99", admin, nil, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("days tidak valid: %d", rec.Code)
	}
	// Tunggu kunci putaran manual dilepas (laporan disimpan sesaat sebelum unlock).
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		lc, err := e.db.Pool.Acquire(e.ctx)
		if err != nil {
			t.Fatal(err)
		}
		var free bool
		err = lc.QueryRow(e.ctx, `SELECT pg_try_advisory_lock($1)`, ReconcileLockKey).Scan(&free)
		if err == nil && free {
			_, err = lc.Exec(e.ctx, `SELECT pg_advisory_unlock($1)`, ReconcileLockKey)
		}
		lc.Release()
		if err != nil {
			t.Fatal(err)
		}
		if free {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("kunci rekonsiliasi tidak dilepas")
		}
	}

	// Jadwal: putaran terjadwal baru hanya bila jatuh tempo.
	sched := ReconcileSchedule{Enabled: true, Hour: 5, Days: 3}
	scheduled := func() int { return e.count(`SELECT count(*) FROM payment_reconciliations WHERE source = 'schedule'`) }
	n := scheduled()
	e.svc.ReconcileIfDue(e.ctx, sched)
	if scheduled() != n {
		t.Fatal("putaran terjadwal hari ini sudah ada")
	}
	e.exec(`UPDATE payment_reconciliations SET started_at = started_at - interval '2 days', finished_at = finished_at - interval '2 days'
		WHERE source = 'schedule'`)
	e.svc.ReconcileIfDue(e.ctx, sched)
	if scheduled() != n+1 {
		t.Fatal("putaran terjadwal jatuh tempo")
	}

	// Antrean admin lintas org memuat tanda rekonsiliasi; health payment_review degraded.
	items := e.reviewList("/api/v1/admin/payments/review?org_id="+f.org, admin)
	if findReview(items, vc.ID) == nil || findReview(items, ve.ID) == nil || findReview(items, va.ID) != nil {
		t.Fatalf("antrean admin: %d item", len(items))
	}
	ok, detail := ReviewHealth(e.ctx, e.db.Pool, envOf(map[string]string{"TRIPAY_MERCHANT_CODE": "T1", "TRIPAY_API_KEY": "a",
		"TRIPAY_PRIVATE_KEY": "p"}), time.Now())
	if ok || !strings.Contains(detail, "perlu ditinjau") || !strings.Contains(detail, "rekonsiliasi terakhir") {
		t.Fatalf("health: %v %s", ok, detail)
	}
	if ok, detail := ReviewHealth(e.ctx, e.db.Pool, envOf(nil), time.Now()); ok || !strings.Contains(detail, "nonaktif") {
		t.Fatalf("health tanpa Tripay: %v %s", ok, detail)
	}
	e.verifyAudit()
}
