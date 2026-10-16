// Package db membungkus pgxpool dengan helper transaksi: InTx (READ COMMITTED)
// yang mem-flush buffer audit sebagai pernyataan terakhir sebelum COMMIT,
// menulis outbox di tx yang sama, dan mencatat pesan yang sudah diproses.
package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// DB adalah akses database aplikasi.
type DB struct {
	Pool  *pgxpool.Pool
	Audit *audit.Chain
	Log   *slog.Logger
}

// New membuat DB. chain boleh nil hanya untuk proses yang tidak menulis audit.
func New(pool *pgxpool.Pool, chain *audit.Chain, log *slog.Logger) *DB {
	if log == nil {
		log = slog.Default()
	}
	return &DB{Pool: pool, Audit: chain, Log: log}
}

// Tx membungkus pgx.Tx. Ctx milik InTx dipakai untuk Audit/Emit/MarkProcessed.
type Tx struct {
	raw     pgx.Tx
	ctx     context.Context
	pending []audit.Pending
}

// Raw mengembalikan pgx.Tx asli (mis. untuk CopyFrom/Batch).
func (t *Tx) Raw() pgx.Tx { return t.raw }

// Exec menjalankan perintah SQL.
func (t *Tx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return t.raw.Exec(ctx, sql, args...)
}

// Query menjalankan query SQL.
func (t *Tx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return t.raw.Query(ctx, sql, args...)
}

// QueryRow menjalankan query satu baris.
func (t *Tx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return t.raw.QueryRow(ctx, sql, args...)
}

// Audit menyangga entri audit; ditulis saat flush sebelum COMMIT. Metadata
// request (request_id, correlation_id, IP) diambil dari ctx InTx sekarang.
func (t *Tx) Audit(e audit.Entry) {
	t.pending = append(t.pending, audit.Capture(t.ctx, e))
}

// Emit menulis event ke outbox di tx yang sama.
func (t *Tx) Emit(e outbox.Event) error {
	_, err := outbox.Insert(t.ctx, t.raw, e)
	return err
}

// MarkProcessed mencatat (consumer, msgID) di processed_messages. firstTime
// false berarti pesan sudah pernah diproses (consumer harus melewatinya).
func (t *Tx) MarkProcessed(consumer, msgID string) (bool, error) {
	tag, err := t.raw.Exec(t.ctx, `INSERT INTO processed_messages (consumer, message_id)
		VALUES ($1, $2) ON CONFLICT DO NOTHING`, consumer, msgID)
	if err != nil {
		return false, fmt.Errorf("processed_messages: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// InTx menjalankan fn dalam transaksi READ COMMITTED. Bila fn sukses, buffer
// audit di-flush sebagai pernyataan terakhir lalu COMMIT; error apa pun
// berarti ROLLBACK (seq audit ikut batal, tanpa celah).
func (d *DB) InTx(ctx context.Context, fn func(tx *Tx) error) error {
	raw, err := d.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	tx := &Tx{raw: raw, ctx: ctx}
	committed := false
	defer func() {
		if !committed {
			_ = raw.Rollback(context.WithoutCancel(ctx))
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	var appended []audit.Row
	if len(tx.pending) > 0 {
		if d.Audit == nil {
			return audit.ErrNoChain
		}
		if appended, err = d.Audit.Append(ctx, raw, tx.pending); err != nil {
			return err
		}
	}
	if err := raw.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	committed = true
	if len(appended) > 0 {
		d.Audit.LogAppended(ctx, appended)
	}
	return nil
}

// WriteAuditStandalone menulis satu entri audit di tx terpisah (event
// keamanan gagal). Lihat audit.Chain.WriteStandalone.
func (d *DB) WriteAuditStandalone(ctx context.Context, e audit.Entry) error {
	if d.Audit == nil {
		return audit.ErrNoChain
	}
	return d.Audit.WriteStandalone(ctx, d.Pool, e)
}

// ErrLockNotAcquired dikembalikan WithAdvisoryLock bila lock dipegang proses lain.
var ErrLockNotAcquired = errors.New("advisory lock sedang dipegang proses lain")

// WithAdvisoryLock menjalankan fn sambil memegang session advisory lock key
// pada koneksi khusus (pg_try_advisory_lock, tidak menunggu). Dipakai job
// tunggal seperti sweeper. Mengembalikan ErrLockNotAcquired bila gagal.
func (d *DB) WithAdvisoryLock(ctx context.Context, key int64, fn func(ctx context.Context) error) error {
	conn, err := d.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("advisory lock: acquire: %w", err)
	}
	defer conn.Release()
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&ok); err != nil {
		return fmt.Errorf("advisory lock: %w", err)
	}
	if !ok {
		return ErrLockNotAcquired
	}
	defer func() {
		if _, err := conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, key); err != nil {
			// Koneksi bermasalah: tutup agar lock lepas bersama sesi.
			_ = conn.Conn().Close(context.WithoutCancel(ctx))
		}
	}()
	return fn(ctx)
}
