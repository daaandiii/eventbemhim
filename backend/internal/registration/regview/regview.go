// Package regview adalah read model pendaftaran di DB core: satu query
// menggabungkan registrasi, event, attempt pembayaran aktif/terakhir, tiket,
// kehadiran, dan sertifikat, lalu menurunkan journey (journey.Derive).
// Dipakai /me/registrations, panel peserta, view 360, ekspor PDP, dan field
// viewer di detail event. Tidak ada panggilan ke mitra.
package regview

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/registration/journey"
)

// Querier dipenuhi *pgxpool.Pool, pgx.Tx, dan *db.Tx.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// SlugSQL adalah ekspresi SQL slug event (alias tabel events = e). Default id
// event karena kolom events.slug belum ada di skema; paket events
// menggantinya saat start bila kolom slug terdeteksi.
var SlugSQL = "e.id::text"

// EventRef (skema EventRef).
type EventRef struct {
	ID       string    `json:"id"`
	Slug     string    `json:"slug"`
	Title    string    `json:"title"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	OrgName  string    `json:"org_name"`
	Status   string    `json:"status"`
}

// Payment (skema Payment, tanpa data pelanggan).
type Payment struct {
	ID             string  `json:"id"`
	RegistrationID string  `json:"registration_id"`
	Status         string  `json:"status"`
	Method         string  `json:"method"`
	AmountIDR      int64   `json:"amount_idr"`
	FeeCustomerIDR *int64  `json:"fee_customer_idr,omitempty"`
	TotalIDR       int64   `json:"total_idr"`
	MerchantRef    string  `json:"merchant_ref"`
	ProviderRef    *string `json:"provider_ref"`
	CheckoutURL    *string `json:"checkout_url"`
	PayCode        *string `json:"pay_code"`
	QRString       *string `json:"qr_string"`
	QRURL          *string `json:"qr_url"`
	// Instructions: langkah bayar dari respons create Tripay (tersimpan di payments.instructions),
	// agar halaman pendaftaran tetap menampilkannya setelah dimuat ulang. Selalu array.
	Instructions json.RawMessage `json:"instructions"`
	ExpiresAt    *time.Time      `json:"expires_at"`
	PaidAt       *time.Time      `json:"paid_at"`
	SupersededAt *time.Time      `json:"superseded_at"`
	Simulated    bool            `json:"simulated"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// Ticket (skema Ticket, TANPA code/short_code).
type Ticket struct {
	ID             string     `json:"id"`
	RegistrationID string     `json:"registration_id"`
	Event          EventRef   `json:"event"`
	Status         string     `json:"status"`
	Version        int        `json:"version"`
	ReadyToScan    bool       `json:"ready_to_scan"`
	IssuedAt       time.Time  `json:"issued_at"`
	UsedAt         *time.Time `json:"used_at"`
}

// Certificate (skema Certificate).
type Certificate struct {
	ID             string     `json:"id"`
	RegistrationID string     `json:"registration_id"`
	Event          EventRef   `json:"event"`
	Serial         string     `json:"serial"`
	RecipientName  string     `json:"recipient_name"`
	VerifyCode     string     `json:"verify_code"`
	VerifyURL      string     `json:"verify_url"`
	CurrentVersion int        `json:"current_version"`
	IssuedAt       time.Time  `json:"issued_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
}

// Refund (skema RegistrationRefund): kasus pengembalian dana yang tercatat
// untuk satu pembayaran registrasi ini (pembayaran ganda, pembayaran masuk
// setelah kuota penuh, event dibatalkan, atau refund dari Tripay). Catatan
// internal panitia (method, catatan saat kasus dibuat, catatan transfer pada
// completed yang bisa memuat data rekening) tidak ikut; hanya alasan keputusan
// "tidak dikembalikan" (declined) sebagai decision_note.
type Refund struct {
	ID              string     `json:"id"`
	PaymentID       string     `json:"payment_id"`
	MerchantRef     string     `json:"merchant_ref"`
	Status          string     `json:"status"`
	Reason          string     `json:"reason"`
	AmountIDR       int64      `json:"amount_idr"`
	PaymentTotalIDR int64      `json:"payment_total_idr"`
	CreatedAt       time.Time  `json:"created_at"`
	CompletedAt     *time.Time `json:"completed_at"`
	// DecisionNote: alasan keputusan panitia (refunds.note) untuk status declined;
	// null untuk pending dan completed (catatan transfer bersifat internal).
	DecisionNote *string `json:"decision_note"`
}

// Attendance (skema Attendance).
type Attendance struct {
	ID             string    `json:"id"`
	TicketID       string    `json:"ticket_id"`
	RegistrationID string    `json:"registration_id"`
	EventID        string    `json:"event_id"`
	Source         string    `json:"source"`
	EntryMethod    string    `json:"entry_method"`
	ExternalScanID *string   `json:"external_scan_id"`
	ScannedAt      time.Time `json:"scanned_at"`
	ReceivedAt     time.Time `json:"received_at"`
}

// Registration (skema Registration).
type Registration struct {
	ID              string          `json:"id"`
	Event           EventRef        `json:"event"`
	UserID          string          `json:"user_id"`
	Status          string          `json:"status"`
	AmountIDR       int64           `json:"amount_idr"`
	HoldUntil       *time.Time      `json:"hold_until"`
	CertificateName *string         `json:"certificate_name"`
	Journey         journey.Journey `json:"journey"`
	Payment         *Payment        `json:"payment"`
	Ticket          *Ticket         `json:"ticket"`
	Certificate     *Certificate    `json:"certificate"`
	// Refunds: kasus pengembalian dana registrasi (urut created_at), selalu array.
	Refunds []Refund `json:"refunds"`
	// PaymentUnderReview: ada attempt pembayaran registrasi ini yang ditahan untuk
	// ditinjau panitia (needs_review terbuka, belum PAID/REFUND; BL-58). Selama
	// true peserta tidak diajak membayar ulang.
	PaymentUnderReview bool      `json:"payment_under_review"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// Item adalah satu baris read model beserta data tambahan untuk panel.
type Item struct {
	Registration
	OrgID      string
	EventID    string
	Attendance *Attendance
	FullName   string
	Email      string
	NPM        *string
}

// Filter membatasi Load. Field nil/kosong diabaikan.
type Filter struct {
	RegistrationID *uuid.UUID
	UserID         *uuid.UUID
	EventID        *uuid.UUID
	OrgID          *uuid.UUID
	Status         string
	Query          string // cari nama/email, atau kode tiket 8 karakter (panel)
	Attendance     string // "" | AttendanceNone | AttendancePresent
	After          *Cursor
	Limit          int // 0 = tanpa batas
}

// Nilai Filter.Attendance (parameter attendance daftar peserta panel).
const (
	AttendanceNone    = "none"    // belum tercatat hadir
	AttendancePresent = "present" // sudah tercatat hadir
)

// ValidAttendance melaporkan apakah v nilai filter kehadiran yang sah ("" = semua).
func ValidAttendance(v string) bool {
	return v == "" || v == AttendanceNone || v == AttendancePresent
}

// AttendanceSQL mengembalikan kondisi SQL filter kehadiran (alias tickets = t,
// attendances = a) atau "" bila tanpa filter. Hadir sejalan dengan journey
// checked_in: ada baris kehadiran atau tiket sudah used.
func AttendanceSQL(v string) string {
	switch v {
	case AttendancePresent:
		return "(a.id IS NOT NULL OR t.status = 'used')"
	case AttendanceNone:
		return "(a.id IS NULL AND (t.id IS NULL OR t.status <> 'used'))"
	}
	return ""
}

// shortCodeAlphabet adalah alfabet Crockford base32 kode tiket (tanpa I, L, O, U).
const shortCodeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NormalizeShortCode menormalkan input kode tiket ala Crockford (sama dengan
// mitra absensi): huruf besar, buang spasi/tanda hubung/garis bawah, O jadi 0,
// I/L jadi 1. ok=false bila hasilnya bukan tepat 8 karakter alfabet.
func NormalizeShortCode(s string) (string, bool) {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == ' ' || r == '-' || r == '\t' || r == '_':
			continue
		case r >= 'a' && r <= 'z':
			r -= 'a' - 'A'
		}
		switch r {
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		if r > 127 || !strings.ContainsRune(shortCodeAlphabet, r) || b.Len() >= 8 {
			return "", false
		}
		b.WriteRune(r)
	}
	if b.Len() != 8 {
		return "", false
	}
	return b.String(), true
}

// Cursor keyset (created_at, id) urutan menurun.
type Cursor struct {
	At time.Time
	ID string
}

// Encode mengubah cursor menjadi string opaque.
func (c Cursor) Encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.At.UnixMicro(), 10) + "|" + c.ID))
}

// ErrBadCursor dikembalikan DecodeCursor untuk cursor rusak.
var ErrBadCursor = errors.New("cursor tidak valid")

// DecodeCursor kebalikan Encode.
func DecodeCursor(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, ErrBadCursor
	}
	ts, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return nil, ErrBadCursor
	}
	us, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, ErrBadCursor
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrBadCursor
	}
	return &Cursor{At: time.UnixMicro(us).UTC(), ID: id}, nil
}

// UnderReviewSQL adalah kondisi SQL attempt pembayaran yang ditahan untuk
// ditinjau (alias tabel payments = alias): needs_review terbuka dan belum
// PAID/REFUND, sejalan dengan payment.View.UnderReview (BL-58).
func UnderReviewSQL(alias string) string {
	return "(" + alias + ".needs_review AND " + alias + ".status NOT IN ('PAID', 'REFUND'))"
}

func baseSelect() string {
	return `SELECT r.id::text, r.event_id::text, r.org_id::text, r.user_id::text, r.status, r.amount_idr,
	r.hold_until, r.certificate_name, COALESCE(r.cancel_reason, ''), r.confirmed_at, r.created_at, r.updated_at,
	` + SlugSQL + `, e.title, e.starts_at, e.ends_at, e.status, o.name,
	EXTRACT(EPOCH FROM e.close_grace)::bigint, e.registration_closes_at,
	u.full_name, u.email::text, u.npm,
	p.id::text, p.status, p.method, p.amount, p.fee_customer, p.total_amount, p.merchant_ref, p.provider_ref,
	p.checkout_url, p.pay_code, p.qr_string, p.qr_url, p.instructions, p.expires_at, p.paid_at, p.superseded_at, p.simulated,
	p.created_at, p.updated_at,
	t.id::text, t.status, t.version, t.absensi_synced_version, t.issued_at, t.used_at,
	a.id::text, a.source, a.entry_method, a.external_scan_id, a.scanned_at, a.received_at,
	c.id::text, c.serial, c.recipient_name, c.verify_code, c.current_version, c.issued_at, c.revoked_at,
	rf.items,
	EXISTS (SELECT 1 FROM payments pr WHERE pr.registration_id = r.id AND ` + UnderReviewSQL("pr") + `)
FROM registrations r
JOIN events e ON e.id = r.event_id
JOIN organizations o ON o.id = e.org_id
JOIN users u ON u.id = r.user_id
LEFT JOIN LATERAL (
	SELECT pp.* FROM payments pp
	WHERE pp.registration_id = r.id
	ORDER BY COALESCE(pp.id = r.confirmed_payment_id, false) DESC,
		(` + UnderReviewSQL("pp") + `) DESC,
		(pp.status IN ('CREATING', 'UNPAID') AND pp.superseded_at IS NULL) DESC,
		pp.created_at DESC
	LIMIT 1
) p ON true
LEFT JOIN tickets t ON t.registration_id = r.id
LEFT JOIN attendances a ON a.ticket_id = t.id
LEFT JOIN certificates c ON c.registration_id = r.id
LEFT JOIN LATERAL (
	SELECT json_agg(json_build_object('id', f.id, 'payment_id', f.payment_id, 'merchant_ref', fp.merchant_ref,
		'status', f.status, 'reason', f.reason, 'amount_idr', f.amount,
		'payment_total_idr', COALESCE(fp.total_amount, fp.amount),
		'created_at', f.created_at, 'completed_at', f.completed_at,
		'decision_note', CASE WHEN f.status = 'declined' THEN NULLIF(btrim(f.note), '') END)
		ORDER BY f.created_at, f.id) AS items
	FROM refunds f JOIN payments fp ON fp.id = f.payment_id
	WHERE f.registration_id = r.id
) rf ON true`
}

// Load menjalankan read model. baseURL dipakai membentuk verify_url.
func Load(ctx context.Context, q Querier, f Filter, now time.Time, baseURL string) ([]Item, error) {
	if !ValidAttendance(f.Attendance) {
		return nil, fmt.Errorf("regview: filter kehadiran %q tidak dikenal", f.Attendance)
	}
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.RegistrationID != nil {
		add("r.id = ?::uuid", f.RegistrationID.String())
	}
	if f.UserID != nil {
		add("r.user_id = ?::uuid", f.UserID.String())
	}
	if f.EventID != nil {
		add("r.event_id = ?::uuid", f.EventID.String())
	}
	if f.OrgID != nil {
		add("r.org_id = ?::uuid", f.OrgID.String())
	}
	if f.Status != "" {
		add("r.status = ?", f.Status)
	}
	if f.Query != "" {
		args = append(args, "%"+escapeLike(f.Query)+"%")
		like := "$" + strconv.Itoa(len(args))
		cond := "u.full_name ILIKE " + like + " OR u.email::text ILIKE " + like
		// Kode tiket hanya dicocokkan utuh (8 karakter), tidak sebagian.
		if sc, ok := NormalizeShortCode(f.Query); ok {
			args = append(args, sc)
			cond += " OR t.short_code = $" + strconv.Itoa(len(args))
		}
		where = append(where, "("+cond+")")
	}
	if c := AttendanceSQL(f.Attendance); c != "" {
		where = append(where, c)
	}
	if f.After != nil {
		args = append(args, f.After.At, f.After.ID)
		where = append(where, fmt.Sprintf("(r.created_at, r.id) < ($%d, $%d::uuid)", len(args)-1, len(args)))
	}
	sql := baseSelect()
	if len(where) > 0 {
		sql += "\nWHERE " + strings.Join(where, " AND ")
	}
	sql += "\nORDER BY r.created_at DESC, r.id DESC"
	if f.Limit > 0 {
		sql += " LIMIT " + strconv.Itoa(f.Limit)
	}
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("regview: query: %w", err)
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		it, err := scan(rows, now, baseURL)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("regview: rows: %w", err)
	}
	return out, nil
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func utcp(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func scan(rows pgx.Rows, now time.Time, baseURL string) (Item, error) {
	var it Item
	var (
		cancelReason string
		confirmedAt  *time.Time
		graceSec     int64
		regCloses    *time.Time

		pID, pStatus, pMethod, pMerchant         *string
		pAmount, pFeeCust, pTotal                *int64
		pProvRef, pCheckout, pPayCode, pQR, pQRU *string
		pExp, pPaid, pSup, pCreated, pUpdated    *time.Time
		pSim                                     *bool
		pInstr                                   []byte

		tID, tStatus             *string
		tVer, tSynced            *int
		tIssued, tUsed           *time.Time
		aID, aSource, aMethod    *string
		aExt                     *string
		aScanned, aReceived      *time.Time
		cID, cSerial, cName, cVC *string
		cVer                     *int
		cIssued, cRevoked        *time.Time
		refundsRaw               []byte
	)
	r := &it.Registration
	if err := rows.Scan(&r.ID, &it.EventID, &it.OrgID, &r.UserID, &r.Status, &r.AmountIDR,
		&r.HoldUntil, &r.CertificateName, &cancelReason, &confirmedAt, &r.CreatedAt, &r.UpdatedAt,
		&r.Event.Slug, &r.Event.Title, &r.Event.StartsAt, &r.Event.EndsAt, &r.Event.Status, &r.Event.OrgName,
		&graceSec, &regCloses,
		&it.FullName, &it.Email, &it.NPM,
		&pID, &pStatus, &pMethod, &pAmount, &pFeeCust, &pTotal, &pMerchant, &pProvRef,
		&pCheckout, &pPayCode, &pQR, &pQRU, &pInstr, &pExp, &pPaid, &pSup, &pSim,
		&pCreated, &pUpdated,
		&tID, &tStatus, &tVer, &tSynced, &tIssued, &tUsed,
		&aID, &aSource, &aMethod, &aExt, &aScanned, &aReceived,
		&cID, &cSerial, &cName, &cVC, &cVer, &cIssued, &cRevoked,
		&refundsRaw, &r.PaymentUnderReview); err != nil {
		return Item{}, fmt.Errorf("regview: scan: %w", err)
	}
	r.Event.ID = it.EventID
	r.Event.StartsAt, r.Event.EndsAt = r.Event.StartsAt.UTC(), r.Event.EndsAt.UTC()
	r.HoldUntil = utcp(r.HoldUntil)
	r.CreatedAt, r.UpdatedAt = r.CreatedAt.UTC(), r.UpdatedAt.UTC()
	refunds, err := refundsJSON(refundsRaw)
	if err != nil {
		return Item{}, err
	}
	r.Refunds = refunds
	refundStatuses := make([]string, len(refunds))
	for i, f := range refunds {
		refundStatuses[i] = f.Status
	}

	var jp *journey.Payment
	if pID != nil {
		p := &Payment{ID: *pID, RegistrationID: r.ID, Status: deref(pStatus), Method: deref(pMethod),
			AmountIDR: derefI(pAmount), FeeCustomerIDR: pFeeCust, MerchantRef: deref(pMerchant), ProviderRef: pProvRef,
			CheckoutURL: pCheckout, PayCode: pPayCode, QRString: pQR, QRURL: pQRU,
			ExpiresAt: utcp(pExp), PaidAt: utcp(pPaid), SupersededAt: utcp(pSup), Simulated: pSim != nil && *pSim}
		p.Instructions = instructionsJSON(pInstr)
		p.TotalIDR = p.AmountIDR
		if pTotal != nil {
			p.TotalIDR = *pTotal
		}
		if pCreated != nil {
			p.CreatedAt = pCreated.UTC()
		}
		if pUpdated != nil {
			p.UpdatedAt = pUpdated.UTC()
		}
		r.Payment = p
		jp = &journey.Payment{Status: p.Status, ExpiresAt: p.ExpiresAt, PaidAt: p.PaidAt, Superseded: p.SupersededAt != nil}
	}
	var jt *journey.Ticket
	if tID != nil {
		t := &Ticket{ID: *tID, RegistrationID: r.ID, Event: r.Event, Status: deref(tStatus), Version: derefN(tVer), UsedAt: utcp(tUsed)}
		if tIssued != nil {
			t.IssuedAt = tIssued.UTC()
		}
		jt = &journey.Ticket{Status: t.Status, Version: t.Version, SyncedVersion: derefN(tSynced), IssuedAt: t.IssuedAt, UsedAt: t.UsedAt}
		t.ReadyToScan = jt.ReadyToScan()
		r.Ticket = t
	}
	var ja *journey.Attendance
	if aID != nil {
		a := &Attendance{ID: *aID, TicketID: deref(tID), RegistrationID: r.ID, EventID: it.EventID,
			Source: deref(aSource), EntryMethod: deref(aMethod), ExternalScanID: aExt}
		if aScanned != nil {
			a.ScannedAt = aScanned.UTC()
		}
		if aReceived != nil {
			a.ReceivedAt = aReceived.UTC()
		}
		it.Attendance = a
		ja = &journey.Attendance{ScannedAt: a.ScannedAt}
	}
	var jc *journey.Cert
	if cID != nil {
		c := &Certificate{ID: *cID, RegistrationID: r.ID, Event: r.Event, Serial: deref(cSerial),
			RecipientName: deref(cName), VerifyCode: deref(cVC), CurrentVersion: derefN(cVer), RevokedAt: utcp(cRevoked)}
		c.VerifyURL = strings.TrimRight(baseURL, "/") + "/verify/" + c.VerifyCode
		if cIssued != nil {
			c.IssuedAt = cIssued.UTC()
		}
		r.Certificate = c
		jc = &journey.Cert{IssuedAt: c.IssuedAt, Revoked: c.RevokedAt != nil}
	}
	r.Journey = journey.Derive(
		journey.Reg{Status: r.Status, HoldUntil: r.HoldUntil, ConfirmedAt: confirmedAt, CancelReason: cancelReason, CreatedAt: r.CreatedAt,
			Refund: journey.SummarizeRefunds(refundStatuses...), PaymentUnderReview: r.PaymentUnderReview},
		jp, jt, ja, jc,
		journey.Event{Status: r.Event.Status, StartsAt: r.Event.StartsAt, EndsAt: r.Event.EndsAt,
			CloseGrace: time.Duration(graceSec) * time.Second, RegistrationClosesAt: regCloses},
		now)
	return it, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefI(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func derefN(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

// refundsJSON mengurai agregat json_agg refunds; NULL (tanpa kasus) menjadi
// slice kosong agar field refunds selalu berupa array.
func refundsJSON(raw []byte) ([]Refund, error) {
	var out []Refund
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("regview: refunds: %w", err)
		}
	}
	if out == nil {
		return []Refund{}, nil
	}
	for i := range out {
		out[i].CreatedAt = out[i].CreatedAt.UTC()
		out[i].CompletedAt = utcp(out[i].CompletedAt)
	}
	return out, nil
}

// instructionsJSON mengembalikan payments.instructions bila berupa array JSON,
// selain itu (NULL, null JSON, bentuk lain) array kosong sesuai kontrak.
func instructionsJSON(raw []byte) json.RawMessage {
	var arr []json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &arr) != nil || arr == nil {
		return json.RawMessage("[]")
	}
	return json.RawMessage(raw)
}

// MaskEmail memasking email untuk panel: "an***@gmail.com".
func MaskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok {
		return "***"
	}
	keep := 2
	if utf8.RuneCountInString(local) <= 2 {
		keep = 1
	}
	rs := []rune(local)
	if len(rs) < keep {
		keep = len(rs)
	}
	return string(rs[:keep]) + "***@" + domain
}

// MaskNPM menyisakan 2 karakter awal dan akhir.
func MaskNPM(npm *string) *string {
	if npm == nil || *npm == "" {
		return nil
	}
	rs := []rune(*npm)
	var out string
	if len(rs) <= 4 {
		out = strings.Repeat("*", len(rs))
	} else {
		out = string(rs[:2]) + strings.Repeat("*", len(rs)-4) + string(rs[len(rs)-2:])
	}
	return &out
}
