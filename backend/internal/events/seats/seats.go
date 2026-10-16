// Package seats mengambil kursi event secara aman terhadap konkurensi
// (docs/PLAN.md §4b): events FOR UPDATE, cek status published dan jendela
// daftar, lalu COUNT(pending_payment ∪ confirmed) < capacity. Dipakai untuk
// daftar baru, daftar ulang, event gratis, dan PAID yang datang terlambat
// (paket payment). Pemanggil wajib berada di dalam transaksi.
package seats

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
)

// Tx adalah antarmuka minimal transaksi (dipenuhi *db.Tx dan pgx.Tx).
type Tx interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Galat Acquire. Pemanggil memetakan ke HTTP (lihat registration).
var (
	ErrNotFound     = errors.New("seats: event tidak ditemukan")
	ErrNotPublished = errors.New("seats: event tidak terbit")
	ErrNotOpen      = errors.New("seats: pendaftaran belum dibuka")
	ErrClosed       = errors.New("seats: pendaftaran sudah ditutup")
	ErrFull         = errors.New("seats: kuota penuh")
)

// Event adalah snapshot event yang terkunci (FOR UPDATE) saat Acquire.
type Event struct {
	ID                   uuid.UUID
	OrgID                uuid.UUID
	Title                string
	Status               string
	StartsAt             time.Time
	EndsAt               time.Time
	RegistrationOpensAt  *time.Time
	RegistrationClosesAt *time.Time
	Capacity             int
	Taken                int
	PriceIDR             int64
	RequiresNPM          bool
	AllowMinors          bool
}

// IsFree melaporkan event gratis.
func (e Event) IsFree() bool { return e.PriceIDR == 0 }

// ClosesAt adalah batas jendela daftar: registration_closes_at, atau ends_at bila kosong.
func (e Event) ClosesAt() time.Time {
	if e.RegistrationClosesAt != nil {
		return *e.RegistrationClosesAt
	}
	return e.EndsAt
}

type options struct {
	ignoreWindow bool
}

// Option mengubah perilaku Acquire.
type Option func(*options)

// IgnoreWindow melewati cek jendela daftar (mis. PAID terlambat yang tetap
// diterima selama kursi ada; keputusan ada di paket payment).
func IgnoreWindow() Option { return func(o *options) { o.ignoreWindow = true } }

// Lock mengunci baris event (FOR UPDATE) dan menghitung kursi terpakai tanpa
// memvalidasi apa pun.
func Lock(ctx context.Context, tx Tx, eventID uuid.UUID) (Event, error) {
	var e Event
	var id, orgID string
	err := tx.QueryRow(ctx, `SELECT id::text, org_id::text, title, status, starts_at, ends_at,
			registration_opens_at, registration_closes_at, capacity, price_idr, requires_npm, allow_minors
		FROM events WHERE id = $1::uuid FOR UPDATE`, eventID.String()).
		Scan(&id, &orgID, &e.Title, &e.Status, &e.StartsAt, &e.EndsAt,
			&e.RegistrationOpensAt, &e.RegistrationClosesAt, &e.Capacity, &e.PriceIDR, &e.RequiresNPM, &e.AllowMinors)
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, fmt.Errorf("seats: kunci event: %w", err)
	}
	e.ID, _ = uuid.Parse(id)
	e.OrgID, _ = uuid.Parse(orgID)
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM registrations
		WHERE event_id = $1::uuid AND status IN ('pending_payment', 'confirmed')`, eventID.String()).Scan(&e.Taken); err != nil {
		return Event{}, fmt.Errorf("seats: hitung kursi: %w", err)
	}
	return e, nil
}

// Acquire mengunci event lalu memastikan satu kursi tersedia. Bila sukses,
// pemanggil menulis/mengaktifkan registrasi di tx yang sama sebelum COMMIT.
// Urutan kunci baku: registrations → payments → tickets → events.
func Acquire(ctx context.Context, tx Tx, eventID uuid.UUID, now time.Time, opts ...Option) (Event, error) {
	var o options
	for _, fn := range opts {
		fn(&o)
	}
	e, err := Lock(ctx, tx, eventID)
	if err != nil {
		return Event{}, err
	}
	if err := Check(e, now, o.ignoreWindow); err != nil {
		return e, err
	}
	return e, nil
}

// Check memvalidasi status, jendela daftar, dan kapasitas (murni, untuk tes).
func Check(e Event, now time.Time, ignoreWindow bool) error {
	if e.Status != "published" {
		return ErrNotPublished
	}
	if !ignoreWindow {
		if e.RegistrationOpensAt != nil && now.Before(*e.RegistrationOpensAt) {
			return ErrNotOpen
		}
		if !now.Before(e.ClosesAt()) {
			return ErrClosed
		}
	}
	if e.Taken >= e.Capacity {
		return ErrFull
	}
	return nil
}
