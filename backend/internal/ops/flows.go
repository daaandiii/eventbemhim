package ops

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// FlowCheck adalah satu invarian alur (plan §4h monitor invarian).
type FlowCheck struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int64  `json:"count"` // -1 bila tidak bisa dihitung
}

// flowQueries: kunci, label Indonesia, SQL hitung.
var flowQueries = []struct{ key, label, sql string }{
	{"confirmed_without_ticket", "Pendaftaran terkonfirmasi tanpa tiket lebih dari 2 menit",
		`SELECT count(*) FROM registrations r WHERE r.status = 'confirmed' AND r.confirmed_at < now() - interval '2 minutes'
		 AND NOT EXISTS (SELECT 1 FROM tickets t WHERE t.registration_id = r.id)`},
	{"ticket_unsynced", "Tiket belum tersinkron ke gerbang lebih dari 5 menit",
		`SELECT count(*) FROM tickets WHERE absensi_synced_version < version AND updated_at < now() - interval '5 minutes'`},
	{"payment_creating", "Pembayaran tertahan di CREATING lebih dari 5 menit",
		`SELECT count(*) FROM payments WHERE status = 'CREATING' AND created_at < now() - interval '5 minutes'`},
	{"payment_unpaid_overdue", "Pembayaran UNPAID melewati batas waktu",
		`SELECT count(*) FROM payments WHERE status = 'UNPAID' AND expires_at < now() - interval '10 minutes'`},
	{"certificate_missing", "Peserta hadir tanpa sertifikat lebih dari 10 menit setelah event ditutup",
		`SELECT count(*) FROM attendances a JOIN events e ON e.id = a.event_id
		 WHERE e.status = 'closed' AND e.closed_at < now() - interval '10 minutes'
		 AND NOT EXISTS (SELECT 1 FROM certificates c WHERE c.registration_id = a.registration_id)`},
	{"outbox_pending", "Event outbox belum terkirim lebih dari 1 menit",
		`SELECT count(*) FROM outbox WHERE published_at IS NULL AND created_at < now() - interval '1 minute'`},
	{"email_failed_24h", "Email gagal dikirim dalam 24 jam terakhir",
		`SELECT count(*) FROM email_log WHERE status = 'failed' AND created_at > now() - interval '24 hours'`},
	// Email yang terkena kuota ditunda lalu dicoba lagi; tertunda lebih dari sejam
	// berarti kuota terlalu kecil atau MAIL_SMTP_MAX_SENDS sudah tercapai (BL-16).
	// Sengaja tanpa batas atas: job pemulihan email menutup baris deferred setelah
	// notify.DeferredExpireAfter, jadi baris yang lebih tua berarti job itu gagal.
	{"email_deferred_1h", "Email tertunda karena kuota lebih dari 1 jam",
		`SELECT count(*) FROM email_log WHERE status = 'deferred' AND created_at < now() - interval '1 hour'`},
	// Status sending lebih dari 15 menit: worker berhenti di tengah kirim dan job
	// pemulihan belum menutupnya (BL-74); seharusnya selalu 0.
	{"email_sending_stuck", "Email tertahan di status sedang dikirim lebih dari 15 menit",
		`SELECT count(*) FROM email_log WHERE status = 'sending' AND sent_at < now() - interval '15 minutes'`},
}

// blockedReasons: alasan email peserta tidak sampai karena konfigurasi (BL-41).
// Mode log hanya dihitung bila pembayaran sudah mode produksi.
func blockedReasons(production bool) []string {
	out := []string{mailer.ReasonNotAllowlisted, mailer.ReasonNotConfigured, mailer.ReasonMaxSends}
	if production {
		out = append(out, mailer.ReasonDeliveryLog)
	}
	return out
}

// emailBlockedSQL: email 24 jam terakhir yang tertahan konfigurasi, termasuk yang
// masih menunggu MAIL_SMTP_MAX_SENDS dibuka ($1 = blockedReasons).
const emailBlockedSQL = `SELECT count(*) FROM email_log WHERE created_at > now() - interval '24 hours'
	AND status IN ('suppressed', 'deferred') AND suppress_reason = ANY($1)`

func (s *Service) production() bool {
	return platform.PaymentMode(s.env("TRIPAY_BASE_URL", "")) == platform.PaymentModeProduction
}

// Flows menghitung semua invarian; galat per query menghasilkan -1.
func (s *Service) Flows(ctx context.Context) []FlowCheck {
	out := make([]FlowCheck, 0, len(flowQueries)+3)
	for _, q := range flowQueries {
		fc := FlowCheck{Key: q.key, Label: q.label, Count: -1}
		if s.DB != nil {
			_ = s.DB.Pool.QueryRow(ctx, q.sql).Scan(&fc.Count)
		}
		out = append(out, fc)
	}
	blocked := FlowCheck{Key: "email_blocked_24h", Label: "Email tertahan konfigurasi (allowlist, SMTP, batas kiriman) dalam 24 jam terakhir", Count: -1}
	if s.DB != nil {
		_ = s.DB.Pool.QueryRow(ctx, emailBlockedSQL, blockedReasons(s.production())).Scan(&blocked.Count)
	}
	out = append(out, blocked)
	dlq := FlowCheck{Key: "dlq_messages", Label: "Pesan di DLQ", Count: -1}
	if s.Mgmt != nil {
		if qs, err := s.Mgmt.Queues(ctx); err == nil {
			dlq.Count = 0
			for _, q := range qs {
				if q.IsDLQ {
					dlq.Count += q.Messages
				}
			}
		}
	}
	out = append(out, dlq)
	wh := FlowCheck{Key: "partner_webhook_failed", Label: "Webhook mitra absensi yang gagal", Count: -1}
	if s.Absensi != nil {
		if st, err := s.Absensi.Status(ctx); err == nil {
			wh.Count = int64(st.Webhook.Failed)
		}
	}
	out = append(out, wh)
	return out
}

// EmailReason adalah rincian email 24 jam terakhir per status dan alasan (BL-41).
type EmailReason struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"` // suppress_reason
	Label  string `json:"label"`
	Hint   string `json:"hint,omitempty"`
	Level  string `json:"level"` // info | warning
	Count  int64  `json:"count"`
}

// EmailWarning adalah kartu peringatan email di panel Integrasi.
type EmailWarning struct {
	Key    string `json:"key"` // <status> atau <status>:<reason>
	Level  string `json:"level"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Count  int64  `json:"count"`
}

// EmailBreakdown mengelompokkan email_log 24 jam terakhir per status dan alasan.
func (s *Service) EmailBreakdown(ctx context.Context) ([]EmailReason, error) {
	out := []EmailReason{}
	if s.DB == nil {
		return out, nil
	}
	rows, err := s.DB.Pool.Query(ctx, `SELECT status, coalesce(suppress_reason, ''), count(*) FROM email_log
		WHERE created_at > now() - interval '24 hours' GROUP BY 1, 2 ORDER BY 3 DESC, 1, 2`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	prod := s.production()
	for rows.Next() {
		var e EmailReason
		if err := rows.Scan(&e.Status, &e.Reason, &e.Count); err != nil {
			return out, err
		}
		info := mailer.DescribeStatus(e.Status, e.Reason, prod)
		e.Label, e.Hint, e.Level = info.Label, info.Hint, info.Level
		out = append(out, e)
	}
	return out, rows.Err()
}

// EmailWarnings: kartu untuk email gagal, tertunda (kuota atau batas total), dan
// tertahan konfigurasi (allowlist, SMTP, mode log di produksi). Domain uji,
// throttle, dan email basi bukan masalah sistem sehingga tidak dijadikan kartu.
func EmailWarnings(breakdown []EmailReason) []EmailWarning {
	out := []EmailWarning{}
	for _, e := range breakdown {
		if e.Count <= 0 || e.Status == mailer.StatusSent || e.Status == mailer.StatusQueued || e.Status == mailer.StatusSending {
			continue
		}
		if e.Status == mailer.StatusSuppressed && e.Level != mailer.LevelWarning {
			continue
		}
		key := e.Status
		if e.Reason != "" {
			key += ":" + e.Reason
		}
		detail := fmt.Sprintf("%d email dalam 24 jam terakhir.", e.Count)
		if e.Hint != "" {
			detail += " " + e.Hint
		}
		out = append(out, EmailWarning{Key: key, Level: e.Level, Title: e.Label, Detail: detail, Count: e.Count})
	}
	return out
}

func (s *Service) handleFlows(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	emails := map[string]int64{}
	breakdown, err := s.EmailBreakdown(ctx)
	if err != nil {
		s.Log.Warn("ops: rincian email gagal dibaca", slog.String("error", err.Error()))
	}
	for _, e := range breakdown {
		emails[e.Status] += e.Count
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"checked_at":          time.Now().UTC(),
		"flows":               s.Flows(ctx),
		"emails_24h":          emails,
		"email_breakdown_24h": breakdown,
		"email_warnings":      EmailWarnings(breakdown),
		"config": map[string]string{
			"mail_delivery":          s.env("MAIL_DELIVERY", "log"),
			"tripay_callback_verify": s.env("TRIPAY_CALLBACK_VERIFY", "off"),
		},
	})
}
