package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/events/contact"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
)

// Email refund (BL-34, kebijakan refund 17-10). Tiket tidak dapat di-refund atas
// permintaan peserta; sistem hanya mencatat pengecualian untuk diputuskan panitia
// secara manual (Tripay tidak punya API refund): pembayaran ganda, pembayaran
// terlambat saat kuota penuh, dan event dibatalkan penyelenggara. refund_pending
// memberi tahu bahwa pengecualian dicatat (tanpa meminta data rekening lewat
// aplikasi); refund_completed memberi tahu keputusan panitia.

// Status refund yang dibaca consumer (refunds.status, migrasi 00030/00091).
const (
	refundPending   = "pending"
	refundCompleted = "completed"
)

// exceptionLabels: alasan refund yang termasuk pengecualian peserta dan frasa
// "karena ..." di email. manual (keputusan panitia) dan provider_refund (Tripay)
// tidak mendapat email refund_pending.
var exceptionLabels = map[string]string{
	"duplicate_payment": "pendaftaran yang sama sudah lunas lewat pembayaran lain (pembayaran ganda)",
	"late_payment_full": "pembayaran masuk setelah batas waktu saat kuota event sudah penuh",
	"event_cancelled":   "event dibatalkan oleh penyelenggara",
}

// ExceptionLabel mengembalikan frasa pengecualian refund; false bila alasan
// bukan pengecualian peserta.
func ExceptionLabel(reason string) (string, bool) {
	l, ok := exceptionLabels[reason]
	return l, ok
}

// refundMethodLabels: metode pengembalian yang dicatat panitia atau mesin status.
var refundMethodLabels = map[string]string{
	"manual_transfer": "transfer manual oleh panitia",
	"transfer":        "transfer bank",
	"cash":            "tunai",
	"tripay":          "pengembalian lewat Tripay",
}

// RefundMethodLabel mengembalikan nama metode pengembalian (teks panitia apa adanya bila tidak dikenal).
func RefundMethodLabel(m string) string {
	m = strings.TrimSpace(m)
	if l, ok := refundMethodLabels[strings.ToLower(m)]; ok {
		return l
	}
	if m == "" {
		return "dicatat panitia"
	}
	return m
}

// refundRow adalah satu refund beserta pembayaran, pendaftaran, dan peserta.
type refundRow struct {
	ID, Reason, Status, RegID, EventID, Title, OrgName, Email, Name, MerchantRef string
	Amount                                                                       int64
	Method, Note                                                                 *string
	DecidedAt                                                                    time.Time
	Erased                                                                       bool
}

func (s *Service) loadRefund(ctx context.Context, id uuid.UUID) (*refundRow, error) {
	f := &refundRow{}
	err := s.Pool.QueryRow(ctx, `SELECT f.id::text, f.reason, f.status, f.registration_id::text, f.event_id::text, e.title, o.name,
			u.email::text, u.full_name, p.merchant_ref, f.amount, f.method, f.note, coalesce(f.completed_at, f.updated_at),
			(u.erased_at IS NOT NULL)
		FROM refunds f JOIN payments p ON p.id = f.payment_id JOIN registrations r ON r.id = f.registration_id
		JOIN users u ON u.id = r.user_id JOIN events e ON e.id = f.event_id JOIN organizations o ON o.id = e.org_id
		WHERE f.id = $1::uuid`, id.String()).Scan(&f.ID, &f.Reason, &f.Status, &f.RegID, &f.EventID, &f.Title, &f.OrgName,
		&f.Email, &f.Name, &f.MerchantRef, &f.Amount, &f.Method, &f.Note, &f.DecidedAt, &f.Erased)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return f, err
}

// contactLine merangkum kontak panitia event (cadangan org, BL-29) untuk badan
// email: "Rina (WhatsApp +62..., atau panitia@bem.ac.id)". "" bila tidak ada
// atau gagal dibaca (email tetap dikirim tanpa baris kontak).
func (s *Service) contactLine(ctx context.Context, eventID string) string {
	c, err := contact.Load(ctx, s.Pool, eventID)
	if err != nil {
		s.Log.Debug("kontak panitia tidak terbaca", slog.String("error", err.Error()))
		return ""
	}
	return ContactText(c)
}

// ContactText memformat kontak terselesaikan; "" bila tidak ada narahubung.
func ContactText(c *contact.Contact) string {
	if c == nil {
		return ""
	}
	var ways []string
	if c.WhatsApp != nil && *c.WhatsApp != "" {
		ways = append(ways, "WhatsApp "+*c.WhatsApp)
	}
	if c.Email != nil && *c.Email != "" {
		ways = append(ways, *c.Email)
	}
	text := strings.Join(ways, " atau ")
	if c.Name != nil && *c.Name != "" {
		if text == "" {
			return *c.Name
		}
		return *c.Name + " (" + text + ")"
	}
	return text
}

// refundCreated: email refund_pending untuk pengecualian yang baru dicatat.
func (s *Service) refundCreated(ctx context.Context, id uuid.UUID) error {
	key := id.String() + ":refund_pending"
	f, err := s.loadRefund(ctx, id)
	if err != nil {
		return err
	}
	if f == nil || f.Erased || f.Status != refundPending {
		// Sudah diputuskan sebelum email ini diproses: email keputusan yang dikirim.
		s.dropStale(ctx, key)
		return nil
	}
	label, ok := ExceptionLabel(f.Reason)
	if !ok {
		s.Log.Debug("refund bukan pengecualian peserta: email refund_pending dilewati", slog.String("reason", f.Reason))
		s.dropStale(ctx, key)
		return nil
	}
	data := map[string]any{"Name": f.Name, "Event": f.Title, "Nominal": idfmt.Rupiah(f.Amount), "Referensi": f.MerchantRef,
		"Pengecualian": label, "Kontak": s.contactLine(ctx, f.EventID), "URLStatus": s.Cfg.Abs("/app/pendaftaran/" + f.RegID)}
	snd := s.eventFooter(ctx, data, f.EventID, f.OrgName)
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplRefundPending, To: f.Email, DedupeKey: key, Data: data,
		RegistrationID: f.RegID}))
	return err
}

// refundDecided: email refund_completed berisi keputusan panitia. completed =
// dikembalikan (metode, tanggal, catatan); status akhir lain (declined) = tidak
// dikembalikan (alasan di note). Dedupe per refund per status keputusan.
func (s *Service) refundDecided(ctx context.Context, id uuid.UUID) error {
	f, err := s.loadRefund(ctx, id)
	if err != nil {
		return err
	}
	if f == nil || f.Status == refundPending {
		return nil // belum ada keputusan
	}
	key := fmt.Sprintf("%s:refund_decision:%s", f.ID, f.Status)
	if f.Erased {
		s.dropStale(ctx, key)
		return nil
	}
	note := ""
	if f.Note != nil {
		note = strings.TrimSpace(*f.Note)
	}
	returned := f.Status == refundCompleted
	data := map[string]any{"Name": f.Name, "Event": f.Title, "Nominal": idfmt.Rupiah(f.Amount), "Referensi": f.MerchantRef,
		"Dikembalikan": returned, "TanggalKeputusan": tanggalJam(f.DecidedAt), "Metode": "", "CatatanPanitia": "", "Alasan": "",
		"Kontak": s.contactLine(ctx, f.EventID), "URLStatus": s.Cfg.Abs("/app/pendaftaran/" + f.RegID)}
	if returned {
		method := ""
		if f.Method != nil {
			method = *f.Method
		}
		data["Metode"], data["CatatanPanitia"] = RefundMethodLabel(method), note
	} else {
		data["Alasan"] = note
	}
	snd := s.eventFooter(ctx, data, f.EventID, f.OrgName)
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplRefundCompleted, To: f.Email, DedupeKey: key, Data: data,
		RegistrationID: f.RegID}))
	return err
}
