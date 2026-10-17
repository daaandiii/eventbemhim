package ledger

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

// Rekonsiliasi saldo per org (BL-49): pembayaran (sumber kebenaran dari
// Tripay/panitia) dibandingkan dengan buku kas, lalu dihitung dana yang
// semestinya masih ditahan merchant Tripay dan dana manual yang masih dipegang
// panitia. Satu merchant Tripay menampung semua org, jadi angka per org inilah
// yang dicocokkan pemegang merchant dengan setoran ke bendahara (SOP BL-22).

// ReconOnline adalah pembayaran Tripay mode produksi (uang sungguhan).
type ReconOnline struct {
	Count          int   `json:"count"`
	GrossIDR       int64 `json:"gross_idr"`        // total dibayar peserta (harga + biaya layanan)
	PriceIDR       int64 `json:"price_idr"`        // harga tiket
	FeeCustomerIDR int64 `json:"fee_customer_idr"` // biaya layanan dibayar peserta
	FeeMerchantIDR int64 `json:"fee_merchant_idr"` // biaya Tripay ditanggung penyelenggara
	ReceivedIDR    int64 `json:"received_idr"`     // masuk saldo merchant untuk org ini (harga - biaya Tripay)
}

// ReconSandbox adalah pembayaran sandbox/simulasi (tercatat di buku kas, bukan uang sungguhan).
type ReconSandbox struct {
	Count    int   `json:"count"`
	PriceIDR int64 `json:"price_idr"`
}

// ReconManual adalah pembayaran manual yang diterima panitia.
type ReconManual struct {
	Count       int   `json:"count"`
	CashIDR     int64 `json:"cash_idr"`
	TransferIDR int64 `json:"transfer_idr"`
}

// ReconRefunds adalah pengecualian refund org.
type ReconRefunds struct {
	CompletedOnlineIDR  int64 `json:"completed_online_idr"`
	CompletedManualIDR  int64 `json:"completed_manual_idr"`
	CompletedSandboxIDR int64 `json:"completed_sandbox_idr"`
	PendingCount        int   `json:"pending_count"`
	PendingIDR          int64 `json:"pending_idr"`
	DeclinedCount       int   `json:"declined_count"`
}

// ReconPayouts adalah setoran ke bendahara (neto setelah pembalikan).
type ReconPayouts struct {
	Count       int   `json:"count"`
	MerchantIDR int64 `json:"merchant_idr"`
	ManualIDR   int64 `json:"manual_idr"`
}

// ReconHeld adalah dana yang semestinya belum disetor ke bendahara.
type ReconHeld struct {
	// MerchantIDR: diterima merchant - refund pembayaran online yang sudah dikembalikan - setoran dari merchant.
	MerchantIDR int64 `json:"merchant_idr"`
	// ManualIDR: pembayaran manual - refund pembayaran manual - setoran dari dana manual.
	ManualIDR int64 `json:"manual_idr"`
}

// ReconCheck adalah satu pemeriksaan konsistensi pembayaran terhadap buku kas.
type ReconCheck struct {
	Code   string `json:"code"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Reconciliation (skema LedgerReconciliation).
type Reconciliation struct {
	Online      ReconOnline  `json:"online"`
	Sandbox     ReconSandbox `json:"sandbox"`
	Manual      ReconManual  `json:"manual"`
	Refunds     ReconRefunds `json:"refunds"`
	Payouts     ReconPayouts `json:"payouts"`
	Ledger      Summary      `json:"ledger"`
	Held        ReconHeld    `json:"held"`
	Checks      []ReconCheck `json:"checks"`
	PaymentMode string       `json:"payment_mode"`
	GeneratedAt time.Time    `json:"generated_at"`
}

// reconciliation: GET /orgs/{orgID}/ledger/reconciliation. Hanya agregat, tanpa
// data pribadi; dibaca dari satu potret data (REPEATABLE READ).
func (h *handler) reconciliation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := parseUUID(chi.URLParam(r, "orgID"))
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	tx, err := h.readOnlySnapshot(ctx)
	if err != nil {
		h.fail(w, r, err, "reconciliation begin")
		return
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	rc, err := loadReconciliation(ctx, tx, orgID)
	if err != nil {
		h.fail(w, r, err, "reconciliation")
		return
	}
	rc.GeneratedAt = h.now().UTC()
	httpx.JSON(w, http.StatusOK, rc)
}

// loadReconciliation menghitung rekonsiliasi satu org di dalam tx baca.
func loadReconciliation(ctx context.Context, tx pgx.Tx, orgID string) (*Reconciliation, error) {
	rc := &Reconciliation{PaymentMode: paymentMode(), Checks: []ReconCheck{}}
	var paidSum int64
	if err := tx.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE c = 'online'),
			COALESCE(sum(COALESCE(p.total_amount, p.amount + COALESCE(p.fee_customer, 0))) FILTER (WHERE c = 'online'), 0),
			COALESCE(sum(p.amount) FILTER (WHERE c = 'online'), 0),
			COALESCE(sum(COALESCE(p.fee_customer, 0)) FILTER (WHERE c = 'online'), 0),
			COALESCE(sum(COALESCE(p.fee_merchant, 0)) FILTER (WHERE c = 'online'), 0),
			count(*) FILTER (WHERE c = 'sandbox'),
			COALESCE(sum(p.amount) FILTER (WHERE c = 'sandbox'), 0),
			count(*) FILTER (WHERE c = 'manual'),
			COALESCE(sum(p.amount) FILTER (WHERE c = 'manual' AND m.channel = 'cash'), 0),
			COALESCE(sum(p.amount) FILTER (WHERE c = 'manual' AND m.channel = 'transfer'), 0),
			COALESCE(sum(p.amount), 0)
		FROM (SELECT p.*, `+payClassSQL+` AS c FROM payments p
		      WHERE p.org_id = $1::uuid AND p.status IN ('PAID', 'REFUND')) p
		LEFT JOIN manual_payments m ON m.payment_id = p.id`, orgID).
		Scan(&rc.Online.Count, &rc.Online.GrossIDR, &rc.Online.PriceIDR, &rc.Online.FeeCustomerIDR, &rc.Online.FeeMerchantIDR,
			&rc.Sandbox.Count, &rc.Sandbox.PriceIDR, &rc.Manual.Count, &rc.Manual.CashIDR, &rc.Manual.TransferIDR, &paidSum); err != nil {
		return nil, fmt.Errorf("pembayaran: %w", err)
	}
	rc.Online.ReceivedIDR = rc.Online.PriceIDR - rc.Online.FeeMerchantIDR

	var refundCompletedSum int64
	if err := tx.QueryRow(ctx, `SELECT
			COALESCE(sum(f.amount) FILTER (WHERE f.status = 'completed' AND c = 'online'), 0),
			COALESCE(sum(f.amount) FILTER (WHERE f.status = 'completed' AND c = 'manual'), 0),
			COALESCE(sum(f.amount) FILTER (WHERE f.status = 'completed' AND c = 'sandbox'), 0),
			count(*) FILTER (WHERE f.status = 'pending'),
			COALESCE(sum(f.amount) FILTER (WHERE f.status = 'pending'), 0),
			count(*) FILTER (WHERE f.status = 'declined'),
			COALESCE(sum(f.amount) FILTER (WHERE f.status = 'completed'), 0)
		FROM refunds f JOIN (SELECT p.id, `+payClassSQL+` AS c FROM payments p WHERE p.org_id = $1::uuid) p ON p.id = f.payment_id
		WHERE f.org_id = $1::uuid`, orgID).
		Scan(&rc.Refunds.CompletedOnlineIDR, &rc.Refunds.CompletedManualIDR, &rc.Refunds.CompletedSandboxIDR,
			&rc.Refunds.PendingCount, &rc.Refunds.PendingIDR, &rc.Refunds.DeclinedCount, &refundCompletedSum); err != nil {
		return nil, fmt.Errorf("refund: %w", err)
	}

	var ledgerIncome, ledgerFee, ledgerRefund int64
	if err := tx.QueryRow(ctx, `SELECT
			COALESCE(sum(amount) FILTER (WHERE direction = 'in'), 0),
			COALESCE(sum(amount) FILTER (WHERE direction = 'out'), 0),
			COALESCE(sum(CASE WHEN direction = 'in' THEN amount ELSE -amount END) FILTER (WHERE kind = 'ticket_income'), 0),
			COALESCE(sum(CASE WHEN direction = 'out' THEN amount ELSE -amount END) FILTER (WHERE kind = 'fee'), 0),
			COALESCE(sum(CASE WHEN direction = 'out' THEN amount ELSE -amount END) FILTER (WHERE kind = 'refund'), 0),
			count(*) FILTER (WHERE kind = 'payout' AND direction = 'out'),
			COALESCE(sum(CASE WHEN direction = 'out' THEN amount ELSE -amount END) FILTER (WHERE kind = 'payout' AND funds_source = 'merchant'), 0),
			COALESCE(sum(CASE WHEN direction = 'out' THEN amount ELSE -amount END) FILTER (WHERE kind = 'payout' AND funds_source = 'manual'), 0)
		FROM ledger_entries WHERE org_id = $1::uuid`, orgID).
		Scan(&rc.Ledger.In, &rc.Ledger.Out, &ledgerIncome, &ledgerFee, &ledgerRefund,
			&rc.Payouts.Count, &rc.Payouts.MerchantIDR, &rc.Payouts.ManualIDR); err != nil {
		return nil, fmt.Errorf("buku kas: %w", err)
	}
	rc.Ledger.Net = rc.Ledger.In - rc.Ledger.Out
	rc.Held.MerchantIDR = rc.Online.ReceivedIDR - rc.Refunds.CompletedOnlineIDR - rc.Payouts.MerchantIDR
	rc.Held.ManualIDR = rc.Manual.CashIDR + rc.Manual.TransferIDR - rc.Refunds.CompletedManualIDR - rc.Payouts.ManualIDR

	// Pemeriksaan konsistensi: setiap pembayaran lunas wajib tercatat di buku kas.
	var missing, review int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM payments p
		WHERE p.org_id = $1::uuid AND p.status IN ('PAID', 'REFUND') AND p.amount > 0
		  AND NOT EXISTS (SELECT 1 FROM ledger_entries l
		                  WHERE l.kind = 'ticket_income' AND l.source_type = 'payment' AND l.source_id = p.id::text)`, orgID).
		Scan(&missing); err != nil {
		return nil, fmt.Errorf("cek pembayaran tanpa buku kas: %w", err)
	}
	// Biaya Tripay hanya dicatat untuk pembayaran lunas; tinjauan dihitung untuk semua attempt.
	var feeSum int64
	if err := tx.QueryRow(ctx, `SELECT
			COALESCE(sum(COALESCE(fee_merchant, 0)) FILTER (WHERE status IN ('PAID', 'REFUND')), 0),
			count(*) FILTER (WHERE needs_review)
		FROM payments WHERE org_id = $1::uuid`, orgID).Scan(&feeSum, &review); err != nil {
		return nil, fmt.Errorf("cek biaya: %w", err)
	}
	rc.Checks = append(rc.Checks,
		ReconCheck{Code: "paid_without_ledger", OK: missing == 0,
			Detail: fmt.Sprintf("%d pembayaran lunas belum tercatat sebagai pemasukan tiket di buku kas.", missing)},
		ReconCheck{Code: "ticket_income_matches_payments", OK: ledgerIncome == paidSum,
			Detail: fmt.Sprintf("Pemasukan tiket di buku kas %s, harga tiket pembayaran lunas %s.", formatRupiah(ledgerIncome), formatRupiah(paidSum))},
		ReconCheck{Code: "fee_matches_payments", OK: ledgerFee == feeSum,
			Detail: fmt.Sprintf("Biaya Tripay di buku kas %s, biaya merchant pada pembayaran lunas %s.", formatRupiah(ledgerFee), formatRupiah(feeSum))},
		ReconCheck{Code: "refund_ledger_matches_refunds", OK: ledgerRefund == refundCompletedSum,
			Detail: fmt.Sprintf("Refund di buku kas %s, pengecualian yang sudah dikembalikan %s.", formatRupiah(ledgerRefund), formatRupiah(refundCompletedSum))},
		ReconCheck{Code: "payments_need_review", OK: review == 0,
			Detail: fmt.Sprintf("%d pembayaran ditandai perlu ditinjau (mis. nominal dari Tripay tidak cocok).", review)},
	)
	return rc, nil
}
