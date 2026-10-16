package ops

import (
	"context"
	"net/http"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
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
}

// Flows menghitung semua invarian; galat per query menghasilkan -1.
func (s *Service) Flows(ctx context.Context) []FlowCheck {
	out := make([]FlowCheck, 0, len(flowQueries)+2)
	for _, q := range flowQueries {
		fc := FlowCheck{Key: q.key, Label: q.label, Count: -1}
		if s.DB != nil {
			_ = s.DB.Pool.QueryRow(ctx, q.sql).Scan(&fc.Count)
		}
		out = append(out, fc)
	}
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

func (s *Service) handleFlows(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	emails := map[string]int64{}
	if s.DB != nil {
		if rows, err := s.DB.Pool.Query(ctx, `SELECT status, count(*) FROM email_log
			WHERE created_at > now() - interval '24 hours' GROUP BY status`); err == nil {
			for rows.Next() {
				var st string
				var n int64
				if rows.Scan(&st, &n) == nil {
					emails[st] = n
				}
			}
			rows.Close()
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"checked_at": time.Now().UTC(),
		"flows":      s.Flows(ctx),
		"emails_24h": emails,
		"config": map[string]string{
			"mail_delivery":          s.env("MAIL_DELIVERY", "log"),
			"tripay_callback_verify": s.env("TRIPAY_CALLBACK_VERIFY", "off"),
		},
	})
}
