//go:build integration

package payment

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/ledger"
)

// Siap produksi gelombang 2 (paket B): panel pengecualian refund (BL-45), S&K
// checkout, pembayaran manual dan bukti bayar (BL-46/47), laporan LPJ,
// laporan pembayaran, setoran ke bendahara, dan rekonsiliasi (BL-48/49).

func decodeJSON[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("json: %v (%s)", err, body)
	}
	return v
}

type refundPage struct {
	Items      []ledger.Refund `json:"items"`
	Pagination struct {
		NextCursor *string `json:"next_cursor"`
		Limit      int     `json:"limit"`
		Total      int     `json:"total"`
	} `json:"pagination"`
}

// duplicateRefund membuat registrasi baru yang dibayar dua kali (ganti metode,
// keduanya PAID) sehingga attempt pertama menjadi pengecualian duplicate_payment.
func (e *env) duplicateRefund(f fixture) (user, reg, refundID, paymentID string) {
	e.t.Helper()
	user = e.seedUser()
	reg = e.seedReg(f, user)
	v1 := e.pay(user, reg, "BRIVA")
	v2 := e.pay(user, reg, "QRIS")
	e.mustOK(e.callback(v2.MerchantRef, "PAID", 0))
	e.mustOK(e.callback(v1.MerchantRef, "PAID", 0))
	return user, reg, e.str(`SELECT id::text FROM refunds WHERE payment_id = $1::uuid`, v1.ID), v1.ID
}

func testRefundPanelDecisions(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	_, _, refundA, payA := e.duplicateRefund(f)
	_, _, refundB, _ := e.duplicateRefund(f)
	member := e.seedUser()
	base := "/api/v1/orgs/" + f.org + "/refunds"

	// Daftar siap ditindaklanjuti + paginasi 1 per halaman.
	rec := e.do("GET", base+"?status=pending&limit=1", member, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("refunds: %d %s", rec.Code, rec.Body.String())
	}
	p1 := decodeJSON[refundPage](t, rec.Body.Bytes())
	if len(p1.Items) != 1 || p1.Pagination.Total != 2 || p1.Pagination.NextCursor == nil || p1.Pagination.Limit != 1 {
		t.Fatalf("halaman 1: %s", rec.Body.String())
	}
	rec = e.do("GET", base+"?status=pending&limit=1&cursor="+*p1.Pagination.NextCursor, member, nil, nil)
	p2 := decodeJSON[refundPage](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(p2.Items) != 1 || p2.Pagination.NextCursor != nil || p2.Items[0].ID == p1.Items[0].ID {
		t.Fatalf("halaman 2: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do("GET", base, member, nil, nil)
	all := decodeJSON[refundPage](t, rec.Body.Bytes())
	if len(all.Items) != 2 || all.Pagination.Limit != ledger.RefundListDefaultLimit {
		t.Fatalf("bawaan 50: %s", rec.Body.String())
	}
	var a ledger.Refund
	for _, it := range all.Items {
		if it.ID == refundA {
			a = it
		}
	}
	total := int64(e.count(`SELECT total_amount FROM payments WHERE id = $1::uuid`, payA))
	if a.ReasonLabel != "Pembayaran ganda" || a.StatusLabel != "Menunggu keputusan panitia" || a.RegistrationStatus != "confirmed" ||
		!strings.Contains(a.ParticipantEmailMasked, "***@example.test") || a.ProviderRef == nil || a.PaymentProvider != "tripay" ||
		a.PaymentStatus != StatusPaid || a.PaidAt == nil || a.PaymentTotalIDR != total || a.Amount != 25000 ||
		a.FeeCustomerIDR == nil || *a.FeeCustomerIDR != total-25000 {
		t.Fatalf("baris refund: %+v", a)
	}
	fullEmail := e.str(`SELECT u.email::text FROM refunds f JOIN registrations g ON g.id = f.registration_id
		JOIN users u ON u.id = g.user_id WHERE f.id = $1::uuid`, refundA)
	if strings.Contains(rec.Body.String(), fullEmail) {
		t.Fatal("email penuh tidak boleh dikirim")
	}
	if rec := e.do("GET", base+"?status=selesai", member, nil, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("status tak dikenal: %d", rec.Code)
	}

	// Validasi dan isolasi org.
	decide := func(org, id string, body map[string]string) *httptest.ResponseRecorder {
		return e.do("POST", "/api/v1/orgs/"+org+"/refunds/"+id+"/decide", member, body, nil)
	}
	other := e.seedEvent(1)
	if rec := decide(other.org, refundA, map[string]string{"decision": "not_refunded", "note": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("org lain harus 404: %d", rec.Code)
	}
	if rec := decide(f.org, refundA, map[string]string{"decision": "not_refunded", "note": "  "}); rec.Code != http.StatusUnprocessableEntity || problemCode(rec) != "NOTE_REQUIRED" {
		t.Fatalf("alasan wajib: %d %s", rec.Code, rec.Body.String())
	}
	if rec := decide(f.org, refundA, map[string]string{"decision": "batal", "note": "x"}); rec.Code != http.StatusUnprocessableEntity || problemCode(rec) != "INVALID_DECISION" {
		t.Fatalf("keputusan tak dikenal: %d", rec.Code)
	}
	if rec := decide(f.org, refundA, map[string]string{"decision": "refunded", "note": "x", "method": strings.Repeat("m", 51)}); problemCode(rec) != "INVALID_METHOD" {
		t.Fatalf("metode > 50: %d %s", rec.Code, rec.Body.String())
	}

	// Tidak dikembalikan: status declined, tanpa entri ledger, outbox + audit.
	rec = decide(f.org, refundA, map[string]string{"decision": "not_refunded", "note": "Peserta tetap memakai tiket pertama dan setuju"})
	res := decodeJSON[map[string]any](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || res["status"] != "declined" || res["decision"] != "not_refunded" || res["ledger_entry_id"] != nil {
		t.Fatalf("not_refunded: %d %s", rec.Code, rec.Body.String())
	}
	if e.str(`SELECT status || '|' || (decided_at IS NOT NULL)::text || '|' || (completed_at IS NULL)::text FROM refunds WHERE id = $1::uuid`, refundA) != "declined|true|true" ||
		e.str(`SELECT refund_state FROM payments WHERE id = $1::uuid`, payA) != "declined" {
		t.Fatal("status declined di refunds dan payments")
	}
	if e.count(`SELECT count(*) FROM ledger_entries WHERE kind = 'refund' AND source_id = $1`, refundA) != 0 {
		t.Fatal("tidak dikembalikan = tanpa entri ledger")
	}
	if e.outbox("refund.completed", refundA) != 1 || e.count(`SELECT count(*) FROM audit_log WHERE action = 'refund.declined' AND entity_id = $1`, refundA) != 1 {
		t.Fatal("outbox refund.completed dan audit refund.declined")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%setuju%'`) != 0 {
		t.Fatal("alasan (teks bebas) tidak boleh masuk audit")
	}
	if rec := decide(f.org, refundA, map[string]string{"decision": "not_refunded", "note": "lagi"}); rec.Code != http.StatusConflict || problemCode(rec) != "ALREADY_DECIDED" {
		t.Fatalf("diputuskan dua kali: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do("GET", base+"?status=declined", member, nil, nil)
	if d := decodeJSON[refundPage](t, rec.Body.Bytes()); len(d.Items) != 1 || d.Items[0].ID != refundA || d.Items[0].Note == nil ||
		d.Items[0].StatusLabel != "Tidak dikembalikan" || d.Items[0].DecidedAt == nil {
		t.Fatalf("filter declined: %s", rec.Body.String())
	}

	// Keputusan diubah menjadi dikembalikan: entri pembalik, status completed, final.
	rec = decide(f.org, refundA, map[string]string{"decision": "refunded", "method": "Transfer BCA", "note": "Ditransfer 17/10"})
	res = decodeJSON[map[string]any](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || res["status"] != "completed" || res["ledger_entry_id"] == nil {
		t.Fatalf("refunded: %d %s", rec.Code, rec.Body.String())
	}
	if e.count(`SELECT count(*) FROM ledger_entries WHERE kind = 'refund' AND direction = 'out' AND source_id = $1`, refundA) != 1 ||
		e.str(`SELECT refund_state FROM payments WHERE id = $1::uuid`, payA) != "completed" || e.outbox("refund.completed", refundA) != 2 {
		t.Fatal("refunded: ledger, refund_state, outbox")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'refund.completed' AND entity_id = $1
		AND details->>'from' = 'declined' AND details->>'decision' = 'refunded' AND NOT (details ? 'method')`, refundA) != 1 {
		t.Fatal("audit refund.completed (dari declined, tanpa metode)")
	}
	if rec := e.do("POST", base+"/"+refundA+"/mark-completed", member, map[string]string{"note": "lagi"}, nil); rec.Code != http.StatusConflict || problemCode(rec) != "ALREADY_COMPLETED" {
		t.Fatalf("mark-completed setelah selesai: %d", rec.Code)
	}
	// Jalur lama mark-completed tetap berbentuk lama.
	rec = e.do("POST", base+"/"+refundB+"/mark-completed", member, map[string]string{"note": "Tunai dikembalikan di sekretariat"}, nil)
	res = decodeJSON[map[string]any](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || res["status"] != "completed" || res["ledger_entry_id"] == "" || res["decision"] != nil {
		t.Fatalf("mark-completed: %d %s", rec.Code, rec.Body.String())
	}
	if e.str(`SELECT method FROM refunds WHERE id = $1::uuid`, refundB) != "manual_transfer" {
		t.Fatal("metode bawaan manual_transfer")
	}
	e.verifyAudit()
}

func testTermsConsent(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	if rec := e.post(u, reg, map[string]string{"method": "QRIS", "terms_version": "1 0"}, "terms-bad"); rec.Code != http.StatusUnprocessableEntity ||
		problemCode(rec) != "INVALID_TERMS_VERSION" {
		t.Fatalf("versi S&K salah: %d %s", rec.Code, rec.Body.String())
	}
	q := `SELECT count(*) FROM consents WHERE user_id = $1::uuid AND purpose = 'terms' AND registration_id = $2::uuid`
	if rec := e.post(u, reg, map[string]string{"method": "QRIS", "terms_version": "1.0"}, "terms-1"); rec.Code != http.StatusCreated {
		t.Fatalf("bayar + S&K: %d %s", rec.Code, rec.Body.String())
	}
	if e.count(q, u, reg) != 1 || e.str(`SELECT document_version || '|' || event_id::text || '|' || notice_version FROM consents
		WHERE user_id = $1::uuid AND purpose = 'terms'`, u) != "1.0|"+f.event+"|1.0" {
		t.Fatal("consent terms tercatat dengan versi, event, dan notice")
	}
	// Klik ulang (kunci baru, metode sama) tidak menggandakan; versi baru dicatat sekali lagi.
	if rec := e.post(u, reg, map[string]string{"method": "QRIS", "terms_version": "1.0"}, "terms-2"); rec.Code != http.StatusOK || e.count(q, u, reg) != 1 {
		t.Fatalf("ulang versi sama: %d %d", rec.Code, e.count(q, u, reg))
	}
	if rec := e.post(u, reg, map[string]string{"method": "QRIS", "terms_version": "1.1"}, "terms-3"); rec.Code != http.StatusOK || e.count(q, u, reg) != 2 {
		t.Fatalf("versi baru: %d %d", rec.Code, e.count(q, u, reg))
	}
	// Tanpa terms_version (web lama) tetap jalan.
	u2 := e.seedUser()
	if v := e.pay(u2, e.seedReg(f, u2), "QRIS"); v.ID == "" {
		t.Fatal("tanpa terms_version")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'consent.terms_accepted' AND subject_user_id = $1::uuid`, u) != 2 {
		t.Fatal("audit consent.terms_accepted")
	}
	if e.str(`SELECT sandbox::text FROM payments WHERE registration_id = $1::uuid LIMIT 1`, reg) != "true" {
		t.Fatal("attempt mode sandbox ditandai sandbox=true")
	}
	e.verifyAudit()
}

func testManualPaymentAndReceipts(t *testing.T) {
	e := setup(t)
	f := e.seedEvent(10)
	u := e.seedUser()
	reg := e.seedReg(f, u)
	v := e.pay(u, reg, "BRIVA") // kode bayar Tripay masih aktif
	member := e.seedUser()
	path := "/api/v1/orgs/" + f.org + "/registrations/" + reg + "/manual-payment"
	body := map[string]string{"method": "cash", "proof": "KW-0001", "note": "Dibayar tunai di meja 1"}

	if rec := e.do("POST", path, member, map[string]string{"method": "cash", "proof": "x", "note": "n"}, nil); problemCode(rec) != "PROOF_REQUIRED" {
		t.Fatalf("bukti wajib: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("POST", path, member, map[string]string{"method": "qris", "proof": "KW-1", "note": "n"}, nil); problemCode(rec) != "INVALID_METHOD" {
		t.Fatalf("metode manual: %d", rec.Code)
	}
	other := e.seedEvent(1)
	if rec := e.do("POST", "/api/v1/orgs/"+other.org+"/registrations/"+reg+"/manual-payment", member, body, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("org lain harus 404: %d", rec.Code)
	}
	rec := e.do("POST", path, member, body, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("manual-payment: %d %s", rec.Code, rec.Body.String())
	}
	mr := decodeJSON[ManualResult](t, rec.Body.Bytes())
	if mr.RegistrationStatus != "confirmed" || mr.Method != MethodManualCash || mr.AmountIDR != 25000 || mr.SupersededAttempts != 1 || mr.Warning == "" {
		t.Fatalf("hasil: %+v", mr)
	}
	if e.regStatus(reg) != "confirmed" || e.str(`SELECT confirmed_payment_id::text FROM registrations WHERE id = $1::uuid`, reg) != mr.PaymentID {
		t.Fatal("registrasi dikonfirmasi pembayaran manual")
	}
	if e.str(`SELECT provider || '|' || status || '|' || sandbox::text || '|' || fee_customer::text || '|' || total_amount::text
		FROM payments WHERE id = $1::uuid`, mr.PaymentID) != "manual|PAID|false|0|25000" ||
		e.str(`SELECT channel || '|' || proof FROM manual_payments WHERE payment_id = $1::uuid`, mr.PaymentID) != "cash|KW-0001" {
		t.Fatal("baris payments/manual_payments")
	}
	if e.str(`SELECT description FROM ledger_entries WHERE kind = 'ticket_income' AND source_id = $1`, mr.PaymentID) != "Pemasukan tunai "+mr.MerchantRef ||
		e.count(`SELECT count(*) FROM ledger_entries WHERE kind = 'fee' AND source_id = $1`, mr.PaymentID) != 0 {
		t.Fatal("ledger ticket_income manual tanpa fee")
	}
	if e.str(`SELECT (superseded_at IS NOT NULL)::text FROM payments WHERE id = $1::uuid`, v.ID) != "true" {
		t.Fatal("kode bayar Tripay aktif harus superseded")
	}
	if e.outbox("payment.received", mr.PaymentID) != 1 || e.outbox("ticket.requested", reg) != 1 {
		t.Fatal("outbox payment.received + ticket.requested")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment.paid' AND entity_id = $1 AND details->>'provider' = 'manual'
		AND source_system = 'panel'`, mr.PaymentID) != 1 || e.count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%KW-0001%'
		OR details_text LIKE '%meja 1%'`) != 0 {
		t.Fatal("audit payment.paid manual tanpa bukti/catatan")
	}
	if rec := e.do("POST", path, member, body, nil); rec.Code != http.StatusConflict || problemCode(rec) != "REGISTRATION_NOT_PENDING" {
		t.Fatalf("klik ganda: %d %s", rec.Code, rec.Body.String())
	}
	// Peserta tetap membayar kode lama: pengecualian pembayaran ganda.
	e.mustOK(e.callback(v.MerchantRef, "PAID", 0))
	if e.str(`SELECT reason FROM refunds WHERE payment_id = $1::uuid`, v.ID) != "duplicate_payment" {
		t.Fatal("PAID kode lama = duplicate_payment")
	}

	// Bukti pembayaran peserta.
	rec = e.do("GET", "/api/v1/payments/"+mr.PaymentID+"/receipt", u, nil, nil)
	rc := decodeJSON[Receipt](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || !rc.ValidAsProof || rc.Source != "manual" || rc.MethodLabel != "Tunai" || rc.Status != "paid" ||
		rc.TotalIDR != 25000 || rc.ReceiptNumber != mr.MerchantRef || rc.Notice == "" || rc.Org.ID != f.org || rc.Event.ID != f.event ||
		rc.ParticipantName != "Peserta Uji" || rc.Refund != nil || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("bukti manual: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do("GET", "/api/v1/payments/"+v.ID+"/receipt", u, nil, nil)
	rc = decodeJSON[Receipt](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || rc.ValidAsProof || rc.Source != "sandbox" || rc.Status != "refund_pending" || rc.Refund == nil ||
		rc.Refund.Reason != "duplicate_payment" || rc.ProviderRef == nil || rc.FeeCustomerIDR != 4250 || rc.TotalIDR != 29250 {
		t.Fatalf("bukti sandbox: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("GET", "/api/v1/payments/"+mr.PaymentID+"/receipt", e.seedUser(), nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("bukti milik orang lain: %d", rec.Code)
	}
	u2 := e.seedUser()
	unpaid := e.pay(u2, e.seedReg(f, u2), "QRIS")
	if rec := e.do("GET", "/api/v1/payments/"+unpaid.ID+"/receipt", u2, nil, nil); rec.Code != http.StatusConflict || problemCode(rec) != "RECEIPT_NOT_AVAILABLE" {
		t.Fatalf("belum lunas: %d %s", rec.Code, rec.Body.String())
	}
	// Bukti untuk panitia org: diaudit; org lain 404.
	if rec := e.do("GET", "/api/v1/orgs/"+f.org+"/payments/"+mr.PaymentID+"/receipt", member, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("bukti panitia: %d %s", rec.Code, rec.Body.String())
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'payment_receipt.viewed' AND entity_id = $1`, mr.PaymentID) != 1 {
		t.Fatal("audit payment_receipt.viewed")
	}
	if rec := e.do("GET", "/api/v1/orgs/"+other.org+"/payments/"+mr.PaymentID+"/receipt", member, nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("bukti org lain: %d", rec.Code)
	}
	// Event dibatalkan: pembayaran manual ditolak dan tidak ada yang tertulis.
	u3 := e.seedUser()
	reg3 := e.seedReg(f, u3)
	e.exec(`UPDATE events SET status = 'cancelled', cancelled_at = now() WHERE id = $1::uuid`, f.event)
	if rec := e.do("POST", "/api/v1/orgs/"+f.org+"/registrations/"+reg3+"/manual-payment", member, body, nil); rec.Code != http.StatusConflict ||
		problemCode(rec) != "EVENT_NOT_OPEN" {
		t.Fatalf("event batal: %d %s", rec.Code, rec.Body.String())
	}
	if e.count(`SELECT count(*) FROM payments WHERE registration_id = $1::uuid`, reg3) != 0 {
		t.Fatal("pembayaran manual yang ditolak harus rollback")
	}
	e.verifyAudit()
}

func testFinanceReportsAndPayout(t *testing.T) {
	t.Setenv("TRIPAY_BASE_URL", "") // mode pembayaran laporan = sandbox
	e := setup(t)
	f := e.seedEvent(10)
	member := e.seedUser()
	org := "/api/v1/orgs/" + f.org
	// Tripay produksi (disimulasikan: sandbox=false), Tripay sandbox, manual transfer, dan satu pending.
	u1 := e.seedUser()
	v1 := e.pay(u1, e.seedReg(f, u1), "QRIS")
	e.mustOK(e.callback(v1.MerchantRef, "PAID", 0))
	e.exec(`UPDATE payments SET sandbox = false WHERE id = $1::uuid`, v1.ID)
	u2 := e.seedUser()
	v2 := e.pay(u2, e.seedReg(f, u2), "BRIVA")
	e.mustOK(e.callback(v2.MerchantRef, "PAID", 0))
	u3 := e.seedUser()
	r3 := e.seedReg(f, u3)
	if rec := e.do("POST", org+"/registrations/"+r3+"/manual-payment", member,
		map[string]string{"method": "transfer", "proof": "TRF-778899", "note": "Transfer ke rekening panitia"}, nil); rec.Code != http.StatusCreated {
		t.Fatalf("manual transfer: %d %s", rec.Code, rec.Body.String())
	}
	u4 := e.seedUser()
	e.seedReg(f, u4)
	post := func(p string, body map[string]any) map[string]any {
		t.Helper()
		rec := e.do("POST", org+p, member, body, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body.String())
		}
		return decodeJSON[map[string]any](t, rec.Body.Bytes())
	}
	post("/ledger/sponsor", map[string]any{"amount": 100000, "description": "Sponsor Bank Kampus", "event_id": f.event})
	post("/ledger/expense", map[string]any{"amount": 30000, "description": "Konsumsi pembicara", "event_id": f.event})
	pm := post("/ledger/payout", map[string]any{"amount": 20000, "description": "Setor ke bendahara (Budi), BCA 123", "event_id": f.event})
	if pm["kind"] != "payout" || pm["direction"] != "out" || pm["funds_source"] != "merchant" {
		t.Fatalf("payout bawaan merchant: %v", pm)
	}
	pc := post("/ledger/payout", map[string]any{"amount": 10000, "description": "Setor tunai ke bendahara", "event_id": f.event, "funds_source": "manual"})
	if rec := e.do("POST", org+"/ledger/payout", member, map[string]any{"amount": 1000, "description": "x", "funds_source": "kas"}, nil); problemCode(rec) != "INVALID_FUNDS_SOURCE" {
		t.Fatalf("sumber dana tak dikenal: %d %s", rec.Code, rec.Body.String())
	}
	rv := post("/ledger/"+pc["id"].(string)+"/reverse", map[string]any{"note": "Salah catat, uang tunai belum disetor"})
	if e.str(`SELECT kind || '|' || direction || '|' || funds_source FROM ledger_entries WHERE id = $1::uuid`, rv["id"]) != "payout|in|manual" {
		t.Fatal("pembalik payout menyalin sumber dana")
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'ledger.payout_recorded' AND details->>'funds_source' IS NOT NULL`) != 2 {
		t.Fatal("audit ledger.payout_recorded")
	}

	// Ringkasan LPJ.
	rec := e.do("GET", org+"/events/"+f.event+"/finance-summary", member, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("finance-summary: %d %s", rec.Code, rec.Body.String())
	}
	s := decodeJSON[ledger.FinanceSummary](t, rec.Body.Bytes())
	pp, fin := s.Participants, s.Finance
	if pp.Registrations != 4 || pp.Confirmed != 3 || pp.PendingPayment != 1 || pp.PaidOnline != 1 || pp.PaidSandbox != 1 || pp.PaidManual != 1 || pp.Free != 0 {
		t.Fatalf("peserta: %+v", pp)
	}
	if fin.TicketIncomeIDR != 75000 || fin.TicketIncomeOnlineIDR != 25000 || fin.TicketIncomeSandboxIDR != 25000 || fin.TicketIncomeManualIDR != 25000 ||
		fin.SponsorIDR != 100000 || fin.ExpenseIDR != 30000 || fin.PayoutIDR != 20000 || fin.FeeIDR != 0 || fin.RefundIDR != 0 ||
		fin.NetIDR != 145000 || fin.BalanceIDR != 125000 || fin.CustomerFeeIDR <= 0 {
		t.Fatalf("keuangan: %+v", fin)
	}
	if len(s.Sponsors) != 1 || len(s.Expenses) != 1 || len(s.Payouts) != 2 || s.AuditSeq <= 0 || len(s.Notes) == 0 ||
		s.Event.ID != f.event || s.PaymentMode != "sandbox" {
		t.Fatalf("lampiran/jejak: %s", rec.Body.String())
	}
	reversed := 0
	for _, p := range s.Payouts {
		if p.Reversed {
			reversed++
		}
	}
	if reversed != 1 {
		t.Fatal("payout yang dibalik ditandai reversed")
	}
	other := e.seedEvent(1)
	if rec := e.do("GET", "/api/v1/orgs/"+other.org+"/events/"+f.event+"/finance-summary", member, nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("event org lain: %d", rec.Code)
	}

	// Laporan pembayaran CSV + JSON (audit fail-closed tercatat).
	rec = e.do("GET", org+"/events/"+f.event+"/payments/export", member, nil, nil)
	csv := rec.Body.String()
	lines := strings.Split(strings.TrimSpace(csv), "\r\n")
	if rec.Code != http.StatusOK || !strings.HasPrefix(csv, "\xEF\xBB\xBFNo,Nama,Sumber") || len(lines) != 4 ||
		!strings.Contains(csv, "Transfer (dicatat panitia)") || !strings.Contains(csv, "Tripay sandbox") || strings.Contains(csv, "@example.test") {
		t.Fatalf("CSV: %d %q", rec.Code, csv)
	}
	rec = e.do("GET", org+"/events/"+f.event+"/payments/export?format=json", member, nil, nil)
	rep := decodeJSON[ledger.PaymentReport](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || rep.Totals.Count != 3 || rep.Totals.PriceIDR != 75000 || rep.Totals.OnlineIDR != 25000 ||
		rep.Totals.ManualIDR != 25000 || rep.Totals.SandboxIDR != 25000 || len(rep.Items) != 3 {
		t.Fatalf("JSON: %d %s", rec.Code, rec.Body.String())
	}
	if e.count(`SELECT count(*) FROM audit_log WHERE action = 'payments.exported' AND entity_id = $1`, f.event) != 2 {
		t.Fatal("audit payments.exported per ekspor")
	}
	if rec := e.do("GET", org+"/events/"+f.event+"/payments/export?format=xlsx", member, nil, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("format tak dikenal: %d", rec.Code)
	}

	// Rekonsiliasi org: dana di merchant dan dana manual, semua cek konsisten.
	rec = e.do("GET", org+"/ledger/reconciliation", member, nil, nil)
	rc := decodeJSON[ledger.Reconciliation](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || rc.Online.Count != 1 || rc.Online.PriceIDR != 25000 || rc.Online.ReceivedIDR != 25000 ||
		rc.Sandbox.Count != 1 || rc.Manual.Count != 1 || rc.Manual.TransferIDR != 25000 || rc.Payouts.MerchantIDR != 20000 ||
		rc.Payouts.ManualIDR != 0 || rc.Held.MerchantIDR != 5000 || rc.Held.ManualIDR != 25000 || len(rc.Checks) != 5 {
		t.Fatalf("rekonsiliasi: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range rc.Checks {
		if !c.OK {
			t.Fatalf("cek %s gagal: %s", c.Code, c.Detail)
		}
	}
	// Pembayaran lunas tanpa entri buku kas terdeteksi.
	e.exec(`INSERT INTO payments (registration_id, event_id, org_id, provider, merchant_ref, method, status, amount, paid_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'tripay', $4, 'QRIS', 'PAID', 25000, now())`,
		e.seedReg(f, e.seedUser()), f.event, f.org, NewMerchantRef())
	rec = e.do("GET", org+"/ledger/reconciliation", member, nil, nil)
	rc = decodeJSON[ledger.Reconciliation](t, rec.Body.Bytes())
	for _, c := range rc.Checks {
		if (c.Code == "paid_without_ledger" || c.Code == "ticket_income_matches_payments") && c.OK {
			t.Fatalf("cek %s harus gagal: %s", c.Code, c.Detail)
		}
	}
	// Daftar ledger memuat sumber dana payout.
	rec = e.do("GET", org+"/ledger", member, nil, nil)
	if !strings.Contains(rec.Body.String(), `"funds_source":"merchant"`) || !strings.Contains(rec.Body.String(), `"kind":"payout"`) {
		t.Fatalf("ledger list: %s", rec.Body.String())
	}
	e.verifyAudit()
}
