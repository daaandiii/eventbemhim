package ledger

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Ringkasan LPJ per event dan laporan pembayaran per event (BL-48), serta
// klasifikasi pembayaran yang dipakai rekonsiliasi (BL-49).

// Kelas pembayaran untuk laporan keuangan.
const (
	// PayClassOnline: Tripay mode produksi, uang sungguhan masuk saldo merchant.
	PayClassOnline = "online"
	// PayClassSandbox: Tripay sandbox atau data simulasi; tidak ada uang sungguhan.
	PayClassSandbox = "sandbox"
	// PayClassManual: tunai/transfer yang diterima dan dicatat panitia.
	PayClassManual = "manual"
)

// payClassSQL mengklasifikasikan baris payments beralias p. payments.sandbox NULL
// (baris sebelum migrasi 00092, saat semua pembayaran online masih sandbox)
// dibaca sandbox: gagal-tertutup, tidak pernah dihitung sebagai uang sungguhan.
// Aturan yang sama dengan PayClass.
const payClassSQL = `CASE WHEN p.provider = 'manual' THEN 'manual'
	WHEN p.provider = 'tripay' AND p.sandbox = false AND NOT p.simulated THEN 'online'
	ELSE 'sandbox' END`

// PayClass mengklasifikasikan satu pembayaran (aturan sama dengan payClassSQL):
// manual, online (Tripay produksi), atau sandbox (Tripay sandbox, baris lama
// tanpa penanda mode, provider seed, atau simulated).
func PayClass(provider string, sandbox *bool, simulated bool) string {
	switch {
	case provider == "manual":
		return PayClassManual
	case provider == "tripay" && sandbox != nil && !*sandbox && !simulated:
		return PayClassOnline
	}
	return PayClassSandbox
}

// ReportMaxRows membatasi satu ekspor laporan pembayaran.
const ReportMaxRows = 50000

// csvBOM membuat Excel membaca CSV sebagai UTF-8.
const csvBOM = "\xEF\xBB\xBF"

// wib adalah zona tampilan WIB untuk kolom waktu.
func wib() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

// paymentMode membaca mode pembayaran saat ini (satu sumber: platform.PaymentMode).
func paymentMode() string { return platform.PaymentMode(os.Getenv("TRIPAY_BASE_URL")) }

// ReportEvent adalah identitas event pada laporan.
type ReportEvent struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Venue    string    `json:"venue"`
	Status   string    `json:"status"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	PriceIDR int64     `json:"price_idr"`
	Capacity int       `json:"capacity"`
	OrgName  string    `json:"org_name"`
}

// loadReportEvent membaca event milik org (nil bila tidak ada: 404).
func loadReportEvent(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID, eventID string) (*ReportEvent, error) {
	var e ReportEvent
	err := q.QueryRow(ctx, `SELECT e.id::text, e.title, e.venue, e.status, e.starts_at, e.ends_at, e.price_idr, e.capacity, o.name
		FROM events e JOIN organizations o ON o.id = e.org_id
		WHERE e.id = $1::uuid AND e.org_id = $2::uuid`, eventID, orgID).
		Scan(&e.ID, &e.Title, &e.Venue, &e.Status, &e.StartsAt, &e.EndsAt, &e.PriceIDR, &e.Capacity, &e.OrgName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e.StartsAt, e.EndsAt = e.StartsAt.UTC(), e.EndsAt.UTC()
	return &e, nil
}

// SummaryParticipants adalah angka peserta untuk LPJ.
type SummaryParticipants struct {
	Registrations       int            `json:"registrations"` // semua pendaftaran, semua status
	Confirmed           int            `json:"confirmed"`
	PendingPayment      int            `json:"pending_payment"`
	Cancelled           int            `json:"cancelled"`
	Expired             int            `json:"expired"`
	Refunded            int            `json:"refunded"`
	PaidOnline          int            `json:"paid_online"`  // terkonfirmasi lewat Tripay produksi
	PaidSandbox         int            `json:"paid_sandbox"` // terkonfirmasi lewat Tripay sandbox/simulasi
	PaidManual          int            `json:"paid_manual"`  // terkonfirmasi lewat pembayaran manual panitia
	Free                int            `json:"free"`         // terkonfirmasi tanpa pembayaran
	Attended            int            `json:"attended"`
	AttendedByMethod    map[string]int `json:"attended_by_method"`
	CertificatesIssued  int            `json:"certificates_issued"` // terbit dan tidak dicabut
	CertificatesRevoked int            `json:"certificates_revoked"`
}

// SummaryFinance adalah angka keuangan event dari buku kas (ledger_entries
// ber-event_id ini; entri tingkat org tanpa event tidak ikut).
type SummaryFinance struct {
	TicketIncomeIDR        int64 `json:"ticket_income_idr"`
	TicketIncomeOnlineIDR  int64 `json:"ticket_income_online_idr"`
	TicketIncomeManualIDR  int64 `json:"ticket_income_manual_idr"`
	TicketIncomeSandboxIDR int64 `json:"ticket_income_sandbox_idr"` // bukan uang sungguhan
	CustomerFeeIDR         int64 `json:"customer_fee_idr"`          // biaya layanan dibayar peserta (bukan pemasukan)
	FeeIDR                 int64 `json:"fee_idr"`                   // biaya Tripay yang ditanggung penyelenggara
	SponsorIDR             int64 `json:"sponsor_idr"`
	ExpenseIDR             int64 `json:"expense_idr"`
	RefundIDR              int64 `json:"refund_idr"` // pengecualian yang dananya sudah dikembalikan
	RefundPendingCount     int   `json:"refund_pending_count"`
	RefundPendingIDR       int64 `json:"refund_pending_idr"`
	RefundDeclinedCount    int   `json:"refund_declined_count"`
	// NetIDR: neto kegiatan = tiket - biaya - refund + sponsor - pengeluaran.
	NetIDR int64 `json:"net_idr"`
	// PayoutIDR: dana yang sudah disetor ke bendahara (bukan biaya kegiatan).
	PayoutIDR int64 `json:"payout_idr"`
	// BalanceIDR: neto - setoran = saldo buku kas event yang belum disetor.
	BalanceIDR int64 `json:"balance_idr"`
}

// SummaryEntry adalah satu entri manual (sponsor, pengeluaran, setoran) untuk lampiran LPJ.
type SummaryEntry struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	AmountIDR   int64     `json:"amount_idr"`
	OccurredAt  time.Time `json:"occurred_at"`
	Reversed    bool      `json:"reversed"` // sudah dibalik (tidak dihitung)
	FundsSource *string   `json:"funds_source,omitempty"`
}

// FinanceSummary (skema FinanceSummary) adalah ringkasan LPJ satu event.
type FinanceSummary struct {
	Event        ReportEvent         `json:"event"`
	Participants SummaryParticipants `json:"participants"`
	Finance      SummaryFinance      `json:"finance"`
	Sponsors     []SummaryEntry      `json:"sponsors"`
	Expenses     []SummaryEntry      `json:"expenses"`
	Payouts      []SummaryEntry      `json:"payouts"`
	Notes        []string            `json:"notes"`
	PaymentMode  string              `json:"payment_mode"`
	AuditSeq     int64               `json:"audit_seq"` // nomor urut audit terakhir saat ringkasan dibuat (jejak)
	GeneratedAt  time.Time           `json:"generated_at"`
}

// readOnlySnapshot membuka transaksi baca REPEATABLE READ agar semua angka
// laporan berasal dari satu potret data.
func (h *handler) readOnlySnapshot(ctx context.Context) (pgx.Tx, error) {
	return h.d.DB.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
}

// financeSummary: GET /orgs/{orgID}/events/{eventId}/finance-summary. Ringkasan
// LPJ (peserta, kehadiran, sertifikat, pemasukan per sumber, biaya, sponsor,
// pengeluaran, refund, setoran, neto) untuk halaman cetak. Hanya agregat dan
// keterangan entri manual; tanpa data pribadi peserta.
func (h *handler) financeSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok1 := parseUUID(chi.URLParam(r, "orgID"))
	eventID, ok2 := parseUUID(chi.URLParam(r, "eventId"))
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	tx, err := h.readOnlySnapshot(ctx)
	if err != nil {
		h.fail(w, r, err, "finance-summary begin")
		return
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	ev, err := loadReportEvent(ctx, tx, orgID, eventID)
	if err != nil {
		h.fail(w, r, err, "finance-summary event")
		return
	}
	if ev == nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	s, err := loadFinanceSummary(ctx, tx, orgID, *ev)
	if err != nil {
		h.fail(w, r, err, "finance-summary")
		return
	}
	s.GeneratedAt = h.now().UTC()
	httpx.JSON(w, http.StatusOK, s)
}

// loadFinanceSummary menghitung ringkasan LPJ di dalam tx baca.
func loadFinanceSummary(ctx context.Context, tx pgx.Tx, orgID string, ev ReportEvent) (*FinanceSummary, error) {
	s := &FinanceSummary{Event: ev, PaymentMode: paymentMode(), Sponsors: []SummaryEntry{}, Expenses: []SummaryEntry{},
		Payouts: []SummaryEntry{}, Notes: []string{}}
	s.Participants.AttendedByMethod = map[string]int{}
	p := &s.Participants
	if err := tx.QueryRow(ctx, `SELECT count(*),
			count(*) FILTER (WHERE r.status = 'confirmed'),
			count(*) FILTER (WHERE r.status = 'pending_payment'),
			count(*) FILTER (WHERE r.status = 'cancelled'),
			count(*) FILTER (WHERE r.status = 'expired'),
			count(*) FILTER (WHERE r.status = 'refunded'),
			count(*) FILTER (WHERE r.status = 'confirmed' AND p.id IS NOT NULL AND (`+payClassSQL+`) = 'online'),
			count(*) FILTER (WHERE r.status = 'confirmed' AND p.id IS NOT NULL AND (`+payClassSQL+`) = 'sandbox'),
			count(*) FILTER (WHERE r.status = 'confirmed' AND p.id IS NOT NULL AND (`+payClassSQL+`) = 'manual'),
			count(*) FILTER (WHERE r.status = 'confirmed' AND p.id IS NULL)
		FROM registrations r LEFT JOIN payments p ON p.id = r.confirmed_payment_id
		WHERE r.event_id = $1::uuid`, ev.ID).
		Scan(&p.Registrations, &p.Confirmed, &p.PendingPayment, &p.Cancelled, &p.Expired, &p.Refunded,
			&p.PaidOnline, &p.PaidSandbox, &p.PaidManual, &p.Free); err != nil {
		return nil, fmt.Errorf("peserta: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT a.entry_method, count(*) FROM attendances a
		JOIN registrations r ON r.id = a.registration_id
		WHERE a.event_id = $1::uuid AND r.status = 'confirmed' GROUP BY a.entry_method`, ev.ID)
	if err != nil {
		return nil, fmt.Errorf("kehadiran: %w", err)
	}
	for rows.Next() {
		var m string
		var n int
		if err := rows.Scan(&m, &n); err != nil {
			rows.Close()
			return nil, err
		}
		p.AttendedByMethod[m] = n
		p.Attended += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE revoked_at IS NULL), count(*) FILTER (WHERE revoked_at IS NOT NULL)
		FROM certificates WHERE event_id = $1::uuid`, ev.ID).Scan(&p.CertificatesIssued, &p.CertificatesRevoked); err != nil {
		return nil, fmt.Errorf("sertifikat: %w", err)
	}

	f := &s.Finance
	// Jumlah per jenis dan arah (termasuk entri pembalik), pemasukan tiket dipisah per kelas pembayaran.
	rows, err = tx.Query(ctx, `SELECT l.kind, l.direction, COALESCE((`+payClassSQL+`), ''), COALESCE(sum(l.amount), 0)
		FROM ledger_entries l
		LEFT JOIN payments p ON p.event_id = $2::uuid AND l.kind = 'ticket_income' AND l.source_type = 'payment'
			AND p.id::text = l.source_id
		WHERE l.org_id = $1::uuid AND l.event_id = $2::uuid
		GROUP BY 1, 2, 3`, orgID, ev.ID)
	if err != nil {
		return nil, fmt.Errorf("ledger: %w", err)
	}
	for rows.Next() {
		var kind, dir, class string
		var sum int64
		if err := rows.Scan(&kind, &dir, &class, &sum); err != nil {
			rows.Close()
			return nil, err
		}
		in := sum
		if dir == DirOut {
			in = -sum
		}
		switch kind {
		case KindTicketIncome:
			f.TicketIncomeIDR += in
			switch class {
			case PayClassManual:
				f.TicketIncomeManualIDR += in
			case PayClassOnline:
				f.TicketIncomeOnlineIDR += in
			default:
				f.TicketIncomeSandboxIDR += in
			}
		case KindFee:
			f.FeeIDR -= in
		case KindSponsor:
			f.SponsorIDR += in
		case KindExpense:
			f.ExpenseIDR -= in
		case KindRefund:
			f.RefundIDR -= in
		case KindPayout:
			f.PayoutIDR -= in
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	f.NetIDR = f.TicketIncomeIDR - f.FeeIDR - f.RefundIDR + f.SponsorIDR - f.ExpenseIDR
	f.BalanceIDR = f.NetIDR - f.PayoutIDR
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'pending'),
			COALESCE(sum(amount) FILTER (WHERE status = 'pending'), 0),
			count(*) FILTER (WHERE status = 'declined')
		FROM refunds WHERE event_id = $1::uuid AND org_id = $2::uuid`, ev.ID, orgID).
		Scan(&f.RefundPendingCount, &f.RefundPendingIDR, &f.RefundDeclinedCount); err != nil {
		return nil, fmt.Errorf("refund: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(fee_customer), 0) FROM payments
		WHERE event_id = $1::uuid AND org_id = $2::uuid AND status IN ('PAID', 'REFUND')`, ev.ID, orgID).
		Scan(&f.CustomerFeeIDR); err != nil {
		return nil, fmt.Errorf("biaya layanan: %w", err)
	}

	rows, err = tx.Query(ctx, `SELECT l.id::text, l.kind, l.description, l.amount, l.occurred_at, l.funds_source,
			EXISTS (SELECT 1 FROM ledger_entries x WHERE x.reverses_entry_id = l.id)
		FROM ledger_entries l
		WHERE l.org_id = $1::uuid AND l.event_id = $2::uuid AND l.source_type = 'manual'
		  AND l.kind IN ('sponsor', 'expense', 'payout')
		ORDER BY l.occurred_at, l.id LIMIT 2000`, orgID, ev.ID)
	if err != nil {
		return nil, fmt.Errorf("entri manual: %w", err)
	}
	for rows.Next() {
		var e SummaryEntry
		var kind string
		if err := rows.Scan(&e.ID, &kind, &e.Description, &e.AmountIDR, &e.OccurredAt, &e.FundsSource, &e.Reversed); err != nil {
			rows.Close()
			return nil, err
		}
		e.OccurredAt = e.OccurredAt.UTC()
		switch kind {
		case KindSponsor:
			s.Sponsors = append(s.Sponsors, e)
		case KindExpense:
			s.Expenses = append(s.Expenses, e)
		default:
			s.Payouts = append(s.Payouts, e)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT seq FROM audit_head WHERE id = 1`).Scan(&s.AuditSeq); err != nil {
		return nil, fmt.Errorf("audit seq: %w", err)
	}
	if f.TicketIncomeSandboxIDR != 0 {
		s.Notes = append(s.Notes, fmt.Sprintf("Pemasukan tiket %s berasal dari pembayaran mode sandbox atau data simulasi, bukan uang sungguhan.",
			formatRupiah(f.TicketIncomeSandboxIDR)))
	}
	if f.RefundPendingCount > 0 {
		s.Notes = append(s.Notes, fmt.Sprintf("Ada %d pengecualian refund (%s) yang belum diputuskan panitia.",
			f.RefundPendingCount, formatRupiah(f.RefundPendingIDR)))
	}
	return s, nil
}

// formatRupiah menulis nominal sebagai "Rp25.000" (pemisah ribuan titik).
func formatRupiah(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	digits := strconv.FormatInt(v, 10)
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-Rp" + b.String()
	}
	return "Rp" + b.String()
}

// Status pembayaran pada laporan (gabungan payments.status dan keputusan refund).
const (
	ReportStatusPaid           = "paid"
	ReportStatusRefundPending  = "refund_pending"
	ReportStatusRefunded       = "refunded"
	ReportStatusRefundDeclined = "refund_declined"
)

var reportStatusLabels = map[string]string{
	ReportStatusPaid:           "Lunas",
	ReportStatusRefundPending:  "Lunas, pengecualian menunggu keputusan",
	ReportStatusRefunded:       "Dana dikembalikan",
	ReportStatusRefundDeclined: "Lunas, pengecualian tidak dikembalikan",
}

// ReportStatus menurunkan status laporan dari status payment dan status refund
// (refundStatus kosong = tidak ada pengecualian).
func ReportStatus(paymentStatus, refundStatus string) string {
	switch {
	case paymentStatus == "REFUND", refundStatus == RefundStatusCompleted:
		return ReportStatusRefunded
	case refundStatus == RefundStatusPending:
		return ReportStatusRefundPending
	case refundStatus == RefundStatusDeclined:
		return ReportStatusRefundDeclined
	}
	return ReportStatusPaid
}

// ReportStatusLabel mengembalikan label status laporan.
func ReportStatusLabel(status string) string { return labelOr(reportStatusLabels, status) }

// SourceLabel menamai sumber pembayaran untuk laporan dan bukti bayar.
func SourceLabel(class, provider, manualChannel string) string {
	switch {
	case class == PayClassManual && manualChannel == "transfer":
		return "Transfer (dicatat panitia)"
	case class == PayClassManual:
		return "Tunai (dicatat panitia)"
	case class == PayClassOnline:
		return "Tripay"
	case provider == "tripay":
		return "Tripay sandbox (bukan uang sungguhan)"
	}
	return "Data simulasi (bukan uang sungguhan)"
}

// PaymentReportRow (skema PaymentReportRow) adalah satu pembayaran lunas event.
// Data minimal: tanpa email maupun NPM.
type PaymentReportRow struct {
	No                int        `json:"no"`
	PaymentID         string     `json:"payment_id"`
	RegistrationID    string     `json:"registration_id"`
	Name              string     `json:"name"`
	Class             string     `json:"class"` // online | sandbox | manual
	SourceLabel       string     `json:"source_label"`
	Method            string     `json:"method"`
	MerchantRef       string     `json:"merchant_ref"`
	ProviderRef       *string    `json:"provider_ref"`
	PriceIDR          int64      `json:"price_idr"`
	FeeCustomerIDR    int64      `json:"fee_customer_idr"`
	TotalIDR          int64      `json:"total_idr"`
	FeeMerchantIDR    int64      `json:"fee_merchant_idr"`
	NetIDR            int64      `json:"net_idr"` // harga - biaya Tripay (yang diterima penyelenggara)
	PaidAt            *time.Time `json:"paid_at"`
	Status            string     `json:"status"`
	StatusLabel       string     `json:"status_label"`
	RefundReason      *string    `json:"refund_reason"`
	RefundReasonLabel *string    `json:"refund_reason_label"`
}

// PaymentReportTotals adalah jumlah kolom laporan pembayaran.
type PaymentReportTotals struct {
	Count          int   `json:"count"`
	PriceIDR       int64 `json:"price_idr"`
	FeeCustomerIDR int64 `json:"fee_customer_idr"`
	TotalIDR       int64 `json:"total_idr"`
	FeeMerchantIDR int64 `json:"fee_merchant_idr"`
	NetIDR         int64 `json:"net_idr"`
	OnlineIDR      int64 `json:"online_idr"`  // harga dari pembayaran Tripay produksi
	ManualIDR      int64 `json:"manual_idr"`  // harga dari pembayaran manual panitia
	SandboxIDR     int64 `json:"sandbox_idr"` // harga dari pembayaran sandbox/simulasi
	RefundedIDR    int64 `json:"refunded_idr"`
}

// PaymentReport (skema PaymentReport) adalah bentuk JSON laporan pembayaran event.
type PaymentReport struct {
	Event       ReportEvent         `json:"event"`
	PaymentMode string              `json:"payment_mode"`
	GeneratedAt time.Time           `json:"generated_at"`
	Items       []PaymentReportRow  `json:"items"`
	Totals      PaymentReportTotals `json:"totals"`
}

// loadPaymentReport membaca pembayaran lunas (PAID/REFUND) event, paling banyak
// ReportMaxRows+1 baris agar pemanggil bisa mendeteksi data yang terlalu banyak.
func loadPaymentReport(ctx context.Context, tx pgx.Tx, orgID, eventID string) ([]PaymentReportRow, PaymentReportTotals, error) {
	var t PaymentReportTotals
	rows, err := tx.Query(ctx, `SELECT p.id::text, p.registration_id::text,
			CASE WHEN u.erased_at IS NULL THEN u.full_name ELSE '(dihapus)' END,
			`+payClassSQL+`, p.provider, COALESCE(m.channel, ''), p.method, p.merchant_ref, p.provider_ref, p.amount,
			COALESCE(p.fee_customer, 0), COALESCE(p.total_amount, p.amount + COALESCE(p.fee_customer, 0)),
			COALESCE(p.fee_merchant, 0), p.paid_at, p.status, COALESCE(f.status, ''), f.reason
		FROM payments p
		JOIN registrations g ON g.id = p.registration_id
		JOIN users u ON u.id = g.user_id
		LEFT JOIN refunds f ON f.payment_id = p.id
		LEFT JOIN manual_payments m ON m.payment_id = p.id
		WHERE p.event_id = $1::uuid AND p.org_id = $2::uuid AND p.status IN ('PAID', 'REFUND')
		ORDER BY p.paid_at NULLS LAST, p.created_at, p.id
		LIMIT `+strconv.Itoa(ReportMaxRows+1), eventID, orgID)
	if err != nil {
		return nil, t, fmt.Errorf("laporan pembayaran: %w", err)
	}
	defer rows.Close()
	out := []PaymentReportRow{}
	for rows.Next() {
		var x PaymentReportRow
		var provider, channel, payStatus, refundStatus string
		if err := rows.Scan(&x.PaymentID, &x.RegistrationID, &x.Name, &x.Class, &provider, &channel, &x.Method, &x.MerchantRef,
			&x.ProviderRef, &x.PriceIDR, &x.FeeCustomerIDR, &x.TotalIDR, &x.FeeMerchantIDR, &x.PaidAt, &payStatus,
			&refundStatus, &x.RefundReason); err != nil {
			return nil, t, err
		}
		x.No = len(out) + 1
		x.SourceLabel = SourceLabel(x.Class, provider, channel)
		x.NetIDR = x.PriceIDR - x.FeeMerchantIDR
		if x.PaidAt != nil {
			at := x.PaidAt.UTC()
			x.PaidAt = &at
		}
		x.Status = ReportStatus(payStatus, refundStatus)
		x.StatusLabel = ReportStatusLabel(x.Status)
		if x.RefundReason != nil {
			l := RefundReasonLabel(*x.RefundReason)
			x.RefundReasonLabel = &l
		}
		t.Count++
		t.PriceIDR += x.PriceIDR
		t.FeeCustomerIDR += x.FeeCustomerIDR
		t.TotalIDR += x.TotalIDR
		t.FeeMerchantIDR += x.FeeMerchantIDR
		t.NetIDR += x.NetIDR
		switch x.Class {
		case PayClassOnline:
			t.OnlineIDR += x.PriceIDR
		case PayClassManual:
			t.ManualIDR += x.PriceIDR
		default:
			t.SandboxIDR += x.PriceIDR
		}
		if x.Status == ReportStatusRefunded {
			t.RefundedIDR += x.PriceIDR
		}
		out = append(out, x)
	}
	return out, t, rows.Err()
}

// paymentReport: GET /orgs/{orgID}/events/{eventId}/payments/export?format=csv|json.
// Laporan pembayaran per event untuk bendahara (rekonsiliasi dengan settlement
// Tripay dan lampiran LPJ). CSV ber-BOM (bawaan) atau JSON untuk tampilan cetak.
// Setiap ekspor diaudit payments.exported secara fail-closed.
func (h *handler) paymentReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok1 := parseUUID(chi.URLParam(r, "orgID"))
	eventID, ok2 := parseUUID(chi.URLParam(r, "eventId"))
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "json" {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter format harus csv atau json.")
		return
	}
	tx, err := h.readOnlySnapshot(ctx)
	if err != nil {
		h.fail(w, r, err, "payment-report begin")
		return
	}
	ev, err := loadReportEvent(ctx, tx, orgID, eventID)
	if err != nil {
		_ = tx.Rollback(ctx)
		h.fail(w, r, err, "payment-report event")
		return
	}
	if ev == nil {
		_ = tx.Rollback(ctx)
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	items, totals, err := loadPaymentReport(ctx, tx, orgID, eventID)
	_ = tx.Rollback(context.WithoutCancel(ctx))
	if err != nil {
		h.fail(w, r, err, "payment-report rows")
		return
	}
	if len(items) > ReportMaxRows {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "EXPORT_TOO_LARGE", "Data terlalu banyak untuk diekspor sekaligus.")
		return
	}
	// Fail-closed: audit wajib tercatat sebelum data dikirim.
	if err := h.d.DB.InTx(ctx, func(dtx *db.Tx) error {
		dtx.Audit(audit.Entry{ActorType: actorType(r), ActorID: actorID(r), SourceSystem: "panel", Action: "payments.exported",
			EntityType: "event", EntityID: eventID, OrgID: ptrUUID(orgID), EventID: ptrUUID(eventID),
			Details: map[string]any{"rows": len(items), "format": format}})
		return nil
	}); err != nil {
		h.fail(w, r, err, "payment-report audit")
		return
	}
	now := h.now()
	if format == "json" {
		httpx.JSON(w, http.StatusOK, PaymentReport{Event: *ev, PaymentMode: paymentMode(), GeneratedAt: now.UTC(), Items: items, Totals: totals})
		return
	}
	loc := wib()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="pembayaran-%s.csv"`, now.In(loc).Format("20060102-1504")))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if err := writePaymentReportCSV(w, items, loc); err != nil && h.d.Log != nil {
		h.d.Log.WarnContext(ctx, "ledger: tulis CSV laporan pembayaran terputus", "err", err)
	}
}

// writePaymentReportCSV menulis BOM, header, dan baris. Semua sel teks
// dinetralkan (NeutralizeCSV) agar tidak dieksekusi sebagai formula.
func writePaymentReportCSV(w io.Writer, items []PaymentReportRow, loc *time.Location) error {
	if _, err := io.WriteString(w, csvBOM); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	if err := cw.Write([]string{"No", "Nama", "Sumber", "Metode", "Merchant ref", "Referensi Tripay", "Harga",
		"Biaya layanan peserta", "Total dibayar", "Biaya Tripay", "Diterima penyelenggara", "Waktu bayar (WIB)", "Status",
		"Jenis pengecualian"}); err != nil {
		return err
	}
	opt := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	num := func(v int64) string { return strconv.FormatInt(v, 10) }
	for _, x := range items {
		paid := ""
		if x.PaidAt != nil {
			paid = x.PaidAt.In(loc).Format("2006-01-02 15:04:05")
		}
		rec := []string{strconv.Itoa(x.No), NeutralizeCSV(x.Name), NeutralizeCSV(x.SourceLabel), NeutralizeCSV(x.Method),
			NeutralizeCSV(x.MerchantRef), NeutralizeCSV(opt(x.ProviderRef)), num(x.PriceIDR), num(x.FeeCustomerIDR),
			num(x.TotalIDR), num(x.FeeMerchantIDR), num(x.NetIDR), paid, NeutralizeCSV(x.StatusLabel),
			NeutralizeCSV(opt(x.RefundReasonLabel))}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
