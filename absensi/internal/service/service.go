// Package service berisi logika bisnis sistem mitra absensi: klien core,
// pass berversi, perangkat gerbang, pemindaian, dan antrean webhook.
//
// Semua akses DB memakai pgx dengan transaksi READ COMMITTED. Keputusan
// "satu VALID per pass" dijaga oleh UPDATE bersyarat (status='active') yang
// mengunci baris pass, plus indeks unik parsial scans(pass_id) WHERE
// result='valid' sebagai jaring pengaman.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/absensi/internal/ratelimit"
)

// Bawaan layanan.
const (
	// EnrollTTL adalah masa berlaku token/kode pemasangan perangkat.
	EnrollTTL = 15 * time.Minute
	// DeviceGrace memberi kelonggaran kunci perangkat setelah valid_until agar
	// antrean offline yang tersinkron belakangan tetap diterima (selaras
	// toleransi scanned_at 6 jam).
	DeviceGrace = 6 * time.Hour
	// ScannedAtMaxPast dan ScannedAtMaxFuture: batas pemakaian scanned_at
	// dari perangkat (PLAN §4d).
	ScannedAtMaxPast   = 6 * time.Hour
	ScannedAtMaxFuture = 2 * time.Minute
	// AlreadyRecordedWindow: perangkat sama dalam jendela ini = ALREADY_RECORDED.
	AlreadyRecordedWindow = 30 * time.Second
)

// Service adalah titik masuk logika bisnis absensi.
type Service struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	Now    func() time.Time
	// ManualFailures membatasi input kode pendek yang gagal per perangkat
	// (10/menit; hanya TIDAK_DIKENAL dan INVALID_FORMAT yang dihitung, lihat
	// isManualFailure). nil berarti tidak dibatasi.
	ManualFailures *ratelimit.Failures
	// OnScan dipanggil setelah scan baru di-commit (membangunkan dispatcher).
	OnScan func()
	// OfflinePackLimit membatasi jumlah pass per paket offline; 0 berarti
	// OfflinePackMax.
	OfflinePackLimit int
}

// New membuat Service dengan bawaan produksi.
func New(pool *pgxpool.Pool, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		Pool:           pool,
		Logger:         logger,
		Now:            time.Now,
		ManualFailures: ratelimit.NewFailures(10, time.Minute),
	}
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now().UTC()
	}
	return s.Now().UTC()
}

// Error adalah galat yang dipetakan langsung ke problem+json oleh httpapi.
type Error struct {
	Status     int
	Code       string
	Detail     string
	RetryAfter time.Duration
	Fields     []FieldError
}

// FieldError adalah galat validasi per field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

func newErr(status int, code, detail string) *Error {
	return &Error{Status: status, Code: code, Detail: detail}
}

func badRequest(fields ...FieldError) *Error {
	return &Error{
		Status: http.StatusBadRequest, Code: "VALIDATION_FAILED",
		Detail: "Data yang Anda kirim belum lengkap atau formatnya salah.", Fields: fields,
	}
}

func notFound(detail string) *Error { return newErr(http.StatusNotFound, "NOT_FOUND", detail) }

// AsError mengekstrak *Error dari err.
func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// NormalizeUUID memvalidasi UUID berformat kanonik dan mengembalikan huruf kecil.
func NormalizeUUID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if !uuidRe.MatchString(s) {
		return "", false
	}
	return strings.ToLower(s), true
}

// NilUUID dipakai sebagai device_id untuk check-in manual dari panel core.
const NilUUID = "00000000-0000-0000-0000-000000000000"

func (s *Service) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// pgCode mengembalikan SQLSTATE dan nama constraint dari galat Postgres.
func pgCode(err error) (code, constraint string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func clampLimit(n, def, max int) int {
	if n <= 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
