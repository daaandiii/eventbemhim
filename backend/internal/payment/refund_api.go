package payment

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// Alasan refund (CHECK refunds.reason di 00030). provider_refund hanya ditulis
// mesin status saat Tripay melaporkan REFUND, tidak lewat CreatePendingRefund.
const (
	RefundReasonEventCancelled   = "event_cancelled"
	RefundReasonLatePaymentFull  = "late_payment_full"
	RefundReasonDuplicatePayment = "duplicate_payment"
	RefundReasonManual           = "manual"
	RefundReasonProviderRefund   = "provider_refund"
)

// MaxRefundNoteRunes membatasi catatan alasan refund (refunds.reason_note).
const MaxRefundNoteRunes = 500

// Galat CreatePendingRefund. Pemanggil memetakannya ke Problem HTTP.
var (
	ErrRefundPaymentNotFound = errors.New("payment: pembayaran untuk refund tidak ditemukan")
	ErrRefundNotPaid         = errors.New("payment: refund hanya untuk pembayaran berstatus PAID")
	ErrRefundReason          = errors.New("payment: alasan refund tidak valid")
	ErrRefundNote            = errors.New("payment: catatan refund wajib untuk alasan manual dan maksimal 500 karakter")
)

// PanelActor adalah panitia atau admin yang bertindak lewat panel. Tipe aktor
// "admin" bila admin efektif, selain itu "user" (sama dengan audit paket lain).
func PanelActor(userID string, isAdmin bool) Actor {
	t := "user"
	if isAdmin {
		t = "admin"
	}
	return Actor{Type: t, ID: userID, Source: "panel"}
}

// SystemActor adalah job latar (mis. "event-cancel") yang bertindak tanpa pengguna.
func SystemActor(job string) Actor {
	return Actor{Type: "system", ID: job, Source: "worker:" + job}
}

// CreatePendingRefund mencatat pengecualian refund berstatus pending untuk satu
// payment PAID di dalam tx pemanggil, lalu mengembalikan id refund.
//
//   - Idempoten per payment (refunds.payment_id UNIQUE): bila refund untuk
//     payment ini sudah ada, id lama dikembalikan tanpa audit maupun outbox
//     baru, apa pun alasannya.
//   - Hanya untuk payment PAID; selain itu ErrRefundNotPaid.
//   - reason: event_cancelled | late_payment_full | duplicate_payment | manual.
//     note opsional (maks 500 karakter), wajib untuk manual; disimpan di
//     refunds.reason_note, tidak pernah masuk audit atau outbox.
//   - Urutan kunci baku: registrasi lalu payment dikunci FOR UPDATE di sini.
//     Pemanggil yang perlu mengunci tiket atau event wajib melakukannya SETELAH
//     memanggil fungsi ini (registrations -> payments -> tickets -> events).
//   - Menandai payments.refund_state = pending, menulis audit refund.created,
//     dan mengemisi outbox refund.created {refund_id}.
//
// Fungsi ini tidak mengubah status registrasi atau tiket, dan tidak memeriksa
// org: pemanggil wajib memastikan payment milik org yang sedang diproses.
func CreatePendingRefund(ctx context.Context, tx *db.Tx, paymentID, reason, note string, a Actor) (string, error) {
	switch reason {
	case RefundReasonEventCancelled, RefundReasonLatePaymentFull, RefundReasonDuplicatePayment, RefundReasonManual:
	default:
		return "", ErrRefundReason
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxRefundNoteRunes || (reason == RefundReasonManual && note == "") {
		return "", ErrRefundNote
	}
	if _, err := uuid.Parse(paymentID); err != nil {
		return "", ErrRefundPaymentNotFound
	}
	var regID string
	err := tx.QueryRow(ctx, `SELECT registration_id::text FROM payments WHERE id = $1::uuid`, paymentID).Scan(&regID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrRefundPaymentNotFound
	}
	if err != nil {
		return "", err
	}
	reg, err := lockReg(ctx, tx, regID)
	if err != nil {
		return "", err
	}
	p, err := lockPayment(ctx, tx, paymentID)
	if err != nil {
		return "", err
	}
	var existing string
	err = tx.QueryRow(ctx, `SELECT id::text FROM refunds WHERE payment_id = $1::uuid`, p.ID).Scan(&existing)
	switch {
	case err == nil:
		return existing, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return "", err
	}
	if p.Status != StatusPaid || p.Amount <= 0 {
		return "", ErrRefundNotPaid
	}
	id, _, err := insertPendingRefund(ctx, tx, reg, p, reason, note, a)
	return id, err
}

// insertPendingRefund menulis refund pending (registrasi dan payment sudah
// dikunci pemanggil). created false bila refund untuk payment ini sudah ada:
// id lama dikembalikan tanpa audit maupun outbox.
func insertPendingRefund(ctx context.Context, tx *db.Tx, reg *regRow, p *payRow, reason, note string, a Actor) (string, bool, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO refunds (payment_id, registration_id, event_id, org_id, amount, reason, reason_note)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7)
		ON CONFLICT (payment_id) DO NOTHING RETURNING id::text`,
		p.ID, reg.ID, p.EventID, p.OrgID, p.Amount, reason, nullable(note)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT id::text FROM refunds WHERE payment_id = $1::uuid`, p.ID).Scan(&id)
		return id, false, err
	}
	if err != nil {
		return "", false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE payments SET refund_state = 'pending', updated_at = now() WHERE id = $1::uuid`, p.ID); err != nil {
		return "", false, err
	}
	tx.Audit(a.entry("refund.created", "refund", id, reg, map[string]any{"payment_id": p.ID, "reason": reason, "amount": p.Amount}))
	if err := tx.Emit(outboxRefund(outbox.RefundCreated, id)); err != nil {
		return "", false, err
	}
	return id, true, nil
}

func outboxRefund(typ, refundID string) outbox.Event {
	return outbox.Event{Type: typ, AggregateType: "refund", AggregateID: refundID,
		Payload: map[string]any{"refund_id": refundID}}
}
