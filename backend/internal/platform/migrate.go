package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // driver database/sql "pgx" untuk goose
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// Migrate menjalankan goose (embed FS, session locker Postgres) dengan DSN owner.
// action: "up" (default) atau "status". ErrNoMigrations dianggap sukses.
func Migrate(ctx context.Context, log *slog.Logger, out io.Writer, dsn Secret, fsys fs.FS, action string) error {
	if action == "" {
		action = "up"
	}
	if action != "up" && action != "status" {
		return fmt.Errorf("aksi migrate tidak dikenal: %q (pakai up atau status)", action)
	}
	db, err := sql.Open("pgx", dsn.Reveal())
	if err != nil {
		return errors.New("DSN migrasi tidak bisa dibuka")
	}
	defer db.Close()
	if err := waitDB(ctx, log, db, 60*time.Second); err != nil {
		return err
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("session locker: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, fsys, goose.WithSessionLocker(locker))
	if errors.Is(err, goose.ErrNoMigrations) {
		log.Info("tidak ada migrasi; dianggap sukses")
		return nil
	}
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}

	switch action {
	case "status":
		sts, err := p.Status(ctx)
		if err != nil {
			return fmt.Errorf("status migrasi: %w", err)
		}
		for _, s := range sts {
			applied := "-"
			if !s.AppliedAt.IsZero() {
				applied = s.AppliedAt.UTC().Format(time.RFC3339)
			}
			fmt.Fprintf(out, "%05d  %-8s  %s  %s\n", s.Source.Version, s.State, applied, s.Source.Path)
		}
		return nil
	default:
		res, err := p.Up(ctx)
		if errors.Is(err, goose.ErrNoMigrations) {
			log.Info("tidak ada migrasi; dianggap sukses")
			return nil
		}
		if err != nil {
			return fmt.Errorf("migrasi up: %w", err)
		}
		for _, r := range res {
			log.Info("migrasi diterapkan", slog.Int64("version", r.Source.Version), slog.String("path", r.Source.Path), slog.Duration("duration", r.Duration))
		}
		v, verr := p.GetDBVersion(ctx)
		if verr == nil {
			log.Info("migrasi selesai", slog.Int("applied", len(res)), slog.Int64("db_version", v))
		}
		return nil
	}
}

func waitDB(ctx context.Context, log *slog.Logger, db *sql.DB, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	delay := 500 * time.Millisecond
	for {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := db.PingContext(pctx)
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return fmt.Errorf("database tidak bisa dihubungi: %w", err)
		}
		log.Warn("menunggu database siap", slog.Duration("retry_in", delay))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 5*time.Second)
	}
}
