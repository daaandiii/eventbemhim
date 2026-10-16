package audit

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Pending adalah Entry yang sudah dilengkapi metadata dari context saat
// tx.Audit dipanggil.
type Pending struct {
	Entry
	RequestID     string
	CorrelationID string
	IPTrunc       string
}

// Capture mengambil request_id, correlation_id, dan IP terpotong dari ctx.
func Capture(ctx context.Context, e Entry) Pending {
	return Pending{
		Entry:         e,
		RequestID:     reqctx.RequestID(ctx),
		CorrelationID: reqctx.CorrelationID(ctx),
		IPTrunc:       reqctx.ClientIP(ctx),
	}
}

// Chain menyatukan keyring dan logger jangkar (log stdout per append).
type Chain struct {
	Keys *Keyring
	Log  *slog.Logger
}

// NewChain membuat Chain; log nil memakai slog.Default().
func NewChain(keys *Keyring, log *slog.Logger) *Chain {
	if log == nil {
		log = slog.Default()
	}
	return &Chain{Keys: keys, Log: log}
}

// ErrNoChain dikembalikan bila ada entri audit tetapi kunci belum dikonfigurasi.
var ErrNoChain = errors.New("audit: kunci HMAC belum dikonfigurasi")

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func buildRows(items []Pending, ts time.Time) ([]Row, error) {
	rows := make([]Row, len(items))
	for i, it := range items {
		details, err := canonicalDetails(it.Details)
		if err != nil {
			return nil, err
		}
		if it.ActorType == "" || it.SourceSystem == "" || it.Action == "" {
			return nil, fmt.Errorf("audit: actor_type, source_system, dan action wajib diisi (%q)", it.Action)
		}
		rows[i] = Row{
			TS:            ts,
			ActorType:     it.ActorType,
			ActorID:       it.ActorID,
			SourceSystem:  it.SourceSystem,
			Action:        it.Action,
			EntityType:    it.EntityType,
			EntityID:      it.EntityID,
			SubjectUserID: uuidStr(it.SubjectUserID),
			OrgID:         uuidStr(it.OrgID),
			EventID:       uuidStr(it.EventID),
			RequestID:     it.RequestID,
			CorrelationID: it.CorrelationID,
			IPTrunc:       it.IPTrunc,
			DetailsText:   details,
		}
	}
	return rows, nil
}

// Append menulis items ke audit_log di dalam tx. WAJIB dipanggil sebagai
// pernyataan terakhir sebelum COMMIT pada isolasi READ COMMITTED: UPDATE
// audit_head mengambil row lock sehingga writer lain menunggu sampai COMMIT
// dan membaca seq/last_mac terbaru (tanpa fork, tanpa celah saat rollback).
//
// Baris yang dikembalikan diteruskan ke LogAppended SETELAH COMMIT berhasil.
func (c *Chain) Append(ctx context.Context, tx pgx.Tx, items []Pending) ([]Row, error) {
	if len(items) == 0 {
		return nil, nil
	}
	if c == nil || c.Keys == nil {
		return nil, ErrNoChain
	}
	rows, err := buildRows(items, time.Now().UTC().Truncate(time.Microsecond))
	if err != nil {
		return nil, err
	}
	var endSeq int64
	var last []byte
	if err := tx.QueryRow(ctx,
		`UPDATE audit_head SET seq = seq + $1 WHERE id = 1 RETURNING seq, last_mac`,
		len(rows)).Scan(&endSeq, &last); err != nil {
		return nil, fmt.Errorf("audit: update audit_head: %w", err)
	}
	if err := c.Keys.sealRows(rows, endSeq-int64(len(rows))+1, last); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if _, err := tx.Exec(ctx, `INSERT INTO audit_log
			(seq, ts, kid, actor_type, actor_id, source_system, action, entity_type, entity_id,
			 subject_user_id, org_id, event_id, request_id, correlation_id, ip_trunc, details_text, prev_mac, mac)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::uuid,$11::uuid,$12::uuid,$13,$14,$15,$16,$17,$18)`,
			r.Seq, r.TS, r.Kid, r.ActorType, nullable(r.ActorID), r.SourceSystem, r.Action,
			nullable(r.EntityType), nullable(r.EntityID), nullable(r.SubjectUserID), nullable(r.OrgID),
			nullable(r.EventID), nullable(r.RequestID), nullable(r.CorrelationID), nullable(r.IPTrunc),
			r.DetailsText, r.PrevMAC, r.MAC); err != nil {
			return nil, fmt.Errorf("audit: insert audit_log seq %d: %w", r.Seq, err)
		}
	}
	tail := rows[len(rows)-1].MAC
	if _, err := tx.Exec(ctx, `UPDATE audit_head SET last_mac = $1 WHERE id = 1`, tail); err != nil {
		return nil, fmt.Errorf("audit: update last_mac: %w", err)
	}
	return rows, nil
}

// LogAppended menulis jangkar stdout per baris (seq + mac) setelah COMMIT.
func (c *Chain) LogAppended(ctx context.Context, rows []Row) {
	for _, r := range rows {
		c.Log.LogAttrs(ctx, slog.LevelInfo, "audit_append",
			slog.Int64("seq", r.Seq), slog.String("action", r.Action),
			slog.String("mac", hex.EncodeToString(r.MAC)))
	}
}

// WriteStandalone menulis satu entri di tx terpisah, untuk event keamanan
// yang gagal (login gagal, signature salah) ketika tx utama di-rollback.
func (c *Chain) WriteStandalone(ctx context.Context, pool *pgxpool.Pool, e Entry) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("audit: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	rows, err := c.Append(ctx, tx, []Pending{Capture(ctx, e)})
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("audit: commit: %w", err)
	}
	c.LogAppended(ctx, rows)
	return nil
}

// Querier adalah subset pgxpool.Pool/pgx.Tx yang dipakai Verify.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Head adalah isi audit_head.
type Head struct {
	Seq     int64
	LastMAC []byte
}

// Result adalah hasil verifikasi untuk /admin/audit/verify.
type Result struct {
	ValidUntilSeq  int64
	FirstBrokenSeq int64 // 0 bila utuh
	Head           Head
	CheckpointOK   bool
	CheckpointSeq  int64
}

// Valid bernilai true bila rantai, head, dan checkpoint konsisten.
func (r Result) Valid() bool { return r.FirstBrokenSeq == 0 && r.CheckpointOK }

// Verify membaca seluruh rantai dan membandingkannya dengan audit_head dan
// checkpoint terakhir (mendeteksi ekor yang dipotong).
func Verify(ctx context.Context, q Querier, keys *Keyring) (Result, error) {
	var res Result
	if keys == nil {
		return res, ErrNoChain
	}
	if err := q.QueryRow(ctx, `SELECT seq, last_mac FROM audit_head WHERE id = 1`).
		Scan(&res.Head.Seq, &res.Head.LastMAC); err != nil {
		return res, fmt.Errorf("audit: baca audit_head: %w", err)
	}
	rows, err := loadRows(ctx, q)
	if err != nil {
		return res, err
	}
	var cps []checkpoint
	crows, err := q.Query(ctx, `SELECT seq, mac FROM audit_checkpoints ORDER BY id DESC LIMIT 1`)
	if err != nil {
		return res, fmt.Errorf("audit: baca checkpoint: %w", err)
	}
	for crows.Next() {
		var cp checkpoint
		if err := crows.Scan(&cp.Seq, &cp.MAC); err != nil {
			crows.Close()
			return res, err
		}
		cps = append(cps, cp)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return res, err
	}
	return evaluate(keys, rows, res.Head, cps), nil
}

type checkpoint struct {
	Seq int64
	MAC []byte
}

// evaluate menggabungkan verifikasi baris, head, dan checkpoint (murni, dites unit).
func evaluate(keys *Keyring, rows []Row, head Head, cps []checkpoint) Result {
	res := Result{Head: head, CheckpointOK: true}
	cr := keys.VerifyRows(rows)
	res.ValidUntilSeq = cr.ValidUntilSeq
	res.FirstBrokenSeq = cr.FirstBrokenSeq
	if res.FirstBrokenSeq == 0 && (cr.ValidUntilSeq != head.Seq || !equalMAC(cr.LastMAC, head.LastMAC)) {
		// Ekor hilang atau head dimanipulasi.
		res.FirstBrokenSeq = cr.ValidUntilSeq + 1
	}
	if len(cps) > 0 {
		cp := cps[0]
		res.CheckpointSeq = cp.Seq
		switch {
		case cp.Seq > cr.ValidUntilSeq:
			res.CheckpointOK = false
			if res.FirstBrokenSeq == 0 || res.FirstBrokenSeq > cr.ValidUntilSeq+1 {
				res.FirstBrokenSeq = cr.ValidUntilSeq + 1
			}
		case cp.Seq > 0 && !equalMAC(rows[cp.Seq-1].MAC, cp.MAC):
			res.CheckpointOK = false
		}
	}
	return res
}

func equalMAC(a, b []byte) bool { return hex.EncodeToString(a) == hex.EncodeToString(b) }

func loadRows(ctx context.Context, q Querier) ([]Row, error) {
	rs, err := q.Query(ctx, `SELECT seq, ts, kid, actor_type, coalesce(actor_id,''), source_system, action,
		coalesce(entity_type,''), coalesce(entity_id,''), coalesce(subject_user_id::text,''),
		coalesce(org_id::text,''), coalesce(event_id::text,''), coalesce(request_id,''),
		coalesce(correlation_id,''), coalesce(ip_trunc,''), details_text, prev_mac, mac
		FROM audit_log ORDER BY seq`)
	if err != nil {
		return nil, fmt.Errorf("audit: baca audit_log: %w", err)
	}
	defer rs.Close()
	var out []Row
	for rs.Next() {
		var r Row
		if err := rs.Scan(&r.Seq, &r.TS, &r.Kid, &r.ActorType, &r.ActorID, &r.SourceSystem, &r.Action,
			&r.EntityType, &r.EntityID, &r.SubjectUserID, &r.OrgID, &r.EventID, &r.RequestID,
			&r.CorrelationID, &r.IPTrunc, &r.DetailsText, &r.PrevMAC, &r.MAC); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// Checkpoint menyalin audit_head ke audit_checkpoints bila ada entri baru.
// Mengembalikan seq yang dicatat (0 bila tidak ada yang baru).
func Checkpoint(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	var seq int64
	err := pool.QueryRow(ctx, `INSERT INTO audit_checkpoints (seq, mac)
		SELECT h.seq, h.last_mac FROM audit_head h
		WHERE h.id = 1 AND h.seq > coalesce((SELECT max(seq) FROM audit_checkpoints), 0)
		RETURNING seq`).Scan(&seq)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return seq, err
}

// RunCheckpointer menulis checkpoint tiap 1 menit atau tiap 50 entri baru,
// sampai ctx selesai. Dijalankan worker.
func RunCheckpointer(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	const (
		poll     = 5 * time.Second
		interval = time.Minute
		every    = 50
	)
	var lastSeq int64
	lastAt := time.Now()
	t := time.NewTicker(poll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		var head int64
		if err := pool.QueryRow(ctx, `SELECT seq FROM audit_head WHERE id = 1`).Scan(&head); err != nil {
			log.Warn("audit checkpoint: baca head gagal", slog.String("error", err.Error()))
			continue
		}
		if head-lastSeq < every && time.Since(lastAt) < interval {
			continue
		}
		seq, err := Checkpoint(ctx, pool)
		if err != nil {
			log.Warn("audit checkpoint gagal", slog.String("error", err.Error()))
			continue
		}
		lastAt = time.Now()
		if seq > 0 {
			lastSeq = seq
			log.Info("audit_checkpoint", slog.Int64("seq", seq))
		} else {
			lastSeq = head
		}
	}
}
