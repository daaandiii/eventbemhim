package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Status pengiriman webhook di API. "retrying" diturunkan dari pending dengan
// attempts > 0 (DB hanya menyimpan pending|delivered|failed).
const (
	DeliveryPending   = "pending"
	DeliveryRetrying  = "retrying"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// Delivery adalah skema WebhookDelivery di kontrak.
type Delivery struct {
	ID             string     `json:"id"`
	WebhookID      string     `json:"webhook_id"`
	EventType      string     `json:"event_type"`
	ScanID         string     `json:"scan_id"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	NextAttemptAt  *time.Time `json:"next_attempt_at"`
	LastStatusCode *int       `json:"last_status_code"`
	LastError      *string    `json:"last_error"`
	CreatedAt      time.Time  `json:"created_at"`
	DeliveredAt    *time.Time `json:"delivered_at"`
}

// DeliveryList adalah balasan GET /webhook-deliveries.
type DeliveryList struct {
	Items      []Delivery `json:"items"`
	Pagination Pagination `json:"pagination"`
}

const deliveryColumns = `id::text, webhook_id, event_type, scan_id::text, status, attempts, next_attempt_at, last_status_code, last_error, created_at, delivered_at`

func scanDelivery(row pgx.Row) (Delivery, error) {
	var d Delivery
	var next time.Time
	err := row.Scan(&d.ID, &d.WebhookID, &d.EventType, &d.ScanID, &d.Status, &d.Attempts, &next, &d.LastStatusCode, &d.LastError, &d.CreatedAt, &d.DeliveredAt)
	if err != nil {
		return d, err
	}
	d.CreatedAt = d.CreatedAt.UTC()
	d.DeliveredAt = utcPtr(d.DeliveredAt)
	if d.Status == DeliveryPending {
		n := next.UTC()
		d.NextAttemptAt = &n
		if d.Attempts > 0 {
			d.Status = DeliveryRetrying
		}
	}
	return d, nil
}

// ListDeliveries mengembalikan pengiriman webhook terbaru dulu.
func (s *Service) ListDeliveries(ctx context.Context, status, cursor string, limit int) (DeliveryList, error) {
	limit = clampLimit(limit, 50, 200)
	var args []any
	where := []string{"TRUE"}
	switch status {
	case "":
	case DeliveryPending:
		where = append(where, "status = 'pending' AND attempts = 0")
	case DeliveryRetrying:
		where = append(where, "status = 'pending' AND attempts > 0")
	case DeliveryDelivered, DeliveryFailed:
		args = append(args, status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	default:
		return DeliveryList{}, badRequest(FieldError{"status", "Harus pending, retrying, delivered, atau failed."})
	}
	cur, ok := decodeCursor(cursor)
	if !ok {
		return DeliveryList{}, badRequest(FieldError{"cursor", "Cursor tidak valid."})
	}
	if cur != nil {
		args = append(args, cur.At, cur.ID)
		where = append(where, fmt.Sprintf("(created_at, id) < ($%d, $%d::uuid)", len(args)-1, len(args)))
	}
	args = append(args, limit+1)
	q := `SELECT ` + deliveryColumns + ` FROM webhook_deliveries WHERE ` + strings.Join(where, " AND ") +
		fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return DeliveryList{}, fmt.Errorf("daftar webhook: %w", err)
	}
	defer rows.Close()
	out := DeliveryList{Items: []Delivery{}, Pagination: Pagination{Limit: limit}}
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return DeliveryList{}, fmt.Errorf("baca webhook: %w", err)
		}
		out.Items = append(out.Items, d)
	}
	if err := rows.Err(); err != nil {
		return DeliveryList{}, fmt.Errorf("daftar webhook: %w", err)
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[limit-1]
		next := encodeCursor(last.CreatedAt, last.ID)
		out.Pagination.NextCursor = &next
	}
	return out, nil
}

// RetryDelivery menjadwalkan pengiriman ulang sekarang. webhook-id tetap;
// webhook-timestamp dan tanda tangan dihitung ulang saat dikirim.
func (s *Service) RetryDelivery(ctx context.Context, id string) (Delivery, error) {
	did, ok := NormalizeUUID(id)
	if !ok {
		return Delivery{}, notFound("Pengiriman webhook tidak ditemukan.")
	}
	now := s.now()
	var out Delivery
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM webhook_deliveries WHERE id = $1 FOR UPDATE`, did).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("Pengiriman webhook tidak ditemukan.")
		}
		if err != nil {
			return fmt.Errorf("baca webhook: %w", err)
		}
		if status == DeliveryDelivered {
			return newErr(http.StatusConflict, "ALREADY_DELIVERED", "Webhook ini sudah terkirim ke core.")
		}
		d, err := scanDelivery(tx.QueryRow(ctx, `
			UPDATE webhook_deliveries SET status = 'pending', next_attempt_at = $2, updated_at = $2
			WHERE id = $1 RETURNING `+deliveryColumns, did, now))
		if err != nil {
			return fmt.Errorf("jadwalkan ulang webhook: %w", err)
		}
		out = d
		return nil
	})
	if err != nil {
		return Delivery{}, err
	}
	if s.OnScan != nil {
		s.OnScan()
	}
	return out, nil
}

// PartnerStatus adalah skema PartnerStatus di kontrak.
type PartnerStatus struct {
	Status        string        `json:"status"`
	Version       string        `json:"version"`
	DB            string        `json:"db"`
	PassesTotal   int           `json:"passes_total"`
	PassesActive  int           `json:"passes_active"`
	DevicesActive int           `json:"devices_active"`
	ScansLastHour int           `json:"scans_last_hour"`
	Webhook       WebhookStatus `json:"webhook"`
	CheckedAt     time.Time     `json:"checked_at"`
}

// WebhookStatus adalah ringkasan antrean webhook.
type WebhookStatus struct {
	Pending       int        `json:"pending"`
	Failed        int        `json:"failed"`
	LastSuccessAt *time.Time `json:"last_success_at"`
	LastFailureAt *time.Time `json:"last_failure_at"`
}

// Version dilaporkan oleh GET /status.
const Version = "0.1.0"

// Status meringkas kesehatan sistem absensi untuk panel Integrasi. Galat DB
// tidak dikembalikan sebagai galat, melainkan status degraded dengan db=down.
func (s *Service) Status(ctx context.Context) PartnerStatus {
	now := s.now()
	st := PartnerStatus{Status: "ok", Version: Version, DB: "ok", CheckedAt: now}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var retrying int
	err := s.Pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM passes),
			(SELECT count(*) FROM passes WHERE status = 'active'),
			(SELECT count(*) FROM devices WHERE revoked_at IS NULL AND key_hash IS NOT NULL AND valid_until > $1),
			(SELECT count(*) FROM scans WHERE received_at > $1 - interval '1 hour'),
			(SELECT count(*) FROM webhook_deliveries WHERE status = 'pending'),
			(SELECT count(*) FROM webhook_deliveries WHERE status = 'pending' AND attempts > 0),
			(SELECT count(*) FROM webhook_deliveries WHERE status = 'failed'),
			(SELECT max(delivered_at) FROM webhook_deliveries),
			(SELECT max(last_attempt_at) FROM webhook_deliveries WHERE last_error IS NOT NULL)`, now).Scan(
		&st.PassesTotal, &st.PassesActive, &st.DevicesActive, &st.ScansLastHour,
		&st.Webhook.Pending, &retrying, &st.Webhook.Failed, &st.Webhook.LastSuccessAt, &st.Webhook.LastFailureAt)
	if err != nil {
		s.Logger.Warn("status: DB tidak bisa dibaca", "error", err.Error())
		return PartnerStatus{Status: "degraded", Version: Version, DB: "down", CheckedAt: now}
	}
	st.Webhook.LastSuccessAt = utcPtr(st.Webhook.LastSuccessAt)
	st.Webhook.LastFailureAt = utcPtr(st.Webhook.LastFailureAt)
	if st.Webhook.Failed > 0 || retrying > 0 {
		st.Status = "degraded"
	}
	return st
}

// randomUUID membangkitkan UUIDv4 acak.
func randomUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
