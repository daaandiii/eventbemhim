package payment

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
)

// Antrean "pembayaran perlu ditinjau" (BL-58). payments.needs_review ditulis
// mesin status (nominal dari Tripay tidak cocok, refund tak terduga, status akhir
// di Tripay belum pasti) dan rekonsiliasi harian. Panitia atau admin melihat
// daftarnya lalu memutuskan: cek ulang ke Tripay, terima sebagai lunas, catat
// sebagai pengecualian refund, atau tandai selesai ditinjau. Catatan keputusan
// adalah teks bebas panitia: disimpan di payments.review_note dan tidak pernah
// masuk audit, outbox, maupun log.

// Alasan tinjauan (payments.review_reason saat needs_review).
const (
	ReviewCreateAmountMismatch  = "create_amount_mismatch"
	ReviewAmountMismatch        = "amount_mismatch"
	ReviewRefundWithoutPaid     = "refund_without_paid"
	ReviewRefundAfterAttendance = "refund_after_attendance"
	ReviewProviderUnreachable   = "provider_unreachable"
	ReviewUnpaidHardLimit       = "unpaid_after_hard_limit"
	ReviewReconcileAmountDiff   = "reconcile_amount_diff"
	ReviewReconcileStatusDiff   = "reconcile_status_diff"
)

// Penyelesaian tinjauan (payments.review_resolution, CHECK 00095).
const (
	ResolutionAccepted        = "accepted"
	ResolutionRefund          = "refund"
	ResolutionDismissed       = "dismissed"
	ResolutionProviderPaid    = "provider_paid"
	ResolutionProviderExpired = "provider_expired"
)

// Aksi panel atas satu pembayaran yang perlu ditinjau.
const (
	ReviewActionRecheck = "recheck"
	ReviewActionAccept  = "accept"
	ReviewActionRefund  = "refund"
	ReviewActionDismiss = "dismiss"
)

// MaxReviewNoteRunes membatasi catatan keputusan tinjauan (payments.review_note).
const MaxReviewNoteRunes = 500

// reviewRank: tanda yang masih terbuka tidak diganti alasan yang lebih ringan;
// alasan setara diganti yang terbaru.
var reviewRank = map[string]int{
	ReviewCreateAmountMismatch:  1,
	ReviewProviderUnreachable:   2,
	ReviewUnpaidHardLimit:       2,
	ReviewReconcileAmountDiff:   3,
	ReviewReconcileStatusDiff:   3,
	ReviewAmountMismatch:        4,
	ReviewRefundWithoutPaid:     4,
	ReviewRefundAfterAttendance: 4,
}

// reviewNotify: alasan yang langsung butuh keputusan manusia, diumumkan lewat
// outbox payment.needs_review (email admin, jalur C). Alasan lain selesai sendiri
// atau dirangkum laporan rekonsiliasi; provider_unreachable diumumkan saat cek
// ulang 72 jam habis.
var reviewNotify = map[string]bool{
	ReviewAmountMismatch:        true,
	ReviewRefundWithoutPaid:     true,
	ReviewRefundAfterAttendance: true,
}

// heldReasons menahan attempt CREATING/UNPAID dari polling sweeper sampai
// diputuskan: Tripay sudah melaporkan peristiwa uang yang tidak bisa diterapkan.
var heldReasons = []string{ReviewAmountMismatch, ReviewRefundWithoutPaid}

// recheckReasons: EXPIRED tanpa kepastian status akhir di Tripay, dicek ulang
// dengan backoff sampai 72 jam (RecheckExpired).
var recheckReasons = []string{ReviewProviderUnreachable, ReviewUnpaidHardLimit}

// Alasan yang selesai sendiri saat Tripay memastikan status akhirnya.
var (
	resolvesOnPaid = map[string]bool{ReviewProviderUnreachable: true, ReviewUnpaidHardLimit: true,
		ReviewCreateAmountMismatch: true, ReviewAmountMismatch: true}
	resolvesOnExpired = map[string]bool{ReviewProviderUnreachable: true, ReviewUnpaidHardLimit: true,
		ReviewCreateAmountMismatch: true}
)

var reviewReasonLabels = map[string]string{
	ReviewCreateAmountMismatch:  "Nominal transaksi dari Tripay tidak sama dengan harga tiket",
	ReviewAmountMismatch:        "Tripay melaporkan lunas dengan nominal yang tidak cocok",
	ReviewRefundWithoutPaid:     "Tripay melaporkan refund untuk pembayaran yang belum tercatat lunas",
	ReviewRefundAfterAttendance: "Tripay melaporkan refund setelah peserta hadir",
	ReviewProviderUnreachable:   "Kedaluwarsa saat Tripay tidak bisa dihubungi; status akhir sedang dipastikan",
	ReviewUnpaidHardLimit:       "Tripay masih mencatat belum dibayar setelah batas waktu; status akhir sedang dipastikan",
	ReviewReconcileAmountDiff:   "Rekonsiliasi: nominal berbeda dengan data Tripay",
	ReviewReconcileStatusDiff:   "Rekonsiliasi: status berbeda dengan data Tripay",
}

var resolutionLabels = map[string]string{
	ResolutionAccepted:        "Diterima sebagai lunas",
	ResolutionRefund:          "Dicatat sebagai pengecualian refund",
	ResolutionDismissed:       "Ditandai selesai ditinjau",
	ResolutionProviderPaid:    "Tripay memastikan lunas; diproses otomatis",
	ResolutionProviderExpired: "Tripay memastikan tidak dibayar",
}

// ReviewReasonLabel mengembalikan label alasan tinjauan berbahasa Indonesia.
func ReviewReasonLabel(reason string) string {
	if l, ok := reviewReasonLabels[reason]; ok {
		return l
	}
	return "Perlu ditinjau"
}

func outboxNeedsReview(paymentID string) outbox.Event {
	return outbox.Event{Type: outbox.PaymentNeedsReview, AggregateType: "payment", AggregateID: paymentID,
		Payload: map[string]any{"payment_id": paymentID}}
}

// flagReview menandai payment perlu ditinjau (registrasi dan payment sudah
// dikunci pemanggil). Tanda yang masih terbuka tidak diganti alasan yang lebih
// ringan (reviewRank). Mengembalikan true bila tanda atau alasannya berubah;
// hanya saat itu pemanggil menulis audit, dan outbox payment.needs_review
// diemisi untuk alasan yang butuh keputusan manusia.
func flagReview(ctx context.Context, tx *db.Tx, p *payRow, reason string) (bool, error) {
	if p.NeedsReview && p.ReviewReason != nil {
		cur := *p.ReviewReason
		if cur == reason || reviewRank[cur] > reviewRank[reason] {
			return false, nil
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE payments SET needs_review = true, review_reason = $2, review_flagged_at = now(),
			review_checks = 0, review_resolution = NULL, review_resolved_at = NULL, review_resolved_by = NULL,
			review_note = NULL, updated_at = now()
		WHERE id = $1::uuid`, p.ID, reason); err != nil {
		return false, err
	}
	p.NeedsReview, p.ReviewReason = true, &reason
	if reviewNotify[reason] {
		if err := tx.Emit(outboxNeedsReview(p.ID)); err != nil {
			return false, err
		}
	}
	return true, nil
}

// resolveReview menutup tanda perlu ditinjau. Cek ulang terjadwal ikut berhenti,
// kecuali attempt masih CREATING/UNPAID (sweeper biasa melanjutkan polling).
func resolveReview(ctx context.Context, tx *db.Tx, p *payRow, resolution, note, by string) (bool, error) {
	if !p.NeedsReview {
		return false, nil
	}
	tag, err := tx.Exec(ctx, `UPDATE payments SET needs_review = false, review_resolution = $2, review_resolved_at = now(),
			review_resolved_by = $3::uuid, review_note = $4,
			next_check_at = CASE WHEN status IN ('CREATING', 'UNPAID') THEN next_check_at END, updated_at = now()
		WHERE id = $1::uuid AND needs_review`, p.ID, resolution, nullable(by), nullable(note))
	if err != nil {
		return false, err
	}
	p.NeedsReview = false
	return tag.RowsAffected() == 1, nil
}

// autoResolve menutup tanda yang selesai sendiri setelah Tripay memastikan
// status akhir (ResolutionProviderPaid atau ResolutionProviderExpired).
func autoResolve(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, resolution string, a Actor) error {
	if !p.NeedsReview || p.ReviewReason == nil {
		return nil
	}
	reason := *p.ReviewReason
	set := resolvesOnExpired
	if resolution == ResolutionProviderPaid {
		set = resolvesOnPaid
	}
	if !set[reason] {
		return nil
	}
	ok, err := resolveReview(ctx, tx, p, resolution, "", "")
	if err != nil || !ok {
		return err
	}
	tx.Audit(a.entry("payment_review.resolved", "payment", p.ID, reg, map[string]any{
		"merchant_ref": p.MerchantRef, "reason": reason, "resolution": resolution}))
	return nil
}

// ReviewItem (skema PaymentReviewItem) adalah satu pembayaran di antrean tinjauan.
// Email peserta selalu dimasking.
type ReviewItem struct {
	PaymentID              string     `json:"payment_id"`
	OrgID                  string     `json:"org_id"`
	OrgName                string     `json:"org_name"`
	EventID                string     `json:"event_id"`
	EventTitle             string     `json:"event_title"`
	RegistrationID         string     `json:"registration_id"`
	RegistrationStatus     string     `json:"registration_status"`
	ParticipantName        string     `json:"participant_name"`
	ParticipantEmailMasked string     `json:"participant_email_masked"`
	MerchantRef            string     `json:"merchant_ref"`
	ProviderRef            *string    `json:"provider_ref"`
	Provider               string     `json:"provider"`
	Method                 string     `json:"method"`
	Status                 string     `json:"status"`
	AmountIDR              int64      `json:"amount_idr"`
	FeeCustomerIDR         *int64     `json:"fee_customer_idr"`
	FeeMerchantIDR         *int64     `json:"fee_merchant_idr"`
	TotalAmountIDR         *int64     `json:"total_amount_idr"`    // total menurut Tripay
	AmountReceivedIDR      *int64     `json:"amount_received_idr"` // diterima merchant menurut Tripay
	ExpiresAt              *time.Time `json:"expires_at"`
	PaidAt                 *time.Time `json:"paid_at"`
	Superseded             bool       `json:"superseded"`
	RefundState            *string    `json:"refund_state"`
	Sandbox                bool       `json:"sandbox"`
	ReviewOpen             bool       `json:"review_open"`
	ReviewReason           string     `json:"review_reason"`
	ReviewReasonLabel      string     `json:"review_reason_label"`
	FlaggedAt              *time.Time `json:"flagged_at"`
	RecheckCount           int        `json:"recheck_count"`
	NextRecheckAt          *time.Time `json:"next_recheck_at"`
	LastCheckedAt          *time.Time `json:"last_checked_at"`
	Resolution             *string    `json:"resolution"`
	ResolutionLabel        string     `json:"resolution_label,omitempty"`
	ResolvedAt             *time.Time `json:"resolved_at"`
	ReviewNote             *string    `json:"review_note"`
	AllowedActions         []string   `json:"allowed_actions"`
	UpdatedAt              time.Time  `json:"updated_at"`

	simulated bool
	sortAt    time.Time
}

// providerBacked: pembayaran tercatat di Tripay (bukan seed, manual, atau simulasi).
func providerBacked(provider string, simulated bool) bool {
	return provider != "seed" && provider != ProviderManual && !simulated
}

// reviewActions mengembalikan aksi yang ditawarkan untuk item terbuka. Terima dan
// catat refund tetap mensyaratkan Tripay melaporkan lunas saat aksi dijalankan.
func reviewActions(status, provider string, simulated, open bool) []string {
	out := []string{}
	if !open {
		return out
	}
	backed := providerBacked(provider, simulated)
	if backed {
		out = append(out, ReviewActionRecheck)
		if status != StatusPaid && status != StatusRefund {
			out = append(out, ReviewActionAccept, ReviewActionRefund)
		}
	}
	return append(out, ReviewActionDismiss)
}

const reviewSelect = `SELECT p.id::text, p.org_id::text, o.name, p.event_id::text, e.title, p.registration_id::text, g.status,
		CASE WHEN u.erased_at IS NULL THEN u.full_name ELSE '(dihapus)' END,
		CASE WHEN u.erased_at IS NULL THEN u.email::text ELSE '' END,
		p.merchant_ref, p.provider_ref, p.provider, p.method, p.status, p.amount, p.fee_customer, p.fee_merchant,
		p.total_amount, p.amount_received, p.expires_at, p.paid_at, p.superseded_at IS NOT NULL, p.refund_state,
		COALESCE(p.sandbox, true), p.simulated, p.needs_review, COALESCE(p.review_reason, ''), p.review_flagged_at,
		p.review_checks, CASE WHEN p.needs_review AND p.status = 'EXPIRED' THEN p.next_check_at END, p.last_checked_at,
		p.review_resolution, p.review_resolved_at, p.review_note, p.updated_at,
		COALESCE(p.review_resolved_at, p.review_flagged_at, p.updated_at)
	FROM payments p
	JOIN organizations o ON o.id = p.org_id
	JOIN events e ON e.id = p.event_id
	JOIN registrations g ON g.id = p.registration_id
	JOIN users u ON u.id = g.user_id`

func scanReviewItem(row pgx.CollectableRow) (ReviewItem, error) {
	var it ReviewItem
	var email string
	err := row.Scan(&it.PaymentID, &it.OrgID, &it.OrgName, &it.EventID, &it.EventTitle, &it.RegistrationID, &it.RegistrationStatus,
		&it.ParticipantName, &email, &it.MerchantRef, &it.ProviderRef, &it.Provider, &it.Method, &it.Status, &it.AmountIDR,
		&it.FeeCustomerIDR, &it.FeeMerchantIDR, &it.TotalAmountIDR, &it.AmountReceivedIDR, &it.ExpiresAt, &it.PaidAt,
		&it.Superseded, &it.RefundState, &it.Sandbox, &it.simulated, &it.ReviewOpen, &it.ReviewReason, &it.FlaggedAt,
		&it.RecheckCount, &it.NextRecheckAt, &it.LastCheckedAt, &it.Resolution, &it.ResolvedAt, &it.ReviewNote,
		&it.UpdatedAt, &it.sortAt)
	if err != nil {
		return it, err
	}
	if email != "" {
		it.ParticipantEmailMasked = regview.MaskEmail(email)
	}
	if it.ReviewReason != "" {
		it.ReviewReasonLabel = ReviewReasonLabel(it.ReviewReason)
	}
	if it.Resolution != nil {
		it.ResolutionLabel = resolutionLabels[*it.Resolution]
	}
	it.AllowedActions = reviewActions(it.Status, it.Provider, it.simulated, it.ReviewOpen)
	for _, t := range []*time.Time{it.ExpiresAt, it.PaidAt, it.FlaggedAt, it.NextRecheckAt, it.LastCheckedAt, it.ResolvedAt} {
		if t != nil {
			*t = t.UTC()
		}
	}
	it.UpdatedAt = it.UpdatedAt.UTC()
	return it, nil
}

// Status antrean pada daftar.
const (
	ReviewStateOpen     = "open"
	ReviewStateResolved = "resolved"
)

// Batas daftar tinjauan.
const (
	ReviewListDefaultLimit = 50
	ReviewListMaxLimit     = 200
)

// ReviewQuery adalah filter daftar tinjauan. OrgID kosong = semua org (admin).
type ReviewQuery struct {
	OrgID   string
	EventID string
	State   string
	Limit   int
	Cursor  *reviewCursor
}

type reviewCursor struct {
	At time.Time
	ID string
}

func (c reviewCursor) encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.At.UTC().Format(time.RFC3339Nano) + "|" + c.ID))
}

func decodeReviewCursor(s string) (*reviewCursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	at, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return nil, errors.New("cursor tidak valid")
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, err
	}
	u, err := parseUUIDString(id)
	if err != nil {
		return nil, err
	}
	return &reviewCursor{At: t, ID: u}, nil
}

func parseUUIDString(s string) (string, error) {
	u := ptrUUID(strings.TrimSpace(s))
	if u == nil {
		return "", errors.New("uuid tidak valid")
	}
	return u.String(), nil
}

// parseReviewQuery membaca state (open | resolved), event_id, limit (1-200,
// bawaan 50), dan cursor dari query string.
func parseReviewQuery(r *http.Request) (ReviewQuery, bool) {
	q := r.URL.Query()
	out := ReviewQuery{State: ReviewStateOpen, Limit: ReviewListDefaultLimit}
	switch st := q.Get("state"); st {
	case "", ReviewStateOpen:
	case ReviewStateResolved:
		out.State = st
	default:
		return out, false
	}
	if v := q.Get("event_id"); v != "" {
		id, err := parseUUIDString(v)
		if err != nil {
			return out, false
		}
		out.EventID = id
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > ReviewListMaxLimit {
			return out, false
		}
		out.Limit = n
	}
	cur, err := decodeReviewCursor(q.Get("cursor"))
	if err != nil {
		return out, false
	}
	out.Cursor = cur
	return out, true
}

// ReviewPage adalah satu halaman daftar tinjauan.
type ReviewPage struct {
	Items      []ReviewItem
	NextCursor *string
	Total      int
}

// ListReviews membaca antrean tinjauan (terbaru dulu: waktu ditandai untuk yang
// terbuka, waktu diputuskan untuk yang selesai).
func ListReviews(ctx context.Context, q queryer, f ReviewQuery) (*ReviewPage, error) {
	if f.Limit <= 0 {
		f.Limit = ReviewListDefaultLimit
	}
	// Filter status ditulis literal agar indeks parsial (00095) terpakai.
	filter := ` WHERE ($1::uuid IS NULL OR p.org_id = $1::uuid) AND ($2::uuid IS NULL OR p.event_id = $2::uuid) AND p.needs_review`
	if f.State == ReviewStateResolved {
		filter = ` WHERE ($1::uuid IS NULL OR p.org_id = $1::uuid) AND ($2::uuid IS NULL OR p.event_id = $2::uuid)
			AND NOT p.needs_review AND p.review_resolved_at IS NOT NULL`
	}
	var curAt *time.Time
	curID := ""
	if f.Cursor != nil {
		curAt, curID = &f.Cursor.At, f.Cursor.ID
	}
	rows, err := q.Query(ctx, reviewSelect+filter+`
		AND ($3::timestamptz IS NULL OR (COALESCE(p.review_resolved_at, p.review_flagged_at, p.updated_at), p.id) < ($3::timestamptz, $4::uuid))
		ORDER BY COALESCE(p.review_resolved_at, p.review_flagged_at, p.updated_at) DESC, p.id DESC LIMIT $5`,
		nullable(f.OrgID), nullable(f.EventID), curAt, nullable(curID), f.Limit+1)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanReviewItem)
	if err != nil {
		return nil, err
	}
	page := &ReviewPage{Items: items}
	if len(items) > f.Limit {
		page.Items = items[:f.Limit]
		last := page.Items[len(page.Items)-1]
		c := reviewCursor{At: last.sortAt, ID: last.PaymentID}.encode()
		page.NextCursor = &c
	}
	if err := q.QueryRow(ctx, `SELECT count(*) FROM payments p`+filter, nullable(f.OrgID), nullable(f.EventID)).Scan(&page.Total); err != nil {
		return nil, err
	}
	return page, nil
}

// GetReviewItem membaca satu item tinjauan (status apa pun); nil bila tidak ada
// atau bukan milik orgID (orgID kosong = tanpa cek org).
func GetReviewItem(ctx context.Context, q queryer, paymentID, orgID string) (*ReviewItem, error) {
	rows, err := q.Query(ctx, reviewSelect+` WHERE p.id = $1::uuid AND ($2 = '' OR p.org_id::text = $2)`, paymentID, orgID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanReviewItem)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// queryer adalah subset pool/tx yang dipakai pembacaan tinjauan.
type queryer interface {
	queryRower
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// ReviewRequest (skema PaymentReviewAction) adalah keputusan panel.
type ReviewRequest struct {
	Action string `json:"action"`
	Note   string `json:"note"`
}

// Normalize merapikan lalu memvalidasi permintaan. Catatan wajib untuk terima,
// refund, dan tandai selesai (maks 500 karakter); cek ulang tidak memakai catatan.
func (in ReviewRequest) Normalize() (ReviewRequest, error) {
	in.Action = strings.ToLower(strings.TrimSpace(in.Action))
	in.Note = strings.TrimSpace(in.Note)
	switch in.Action {
	case ReviewActionRecheck:
		in.Note = ""
	case ReviewActionAccept, ReviewActionRefund, ReviewActionDismiss:
		if in.Note == "" || utf8.RuneCountInString(in.Note) > MaxReviewNoteRunes || hasControl(in.Note, true) {
			return in, apiErr(http.StatusUnprocessableEntity, "NOTE_REQUIRED", "Catatan keputusan wajib diisi (maksimal 500 karakter).")
		}
	default:
		return in, apiErr(http.StatusUnprocessableEntity, "INVALID_ACTION", "Aksi harus recheck (cek ulang), accept (terima), refund (catat refund), atau dismiss (tandai selesai).")
	}
	return in, nil
}

// ReviewResult (skema PaymentReviewResult).
type ReviewResult struct {
	PaymentID      string      `json:"payment_id"`
	Action         string      `json:"action"`
	ProviderStatus *string     `json:"provider_status"` // status di Tripay saat aksi; null bila tidak dicek
	ReviewOpen     bool        `json:"review_open"`
	RefundID       *string     `json:"refund_id,omitempty"`
	Item           *ReviewItem `json:"item"`
}

// Galat aksi tinjauan.
var (
	errReviewNotFound   = apiErr(http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
	errReviewNotOpen    = apiErr(http.StatusConflict, "REVIEW_NOT_OPEN", "Pembayaran ini tidak sedang menunggu tinjauan. Muat ulang daftar.")
	errReviewNoProvider = apiErr(http.StatusConflict, "REVIEW_NO_PROVIDER", "Pembayaran ini tidak tercatat di Tripay, jadi tidak bisa dicek atau diterima lewat Tripay.")
	errReviewPaid       = apiErr(http.StatusConflict, "REVIEW_ALREADY_PAID", "Pembayaran ini sudah tercatat lunas atau dikembalikan. Gunakan Tandai selesai ditinjau.")
	errProviderNotPaid  = apiErr(http.StatusConflict, "PROVIDER_NOT_PAID", "Tripay belum melaporkan pembayaran ini lunas, jadi belum bisa diterima atau dicatat sebagai refund.")
	errProviderPaid     = apiErr(http.StatusConflict, "PROVIDER_PAID", "Tripay melaporkan pembayaran ini lunas. Pilih Terima atau Catat sebagai refund.")
	errProviderDown     = apiErr(http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE", "Status pembayaran di Tripay belum bisa dicek. Silakan coba lagi beberapa saat.")
	errPaymentOffline   = apiErr(http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Pembayaran online belum dikonfigurasi.")
)

type reviewHead struct {
	RegistrationID, OrgID, Provider, Status, MerchantRef string
	ProviderRef                                          *string
	Simulated, NeedsReview                               bool
}

func (s *Service) reviewHead(ctx context.Context, orgID, paymentID string) (*reviewHead, error) {
	var h reviewHead
	err := s.DB.Pool.QueryRow(ctx, `SELECT registration_id::text, org_id::text, provider, status, merchant_ref, provider_ref,
			simulated, needs_review FROM payments WHERE id = $1::uuid`, paymentID).
		Scan(&h.RegistrationID, &h.OrgID, &h.Provider, &h.Status, &h.MerchantRef, &h.ProviderRef, &h.Simulated, &h.NeedsReview)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && orgID != "" && h.OrgID != orgID) {
		return nil, errReviewNotFound
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

// Review menjalankan keputusan panel atas satu pembayaran yang perlu ditinjau
// (orgID kosong = tanpa cek org). Status Tripay dibaca di luar transaksi; terima
// dan catat refund hanya bila Tripay melaporkan lunas (gagal tertutup). Semua
// aksi diaudit dengan awalan payment_review. (tidak tampil di aktivitas peserta).
func (s *Service) Review(ctx context.Context, orgID, paymentID string, in ReviewRequest, a Actor) (*ReviewResult, error) {
	req, err := in.Normalize()
	if err != nil {
		return nil, err
	}
	head, err := s.reviewHead(ctx, orgID, paymentID)
	if err != nil {
		return nil, err
	}
	if !head.NeedsReview {
		return nil, errReviewNotOpen
	}
	if (req.Action == ReviewActionAccept || req.Action == ReviewActionRefund) && (head.Status == StatusPaid || head.Status == StatusRefund) {
		return nil, errReviewPaid
	}
	backed := providerBacked(head.Provider, head.Simulated)
	res := &ReviewResult{PaymentID: paymentID, Action: req.Action}
	if req.Action == ReviewActionRecheck {
		if err := s.reviewRecheck(ctx, head, paymentID, a, res); err != nil {
			return nil, err
		}
	} else {
		var txn *Txn
		needProvider := req.Action != ReviewActionDismiss || (head.Status != StatusPaid && head.Status != StatusRefund && backed)
		if needProvider {
			if !backed {
				return nil, errReviewNoProvider
			}
			if s.Provider == nil {
				return nil, errPaymentOffline
			}
			t, err := s.fetchProvider(ctx, head.MerchantRef, head.ProviderRef)
			if err != nil && !IsNotFound(err) {
				s.log().WarnContext(ctx, "payment: tinjauan, cek Tripay gagal", "payment_id", paymentID, "err", err)
				return nil, errProviderDown
			}
			txn = t
			st := "NOT_FOUND"
			if txn != nil {
				st = txn.Status
			}
			res.ProviderStatus = &st
		}
		if err := s.reviewDecide(ctx, head, paymentID, req, txn, a, res); err != nil {
			return nil, err
		}
	}
	item, err := GetReviewItem(ctx, s.DB.Pool, paymentID, "")
	if err != nil {
		return nil, err
	}
	res.Item = item
	if item != nil {
		res.ReviewOpen = item.ReviewOpen
	}
	return res, nil
}

// reviewRecheck: cek ulang ke Tripay (throttle 30 dtk per pembayaran), terapkan
// lewat mesin status, tutup tanda yang selesai sendiri, lalu audit aksi panel.
func (s *Service) reviewRecheck(ctx context.Context, head *reviewHead, paymentID string, a Actor, res *ReviewResult) error {
	if !providerBacked(head.Provider, head.Simulated) {
		return errReviewNoProvider
	}
	if s.Provider == nil {
		return errPaymentOffline
	}
	tag, err := s.DB.Pool.Exec(ctx, `UPDATE payments SET last_checked_at = now()
		WHERE id = $1::uuid AND (last_checked_at IS NULL OR last_checked_at < now() - interval '30 seconds')`, paymentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &Error{Status: http.StatusTooManyRequests, Code: "CHECK_THROTTLED", RetryAfter: 30,
			Detail: "Status baru saja dicek. Coba lagi dalam 30 detik."}
	}
	txn, err := s.fetchProvider(ctx, head.MerchantRef, head.ProviderRef)
	if err != nil && !IsNotFound(err) {
		s.log().WarnContext(ctx, "payment: tinjauan, cek ulang Tripay gagal", "payment_id", paymentID, "err", err)
		return errProviderDown
	}
	st := "NOT_FOUND"
	if txn != nil {
		st = txn.Status
		if _, _, err := s.ApplyProviderStatus(ctx, Update{MerchantRef: head.MerchantRef, Reference: txn.Reference,
			Status: txn.Status, Txn: txn, Actor: a}); err != nil {
			return err
		}
	}
	if txn == nil || txn.Status == StatusExpired || txn.Status == StatusFailed {
		if err := s.confirmNotPaid(ctx, paymentID, a); err != nil {
			return err
		}
	}
	res.ProviderStatus = &st
	return s.DB.InTx(ctx, func(tx *db.Tx) error {
		reg, err := lockReg(ctx, tx, head.RegistrationID)
		if err != nil {
			return err
		}
		tx.Audit(a.entry("payment_review.rechecked", "payment", paymentID, reg, map[string]any{
			"merchant_ref": head.MerchantRef, "provider_status": st}))
		return nil
	})
}

// reviewDecide menerapkan terima, catat refund, atau tandai selesai di satu
// transaksi (urutan kunci baku registrasi -> payment -> event).
func (s *Service) reviewDecide(ctx context.Context, head *reviewHead, paymentID string, req ReviewRequest, txn *Txn, a Actor, res *ReviewResult) error {
	providerPaid := txn != nil && txn.Status == StatusPaid
	return s.DB.InTx(ctx, func(tx *db.Tx) error {
		res.RefundID = nil
		reg, err := lockReg(ctx, tx, head.RegistrationID)
		if err != nil {
			return err
		}
		p, err := lockPayment(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		if p.OrgID != head.OrgID || p.RegistrationID != reg.ID {
			return errReviewNotFound
		}
		if !p.NeedsReview || p.ReviewReason == nil {
			return errReviewNotOpen
		}
		reason := *p.ReviewReason
		by := ""
		if a.Type == "user" || a.Type == "admin" {
			by = a.ID
		}
		details := map[string]any{"merchant_ref": p.MerchantRef, "reason": reason, "from": p.Status}
		switch req.Action {
		case ReviewActionAccept, ReviewActionRefund:
			if p.Status == StatusPaid || p.Status == StatusRefund {
				return errReviewPaid
			}
			if !providerPaid {
				return errProviderNotPaid
			}
			ref := txn.Reference
			if err := s.recordPaid(ctx, tx, reg, p, txn, ref, a); err != nil {
				return err
			}
			if req.Action == ReviewActionAccept {
				if _, err := resolveReview(ctx, tx, p, ResolutionAccepted, req.Note, by); err != nil {
					return err
				}
				// Nasib registrasi mengikuti aturan PAID biasa: konfirmasi, diterima
				// terlambat bila kursi ada, atau pengecualian refund.
				if _, err := s.decidePaid(ctx, tx, reg, p, a); err != nil {
					return err
				}
				tx.Audit(a.entry("payment_review.accepted", "payment", p.ID, reg, details))
				return nil
			}
			if _, err := resolveReview(ctx, tx, p, ResolutionRefund, req.Note, by); err != nil {
				return err
			}
			// Uang sudah masuk merchant tetapi tidak dipakai untuk tiket: dicatat sebagai
			// pengecualian refund (alasan manual, catatan = catatan keputusan) yang
			// diputuskan di panel refund. Registrasi tidak dikonfirmasi.
			id, _, err := insertPendingRefund(ctx, tx, reg, p, RefundReasonManual, req.Note, a)
			if err != nil {
				return err
			}
			res.RefundID = &id
			details["refund_id"] = id
			tx.Audit(a.entry("payment_review.refunded", "payment", p.ID, reg, details))
			return nil
		default: // dismiss
			if providerPaid && p.Status != StatusPaid && p.Status != StatusRefund {
				return errProviderPaid
			}
			if _, err := resolveReview(ctx, tx, p, ResolutionDismissed, req.Note, by); err != nil {
				return err
			}
			tx.Audit(a.entry("payment_review.dismissed", "payment", p.ID, reg, details))
			return nil
		}
	})
}

// reviews: GET /orgs/{orgID}/payments/review (panitia org).
func (h *handler) reviews(w http.ResponseWriter, r *http.Request) {
	orgID, ok := pathUUID(r, "orgID")
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	h.listReviews(w, r, orgID)
}

// adminReviews: GET /admin/payments/review (semua org, opsional org_id).
func (h *handler) adminReviews(w http.ResponseWriter, r *http.Request) {
	orgID := ""
	if v := r.URL.Query().Get("org_id"); v != "" {
		id, err := parseUUIDString(v)
		if err != nil {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "org_id tidak valid.")
			return
		}
		orgID = id
	}
	h.listReviews(w, r, orgID)
}

func (h *handler) listReviews(w http.ResponseWriter, r *http.Request, orgID string) {
	f, ok := parseReviewQuery(r)
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter state (open atau resolved), event_id, limit (1-200), atau cursor tidak valid.")
		return
	}
	f.OrgID = orgID
	page, err := ListReviews(r.Context(), h.s.DB.Pool, f)
	if err != nil {
		h.fail(w, r, err, "review list")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"items": page.Items,
		"pagination": map[string]any{"next_cursor": page.NextCursor, "limit": f.Limit, "total": page.Total}})
}

// review: POST /orgs/{orgID}/payments/{paymentID}/review {action, note}.
func (h *handler) review(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := pathUUID(r, "orgID")
	paymentID, ok2 := pathUUID(r, "paymentID")
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pembayaran tidak ditemukan.")
		return
	}
	var in ReviewRequest
	if !httpx.DecodeOrProblem(w, r, &in) {
		return
	}
	res, err := h.s.Review(r.Context(), orgID, paymentID, in, PanelActor(userID(r), isAdmin(r)))
	if err != nil {
		h.fail(w, r, err, "review")
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}
