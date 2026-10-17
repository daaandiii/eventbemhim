package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
)

// cleanupLockKey adalah kunci advisory lock job pembersihan auth.
const cleanupLockKey int64 = 0x6562_6175_7468 // "ebauth"

// CleanupInterval jeda antar putaran pembersihan.
const CleanupInterval = time.Hour

// RunCleanup adalah job worker: tiap CleanupInterval menghapus akun
// password yang belum terverifikasi lebih dari 7 hari, serta refresh token,
// OTP, dan hitungan throttle login yang sudah lama kedaluwarsa. Berhenti saat
// ctx selesai.
func RunCleanup(ctx context.Context, d deps.Deps) error {
	if d.DB == nil {
		<-ctx.Done()
		return nil
	}
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	now := time.Now
	if d.Clock != nil {
		now = d.Clock.Now
	}
	t := time.NewTicker(CleanupInterval)
	defer t.Stop()
	for {
		err := d.DB.WithAdvisoryLock(ctx, cleanupLockKey, func(ctx context.Context) error {
			n, err := Cleanup(ctx, d.DB, now())
			if err == nil && n > 0 {
				log.Info("auth: akun belum terverifikasi dihapus", slog.Int("jumlah", n))
			}
			return err
		})
		if err != nil && !errors.Is(err, db.ErrLockNotAcquired) && ctx.Err() == nil {
			log.Error("auth: cleanup gagal", slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Cleanup menjalankan satu putaran pembersihan dan mengembalikan jumlah akun
// yang dihapus. Setiap akun yang dihapus dicatat di audit (tanpa PII).
func Cleanup(ctx context.Context, d *db.DB, now time.Time) (int, error) {
	deleted := 0
	err := d.InTx(ctx, func(tx *db.Tx) error {
		rows, err := tx.Query(ctx, `DELETE FROM users
			WHERE email_verified_at IS NULL AND erased_at IS NULL AND created_via = 'password'
			  AND is_demo = false AND created_at < $1
			RETURNING id::text`, now.Add(-UnverifiedMaxAge))
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			uid := parseUUID(id)
			tx.Audit(audit.Entry{
				ActorType: "system", ActorID: "auth_cleanup", SourceSystem: "worker:auth_cleanup",
				Action: "auth.unverified_purged", EntityType: "user", EntityID: id, SubjectUserID: &uid,
				Details: map[string]any{"max_age_days": int(UnverifiedMaxAge / (24 * time.Hour))},
			})
		}
		deleted = len(ids)
		cutoff := now.Add(-24 * time.Hour)
		if _, err := tx.Exec(ctx, `DELETE FROM refresh_tokens WHERE expires_at < $1`, cutoff); err != nil {
			return err
		}
		// Hitungan gagal login per (akun, IP) hanya berarti selama LoginWindow;
		// penanda jaringan dikenal berlaku selama LoginKnownNetworkTTL.
		if _, err := tx.Exec(ctx, `DELETE FROM login_throttle WHERE window_start < $1
			AND (last_success_at IS NULL OR last_success_at < $2)`, cutoff, now.Add(-LoginKnownNetworkTTL)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM auth_codes WHERE expires_at < $1`, cutoff)
		return err
	})
	return deleted, err
}
