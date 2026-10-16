// Package store mengelola koneksi DB absensi (pgx) dan migrasi goose.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // driver database/sql "pgx" untuk goose
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/daaandiii/eventbemhim/absensi/migrations"
)

// Batas tunggu DB saat start (absensi-db mungkin belum siap menerima koneksi).
const (
	connectAttempts = 30
	connectInterval = time.Second
)

// Migrate menjalankan semua migrasi goose yang tertunda terhadap dsn.
// Memakai session locker Postgres (advisory lock) agar aman bila ada dua instans.
func Migrate(ctx context.Context, dsn string, logger *slog.Logger) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("buka DB untuk migrasi: %w", err)
	}
	defer db.Close()

	if err := waitFor(ctx, logger, func(ctx context.Context) error { return db.PingContext(ctx) }); err != nil {
		return err
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("session locker: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	defer p.Close()

	results, err := p.Up(ctx)
	if err != nil {
		return fmt.Errorf("migrasi up: %w", err)
	}
	for _, r := range results {
		logger.Info("migrasi diterapkan",
			slog.Int64("version", r.Source.Version),
			slog.Int64("duration_ms", r.Duration.Milliseconds()))
	}
	v, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("versi DB: %w", err)
	}
	logger.Info("migrasi selesai", slog.Int64("db_version", v), slog.Int("applied", len(results)))
	return nil
}

// OpenPool membuat pool pgx untuk aplikasi dan menunggu sampai DB bisa di-ping.
func OpenPool(ctx context.Context, dsn string, logger *slog.Logger) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// Jangan bungkus err: pesan pgx bisa memuat potongan DSN.
		return nil, errors.New("ABSENSI_DATABASE_URL tidak bisa diurai")
	}
	cfg.MaxConns = 10
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.ConnConfig.RuntimeParams["application_name"] = "absensi"
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("buat pool: %w", err)
	}
	if err := waitFor(ctx, logger, pool.Ping); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func waitFor(ctx context.Context, logger *slog.Logger, ping func(context.Context) error) error {
	var lastErr error
	for attempt := 1; attempt <= connectAttempts; attempt++ {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		lastErr = ping(pctx)
		cancel()
		if lastErr == nil {
			return nil
		}
		logger.Warn("DB belum siap, mencoba lagi", slog.Int("attempt", attempt))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(connectInterval):
		}
	}
	return fmt.Errorf("DB tidak bisa dihubungi setelah %d percobaan: %w", connectAttempts, lastErr)
}
