package webhook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Bawaan dispatcher.
const (
	defaultInterval = time.Second
	defaultBatch    = 10
	defaultLease    = 2 * time.Minute
	requestTimeout  = 10 * time.Second
	maxErrorLen     = 300
)

// Dispatcher mengambil webhook_deliveries yang jatuh tempo dan mengirimnya.
// Klaim memakai FOR UPDATE SKIP LOCKED + lease (next_attempt_at dimajukan),
// sehingga pengiriman HTTP terjadi di luar transaksi dan aman bila ada lebih
// dari satu instans. Bila proses mati di tengah kirim, lease habis dan baris
// dikirim ulang dengan webhook-id yang sama (core men-dedupe).
type Dispatcher struct {
	Pool     *pgxpool.Pool
	HTTP     *http.Client
	Logger   *slog.Logger
	Schedule Schedule
	Now      func() time.Time
	Interval time.Duration
	Batch    int
	Lease    time.Duration
	// UserAgent dikirim di setiap permintaan.
	UserAgent string

	wake chan struct{}
	once sync.Once
}

// NewDispatcher membuat dispatcher dengan bawaan yang aman.
func NewDispatcher(pool *pgxpool.Pool, logger *slog.Logger, sched Schedule) *Dispatcher {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Dispatcher{
		Pool:     pool,
		Logger:   logger,
		Schedule: sched,
		HTTP: &http.Client{
			Timeout: requestTimeout,
			// Jangan ikuti redirect: tujuan webhook tetap CORE_WEBHOOK_URL.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		Now:       time.Now,
		Interval:  defaultInterval,
		Batch:     defaultBatch,
		Lease:     defaultLease,
		UserAgent: "eventbemhim-absensi-webhook/1",
	}
}

func (d *Dispatcher) init() {
	d.once.Do(func() { d.wake = make(chan struct{}, 1) })
}

// Wake meminta dispatcher memeriksa antrean sekarang (tidak memblokir).
func (d *Dispatcher) Wake() {
	if d == nil {
		return
	}
	d.init()
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// Run memproses antrean sampai ctx selesai.
func (d *Dispatcher) Run(ctx context.Context) {
	d.init()
	interval := d.Interval
	if interval <= 0 {
		interval = defaultInterval
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		for {
			n, err := d.RunOnce(ctx)
			if err != nil {
				if ctx.Err() == nil {
					d.Logger.Warn("dispatcher webhook gagal mengambil antrean", slog.String("error", err.Error()))
				}
				break
			}
			if n < d.batch() {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-d.wake:
		}
	}
}

func (d *Dispatcher) batch() int {
	if d.Batch <= 0 {
		return defaultBatch
	}
	return d.Batch
}

type claimed struct {
	id        string
	webhookID string
	body      []byte
	attempts  int
	createdAt time.Time
	url       string
	secret    string
	previous  *string
}

// RunOnce mengklaim dan mengirim satu batch; mengembalikan jumlah yang diproses.
func (d *Dispatcher) RunOnce(ctx context.Context) (int, error) {
	now := d.Now()
	lease := d.Lease
	if lease <= 0 {
		lease = defaultLease
	}
	rows, err := d.Pool.Query(ctx, `
		WITH due AS (
			SELECT id FROM webhook_deliveries
			WHERE status = 'pending' AND next_attempt_at <= $1
			ORDER BY next_attempt_at
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE webhook_deliveries d
		SET next_attempt_at = $3, updated_at = $1
		FROM due, clients c
		WHERE d.id = due.id AND c.id = d.client_id
		RETURNING d.id::text, d.webhook_id, d.payload::text, d.attempts, d.created_at,
		          c.webhook_url, c.webhook_secret, c.webhook_secret_previous`,
		now, d.batch(), now.Add(lease))
	if err != nil {
		return 0, fmt.Errorf("klaim webhook: %w", err)
	}
	var items []claimed
	for rows.Next() {
		var c claimed
		var body string
		if err := rows.Scan(&c.id, &c.webhookID, &body, &c.attempts, &c.createdAt, &c.url, &c.secret, &c.previous); err != nil {
			rows.Close()
			return 0, fmt.Errorf("baca klaim webhook: %w", err)
		}
		c.body = []byte(body)
		items = append(items, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("klaim webhook: %w", err)
	}

	var wg sync.WaitGroup
	for _, it := range items {
		wg.Add(1)
		go func(it claimed) {
			defer wg.Done()
			d.deliver(ctx, it)
		}(it)
	}
	wg.Wait()
	return len(items), nil
}

func (d *Dispatcher) deliver(ctx context.Context, it claimed) {
	secrets := [][]byte{[]byte(it.secret)}
	if it.previous != nil && *it.previous != "" {
		secrets = append(secrets, []byte(*it.previous))
	}
	attemptAt := d.Now()
	ts := attemptAt.Unix()

	status, sendErr := d.send(ctx, it, secrets, ts)
	if ctx.Err() != nil {
		// Proses berhenti: biarkan lease habis, percobaan diulang nanti.
		return
	}
	attempts := it.attempts + 1
	var statusCode *int
	if status > 0 {
		statusCode = &status
	}
	uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	if sendErr == nil {
		_, err := d.Pool.Exec(uctx, `
			UPDATE webhook_deliveries
			SET status = 'delivered', delivered_at = $2, attempts = $3, last_attempt_at = $2,
			    last_status_code = $4, last_error = NULL, updated_at = $2
			WHERE id = $1 AND status = 'pending'`, it.id, attemptAt, attempts, statusCode)
		if err != nil {
			d.Logger.Warn("gagal menandai webhook terkirim", slog.String("delivery_id", it.id), slog.String("error", err.Error()))
			return
		}
		d.Logger.Info("webhook terkirim", slog.String("delivery_id", it.id), slog.String("webhook_id", it.webhookID),
			slog.Int("attempts", attempts), slog.Int("status", status))
		return
	}

	msg := truncate(sendErr.Error(), maxErrorLen)
	next, ok := d.Schedule.Next(attempts, it.createdAt, d.Now())
	var err error
	if ok {
		_, err = d.Pool.Exec(uctx, `
			UPDATE webhook_deliveries
			SET attempts = $2, next_attempt_at = $3, last_attempt_at = $4,
			    last_status_code = $5, last_error = $6, updated_at = $4
			WHERE id = $1 AND status = 'pending'`, it.id, attempts, next, attemptAt, statusCode, msg)
	} else {
		_, err = d.Pool.Exec(uctx, `
			UPDATE webhook_deliveries
			SET status = 'failed', attempts = $2, last_attempt_at = $3,
			    last_status_code = $4, last_error = $5, updated_at = $3
			WHERE id = $1 AND status = 'pending'`, it.id, attempts, attemptAt, statusCode, msg)
	}
	if err != nil {
		d.Logger.Warn("gagal mencatat percobaan webhook", slog.String("delivery_id", it.id), slog.String("error", err.Error()))
		return
	}
	d.Logger.Warn("webhook gagal dikirim",
		slog.String("delivery_id", it.id), slog.String("webhook_id", it.webhookID),
		slog.Int("attempts", attempts), slog.Bool("gave_up", !ok), slog.String("error", msg))
}

func (d *Dispatcher) send(ctx context.Context, it claimed, secrets [][]byte, ts int64) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, it.url, bytes.NewReader(it.body))
	if err != nil {
		return 0, fmt.Errorf("susun permintaan: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", d.UserAgent)
	req.Header.Set(HeaderID, it.webhookID)
	req.Header.Set(HeaderTimestamp, fmt.Sprint(ts))
	req.Header.Set(HeaderSignature, SignatureHeader(secrets, it.webhookID, ts, it.body))
	client := d.HTTP
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, errors.New("core membalas HTTP " + fmt.Sprint(resp.StatusCode))
	}
	return resp.StatusCode, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
