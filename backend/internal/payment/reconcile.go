package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Rekonsiliasi harian Tripay (BL-58): transaksi PAID di merchant/transactions
// selama beberapa hari terakhir dibandingkan dengan tabel payments. Selisih yang
// aman diterapkan lewat mesin status tunggal (lunas yang terlewat, refund dari
// Tripay), selisih lain ditandai perlu ditinjau, lalu laporannya disimpan di
// payment_reconciliations (tanpa data pribadi) dan, bila ada selisih, diumumkan
// lewat outbox payment.reconcile_differences untuk email admin.

// ReconcileLockKey adalah kunci pg_try_advisory_lock rekonsiliasi (satu putaran aktif).
const ReconcileLockKey int64 = 0x45424850_00000002 // "EBHP" + 2

// ActorReconciler: perubahan dari rekonsiliasi terjadwal.
var ActorReconciler = Actor{Type: "system", ID: "payment-reconciler", Source: "worker:payment-reconciler"}

// Jadwal dan batas rekonsiliasi.
const (
	DefaultReconcileHour = 5 // jam WIB putaran harian
	DefaultReconcileDays = 3 // panjang jendela (hari)
	maxReconcileDays     = 14
	reconcileTick        = 10 * time.Minute
	reconcileRetryFailed = time.Hour
	reconcilePerPage     = 50
	reconcileMaxPages    = 40  // maks 2.000 transaksi per putaran
	reconcileMaxVerify   = 100 // maks transaction/detail per putaran
	reconcileMaxItems    = 500 // selisih yang disimpan per laporan
	// reconcileExpiryMargin: expired_time kanal terpanjang (VA 4.320 mnt); transaksi
	// yang dibuat lebih awal dari jendela - margin tidak mungkin lunas di jendela.
	reconcileExpiryMargin = 72 * time.Hour
	reconcileRunTimeout   = 5 * time.Minute
	reconcileRetention    = "180 days"
)

// reconcileCallGap adalah jeda antarpanggilan Tripay (variabel agar tes cepat).
var reconcileCallGap = 250 * time.Millisecond

// Sumber, status, keparahan, dan aksi laporan.
const (
	ReconSourceSchedule = "schedule"
	ReconSourceManual   = "manual"

	ReconOK          = "ok"
	ReconDifferences = "differences"
	ReconPartial     = "partial"
	ReconFailed      = "failed"

	ReconSeverityDifference = "difference"
	ReconSeverityInfo       = "info"

	ReconActionApplied  = "applied"  // diterapkan lewat mesin status
	ReconActionFlagged  = "flagged"  // ditandai perlu ditinjau
	ReconActionHeld     = "held"     // sudah di antrean tinjauan
	ReconActionReported = "reported" // hanya dilaporkan
)

// Jenis selisih.
const (
	ReconProviderPaidUnknown = "provider_paid_unknown"
	ReconMissedPaid          = "missed_paid"
	ReconAmountDiff          = "amount_diff"
	ReconStatusDiff          = "status_diff"
	ReconMissedRefund        = "missed_refund"
	ReconVerifyError         = "verify_error"
	ReconSimulatedCallback   = "simulated_callback"
	ReconOtherMode           = "other_mode"
)

var reconKindLabels = map[string]string{
	ReconProviderPaidUnknown: "Lunas di Tripay, tidak ada di sistem",
	ReconMissedPaid:          "Lunas di Tripay, belum tercatat lunas di sistem",
	ReconAmountDiff:          "Nominal berbeda dengan data Tripay",
	ReconStatusDiff:          "Tercatat lunas di sistem, tidak lunas di Tripay",
	ReconMissedRefund:        "Dikembalikan oleh Tripay, belum tercatat di sistem",
	ReconVerifyError:         "Status di Tripay belum bisa dicek",
	ReconSimulatedCallback:   "Lunas lewat callback simulasi (demo lokal)",
	ReconOtherMode:           "Pembayaran dari mode Tripay lain (sandbox atau produksi)",
}

var reconStatusLabels = map[string]string{
	ReconOK:          "Cocok",
	ReconDifferences: "Ada selisih",
	ReconPartial:     "Belum lengkap",
	ReconFailed:      "Gagal",
}

// merchantRefPattern: merchant_ref milik aplikasi ini (CHECK payments 00030).
var merchantRefPattern = regexp.MustCompile(`^EBH-[0-9a-f]{32}$`)

// ReconcileSchedule adalah jadwal rekonsiliasi harian dari env.
type ReconcileSchedule struct {
	Enabled bool
	Hour    int // jam WIB putaran harian
	Days    int // panjang jendela (hari)
}

// ReconcileScheduleFromEnv membaca PAYMENT_RECONCILE_HOUR (0-23 WIB, bawaan 5;
// "off" = mati) dan PAYMENT_RECONCILE_DAYS (1-14, bawaan 3). Nilai tidak valid
// memakai bawaan dan dilaporkan di notes.
func ReconcileScheduleFromEnv(get platform.Getenv) (ReconcileSchedule, []string) {
	sc := ReconcileSchedule{Enabled: true, Hour: DefaultReconcileHour, Days: DefaultReconcileDays}
	var notes []string
	switch raw := strings.ToLower(strings.TrimSpace(get("PAYMENT_RECONCILE_HOUR"))); raw {
	case "":
	case "off":
		sc.Enabled = false
	default:
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 && v <= 23 {
			sc.Hour = v
		} else {
			notes = append(notes, "PAYMENT_RECONCILE_HOUR tidak valid (harus 0 sampai 23 atau off); memakai bawaan "+strconv.Itoa(DefaultReconcileHour))
		}
	}
	sc.Days = intEnv(get, "PAYMENT_RECONCILE_DAYS", DefaultReconcileDays, 1, maxReconcileDays, &notes)
	return sc, notes
}

// reconcileDue: putaran terjadwal jatuh tempo bila belum ada putaran sejak jam
// target hari ini (WIB), atau putaran terakhir gagal lebih dari 1 jam lalu.
func reconcileDue(now time.Time, hour int, last *time.Time, lastFailed bool) bool {
	n := now.In(idfmt.WIB)
	target := time.Date(n.Year(), n.Month(), n.Day(), hour, 0, 0, 0, idfmt.WIB)
	if n.Before(target) {
		target = target.AddDate(0, 0, -1)
	}
	switch {
	case last == nil, last.Before(target):
		return true
	case lastFailed && now.Sub(*last) >= reconcileRetryFailed:
		return true
	}
	return false
}

// ReconSummary adalah ringkasan angka satu putaran.
type ReconSummary struct {
	ProviderPaid   int  `json:"provider_paid"`   // transaksi PAID Tripay di jendela (milik aplikasi ini)
	LocalPaid      int  `json:"local_paid"`      // pembayaran Tripay lunas di sistem pada jendela
	Matched        int  `json:"matched"`         // cocok
	Differences    int  `json:"differences"`     // selisih yang perlu perhatian
	Applied        int  `json:"applied"`         // diterapkan otomatis lewat mesin status
	Flagged        int  `json:"flagged"`         // ditandai perlu ditinjau
	Info           int  `json:"info"`            // catatan tanpa tindakan
	Foreign        int  `json:"foreign"`         // merchant_ref bukan milik aplikasi ini
	PagesScanned   int  `json:"pages_scanned"`   // halaman merchant/transactions
	Verified       int  `json:"verified"`        // panggilan transaction/detail
	Unverified     int  `json:"unverified"`      // tidak dicek karena batas per putaran
	VerifyErrors   int  `json:"verify_errors"`   // cek detail yang gagal
	Undecodable    int  `json:"undecodable"`     // baris daftar Tripay yang gagal diurai
	OtherMode      int  `json:"other_mode"`      // pembayaran lunas dari mode Tripay lain; tidak dicek
	Truncated      bool `json:"truncated"`       // daftar Tripay tidak terbaca sampai ujung jendela
	ItemsTruncated bool `json:"items_truncated"` // selisih melebihi batas simpan
}

// ReconItem adalah satu selisih atau catatan (tanpa data pribadi).
type ReconItem struct {
	Kind             string  `json:"kind"`
	KindLabel        string  `json:"kind_label"`
	Severity         string  `json:"severity"`
	Action           string  `json:"action"`
	PaymentID        *string `json:"payment_id"`
	OrgID            *string `json:"org_id"`
	EventID          *string `json:"event_id"`
	MerchantRef      string  `json:"merchant_ref"`
	Reference        string  `json:"reference"`
	LocalStatus      string  `json:"local_status,omitempty"`
	ProviderStatus   string  `json:"provider_status,omitempty"`
	LocalTotalIDR    *int64  `json:"local_total_idr,omitempty"`
	ProviderTotalIDR *int64  `json:"provider_total_idr,omitempty"`
	Detail           string  `json:"detail,omitempty"`
}

// ReconReport (skema PaymentReconciliation) adalah laporan satu putaran.
type ReconReport struct {
	ID          string       `json:"id"`
	Source      string       `json:"source"`
	PaymentMode string       `json:"payment_mode"`
	Status      string       `json:"status"`
	StatusLabel string       `json:"status_label"`
	WindowFrom  time.Time    `json:"window_from"`
	WindowTo    time.Time    `json:"window_to"`
	Summary     ReconSummary `json:"summary"`
	Items       []ReconItem  `json:"items"`
	Error       *string      `json:"error"`
	StartedAt   time.Time    `json:"started_at"`
	FinishedAt  time.Time    `json:"finished_at"`
}

// ReconcileOptions mengatur satu putaran.
type ReconcileOptions struct {
	Days        int    // 0 = DefaultReconcileDays
	Source      string // schedule | manual
	RequestedBy string // admin pemicu (manual)
	// Actor: pelaku perubahan status yang diterapkan; AuditActor: pelaku audit putaran.
	Actor, AuditActor Actor
}

// reconLocal adalah pembayaran lokal yang dicocokkan.
type reconLocal struct {
	ID, OrgID, EventID, MerchantRef, Provider, Status string
	ProviderRef                                       *string
	Amount                                            int64
	TotalAmount, FeeMerchant                          *int64
	Simulated, NeedsReview, SimCallback               bool
	ReviewReason                                      *string
	// Sandbox: mode Tripay saat attempt dibuat (NULL baris lama dibaca sandbox).
	Sandbox bool
}

type reconRun struct {
	s          *Service
	rep        *ReconReport
	actor      Actor
	verifyLeft int
}

// Reconcile menjalankan satu putaran rekonsiliasi lalu menyimpan laporannya.
// Pemanggil memegang advisory lock ReconcileLockKey. Galat Tripay tidak
// menggagalkan fungsi (laporan berstatus failed/partial); galat basis data
// dikembalikan.
func (s *Service) Reconcile(ctx context.Context, opt ReconcileOptions) (*ReconReport, error) {
	lister, ok := s.Provider.(TxnLister)
	if s.Provider == nil || !ok {
		return nil, ErrNotConfigured
	}
	days := opt.Days
	if days <= 0 {
		days = DefaultReconcileDays
	}
	if opt.Source == "" {
		opt.Source = ReconSourceSchedule
	}
	if opt.Actor.ID == "" {
		opt.Actor = ActorReconciler
	}
	if opt.AuditActor.ID == "" {
		opt.AuditActor = opt.Actor
	}
	start := s.now().UTC()
	rep := &ReconReport{Source: opt.Source, PaymentMode: s.Cfg.Mode(), WindowFrom: start.Add(-time.Duration(days) * 24 * time.Hour),
		WindowTo: start, StartedAt: start, Items: []ReconItem{}}
	r := &reconRun{s: s, rep: rep, actor: opt.Actor, verifyLeft: reconcileMaxVerify}
	seen, scanErr := r.scanProvider(ctx, lister)
	var dbErr error
	switch {
	case scanErr != nil && rep.Summary.PagesScanned == 0:
		rep.Status = ReconFailed
		rep.setError("Daftar transaksi Tripay tidak bisa dibaca: " + scanErr.Error())
	default:
		if scanErr != nil {
			rep.Summary.Truncated = true
			rep.setError("Daftar transaksi Tripay terhenti di tengah: " + scanErr.Error())
		}
		if dbErr = r.matchProvider(ctx, seen); dbErr == nil {
			dbErr = r.checkLocal(ctx, seen)
		}
		if ctx.Err() != nil && dbErr == nil {
			rep.Summary.Truncated = true
			rep.setError("Waktu putaran habis sebelum semua transaksi diperiksa.")
		}
		rep.Status = r.status()
		if dbErr != nil {
			rep.Status = ReconFailed
			rep.setError("Kesalahan basis data saat rekonsiliasi.")
		}
	}
	rep.FinishedAt = s.now().UTC()
	rep.StatusLabel = reconStatusLabels[rep.Status]
	if err := s.saveReport(ctx, rep, opt); err != nil {
		return nil, errors.Join(dbErr, err)
	}
	attrs := []any{"status", rep.Status, "provider_paid", rep.Summary.ProviderPaid, "local_paid", rep.Summary.LocalPaid,
		"matched", rep.Summary.Matched, "differences", rep.Summary.Differences, "applied", rep.Summary.Applied,
		"flagged", rep.Summary.Flagged, "truncated", rep.Summary.Truncated}
	switch rep.Status {
	case ReconOK:
		s.log().InfoContext(ctx, "rekonsiliasi pembayaran selesai", attrs...)
	case ReconFailed:
		s.log().ErrorContext(ctx, "rekonsiliasi pembayaran gagal", attrs...)
	default:
		s.log().WarnContext(ctx, "rekonsiliasi pembayaran menemukan selisih atau belum lengkap", attrs...)
	}
	return rep, dbErr
}

func (rep *ReconReport) setError(msg string) {
	msg = truncate(redactDigits(msg), 500)
	rep.Error = &msg
}

// status: selisih lebih dulu, lalu belum lengkap, lalu cocok.
func (r *reconRun) status() string {
	sm := r.rep.Summary
	switch {
	case sm.Differences > 0:
		return ReconDifferences
	case sm.Truncated || sm.Unverified > 0 || sm.VerifyErrors > 0 || sm.Undecodable > 0:
		return ReconPartial
	}
	return ReconOK
}

func (r *reconRun) add(it ReconItem) {
	it.KindLabel = reconKindLabels[it.Kind]
	switch {
	case it.Severity == ReconSeverityDifference:
		r.rep.Summary.Differences++
	default:
		r.rep.Summary.Info++
	}
	switch it.Action {
	case ReconActionApplied:
		r.rep.Summary.Applied++
	case ReconActionFlagged:
		r.rep.Summary.Flagged++
	}
	if len(r.rep.Items) >= reconcileMaxItems {
		r.rep.Summary.ItemsTruncated = true
		return
	}
	r.rep.Items = append(r.rep.Items, it)
}

func (r *reconRun) pause(ctx context.Context) error {
	if reconcileCallGap <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(reconcileCallGap)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// scanProvider membaca transaksi PAID Tripay terbaru dulu sampai melewati jendela
// (dikurangi margin kedaluwarsa terpanjang), halaman terakhir, atau batas halaman.
func (r *reconRun) scanProvider(ctx context.Context, lister TxnLister) (map[string]Txn, error) {
	seen := map[string]Txn{}
	stopBefore := r.rep.WindowFrom.Add(-reconcileExpiryMargin)
	for page := 1; ; page++ {
		if page > reconcileMaxPages {
			r.rep.Summary.Truncated = true
			return seen, nil
		}
		if page > 1 {
			if err := r.pause(ctx); err != nil {
				return seen, err
			}
		}
		pctx, cancel := context.WithTimeout(ctx, r.s.Cfg.DetailTimeout)
		pg, err := lister.ListTransactions(pctx, StatusPaid, page, reconcilePerPage)
		cancel()
		if err != nil {
			return seen, err
		}
		r.rep.Summary.PagesScanned++
		r.rep.Summary.Undecodable += pg.Undecodable
		var oldest time.Time
		for _, t := range pg.Items {
			at := t.CreatedAt
			if at.IsZero() {
				at = t.PaidAt
			}
			if !at.IsZero() && (oldest.IsZero() || at.Before(oldest)) {
				oldest = at
			}
			if t.Status != StatusPaid || (!t.PaidAt.IsZero() && t.PaidAt.Before(r.rep.WindowFrom)) {
				continue
			}
			if !merchantRefPattern.MatchString(t.MerchantRef) {
				r.rep.Summary.Foreign++
				continue
			}
			if _, dup := seen[t.MerchantRef]; !dup {
				r.rep.Summary.ProviderPaid++
			}
			seen[t.MerchantRef] = t
		}
		switch {
		case len(pg.Items) == 0 && pg.Undecodable == 0:
			return seen, nil
		case pg.LastPage > 0 && page >= pg.LastPage:
			return seen, nil
		case !oldest.IsZero() && oldest.Before(stopBefore):
			return seen, nil
		}
	}
}

func (s *Service) loadLocalByRefs(ctx context.Context, refs []string) (map[string]reconLocal, error) {
	out := map[string]reconLocal{}
	if len(refs) == 0 {
		return out, nil
	}
	rows, err := s.DB.Pool.Query(ctx, `SELECT p.id::text, p.org_id::text, p.event_id::text, p.merchant_ref, p.provider, p.status,
			p.provider_ref, p.amount, p.total_amount, p.fee_merchant, p.simulated, p.needs_review, p.review_reason, false,
			COALESCE(p.sandbox, true)
		FROM payments p WHERE p.merchant_ref = ANY($1::text[])`, refs)
	if err != nil {
		return nil, err
	}
	locals, err := pgx.CollectRows(rows, scanReconLocal)
	if err != nil {
		return nil, err
	}
	for _, l := range locals {
		out[l.MerchantRef] = l
	}
	return out, nil
}

func scanReconLocal(row pgx.CollectableRow) (reconLocal, error) {
	var l reconLocal
	err := row.Scan(&l.ID, &l.OrgID, &l.EventID, &l.MerchantRef, &l.Provider, &l.Status, &l.ProviderRef, &l.Amount,
		&l.TotalAmount, &l.FeeMerchant, &l.Simulated, &l.NeedsReview, &l.ReviewReason, &l.SimCallback, &l.Sandbox)
	return l, err
}

func (l reconLocal) item(kind, severity, action string, t *Txn) ReconItem {
	id, org, ev := l.ID, l.OrgID, l.EventID
	it := ReconItem{Kind: kind, Severity: severity, Action: action, PaymentID: &id, OrgID: &org, EventID: &ev,
		MerchantRef: l.MerchantRef, LocalStatus: l.Status}
	if l.ProviderRef != nil {
		it.Reference = *l.ProviderRef
	}
	total := l.Amount
	if l.TotalAmount != nil {
		total = *l.TotalAmount
	}
	it.LocalTotalIDR = &total
	if t != nil {
		it.ProviderStatus = t.Status
		if t.Reference != "" {
			it.Reference = t.Reference
		}
		if t.HasAmounts {
			pt := t.TotalAmount
			it.ProviderTotalIDR = &pt
		}
	}
	return it
}

// sandboxRun: putaran berjalan di mode sandbox. Pembayaran yang dibuat di mode
// lain tidak dikenal API Tripay mode ini (merchant dan basis data transaksinya
// terpisah), jadi tidak boleh dicek atau ditandai berdasarkan jawaban API ini.
func (r *reconRun) sandboxRun() bool { return r.rep.PaymentMode == platform.PaymentModeSandbox }

// otherMode mencatat pembayaran dari mode lain sebagai info tanpa tindakan.
func (r *reconRun) otherMode(l reconLocal, t *Txn) {
	r.rep.Summary.OtherMode++
	it := l.item(ReconOtherMode, ReconSeverityInfo, ReconActionReported, t)
	it.Detail = "Dibuat di mode Tripay lain; tidak dicek terhadap Tripay mode ini dan tidak ditandai."
	r.add(it)
}

func (l reconLocal) held() bool {
	return l.NeedsReview && l.ReviewReason != nil && slices.Contains(heldReasons, *l.ReviewReason)
}

// amountsDiffer membandingkan nominal pembayaran lunas dengan data Tripay
// (hanya field yang tersedia di kedua sisi).
func amountsDiffer(l reconLocal, t Txn) bool {
	if !t.HasAmounts {
		return false
	}
	if t.TotalAmount-t.FeeCustomer != l.Amount || (l.TotalAmount != nil && *l.TotalAmount != t.TotalAmount) {
		return true
	}
	return l.FeeMerchant != nil && *l.FeeMerchant != t.FeeMerchant
}

// matchProvider mencocokkan transaksi PAID Tripay dengan payments lokal.
func (r *reconRun) matchProvider(ctx context.Context, seen map[string]Txn) error {
	refs := make([]string, 0, len(seen))
	for ref := range seen {
		refs = append(refs, ref)
	}
	slices.Sort(refs)
	locals, err := r.s.loadLocalByRefs(ctx, refs)
	if err != nil {
		return err
	}
	for _, ref := range refs {
		if ctx.Err() != nil {
			return nil
		}
		t := seen[ref]
		l, ok := locals[ref]
		switch {
		case !ok:
			// merchant_ref berpola aplikasi ini tetapi tidak ada di DB. Di mode sandbox
			// biasanya transaksi instans lain (mis. demo lokal) yang memakai merchant
			// sandbox yang sama, jadi hanya dicatat sebagai info.
			sev, detail := ReconSeverityDifference, "Periksa transaksi ini di dasbor Tripay; uang masuk tanpa pembayaran yang dikenal sistem."
			if r.rep.PaymentMode == platform.PaymentModeSandbox {
				sev, detail = ReconSeverityInfo, "Mode sandbox: kemungkinan transaksi dari instans lain yang memakai merchant sandbox yang sama."
			}
			it := ReconItem{Kind: ReconProviderPaidUnknown, Severity: sev, Action: ReconActionReported,
				MerchantRef: ref, Reference: t.Reference, ProviderStatus: t.Status, Detail: detail}
			if t.HasAmounts {
				pt := t.TotalAmount
				it.ProviderTotalIDR = &pt
			}
			r.add(it)
		case !providerBacked(l.Provider, l.Simulated):
			r.add(l.item(ReconStatusDiff, ReconSeverityInfo, ReconActionReported, &t))
		case l.Sandbox != r.sandboxRun():
			r.otherMode(l, &t)
		case l.Status == StatusPaid:
			if !amountsDiffer(l, t) {
				r.rep.Summary.Matched++
				continue
			}
			r.flag(ctx, l, &t, ReconAmountDiff, ReviewReconcileAmountDiff,
				"Harga, total, atau biaya Tripay di sistem berbeda dengan data Tripay.")
		case l.Status == StatusRefund:
			r.flag(ctx, l, &t, ReconStatusDiff, ReviewReconcileStatusDiff,
				"Sistem mencatat pembayaran ini dikembalikan, tetapi daftar Tripay mencatat lunas.")
		case l.held():
			it := l.item(ReconMissedPaid, ReconSeverityDifference, ReconActionHeld, &t)
			it.Detail = "Sudah di antrean tinjauan; menunggu keputusan panitia."
			r.add(it)
		default:
			r.applyMissedPaid(ctx, l)
		}
	}
	return nil
}

// flag menandai pembayaran perlu ditinjau dari rekonsiliasi lalu mencatat selisihnya.
func (r *reconRun) flag(ctx context.Context, l reconLocal, t *Txn, kind, reason, detail string) {
	it := l.item(kind, ReconSeverityDifference, ReconActionFlagged, t)
	it.Detail = detail
	changed, err := r.s.flagFromReconcile(ctx, l.ID, reason, r.actor, kind)
	switch {
	case err != nil:
		it.Action = ReconActionReported
		it.Detail += " Gagal menandai untuk ditinjau."
		r.s.log().WarnContext(ctx, "rekonsiliasi: tandai tinjauan", "payment_id", l.ID, "err", err)
	case !changed:
		it.Action = ReconActionHeld
	}
	r.add(it)
}

// verify membaca status satu transaksi lewat transaction/detail (kuota per putaran).
func (r *reconRun) verify(ctx context.Context, merchantRef string, providerRef *string) (*Txn, bool, error) {
	if r.verifyLeft <= 0 {
		r.rep.Summary.Unverified++
		return nil, false, nil
	}
	if err := r.pause(ctx); err != nil {
		return nil, false, err
	}
	r.verifyLeft--
	r.rep.Summary.Verified++
	t, err := r.s.fetchProvider(ctx, merchantRef, providerRef)
	if err != nil && IsNotFound(err) {
		return nil, true, nil
	}
	return t, true, err
}

// applyMissedPaid: Tripay lunas, sistem belum. Dipastikan lewat detail lalu
// diterapkan lewat mesin status (konfirmasi, diterima terlambat, atau pengecualian refund).
func (r *reconRun) applyMissedPaid(ctx context.Context, l reconLocal) {
	t, checked, err := r.verify(ctx, l.MerchantRef, l.ProviderRef)
	switch {
	case !checked && err == nil:
		it := l.item(ReconMissedPaid, ReconSeverityDifference, ReconActionReported, nil)
		it.Detail = "Batas cek detail per putaran tercapai; dicek pada putaran berikutnya."
		r.add(it)
		return
	case err != nil:
		r.rep.Summary.VerifyErrors++
		it := l.item(ReconMissedPaid, ReconSeverityDifference, ReconActionReported, nil)
		it.Detail = "Daftar Tripay mencatat lunas, tetapi detail transaksi belum bisa dibaca."
		r.add(it)
		return
	case t == nil || t.Status != StatusPaid:
		st := "tidak ditemukan"
		if t != nil {
			st = t.Status
		}
		it := l.item(ReconMissedPaid, ReconSeverityDifference, ReconActionReported, t)
		it.Detail = "Daftar Tripay mencatat lunas, tetapi detail transaksi berstatus " + st + "."
		r.add(it)
		return
	}
	out, _, err := r.s.ApplyProviderStatus(ctx, Update{MerchantRef: l.MerchantRef, Reference: t.Reference,
		Status: t.Status, Txn: t, Actor: r.actor})
	it := l.item(ReconMissedPaid, ReconSeverityDifference, ReconActionApplied, t)
	switch {
	case err != nil:
		it.Action = ReconActionReported
		it.Detail = "Gagal diterapkan; dicoba lagi pada putaran berikutnya."
		r.s.log().WarnContext(ctx, "rekonsiliasi: terapkan PAID", "payment_id", l.ID, "err", err)
	case out == OutcomeRejected:
		it.Action = ReconActionFlagged
		it.Detail = "Nominal dari Tripay tidak cocok; ditahan untuk ditinjau."
	case out == OutcomeProcessed:
		it.Detail = "Callback atau cek status terlewat; pembayaran diterapkan lewat mesin status."
	default:
		it.Action = ReconActionReported
		it.Detail = "Status sudah berubah saat diterapkan."
	}
	r.add(it)
}

// checkLocal memeriksa pembayaran Tripay yang lunas di sistem pada jendela tetapi
// tidak ada di daftar PAID Tripay: dicek lewat detail satu per satu.
func (r *reconRun) checkLocal(ctx context.Context, seen map[string]Txn) error {
	rows, err := r.s.DB.Pool.Query(ctx, `SELECT p.id::text, p.org_id::text, p.event_id::text, p.merchant_ref, p.provider, p.status,
			p.provider_ref, p.amount, p.total_amount, p.fee_merchant, p.simulated, p.needs_review, p.review_reason,
			EXISTS (SELECT 1 FROM payment_callbacks c WHERE c.payment_id = p.id AND c.status = 'PAID'
				AND c.payload ->> 'note' LIKE 'SIMULATED%'),
			COALESCE(p.sandbox, true)
		FROM payments p
		WHERE p.provider = $1 AND NOT p.simulated AND p.status = 'PAID' AND p.paid_at >= $2 AND p.paid_at <= $3
		ORDER BY p.paid_at, p.id`, r.s.Provider.Name(), r.rep.WindowFrom, r.rep.WindowTo)
	if err != nil {
		return err
	}
	locals, err := pgx.CollectRows(rows, scanReconLocal)
	if err != nil {
		return err
	}
	// Pembayaran dari mode lain (mis. sandbox setelah beralih ke produksi) dilewati
	// sebelum cek detail: API mode ini tidak mengenalnya, sehingga tanpa saringan
	// ini semuanya menjadi selisih palsu dan menghabiskan kuota cek detail.
	kept := locals[:0]
	for _, l := range locals {
		if l.Sandbox != r.sandboxRun() {
			if _, ok := seen[l.MerchantRef]; !ok {
				r.rep.Summary.OtherMode++
			}
			continue
		}
		kept = append(kept, l)
	}
	locals = kept
	r.rep.Summary.LocalPaid = len(locals)
	for _, l := range locals {
		if ctx.Err() != nil {
			return nil
		}
		if _, ok := seen[l.MerchantRef]; ok {
			continue
		}
		t, checked, err := r.verify(ctx, l.MerchantRef, l.ProviderRef)
		switch {
		case !checked && err == nil:
			continue
		case err != nil:
			r.rep.Summary.VerifyErrors++
			it := l.item(ReconVerifyError, ReconSeverityInfo, ReconActionReported, nil)
			it.Detail = "Detail transaksi di Tripay belum bisa dibaca; dicek pada putaran berikutnya."
			r.add(it)
			continue
		case t != nil && t.Status == StatusPaid:
			r.rep.Summary.Matched++
			continue
		case t != nil && t.Status == StatusRefund:
			out, _, err := r.s.ApplyProviderStatus(ctx, Update{MerchantRef: l.MerchantRef, Reference: t.Reference,
				Status: t.Status, Txn: t, Actor: r.actor})
			it := l.item(ReconMissedRefund, ReconSeverityDifference, ReconActionApplied, t)
			it.Detail = "Tripay mengembalikan dana; refund diterapkan lewat mesin status."
			if err != nil || out != OutcomeProcessed {
				it.Action = ReconActionReported
				it.Detail = "Tripay mengembalikan dana, tetapi belum bisa diterapkan; dicoba lagi pada putaran berikutnya."
			}
			r.add(it)
			continue
		}
		// Sistem mencatat lunas, Tripay tidak. Callback simulasi (tripaysim) di
		// lingkungan lokal tanpa verifikasi detail memang tidak pernah lunas di Tripay.
		if l.SimCallback && r.s.Cfg.CallbackVerify == CallbackVerifyOff {
			it := l.item(ReconSimulatedCallback, ReconSeverityInfo, ReconActionReported, t)
			it.Detail = "Lunas dari callback simulasi tripaysim tanpa verifikasi detail; bukan uang sungguhan."
			r.add(it)
			continue
		}
		r.flag(ctx, l, t, ReconStatusDiff, ReviewReconcileStatusDiff,
			"Sistem mencatat lunas, tetapi Tripay tidak mencatat pembayaran ini lunas. Periksa sebelum event.")
	}
	return nil
}

// flagFromReconcile menandai satu pembayaran perlu ditinjau dari rekonsiliasi
// (diaudit payment_review.flagged; tanpa outbox per pembayaran karena laporan
// putaran sudah diumumkan).
func (s *Service) flagFromReconcile(ctx context.Context, paymentID, reason string, a Actor, kind string) (bool, error) {
	var changed bool
	err := s.DB.InTx(ctx, func(tx *db.Tx) error {
		changed = false
		var regID string
		if err := tx.QueryRow(ctx, `SELECT registration_id::text FROM payments WHERE id = $1::uuid`, paymentID).Scan(&regID); err != nil {
			return err
		}
		reg, err := lockReg(ctx, tx, regID)
		if err != nil {
			return err
		}
		p, err := lockPayment(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		if changed, err = flagReview(ctx, tx, p, reason); err != nil || !changed {
			return err
		}
		tx.Audit(a.entry("payment_review.flagged", "payment", p.ID, reg, map[string]any{
			"merchant_ref": p.MerchantRef, "reason": reason, "source": "reconcile", "kind": kind}))
		return nil
	})
	return changed, err
}

// saveReport menyimpan laporan, mengaudit putaran, mengumumkan selisih lewat
// outbox, dan membuang laporan lebih tua dari masa simpan.
func (s *Service) saveReport(ctx context.Context, rep *ReconReport, opt ReconcileOptions) error {
	summary, err := json.Marshal(rep.Summary)
	if err != nil {
		return err
	}
	items, err := json.Marshal(rep.Items)
	if err != nil {
		return err
	}
	wctx := context.WithoutCancel(ctx)
	return s.DB.InTx(wctx, func(tx *db.Tx) error {
		if err := tx.QueryRow(wctx, `INSERT INTO payment_reconciliations
				(source, requested_by, payment_mode, status, window_from, window_to, summary, items, error, started_at, finished_at)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9, $10, $11) RETURNING id::text`,
			rep.Source, nullable(opt.RequestedBy), rep.PaymentMode, rep.Status, rep.WindowFrom, rep.WindowTo,
			string(summary), string(items), rep.Error, rep.StartedAt, rep.FinishedAt).Scan(&rep.ID); err != nil {
			return err
		}
		a := opt.AuditActor
		tx.Audit(audit.Entry{ActorType: a.Type, ActorID: a.ID, SourceSystem: a.Source, Action: "payment_reconciliation.completed",
			EntityType: "payment_reconciliation", EntityID: rep.ID, Details: map[string]any{
				"status": rep.Status, "source": rep.Source, "provider_paid": rep.Summary.ProviderPaid,
				"local_paid": rep.Summary.LocalPaid, "differences": rep.Summary.Differences,
				"applied": rep.Summary.Applied, "flagged": rep.Summary.Flagged, "truncated": rep.Summary.Truncated}})
		if rep.Summary.Differences > 0 {
			if err := tx.Emit(outbox.Event{Type: outbox.PaymentReconcileDifferences, AggregateType: "payment_reconciliation",
				AggregateID: rep.ID, Payload: map[string]any{"reconciliation_id": rep.ID}}); err != nil {
				return err
			}
		}
		_, err := tx.Exec(wctx, `DELETE FROM payment_reconciliations WHERE started_at < now() - $1::interval`, reconcileRetention)
		return err
	})
}

// RunReconciler menjalankan rekonsiliasi harian (job worker): diperiksa tiap 10
// mnt, berjalan sekali sehari mulai PAYMENT_RECONCILE_HOUR WIB dengan advisory
// lock, dan diulang tiap jam bila putaran terakhir gagal. Galat hanya dicatat:
// job tidak pernah menghentikan worker.
func RunReconciler(ctx context.Context, d deps.Deps) error {
	s := NewService(d)
	sched, notes := ReconcileScheduleFromEnv(os.Getenv)
	for _, n := range notes {
		s.log().Warn("payment reconciler: " + n)
	}
	if _, ok := s.Provider.(TxnLister); s.Provider == nil || !ok || s.DB == nil {
		s.log().Info("rekonsiliasi pembayaran harian nonaktif: TRIPAY_* belum lengkap")
		<-ctx.Done()
		return nil
	}
	if !sched.Enabled {
		s.log().Info("rekonsiliasi pembayaran harian dimatikan (PAYMENT_RECONCILE_HOUR=off)")
		<-ctx.Done()
		return nil
	}
	s.log().Info("rekonsiliasi pembayaran harian aktif", "jam_wib", sched.Hour, "hari", sched.Days, "mode", s.Cfg.Mode())
	first := time.NewTimer(2 * time.Minute)
	defer first.Stop()
	t := time.NewTicker(reconcileTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-first.C:
		case <-t.C:
		}
		s.ReconcileIfDue(ctx, sched)
	}
}

// ReconcileIfDue menjalankan putaran terjadwal bila jatuh tempo (di bawah
// advisory lock; putaran manual yang sedang berjalan membuat giliran ini dilewati).
func (s *Service) ReconcileIfDue(ctx context.Context, sched ReconcileSchedule) {
	err := s.DB.WithAdvisoryLock(ctx, ReconcileLockKey, func(ctx context.Context) error {
		var last *time.Time
		var lastStatus string
		err := s.DB.Pool.QueryRow(ctx, `SELECT started_at, status FROM payment_reconciliations WHERE source = 'schedule'
			ORDER BY started_at DESC LIMIT 1`).Scan(&last, &lastStatus)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !reconcileDue(s.now(), sched.Hour, last, lastStatus == ReconFailed) {
			return nil
		}
		rctx, cancel := context.WithTimeout(ctx, reconcileRunTimeout)
		defer cancel()
		_, err = s.Reconcile(rctx, ReconcileOptions{Days: sched.Days, Source: ReconSourceSchedule})
		return err
	})
	switch {
	case err == nil, errors.Is(err, db.ErrLockNotAcquired), ctx.Err() != nil:
	default:
		s.log().ErrorContext(ctx, "rekonsiliasi pembayaran", "err", err)
	}
}

// ListReconciliations membaca laporan terbaru (limit 1-30).
func ListReconciliations(ctx context.Context, q queryer, limit int) ([]ReconReport, error) {
	rows, err := q.Query(ctx, `SELECT id::text, source, payment_mode, status, window_from, window_to, summary, items, error,
			started_at, finished_at
		FROM payment_reconciliations ORDER BY started_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReconReport, error) {
		var rep ReconReport
		var summary, items []byte
		if err := row.Scan(&rep.ID, &rep.Source, &rep.PaymentMode, &rep.Status, &rep.WindowFrom, &rep.WindowTo, &summary, &items,
			&rep.Error, &rep.StartedAt, &rep.FinishedAt); err != nil {
			return rep, err
		}
		if err := json.Unmarshal(summary, &rep.Summary); err != nil {
			return rep, err
		}
		if err := json.Unmarshal(items, &rep.Items); err != nil {
			return rep, err
		}
		if rep.Items == nil {
			rep.Items = []ReconItem{}
		}
		rep.StatusLabel = reconStatusLabels[rep.Status]
		rep.WindowFrom, rep.WindowTo = rep.WindowFrom.UTC(), rep.WindowTo.UTC()
		rep.StartedAt, rep.FinishedAt = rep.StartedAt.UTC(), rep.FinishedAt.UTC()
		return rep, nil
	})
}

// adminReconciliations: GET /admin/payments/reconciliations?limit (1-30, bawaan 7).
func (h *handler) adminReconciliations(w http.ResponseWriter, r *http.Request) {
	limit := 7
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 30 {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter limit harus 1 sampai 30.")
			return
		}
		limit = n
	}
	reps, err := ListReconciliations(r.Context(), h.s.DB.Pool, limit)
	if err != nil {
		h.fail(w, r, err, "reconciliations")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"items": reps})
}

// adminRunReconciliation: POST /admin/payments/reconciliations?days (1-14).
// Putaran berjalan di latar (bisa lebih dari satu menit); 202 setelah advisory
// lock didapat, 409 bila putaran lain sedang berjalan. Hasilnya muncul di daftar.
func (h *handler) adminRunReconciliation(w http.ResponseWriter, r *http.Request) {
	days := 0
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxReconcileDays {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter days harus 1 sampai 14.")
			return
		}
		days = n
	}
	if _, ok := h.s.Provider.(TxnLister); h.s.Provider == nil || !ok {
		h.fail(w, r, errPaymentOffline, "reconcile run")
		return
	}
	if days == 0 {
		sched, _ := ReconcileScheduleFromEnv(os.Getenv)
		days = sched.Days
	}
	admin := PanelActor(userID(r), isAdmin(r))
	opt := ReconcileOptions{Days: days, Source: ReconSourceManual, RequestedBy: admin.ID,
		Actor: Actor{Type: "system", ID: ActorReconciler.ID, Source: "core"}, AuditActor: admin}
	// Permintaan admin diaudit gagal-tertutup setelah kunci didapat, sebelum putaran berjalan.
	requested := func(ctx context.Context) error {
		return h.s.DB.WriteAuditStandalone(ctx, audit.Entry{ActorType: admin.Type, ActorID: admin.ID, SourceSystem: admin.Source,
			Action: "payment_reconciliation.requested", EntityType: "payment_reconciliation", EntityID: ReconSourceManual,
			Details: map[string]any{"days": days}})
	}
	started, err := h.s.StartReconcile(r.Context(), opt, requested)
	switch {
	case errors.Is(err, db.ErrLockNotAcquired):
		httpx.Problem(w, r, http.StatusConflict, "RECONCILE_RUNNING", "Rekonsiliasi lain sedang berjalan. Tunggu beberapa menit lalu muat ulang daftar.")
		return
	case err != nil:
		h.fail(w, r, err, "reconcile run")
		return
	}
	httpx.JSON(w, http.StatusAccepted, map[string]any{"started": started, "days": days})
}

// StartReconcile memulai putaran di latar setelah advisory lock didapat dan
// before (bila ada, mis. audit permintaan) berhasil. Mengembalikan
// db.ErrLockNotAcquired bila putaran lain sedang berjalan.
func (s *Service) StartReconcile(ctx context.Context, opt ReconcileOptions, before func(context.Context) error) (bool, error) {
	acquired := make(chan error, 1)
	bg := context.WithoutCancel(ctx)
	go func() {
		called := false
		err := s.DB.WithAdvisoryLock(bg, ReconcileLockKey, func(lctx context.Context) error {
			called = true
			if before != nil {
				if err := before(lctx); err != nil {
					acquired <- err
					return nil
				}
			}
			acquired <- nil
			rctx, cancel := context.WithTimeout(lctx, reconcileRunTimeout)
			defer cancel()
			_, err := s.Reconcile(rctx, opt)
			return err
		})
		if !called {
			acquired <- err
			return
		}
		if err != nil {
			s.log().ErrorContext(bg, "rekonsiliasi pembayaran manual", "err", err)
		}
	}()
	select {
	case err := <-acquired:
		return err == nil, err
	case <-time.After(15 * time.Second):
		return false, errors.New("advisory lock rekonsiliasi tidak didapat dalam 15 detik")
	}
}

// ReviewHealth untuk cek payment_review di panel Integrasi (BL-58): degraded
// bila ada pembayaran yang perlu ditinjau, atau rekonsiliasi harian aktif tetapi
// belum pernah berjalan, lebih dari 30 jam lalu, gagal, belum lengkap, atau
// menemukan selisih.
func ReviewHealth(ctx context.Context, q queryRower, get platform.Getenv, now time.Time) (bool, string) {
	var open int
	var oldest *time.Time
	if err := q.QueryRow(ctx, `SELECT count(*), min(COALESCE(review_flagged_at, updated_at)) FROM payments WHERE needs_review`).
		Scan(&open, &oldest); err != nil {
		return false, "antrean pembayaran perlu ditinjau tidak bisa dibaca"
	}
	ok := open == 0
	parts := []string{"tidak ada pembayaran yang perlu ditinjau"}
	if open > 0 && oldest != nil {
		parts[0] = fmt.Sprintf("%d pembayaran perlu ditinjau (tertua sejak %s)", open, idfmt.TanggalJam(*oldest))
	}
	sched, _ := ReconcileScheduleFromEnv(get)
	switch {
	case !ConfigFromEnv(get, platform.BaseURL{}).Configured():
		parts = append(parts, "rekonsiliasi harian nonaktif (Tripay belum dikonfigurasi)")
	case !sched.Enabled:
		parts = append(parts, "rekonsiliasi harian dimatikan (PAYMENT_RECONCILE_HOUR=off)")
	default:
		var status string
		var started time.Time
		var diffs int
		err := q.QueryRow(ctx, `SELECT status, started_at, COALESCE((summary ->> 'differences')::int, 0)
			FROM payment_reconciliations ORDER BY started_at DESC LIMIT 1`).Scan(&status, &started, &diffs)
		at := ""
		if err == nil {
			at = " (" + idfmt.TanggalJam(started) + ")"
		}
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			ok = false
			parts = append(parts, "rekonsiliasi harian belum pernah berjalan")
		case err != nil:
			ok = false
			parts = append(parts, "laporan rekonsiliasi tidak bisa dibaca")
		case now.Sub(started) > 30*time.Hour:
			ok = false
			parts = append(parts, "rekonsiliasi terakhir lebih dari 30 jam lalu"+at)
		case status == ReconFailed:
			ok = false
			parts = append(parts, "rekonsiliasi terakhir gagal"+at)
		case status == ReconDifferences:
			ok = false
			parts = append(parts, fmt.Sprintf("rekonsiliasi terakhir menemukan %d selisih%s", diffs, at))
		case status == ReconPartial:
			ok = false
			parts = append(parts, "rekonsiliasi terakhir belum lengkap"+at)
		default:
			parts = append(parts, "rekonsiliasi terakhir cocok"+at)
		}
	}
	return ok, strings.Join(parts, "; ")
}
