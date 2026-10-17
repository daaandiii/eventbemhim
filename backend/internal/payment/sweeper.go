package payment

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

func outboxExpired(paymentID string) outbox.Event {
	return outbox.Event{Type: "payment.expired", AggregateType: "payment", AggregateID: paymentID,
		Payload: map[string]any{"payment_id": paymentID}}
}

// SweeperLockKey adalah kunci pg_try_advisory_lock sweeper pembayaran.
const SweeperLockKey int64 = 0x45424850_00000001 // "EBHP" + 1

// Batas sweeper (§4b(11)).
const (
	sweepBatch        = 50
	createReconcileTO = 10 * time.Minute // CREATING tidak ditemukan dalam 10 mnt -> CREATE_FAILED
	unpaidRecheck     = 5 * time.Minute  // masih UNPAID setelah kedaluwarsa -> cek lagi 5 mnt
	unpaidHardLimit   = 60 * time.Minute // expires_at + 60 mnt -> EXPIRED + needs_review
)

// RunSweeper menjalankan sweeper tiap 1 mnt dengan advisory lock (satu
// instans aktif).
func RunSweeper(ctx context.Context, d deps.Deps) error {
	s := NewService(d)
	if s.Provider == nil {
		s.log().Warn("payment sweeper: TRIPAY_* belum lengkap; hanya meng-expire registrasi")
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	first := time.NewTimer(10 * time.Second)
	defer first.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-first.C:
		case <-t.C:
		}
		err := d.DB.WithAdvisoryLock(ctx, SweeperLockKey, s.SweepOnce)
		switch {
		case err == nil, errors.Is(err, db.ErrLockNotAcquired):
		case ctx.Err() != nil:
			return nil
		default:
			s.log().ErrorContext(ctx, "payment sweeper", "err", err)
		}
	}
}

type sweepItem struct {
	ID          string
	MerchantRef string
	ProviderRef *string
	Status      string
	ExpiresAt   *time.Time
	CreatedAt   time.Time
}

// SweepOnce menjalankan satu putaran: klaim attempt (tx pendek, SKIP LOCKED
// LIMIT 50), cek provider di luar tx, lalu expire registrasi tanpa attempt
// aktif yang hold-nya habis.
func (s *Service) SweepOnce(ctx context.Context) error {
	var items []sweepItem
	err := s.DB.InTx(ctx, func(tx *db.Tx) error {
		items = items[:0]
		rows, err := tx.Query(ctx, `SELECT id::text, merchant_ref, provider_ref, status, expires_at, created_at
			FROM payments
			WHERE status IN ('CREATING', 'UNPAID') AND provider <> 'seed' AND NOT simulated
			  AND (next_check_at IS NULL OR next_check_at <= now())
			ORDER BY next_check_at NULLS FIRST, created_at
			LIMIT $1 FOR UPDATE SKIP LOCKED`, sweepBatch)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (sweepItem, error) {
			var it sweepItem
			err := r.Scan(&it.ID, &it.MerchantRef, &it.ProviderRef, &it.Status, &it.ExpiresAt, &it.CreatedAt)
			return it, err
		})
		if err != nil || len(items) == 0 {
			return err
		}
		ids := make([]string, len(items))
		for i, it := range items {
			ids[i] = it.ID
		}
		_, err = tx.Exec(ctx, `UPDATE payments SET next_check_at = now() + interval '1 minute' WHERE id = ANY($1::uuid[])`, ids)
		return err
	})
	if err != nil {
		return err
	}
	for _, it := range items {
		if ctx.Err() != nil {
			return nil
		}
		if err := s.sweepOne(ctx, it); err != nil {
			s.log().WarnContext(ctx, "payment sweeper: attempt", "payment_id", it.ID, "err", err)
		}
	}
	return s.ExpireRegistrations(ctx)
}

func (s *Service) sweepOne(ctx context.Context, it sweepItem) error {
	now := s.now()
	switch it.Status {
	case StatusCreating:
		if s.Provider == nil {
			return nil
		}
		pctx, cancel := context.WithTimeout(ctx, s.Cfg.DetailTimeout)
		txn, err := s.Provider.Lookup(pctx, it.MerchantRef)
		cancel()
		if err != nil {
			return err // Tripay down: tetap CREATING, dicek lagi nanti
		}
		if txn == nil {
			if now.Sub(it.CreatedAt) > createReconcileTO {
				return s.markCreateFailed(ctx, it.ID, "not_found_after_10m", ActorSweeper)
			}
			return nil
		}
		_, _, err = s.ApplyProviderStatus(ctx, Update{MerchantRef: it.MerchantRef, Reference: txn.Reference,
			Status: txn.Status, Txn: txn, Actor: ActorSweeper})
		return err
	case StatusUnpaid:
		var provErr error
		if s.Provider != nil && it.ProviderRef != nil && *it.ProviderRef != "" {
			pctx, cancel := context.WithTimeout(ctx, s.Cfg.DetailTimeout)
			txn, err := s.Provider.Status(pctx, *it.ProviderRef)
			cancel()
			if err == nil && txn != nil && txn.Status != StatusUnpaid {
				_, _, err = s.ApplyProviderStatus(ctx, Update{MerchantRef: it.MerchantRef, Reference: txn.Reference,
					Status: txn.Status, Txn: txn, Actor: ActorSweeper})
				return err
			}
			provErr = err
		}
		if it.ExpiresAt == nil || now.Before(*it.ExpiresAt) {
			// Belum kedaluwarsa: cek lagi paling lambat 10 mnt atau saat kedaluwarsa.
			if _, err := s.DB.Pool.Exec(ctx, `UPDATE payments SET next_check_at = LEAST(COALESCE(expires_at, now() + interval '10 minutes'),
					now() + interval '10 minutes') WHERE id = $1::uuid AND status = 'UNPAID'`, it.ID); err != nil {
				return err
			}
			return provErr
		}
		if now.After(it.ExpiresAt.Add(unpaidHardLimit)) {
			reason := "unpaid_after_hard_limit"
			if provErr != nil {
				reason = "provider_unreachable"
			}
			if err := s.expireHard(ctx, it.ID, reason); err != nil {
				return err
			}
			return provErr
		}
		_, err := s.DB.Pool.Exec(ctx, `UPDATE payments SET next_check_at = now() + make_interval(secs => $2)
			WHERE id = $1::uuid AND status = 'UNPAID'`, it.ID, unpaidRecheck.Seconds())
		if err != nil {
			return err
		}
		return provErr
	}
	return nil
}

// expireHard: masih UNPAID melewati expires_at + 60 mnt -> EXPIRED + needs_review.
func (s *Service) expireHard(ctx context.Context, paymentID, reason string) error {
	return s.DB.InTx(ctx, func(tx *db.Tx) error {
		var regID string
		if err := tx.QueryRow(ctx, `SELECT registration_id::text FROM payments WHERE id = $1::uuid`, paymentID).Scan(&regID); err != nil {
			return err
		}
		reg, err := lockReg(ctx, tx, regID)
		if err != nil {
			return err
		}
		p, err := lockPayment(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		if p.Status != StatusUnpaid {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE payments SET status = 'EXPIRED', needs_review = true,
				review_reason = COALESCE(review_reason, $2), next_check_at = NULL, updated_at = now() WHERE id = $1::uuid`,
			paymentID, reason); err != nil {
			return err
		}
		if err := tx.Emit(outboxExpired(paymentID)); err != nil {
			return err
		}
		tx.Audit(ActorSweeper.entry("payment.expired", "payment", paymentID, reg, map[string]any{
			"merchant_ref": p.MerchantRef, "reason": reason, "needs_review": true}))
		return nil
	})
}

// ExpireRegistrations meng-expire registrasi pending_payment yang hold-nya
// habis dan tidak punya attempt CREATING/UNPAID.
//
// Email "pembayaran kedaluwarsa" berbasis state: notify hanya mengirim bila
// registrasi sudah expired. payment.expired dari callback/cek status biasanya
// dikonsumsi saat registrasi masih pending_payment (hold belum habis atau
// sweeper belum jalan), sehingga email tidak pernah terkirim. Karena itu
// payment.expired diemit ulang di sini untuk attempt EXPIRED terakhir;
// dedupe_key notify (payment_id:payment_expired) mencegah email ganda.
func (s *Service) ExpireRegistrations(ctx context.Context) error {
	return s.DB.InTx(ctx, func(tx *db.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.id::text FROM registrations r
			WHERE r.status = 'pending_payment' AND r.hold_until IS NOT NULL AND r.hold_until < now()
			  AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.registration_id = r.id AND p.status IN ('CREATING', 'UNPAID'))
			ORDER BY r.hold_until LIMIT 100 FOR UPDATE OF r SKIP LOCKED`)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, id := range ids {
			reg, err := lockReg(ctx, tx, id)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE registrations SET status = 'expired', expired_at = now(), hold_until = NULL,
					updated_at = now() WHERE id = $1::uuid AND status = 'pending_payment'`, id); err != nil {
				return err
			}
			tx.Audit(ActorSweeper.entry("registration.expired", "registration", id, reg, map[string]any{"reason": "hold_expired"}))
			var lastExpired string
			err = tx.QueryRow(ctx, `SELECT id::text FROM payments WHERE registration_id = $1::uuid AND status = 'EXPIRED'
				ORDER BY created_at DESC LIMIT 1`, id).Scan(&lastExpired)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
			case err != nil:
				return err
			default:
				if err := tx.Emit(outboxExpired(lastExpired)); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
