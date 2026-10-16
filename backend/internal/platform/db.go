package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrSuperuser dikembalikan bila peran database aplikasi adalah superuser.
var ErrSuperuser = errors.New("peran database adalah superuser; api/worker menolak berjalan dengan hak superuser")

// OpenPool membuka pgxpool (zona waktu sesi UTC). maxConns dipakai bila DSN
// tidak menyetel pool_max_conns (api 10, worker 6).
func OpenPool(ctx context.Context, dsn Secret, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn.Reveal())
	if err != nil {
		// Pesan asli pgx bisa memuat potongan DSN; jangan diteruskan.
		return nil, errors.New("DATABASE_URL tidak bisa diurai")
	}
	if maxConns > 0 && !strings.Contains(dsn.Reveal(), "pool_max_conns") {
		cfg.MaxConns = maxConns
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	if cfg.ConnConfig.RuntimeParams["application_name"] == "" {
		cfg.ConnConfig.RuntimeParams["application_name"] = "eventbemhim"
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

// EnsureNotSuperuser menolak berjalan bila current_user ber-rolsuper.
func EnsureNotSuperuser(ctx context.Context, pool *pgxpool.Pool) error {
	var super bool
	if err := pool.QueryRow(ctx, `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&super); err != nil {
		return fmt.Errorf("cek rolsuper: %w", err)
	}
	if super {
		return ErrSuperuser
	}
	return nil
}

// ConnectDB membuka pool, menunggu database siap (maks wait), lalu memastikan
// peran bukan superuser. Dipakai api dan worker saat start.
func ConnectDB(ctx context.Context, log *slog.Logger, dsn Secret, maxConns int32, wait time.Duration) (*pgxpool.Pool, error) {
	pool, err := OpenPool(ctx, dsn, maxConns)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	delay := 500 * time.Millisecond
	for {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err = pool.Ping(pctx)
		cancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			pool.Close()
			return nil, fmt.Errorf("database tidak bisa dihubungi: %w", err)
		}
		log.Warn("menunggu database siap", slog.Duration("retry_in", delay))
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 5*time.Second)
	}
	if err := EnsureNotSuperuser(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
