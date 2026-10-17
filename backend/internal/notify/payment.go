package notify

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Email pembayaran (BL-75): instruksi bayar saat attempt UNPAID (payment.pending),
// pengingat sebelum kedaluwarsa (job worker -> payment.reminder_due), dan
// pembayaran diterima (payment.received). Semua berbasis state: attempt dibaca
// ulang saat email diproses, sehingga email yang tertunda kuota tidak terkirim
// bila pembayarannya sudah lunas, kedaluwarsa, atau diganti attempt baru.

// Pengaturan email pembayaran.
const (
	// DefaultReminderBefore: pengingat dikirim 30 menit sebelum expires_at.
	DefaultReminderBefore = 30 * time.Minute
	maxReminderBefore     = 3 * time.Hour
	// reminderMinLeft: pengingat tidak dikirim bila sisa waktu tinggal sedikit.
	reminderMinLeft = 5 * time.Minute
	// reminderMinAge: attempt yang baru dibuat tidak langsung diingatkan
	// (instruksi bayar baru saja dikirim).
	reminderMinAge = 10 * time.Minute
	// sendMinLeft: email instruksi/pengingat yang baru diproses saat sisa waktu
	// kurang dari ini dibatalkan (stale), karena peserta tidak sempat membayar.
	sendMinLeft = 2 * time.Minute
	// ReminderInterval adalah jeda job pengingat.
	ReminderInterval = time.Minute
	reminderBatch    = 200
	// ReminderMarker adalah penanda processed_messages pengingat per attempt.
	ReminderMarker = "notify:payment_reminder"
)

// envBool membaca on/off (true/false, 1/0, ya/tidak); nilai tidak dikenal memakai def.
func envBool(get platform.Getenv, key string, def bool, log *slog.Logger) bool {
	switch strings.ToLower(strings.TrimSpace(get(key))) {
	case "":
		return def
	case "on", "true", "1", "ya", "yes":
		return true
	case "off", "false", "0", "tidak", "no":
		return false
	}
	if log != nil {
		log.Warn("nilai env tidak dikenal; memakai bawaan", slog.String("env", key), slog.Bool("bawaan", def))
	}
	return def
}

// PaymentPendingFromEnv membaca MAIL_PAYMENT_PENDING (bawaan on).
func PaymentPendingFromEnv(get platform.Getenv, log *slog.Logger) bool {
	return envBool(get, "MAIL_PAYMENT_PENDING", true, log)
}

// ReminderBeforeFromEnv membaca MAIL_PAYMENT_REMINDER_MINUTES (bawaan 30, 0 =
// pengingat mati, maksimal 180). Nilai tidak valid memakai bawaan.
func ReminderBeforeFromEnv(get platform.Getenv, log *slog.Logger) time.Duration {
	v := strings.TrimSpace(get("MAIL_PAYMENT_REMINDER_MINUTES"))
	if v == "" {
		return DefaultReminderBefore
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || time.Duration(n)*time.Minute > maxReminderBefore {
		if log != nil {
			log.Warn("MAIL_PAYMENT_REMINDER_MINUTES tidak valid; memakai bawaan 30")
		}
		return DefaultReminderBefore
	}
	return time.Duration(n) * time.Minute
}

// methodLabels: nama kanal Tripay dan pembayaran manual untuk peserta.
var methodLabels = map[string]string{
	"QRIS": "QRIS", "QRISC": "QRIS", "QRIS2": "QRIS", "QRIS_SHOPEEPAY": "QRIS (ShopeePay)",
	"BRIVA": "BRI Virtual Account", "BNIVA": "BNI Virtual Account", "BCAVA": "BCA Virtual Account",
	"MANDIRIVA": "Mandiri Virtual Account", "PERMATAVA": "Permata Virtual Account", "CIMBVA": "CIMB Niaga Virtual Account",
	"BSIVA": "BSI Virtual Account", "MUAMALATVA": "Muamalat Virtual Account", "OCBCVA": "OCBC NISP Virtual Account",
	"DANAMONVA": "Danamon Virtual Account", "OTHERBANKVA": "Virtual Account bank lain",
	"ALFAMART": "Alfamart", "ALFAMIDI": "Alfamidi", "INDOMARET": "Indomaret",
	"OVO": "OVO", "DANA": "DANA", "SHOPEEPAY": "ShopeePay",
	// Pembayaran manual dicatat panitia (payment.MethodManualCash/MethodManualTransfer, Paket B).
	"MANUAL_CASH": "Tunai (dicatat panitia)", "MANUAL_TRANSFER": "Transfer (dicatat panitia)",
}

// MethodLabel mengembalikan nama metode bayar (kode kanal bila tidak dikenal).
func MethodLabel(code string) string {
	if l, ok := methodLabels[strings.ToUpper(strings.TrimSpace(code))]; ok {
		return l
	}
	return code
}

// paymentRow adalah satu attempt pembayaran beserta pendaftaran dan peserta.
type paymentRow struct {
	ID, RegID, Status, RegStatus, Method, Provider, MerchantRef string
	EventID, Title, OrgName, Email, Name                        string
	PayCode, QRString, CheckoutURL                              *string
	Amount                                                      int64
	FeeCustomer, TotalAmount                                    *int64
	ExpiresAt, PaidAt                                           *time.Time
	Superseded, Erased, Simulated, ConfirmedThis                bool
}

// Total adalah nominal yang dibayar peserta (harga + biaya pelanggan).
func (p *paymentRow) Total() int64 {
	if p.TotalAmount != nil && *p.TotalAmount > 0 {
		return *p.TotalAmount
	}
	t := p.Amount
	if p.FeeCustomer != nil {
		t += *p.FeeCustomer
	}
	return t
}

// awaiting: attempt masih menunggu dibayar dan sisa waktunya minimal minLeft.
func (p *paymentRow) awaiting(now time.Time, minLeft time.Duration) bool {
	return !p.Erased && strings.EqualFold(p.Status, "UNPAID") && !p.Superseded && p.RegStatus == "pending_payment" &&
		p.ExpiresAt != nil && p.ExpiresAt.Sub(now) >= minLeft
}

func (s *Service) loadPayment(ctx context.Context, id uuid.UUID) (*paymentRow, error) {
	p := &paymentRow{}
	err := s.Pool.QueryRow(ctx, `SELECT p.id::text, p.registration_id::text, upper(p.status), r.status, p.method, p.provider,
			p.merchant_ref, p.event_id::text, e.title, o.name, u.email::text, u.full_name,
			p.pay_code, p.qr_string, p.checkout_url, p.amount, p.fee_customer, p.total_amount, p.expires_at, p.paid_at,
			(p.superseded_at IS NOT NULL), (u.erased_at IS NOT NULL), p.simulated,
			(r.confirmed_payment_id IS NOT DISTINCT FROM p.id)
		FROM payments p JOIN registrations r ON r.id = p.registration_id JOIN users u ON u.id = r.user_id
		JOIN events e ON e.id = p.event_id JOIN organizations o ON o.id = e.org_id
		WHERE p.id = $1::uuid`, id.String()).Scan(&p.ID, &p.RegID, &p.Status, &p.RegStatus, &p.Method, &p.Provider,
		&p.MerchantRef, &p.EventID, &p.Title, &p.OrgName, &p.Email, &p.Name,
		&p.PayCode, &p.QRString, &p.CheckoutURL, &p.Amount, &p.FeeCustomer, &p.TotalAmount, &p.ExpiresAt, &p.PaidAt,
		&p.Superseded, &p.Erased, &p.Simulated, &p.ConfirmedThis)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

// httpsURL mengembalikan URL bila berskema http/https (tautan checkout Tripay), selain itu "".
func httpsURL(raw *string) string {
	if raw == nil {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(*raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return u.String()
}

// payData mengisi field templat instruksi bayar dan pengingat (kode bayar/QRIS).
func (s *Service) payData(p *paymentRow) (map[string]any, []mailer.Inline) {
	exp := *p.ExpiresAt
	code := ""
	if p.PayCode != nil {
		code = strings.TrimSpace(*p.PayCode)
	}
	data := map[string]any{"Name": p.Name, "Event": p.Title, "Total": idfmt.Rupiah(p.Total()), "Metode": MethodLabel(p.Method),
		"KodeBayar": code, "URLBayar": httpsURL(p.CheckoutURL), "URLStatus": s.Cfg.Abs("/app/pendaftaran/" + p.RegID),
		"Batas": tanggalJam(exp), "JamBatas": jam(exp), "HasQR": false, "QRBayar": true}
	var inline []mailer.Inline
	if p.QRString != nil && strings.TrimSpace(*p.QRString) != "" {
		if png, err := mailer.QRPNG(strings.TrimSpace(*p.QRString), 240); err == nil {
			inline = append(inline, mailer.Inline{Name: mailer.QRPaymentContentID, ContentType: "image/png", Data: png})
			data["HasQR"] = true
		}
	}
	return data, inline
}

// paymentPending: instruksi bayar saat attempt berpindah ke UNPAID.
func (s *Service) paymentPending(ctx context.Context, id uuid.UUID) error {
	if s.NoPaymentPending {
		s.Log.Debug("instruksi bayar tidak dikirim (MAIL_PAYMENT_PENDING=off)")
		return nil
	}
	key := id.String() + ":payment_pending"
	p, err := s.loadPayment(ctx, id)
	if err != nil {
		return err
	}
	if p == nil || !p.awaiting(s.now(), sendMinLeft) {
		s.dropStale(ctx, key)
		return nil
	}
	data, inline := s.payData(p)
	snd := s.eventFooter(ctx, data, p.EventID, p.OrgName)
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplPaymentPending, To: p.Email, DedupeKey: key, Data: data,
		Inline: inline, RegistrationID: p.RegID}))
	return err
}

// paymentReminder: pengingat sebelum kedaluwarsa (dipicu job RunPaymentReminders).
func (s *Service) paymentReminder(ctx context.Context, id uuid.UUID) error {
	key := id.String() + ":payment_reminder"
	p, err := s.loadPayment(ctx, id)
	if err != nil {
		return err
	}
	now := s.now()
	if p == nil || !p.awaiting(now, sendMinLeft) {
		s.dropStale(ctx, key)
		return nil
	}
	data, inline := s.payData(p)
	data["SisaMenit"] = int(math.Ceil(p.ExpiresAt.Sub(now).Minutes()))
	snd := s.eventFooter(ctx, data, p.EventID, p.OrgName)
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplPaymentReminder, To: p.Email, DedupeKey: key, Data: data,
		Inline: inline, RegistrationID: p.RegID}))
	return err
}

// paymentReceived: konfirmasi pembayaran diterima (terpisah dari email tiket).
// Hanya untuk attempt PAID yang benar-benar mengonfirmasi pendaftaran.
func (s *Service) paymentReceived(ctx context.Context, id uuid.UUID) error {
	key := id.String() + ":payment_received"
	p, err := s.loadPayment(ctx, id)
	if err != nil {
		return err
	}
	if p == nil || p.Erased || p.Status != "PAID" || p.RegStatus != "confirmed" || !p.ConfirmedThis {
		s.dropStale(ctx, key)
		return nil
	}
	paid := s.now()
	if p.PaidAt != nil {
		paid = *p.PaidAt
	}
	uji := p.Simulated || (p.Provider == "tripay" && s.Cfg.PaymentMode != platform.PaymentModeProduction)
	data := map[string]any{"Name": p.Name, "Event": p.Title, "Total": idfmt.Rupiah(p.Total()), "Metode": MethodLabel(p.Method),
		"Referensi": p.MerchantRef, "WaktuBayar": tanggalJam(paid), "Uji": uji, "URLStatus": s.Cfg.Abs("/app/pendaftaran/" + p.RegID)}
	snd := s.eventFooter(ctx, data, p.EventID, p.OrgName)
	_, err = s.send(ctx, snd.apply(mailer.Email{Template: mailer.TplPaymentReceived, To: p.Email, DedupeKey: key, Data: data,
		RegistrationID: p.RegID}))
	return err
}

// EmitDueReminders menulis outbox payment.reminder_due untuk attempt UNPAID yang
// kedaluwarsa dalam `before` (sisa minimal 5 menit, dibuat minimal 10 menit lalu,
// bukan simulasi demo). Penanda processed_messages (ReminderMarker) di tx yang
// sama menjamin setiap attempt diingatkan paling banyak sekali, juga bila ada
// lebih dari satu worker.
func EmitDueReminders(ctx context.Context, d *db.DB, before time.Duration, limit int) (int, error) {
	if before <= 0 {
		return 0, nil
	}
	n := 0
	err := d.InTx(ctx, func(tx *db.Tx) error {
		n = 0
		rows, err := tx.Query(ctx, `SELECT p.id::text FROM payments p JOIN registrations r ON r.id = p.registration_id
			WHERE p.status = 'UNPAID' AND p.superseded_at IS NULL AND NOT p.simulated AND r.status = 'pending_payment'
			AND p.expires_at > now() + make_interval(secs => $1) AND p.expires_at <= now() + make_interval(secs => $2)
			AND p.created_at <= now() - make_interval(secs => $3)
			AND NOT EXISTS (SELECT 1 FROM processed_messages m WHERE m.consumer = $4 AND m.message_id = p.id::text)
			ORDER BY p.expires_at LIMIT $5`,
			reminderMinLeft.Seconds(), before.Seconds(), reminderMinAge.Seconds(), ReminderMarker, limit)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, id := range ids {
			first, err := tx.MarkProcessed(ReminderMarker, id)
			if err != nil {
				return err
			}
			if !first {
				continue
			}
			if err := tx.Emit(outbox.Event{Type: outbox.PaymentReminderDue, AggregateType: "payment", AggregateID: id,
				Payload: map[string]any{"payment_id": id}}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// RunPaymentReminders menjalankan EmitDueReminders tiap ReminderInterval sampai
// ctx selesai. MAIL_PAYMENT_REMINDER_MINUTES=0 mematikan pengingat. Galat satu
// putaran hanya dicatat (dicoba lagi putaran berikutnya).
func RunPaymentReminders(ctx context.Context, d deps.Deps) error {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	before := ReminderBeforeFromEnv(os.Getenv, log)
	if before <= 0 || d.DB == nil {
		log.Info("pengingat pembayaran nonaktif")
		<-ctx.Done()
		return nil
	}
	t := time.NewTicker(ReminderInterval)
	defer t.Stop()
	for {
		n, err := EmitDueReminders(ctx, d.DB, before, reminderBatch)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Warn("pengingat pembayaran gagal", slog.String("error", err.Error()))
		case n > 0:
			log.Info("pengingat pembayaran dijadwalkan", slog.Int("jumlah", n))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}
