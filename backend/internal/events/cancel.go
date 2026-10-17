package events

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/journey"
)

// Pembatalan event oleh panitia (BL-25). Event draft atau published menjadi
// cancelled dalam SATU tx dengan urutan kunci baku registrations → payments →
// tickets → events (sama dengan callback PAID: lockReg → lockPayment → events):
//
//   - registrasi pending_payment/confirmed → cancelled (cancel_reason event_cancelled);
//   - attempt CREATING/UNPAID ditandai superseded. Tripay tidak punya API cancel:
//     bila peserta tetap membayar, ApplyProviderStatus melihat event batal dan
//     mencatat refund event_cancelled;
//   - setiap pembayaran PAID tanpa refund dicatat sebagai pengecualian refund
//     pending lewat payment.CreatePendingRefund (diputuskan manual oleh panitia);
//   - tiket void + versi naik + outbox ticket.revoked per tiket (pass mitra dicabut);
//   - outbox event.cancelled {event_id} untuk email pemberitahuan.
//
// Alasan wajib pada POST .../cancel dan disimpan di events.cancel_reason (tampil
// ke peserta); teks bebas itu tidak masuk audit, outbox, maupun log. PATCH
// status=cancelled dipertahankan untuk web lama: tanpa alasan dan hanya bila
// belum ada peserta terkonfirmasi.

// Batas alasan pembatalan (sama dengan CHECK events.cancel_reason di 00111).
const (
	CancelReasonMin = 5
	CancelReasonMax = 500
)

// VoidReasonEventCancelled adalah tickets.void_reason tiket milik event yang dibatalkan.
const VoidReasonEventCancelled = "event_cancelled"

// attendedRefundNote dicatat di refunds.reason_note untuk pembayaran peserta
// yang sudah hadir (bahan keputusan panitia, tanpa data pribadi).
const attendedRefundNote = "Peserta sudah tercatat hadir sebelum event dibatalkan."

// cancelAttempts: tx pembatalan diulang bila ada registrasi yang menjadi aktif
// di antara kunci registrasi dan kunci event (mis. PAID terlambat yang diterima),
// atau bila Postgres memutus deadlock.
const cancelAttempts = 3

// errCancelStale: cakupan yang dikunci tidak lagi lengkap; tx diulang dari awal.
var errCancelStale = errors.New("events: cakupan pembatalan berubah")

// cancelBusyDetail: 409 CANCEL_BUSY setelah semua percobaan habis.
const cancelBusyDetail = "Event sedang menerima pendaftaran atau pembayaran baru. Silakan coba batalkan beberapa saat lagi."

// Cakupan pembatalan dikunci FOR NO KEY UPDATE: saling eksklusif dengan semua
// penulis lain (FOR UPDATE dan UPDATE), tetapi tidak dengan cek FK (FOR KEY
// SHARE). Pencatatan kehadiran memegang kunci tiket lalu menyisipkan
// attendances (cek FK ke registrasi), jadi kunci FOR UPDATE pada registrasi
// bisa membentuk siklus dengan kunci tiket kita.
const (
	// unrefundedPaidSQL: registrasi r punya pembayaran PAID (> 0) tanpa baris refund.
	unrefundedPaidSQL = `EXISTS (SELECT 1 FROM payments p WHERE p.registration_id = r.id AND p.status = 'PAID'
		AND p.amount > 0 AND NOT EXISTS (SELECT 1 FROM refunds f WHERE f.payment_id = p.id))`
	cancelLockRegsSQL = `SELECT r.id::text, r.user_id::text, r.status FROM registrations r
		WHERE r.event_id = $1::uuid AND (r.status IN ('pending_payment', 'confirmed') OR ` + unrefundedPaidSQL + `)
		ORDER BY r.id FOR NO KEY UPDATE OF r`
	cancelLockPaysSQL = `SELECT p.id::text, p.registration_id::text, p.status, p.amount FROM payments p
		WHERE p.registration_id = ANY($1::uuid[])
		  AND ((p.status IN ('CREATING', 'UNPAID') AND p.superseded_at IS NULL)
		    OR (p.status = 'PAID' AND p.amount > 0 AND NOT EXISTS (SELECT 1 FROM refunds f WHERE f.payment_id = p.id)))
		ORDER BY p.id FOR NO KEY UPDATE OF p`
	cancelLockTicketsSQL = `SELECT t.id::text, t.registration_id::text, t.status FROM tickets t
		WHERE t.event_id = $1::uuid AND t.status <> 'void' ORDER BY t.id FOR NO KEY UPDATE OF t`
	// cancelStaleSQL dijalankan setelah kunci event: masih ada registrasi atau
	// tiket relevan di luar cakupan yang dikunci?
	cancelStaleSQL = `SELECT EXISTS (SELECT 1 FROM registrations r WHERE r.event_id = $1::uuid AND NOT (r.id = ANY($2::uuid[]))
			AND (r.status IN ('pending_payment', 'confirmed') OR ` + unrefundedPaidSQL + `))
		OR EXISTS (SELECT 1 FROM tickets t WHERE t.event_id = $1::uuid AND t.status <> 'void' AND NOT (t.id = ANY($3::uuid[])))`
)

// cancelScope adalah baris yang dikunci untuk pembatalan.
type cancelScope struct {
	regs     []scopeReg      // aktif, atau punya PAID tanpa refund (urut id)
	payments []scopePay      // attempt aktif dan PAID tanpa refund milik regs (urut id)
	tickets  []scopeTicket   // semua tiket event yang belum void (urut id)
	attended map[string]bool // registration_id yang sudah tercatat hadir (diisi verify)
}

type scopeReg struct{ ID, UserID, Status string }

type scopePay struct {
	ID, RegID, Status string
	Amount            int64
}

type scopeTicket struct{ ID, RegID, Status string }

func isActiveReg(status string) bool { return status == "pending_payment" || status == "confirmed" }

// lockCancelScope mengunci cakupan pembatalan dengan urutan baku: registrasi,
// attempt aktif dan PAID tanpa refund milik registrasi itu, lalu semua tiket
// event yang belum void. Pemanggil mengunci event SESUDAH ini, lalu verify
// memastikan cakupan masih lengkap.
func lockCancelScope(ctx context.Context, tx *db.Tx, eventID string) (*cancelScope, error) {
	sc := &cancelScope{regs: []scopeReg{}, payments: []scopePay{}, tickets: []scopeTicket{}, attended: map[string]bool{}}
	rows, err := tx.Query(ctx, cancelLockRegsSQL, eventID)
	if err != nil {
		return nil, err
	}
	if sc.regs, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (scopeReg, error) {
		var x scopeReg
		err := r.Scan(&x.ID, &x.UserID, &x.Status)
		return x, err
	}); err != nil {
		return nil, err
	}
	if ids := sc.regIDs(false); len(ids) > 0 {
		if rows, err = tx.Query(ctx, cancelLockPaysSQL, ids); err != nil {
			return nil, err
		}
		if sc.payments, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (scopePay, error) {
			var x scopePay
			err := r.Scan(&x.ID, &x.RegID, &x.Status, &x.Amount)
			return x, err
		}); err != nil {
			return nil, err
		}
	}
	if rows, err = tx.Query(ctx, cancelLockTicketsSQL, eventID); err != nil {
		return nil, err
	}
	if sc.tickets, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (scopeTicket, error) {
		var x scopeTicket
		err := r.Scan(&x.ID, &x.RegID, &x.Status)
		return x, err
	}); err != nil {
		return nil, err
	}
	return sc, nil
}

// regIDs mengembalikan id registrasi cakupan (activeOnly: hanya pending/confirmed).
// Selalu non-nil: slice nil dikirim pgx sebagai NULL, bukan array kosong.
func (sc *cancelScope) regIDs(activeOnly bool) []string {
	out := make([]string, 0, len(sc.regs))
	for _, r := range sc.regs {
		if !activeOnly || isActiveReg(r.Status) {
			out = append(out, r.ID)
		}
	}
	return out
}

func (sc *cancelScope) ticketIDs() []string {
	out := make([]string, 0, len(sc.tickets))
	for _, t := range sc.tickets {
		out = append(out, t.ID)
	}
	return out
}

// count menghitung registrasi cakupan berstatus status.
func (sc *cancelScope) count(status string) int {
	n := 0
	for _, r := range sc.regs {
		if r.Status == status {
			n++
		}
	}
	return n
}

// attendedActive menghitung registrasi aktif yang sudah tercatat hadir.
func (sc *cancelScope) attendedActive() int {
	n := 0
	for _, r := range sc.regs {
		if isActiveReg(r.Status) && sc.attended[r.ID] {
			n++
		}
	}
	return n
}

// verify dijalankan SETELAH kunci event. Event terkunci menahan pendaftaran
// baru dan PAID terlambat (keduanya mengunci event sebelum mengaktifkan
// registrasi), jadi cakupan yang tidak lengkap hanya mungkin bila aktivasi itu
// selesai di antara kunci registrasi dan kunci event: errCancelStale, tx diulang.
// Kehadiran dibaca di sini karena semua tiket sudah dikunci (tidak ada scan baru).
func (sc *cancelScope) verify(ctx context.Context, tx *db.Tx, eventID string) error {
	ids := sc.regIDs(false)
	var stale bool
	if err := tx.QueryRow(ctx, cancelStaleSQL, eventID, ids, sc.ticketIDs()).Scan(&stale); err != nil {
		return err
	}
	if stale {
		return errCancelStale
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT registration_id::text FROM attendances WHERE registration_id = ANY($1::uuid[])`, ids)
	if err != nil {
		return err
	}
	att, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range att {
		sc.attended[id] = true
	}
	return nil
}

// CancelSummary adalah dampak pembatalan (respons POST cancel dan detail audit).
type CancelSummary struct {
	RegistrationsCancelled int   `json:"registrations_cancelled"`
	ConfirmedCancelled     int   `json:"confirmed_cancelled"`
	PendingCancelled       int   `json:"pending_cancelled"`
	Attended               int   `json:"attended"`
	TicketsVoided          int   `json:"tickets_voided"`
	AttemptsSuperseded     int   `json:"attempts_superseded"`
	RefundsCreated         int   `json:"refunds_created"`
	RefundTotalIDR         int64 `json:"refund_total_idr"`
}

// auditDetails: jumlah saja, tanpa data peserta dan tanpa teks alasan.
func (s CancelSummary) auditDetails() map[string]any {
	return map[string]any{
		"registrations_cancelled": s.RegistrationsCancelled, "confirmed_cancelled": s.ConfirmedCancelled,
		"pending_cancelled": s.PendingCancelled, "attended": s.Attended, "tickets_voided": s.TicketsVoided,
		"attempts_superseded": s.AttemptsSuperseded, "refunds_created": s.RefundsCreated, "refund_total_idr": s.RefundTotalIDR,
	}
}

// cancelActor adalah panitia atau admin yang membatalkan.
type cancelActor struct {
	UserID  string
	IsAdmin bool
}

func (a cancelActor) auditType() string {
	if a.IsAdmin {
		return "admin"
	}
	return "user"
}

// applyCancel menjalankan efek pembatalan pada cakupan yang sudah dikunci dan
// diverifikasi (pemanggil memegang kunci event dan mengubah baris events).
// CreatePendingRefund hanya mengunci ulang registrasi dan payment yang sudah
// kita pegang, jadi memanggilnya setelah kunci event tidak menambah urutan kunci baru.
func applyCancel(ctx context.Context, tx *db.Tx, sc *cancelScope, orgID, eventID uuid.UUID, a cancelActor) (CancelSummary, error) {
	var s CancelSummary
	// 1) Attempt yang masih bisa dibayar tidak lagi dianggap aktif. Sweeper tetap
	//    merekonsiliasinya: PAID berujung refund event_cancelled, sisanya EXPIRED.
	active := []string{}
	for _, p := range sc.payments {
		if p.Status == payment.StatusCreating || p.Status == payment.StatusUnpaid {
			active = append(active, p.ID)
		}
	}
	if len(active) > 0 {
		tag, err := tx.Exec(ctx, `UPDATE payments SET superseded_at = now(), updated_at = now()
			WHERE id = ANY($1::uuid[]) AND status IN ('CREATING', 'UNPAID') AND superseded_at IS NULL`, active)
		if err != nil {
			return s, err
		}
		s.AttemptsSuperseded = int(tag.RowsAffected())
	}
	// 2) Pembatalan oleh penyelenggara adalah pengecualian refund yang dicatat
	//    (bukan janji refund): panitia memutuskan dan menanganinya manual.
	refundOf := map[string]string{}
	actor := payment.PanelActor(a.UserID, a.IsAdmin)
	for _, p := range sc.payments {
		if p.Status != payment.StatusPaid {
			continue
		}
		note := ""
		if sc.attended[p.RegID] {
			note = attendedRefundNote
		}
		id, err := payment.CreatePendingRefund(ctx, tx, p.ID, payment.RefundReasonEventCancelled, note, actor)
		if err != nil {
			return s, fmt.Errorf("refund payment %s: %w", p.ID, err)
		}
		refundOf[p.RegID] = id
		s.RefundsCreated++
		s.RefundTotalIDR += p.Amount
	}
	// 3) Registrasi aktif → cancelled (event_cancelled), termasuk yang sudah hadir:
	//    event batal tidak pernah ditutup, jadi sertifikat tidak terbit.
	if ids := sc.regIDs(true); len(ids) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE registrations SET status = 'cancelled', cancel_reason = $2,
				cancelled_at = now(), hold_until = NULL, updated_at = now()
			WHERE id = ANY($1::uuid[]) AND status IN ('pending_payment', 'confirmed')`, ids, journey.ReasonEventCancelled); err != nil {
			return s, err
		}
	}
	s.ConfirmedCancelled, s.PendingCancelled = sc.count("confirmed"), sc.count("pending_payment")
	s.RegistrationsCancelled = s.ConfirmedCancelled + s.PendingCancelled
	s.Attended = sc.attendedActive()
	// 4) Tiket void + versi naik; ticket.revoked membuat absensi-sync mencabut pass
	//    (sweeper juga mengambil tiket dengan absensi_synced_version < version).
	voided := map[string]string{}
	if ids := sc.ticketIDs(); len(ids) > 0 {
		rows, err := tx.Query(ctx, `UPDATE tickets SET status = 'void', void_reason = $2, voided_at = now(),
				version = version + 1, updated_at = now()
			WHERE id = ANY($1::uuid[]) AND status <> 'void' RETURNING id::text, registration_id::text`, ids, VoidReasonEventCancelled)
		if err != nil {
			return s, err
		}
		got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([2]string, error) {
			var x [2]string
			err := r.Scan(&x[0], &x[1])
			return x, err
		})
		if err != nil {
			return s, err
		}
		for _, x := range got {
			if err := tx.Emit(outbox.Event{Type: outbox.TicketRevoked, AggregateType: "ticket", AggregateID: x[0],
				CorrelationID: x[1], Payload: map[string]any{"ticket_id": x[0]}}); err != nil {
				return s, err
			}
			voided[x[1]] = x[0]
		}
		s.TicketsVoided = len(got)
	}
	// 5) Audit per registrasi (feed aktivitas peserta dan view 360), tanpa PII.
	for _, r := range sc.regs {
		if !isActiveReg(r.Status) {
			continue
		}
		d := map[string]any{"from_status": r.Status, "reason": journey.ReasonEventCancelled}
		if t := voided[r.ID]; t != "" {
			d["ticket_id"] = t
		}
		if f := refundOf[r.ID]; f != "" {
			d["refund_id"] = f
		}
		if sc.attended[r.ID] {
			d["attended"] = true
		}
		e := audit.Entry{ActorType: a.auditType(), ActorID: a.UserID, SourceSystem: "panel", Action: "registration.cancelled",
			EntityType: "registration", EntityID: r.ID, OrgID: &orgID, EventID: &eventID, Details: d}
		if uid, err := uuid.Parse(r.UserID); err == nil {
			e.SubjectUserID = &uid
		}
		tx.Audit(e)
	}
	return s, nil
}

// retryCancel menjalankan fn (satu tx utuh) paling banyak cancelAttempts kali
// selama cakupan berubah atau tx diputus karena deadlock.
func retryCancel(fn func() error) error {
	var err error
	for range cancelAttempts {
		if err = fn(); !errors.Is(err, errCancelStale) && !isDeadlock(err) {
			return err
		}
	}
	return err
}

// ownsEvent memastikan event milik org sebelum mengunci apa pun (org lain = 404
// tanpa menyentuh baris mereka).
func ownsEvent(ctx context.Context, tx *db.Tx, orgID, eventID uuid.UUID) error {
	var one int
	return tx.QueryRow(ctx, `SELECT 1 FROM events WHERE id = $1::uuid AND org_id = $2::uuid`,
		eventID.String(), orgID.String()).Scan(&one)
}

// checkCancellable: hanya draft dan published yang bisa dibatalkan.
func checkCancellable(status string) error {
	switch status {
	case "draft", "published":
		return nil
	case "cancelled":
		return &conflictError{"EVENT_ALREADY_CANCELLED", "Event ini sudah dibatalkan."}
	default:
		return &conflictError{"EVENT_ALREADY_CLOSED", "Event yang sudah ditutup tidak dapat dibatalkan."}
	}
}

// normalizeCancelReason merapikan alasan pembatalan: CRLF menjadi LF, spasi di
// tepi dibuang; 5 sampai 500 karakter tanpa karakter kontrol (selain baris
// baru) atau format (mis. zero-width dan pembalik arah teks).
func normalizeCancelReason(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	for _, r := range s {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return "", false
		}
	}
	if n := utf8.RuneCountInString(s); n < CancelReasonMin || n > CancelReasonMax {
		return "", false
	}
	return s, true
}

// cancelReq (skema EventCancelRequest).
type cancelReq struct {
	Reason string `json:"reason"`
	// Version opsional: bila dikirim dan berbeda dari versi event, 409 VERSION_CONFLICT.
	Version *int `json:"version"`
	// ConfirmAttended wajib true bila ada peserta yang sudah tercatat hadir.
	ConfirmAttended bool `json:"confirm_attended"`
}

// CancelResult (skema EventCancelResult).
type CancelResult struct {
	Event Event `json:"event"`
	CancelSummary
}

// cancel: POST /orgs/{orgID}/events/{eventId}/cancel. Alasan wajib (tampil ke
// peserta); respons memuat event terbaru dan ringkasan dampak.
func (h *handler) cancel(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	eventID, err := uuid.Parse(chi.URLParam(r, "eventId"))
	if !ok || err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	var req cancelReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	reason, ok := normalizeCancelReason(req.Reason)
	if !ok {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_CANCEL_REASON",
			"Alasan pembatalan wajib diisi, 5 sampai 500 karakter. Alasan ini ditampilkan kepada peserta.")
		return
	}
	p, _ := h.principal(r)
	if p == nil {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	a := cancelActor{UserID: p.UserID.String(), IsAdmin: p.IsAdmin}
	var sum CancelSummary
	err = retryCancel(func() error {
		return h.d.DB.InTx(r.Context(), func(tx *db.Tx) error {
			ctx := r.Context()
			if err := ownsEvent(ctx, tx, orgID, eventID); err != nil {
				return err
			}
			sc, err := lockCancelScope(ctx, tx, eventID.String())
			if err != nil {
				return err
			}
			cur, err := h.loadOrgEvent(ctx, tx, orgID, eventID, true)
			if err != nil {
				return err
			}
			if err := checkCancellable(cur.Status); err != nil {
				return err
			}
			if req.Version != nil && *req.Version != cur.Version {
				return errVersion
			}
			if err := sc.verify(ctx, tx, eventID.String()); err != nil {
				return err
			}
			if n := sc.attendedActive(); n > 0 && !req.ConfirmAttended {
				return &conflictError{"ATTENDED_CONFIRMATION_REQUIRED", strconv.Itoa(n) + " peserta sudah tercatat hadir. " +
					"Pendaftaran mereka ikut dibatalkan dan sertifikat tidak akan terbit. Konfirmasi lalu kirim ulang pembatalan."}
			}
			if sum, err = applyCancel(ctx, tx, sc, orgID, eventID, a); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE events SET status = 'cancelled', cancelled_at = now(), cancel_reason = $3,
				version = version + 1, updated_at = now() WHERE id = $1::uuid AND org_id = $2::uuid`,
				eventID.String(), orgID.String(), reason); err != nil {
				return err
			}
			evID := eventID.String()
			if err := tx.Emit(outbox.Event{Type: outbox.EventCancelled, AggregateType: "event", AggregateID: evID,
				CorrelationID: evID, Payload: map[string]any{"event_id": evID}}); err != nil {
				return err
			}
			details := sum.auditDetails()
			details["from_status"], details["from_version"], details["outbox"] = cur.Status, cur.Version, []string{outbox.EventCancelled}
			tx.Audit(audit.Entry{ActorType: a.auditType(), ActorID: a.UserID, SourceSystem: "panel", Action: "event.cancelled",
				EntityType: "event", EntityID: evID, OrgID: &orgID, EventID: &eventID, Details: details})
			return nil
		})
	})
	if err != nil {
		h.writeCancelErr(w, r, err)
		return
	}
	out, err := h.loadOrgEvent(r.Context(), h.d.DB.Pool, orgID, eventID, false)
	if err != nil {
		h.internalError(w, r, "reload", err)
		return
	}
	httpx.JSON(w, http.StatusOK, CancelResult{Event: out.full(), CancelSummary: sum})
}

func (h *handler) writeCancelErr(w http.ResponseWriter, r *http.Request, err error) {
	var ce *conflictError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
	case errors.Is(err, errVersion):
		httpx.Problem(w, r, http.StatusConflict, "VERSION_CONFLICT", "Event sudah diubah orang lain. Muat ulang lalu coba lagi.")
	case errors.As(err, &ce):
		httpx.Problem(w, r, http.StatusConflict, ce.code, ce.detail)
	case errors.Is(err, errCancelStale), isDeadlock(err):
		httpx.Problem(w, r, http.StatusConflict, "CANCEL_BUSY", cancelBusyDetail)
	default:
		h.internalError(w, r, "cancel", err)
	}
}

// CancelInfo (skema EventCancelInfo) adalah isi dialog pembatalan: dampak yang
// akan terjadi bila event dibatalkan sekarang (informatif, tanpa kunci).
type CancelInfo struct {
	EventID      string     `json:"event_id"`
	Status       string     `json:"status"`
	Version      int        `json:"version"`
	StartsAt     time.Time  `json:"starts_at"`
	EndsAt       time.Time  `json:"ends_at"`
	CancelledAt  *time.Time `json:"cancelled_at"`
	CancelReason *string    `json:"cancel_reason"`
	// CanCancel: event draft atau published.
	CanCancel bool `json:"can_cancel"`
	Started   bool `json:"started"`
	Ended     bool `json:"ended"`
	// Registrasi aktif yang akan dibatalkan.
	Confirmed      int `json:"confirmed"`
	PendingPayment int `json:"pending_payment"`
	// Attended: registrasi aktif yang sudah hadir; POST wajib confirm_attended.
	Attended                     int  `json:"attended"`
	AttendedConfirmationRequired bool `json:"attended_confirmation_required"`
	TicketsActive                int  `json:"tickets_active"`
	// AttemptsActive: kode bayar yang masih berlaku di Tripay (tidak bisa dibatalkan).
	AttemptsActive int `json:"attempts_active"`
	// PaidPayments/PaidTotalIDR: pembayaran lunas yang dicatat sebagai pengecualian refund.
	PaidPayments int      `json:"paid_payments"`
	PaidTotalIDR int64    `json:"paid_total_idr"`
	Messages     []string `json:"messages"`
}

const cancelInfoSQL = `SELECT e.id::text, e.status, e.version, e.starts_at, e.ends_at, e.cancelled_at, e.cancel_reason,
	(SELECT count(*) FROM registrations r WHERE r.event_id = e.id AND r.status = 'confirmed')::int,
	(SELECT count(*) FROM registrations r WHERE r.event_id = e.id AND r.status = 'pending_payment')::int,
	(SELECT count(*) FROM registrations r WHERE r.event_id = e.id AND r.status IN ('pending_payment', 'confirmed')
		AND EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id))::int,
	(SELECT count(*) FROM tickets t WHERE t.event_id = e.id AND t.status <> 'void')::int,
	(SELECT count(*) FROM payments p JOIN registrations r ON r.id = p.registration_id
		WHERE r.event_id = e.id AND r.status IN ('pending_payment', 'confirmed')
		  AND p.status IN ('CREATING', 'UNPAID') AND p.superseded_at IS NULL)::int,
	(SELECT count(*) FROM payments p WHERE p.event_id = e.id AND p.status = 'PAID' AND p.amount > 0
		AND NOT EXISTS (SELECT 1 FROM refunds f WHERE f.payment_id = p.id))::int,
	(SELECT COALESCE(sum(p.amount), 0) FROM payments p WHERE p.event_id = e.id AND p.status = 'PAID' AND p.amount > 0
		AND NOT EXISTS (SELECT 1 FROM refunds f WHERE f.payment_id = p.id))::bigint
	FROM events e WHERE e.id = $1::uuid AND e.org_id = $2::uuid`

// loadCancelInfo menghitung isi dialog pembatalan pada waktu now. Event org
// lain atau tidak ada: pgx.ErrNoRows.
func loadCancelInfo(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID, eventID uuid.UUID, now time.Time) (*CancelInfo, error) {
	var ci CancelInfo
	if err := q.QueryRow(ctx, cancelInfoSQL, eventID.String(), orgID.String()).Scan(&ci.EventID, &ci.Status, &ci.Version,
		&ci.StartsAt, &ci.EndsAt, &ci.CancelledAt, &ci.CancelReason, &ci.Confirmed, &ci.PendingPayment, &ci.Attended,
		&ci.TicketsActive, &ci.AttemptsActive, &ci.PaidPayments, &ci.PaidTotalIDR); err != nil {
		return nil, err
	}
	ci.StartsAt, ci.EndsAt, ci.CancelledAt = ci.StartsAt.UTC(), ci.EndsAt.UTC(), utcp(ci.CancelledAt)
	ci.CanCancel = checkCancellable(ci.Status) == nil
	ci.Started, ci.Ended = !now.Before(ci.StartsAt), !now.Before(ci.EndsAt)
	ci.AttendedConfirmationRequired = ci.CanCancel && ci.Attended > 0
	ci.Messages = cancelMessages(ci)
	return &ci, nil
}

// cancelMessages menjelaskan dampak pembatalan untuk dialog panitia. Teks tidak
// menjanjikan refund: pembayaran lunas hanya dicatat sebagai pengecualian.
func cancelMessages(ci CancelInfo) []string {
	switch ci.Status {
	case "cancelled":
		msg := "Event ini sudah dibatalkan."
		if ci.CancelledAt != nil {
			msg = "Event ini sudah dibatalkan pada " + idfmt.TanggalJam(*ci.CancelledAt) + "."
		}
		return []string{msg}
	case "closed":
		return []string{"Event yang sudah ditutup tidak dapat dibatalkan."}
	}
	var msgs []string
	if ci.Confirmed+ci.PendingPayment == 0 {
		msgs = append(msgs, "Belum ada pendaftar aktif, jadi tidak ada peserta yang terdampak.")
	} else {
		msgs = append(msgs, strconv.Itoa(ci.Confirmed)+" pendaftaran terkonfirmasi dan "+strconv.Itoa(ci.PendingPayment)+
			" pendaftaran yang menunggu pembayaran akan dibatalkan, dan peserta diberi tahu lewat email.")
	}
	if ci.TicketsActive > 0 {
		msgs = append(msgs, strconv.Itoa(ci.TicketsActive)+" tiket dinonaktifkan sehingga tidak bisa dipindai di gerbang.")
	}
	if ci.PaidPayments > 0 {
		msgs = append(msgs, strconv.Itoa(ci.PaidPayments)+" pembayaran lunas (total "+idfmt.Rupiah(ci.PaidTotalIDR)+
			") dicatat sebagai pengecualian pengembalian dana. Tripay tidak menyediakan pengembalian otomatis, "+
			"jadi panitia memutuskan dan menangani setiap kasus secara manual.")
	}
	if ci.AttemptsActive > 0 {
		msgs = append(msgs, strconv.Itoa(ci.AttemptsActive)+" kode pembayaran yang masih berlaku tidak bisa dibatalkan di Tripay. "+
			"Bila peserta tetap membayar, pembayaran itu otomatis dicatat sebagai pengecualian pengembalian dana.")
	}
	if ci.Attended > 0 {
		msgs = append(msgs, strconv.Itoa(ci.Attended)+" peserta sudah tercatat hadir. Pendaftaran mereka ikut dibatalkan "+
			"dan sertifikat tidak akan terbit, jadi pembatalan perlu konfirmasi tambahan.")
	}
	if ci.Ended {
		msgs = append(msgs, "Jadwal event sudah selesai ("+idfmt.TanggalJam(ci.EndsAt)+"). Bila event tetap terlaksana, "+
			"gunakan Tutup event agar sertifikat terbit untuk peserta yang hadir.")
	}
	return append(msgs, "Alasan pembatalan ditampilkan kepada peserta di halaman event dan email pemberitahuan. "+
		"Pembatalan tidak dapat diurungkan.")
}

// cancelInfo: GET /orgs/{orgID}/events/{eventId}/cancel (isi dialog pembatalan).
func (h *handler) cancelInfo(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	eventID, err := uuid.Parse(chi.URLParam(r, "eventId"))
	if !ok || err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	ci, err := loadCancelInfo(r.Context(), h.d.DB.Pool, orgID, eventID, h.d.Clock.Now())
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "cancel info", err)
		return
	}
	httpx.JSON(w, http.StatusOK, ci)
}
