package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/absensi/internal/codes"
)

// Status pass.
const (
	PassActive  = "active"
	PassUsed    = "used"
	PassRevoked = "revoked"
	PassErased  = "erased"
)

// PassUpsert adalah body PUT /passes/{ticket_ref}.
type PassUpsert struct {
	EventRef   string    `json:"event_ref"`
	PassCode   *string   `json:"pass_code"`
	ShortCode  *string   `json:"short_code"`
	ValidFrom  time.Time `json:"valid_from"`
	ValidUntil time.Time `json:"valid_until"`
	Status     string    `json:"status"`
	Version    int64     `json:"version"`
}

// Pass adalah status pass tanpa kode (skema Pass di kontrak).
type Pass struct {
	TicketRef         string     `json:"ticket_ref"`
	EventRef          string     `json:"event_ref"`
	Status            string     `json:"status"`
	Version           int64      `json:"version"`
	ValidFrom         time.Time  `json:"valid_from"`
	ValidUntil        time.Time  `json:"valid_until"`
	UsedAt            *time.Time `json:"used_at"`
	UsedByDeviceLabel *string    `json:"used_by_device_label"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// PassUpsertResult adalah balasan PUT /passes/{ticket_ref}.
type PassUpsertResult struct {
	Pass    Pass `json:"pass"`
	Applied bool `json:"applied"`
}

// PassList adalah balasan GET /passes.
type PassList struct {
	Items      []Pass     `json:"items"`
	Pagination Pagination `json:"pagination"`
}

const passColumns = `p.ticket_ref, p.event_ref, p.status, p.version, p.valid_from, p.valid_until, p.used_at, p.updated_at,
	(SELECT NULLIF(s.device_label, '') FROM scans s WHERE s.pass_id = p.ticket_ref AND s.result = 'valid' LIMIT 1)`

func scanPass(row pgx.Row) (Pass, error) {
	var p Pass
	err := row.Scan(&p.TicketRef, &p.EventRef, &p.Status, &p.Version, &p.ValidFrom, &p.ValidUntil, &p.UsedAt, &p.UpdatedAt, &p.UsedByDeviceLabel)
	p.ValidFrom, p.ValidUntil, p.UpdatedAt = p.ValidFrom.UTC(), p.ValidUntil.UTC(), p.UpdatedAt.UTC()
	p.UsedAt = utcPtr(p.UsedAt)
	return p, err
}

type passWrite struct {
	eventRef  string
	codeHash  []byte
	shortCode *string
	status    string
}

// validatePassUpsert memvalidasi body PUT dan menyiapkan nilai yang disimpan.
func validatePassUpsert(ticketRef string, in PassUpsert) (string, passWrite, error) {
	var fields []FieldError
	ref, ok := NormalizeUUID(ticketRef)
	if !ok {
		fields = append(fields, FieldError{"ticket_ref", "Harus UUID."})
	}
	ev, ok := NormalizeUUID(in.EventRef)
	if !ok {
		fields = append(fields, FieldError{"event_ref", "Harus UUID."})
	}
	switch in.Status {
	case PassActive, PassRevoked, PassErased:
	default:
		fields = append(fields, FieldError{"status", "Harus active, revoked, atau erased."})
	}
	if in.Version < 1 {
		fields = append(fields, FieldError{"version", "Minimal 1."})
	}
	if in.ValidFrom.IsZero() {
		fields = append(fields, FieldError{"valid_from", "Wajib diisi (RFC 3339)."})
	}
	if in.ValidUntil.IsZero() {
		fields = append(fields, FieldError{"valid_until", "Wajib diisi (RFC 3339)."})
	}
	w := passWrite{eventRef: ev, status: in.Status}
	if in.Status == PassActive || in.Status == PassRevoked {
		if in.PassCode == nil || !codes.ValidPassCode(*in.PassCode) {
			fields = append(fields, FieldError{"pass_code", "Wajib 16 sampai 128 karakter tanpa spasi."})
		} else {
			w.codeHash = codes.HashString(*in.PassCode)
		}
		if in.ShortCode == nil {
			fields = append(fields, FieldError{"short_code", "Wajib 8 karakter Crockford."})
		} else if sc, err := codes.NormalizeShortCode(*in.ShortCode); err != nil {
			fields = append(fields, FieldError{"short_code", "Wajib 8 karakter Crockford."})
		} else {
			w.shortCode = &sc
		}
	}
	if len(fields) > 0 {
		return "", w, badRequest(fields...)
	}
	if !in.ValidUntil.After(in.ValidFrom) {
		return "", w, newErr(http.StatusUnprocessableEntity, "INVALID_WINDOW", "valid_until harus setelah valid_from.")
	}
	return ref, w, nil
}

// UpsertPass menyimpan pass berversi. Versi kiriman <= versi tersimpan tidak
// mengubah apa pun (applied=false). revoked/erased disimpan sebagai tombstone;
// erased mengosongkan kode. used_at tidak pernah direset: pass yang pernah
// dipakai tetap berstatus used walau versi baru berstatus active.
func (s *Service) UpsertPass(ctx context.Context, ticketRef string, in PassUpsert) (PassUpsertResult, bool, error) {
	ref, w, err := validatePassUpsert(ticketRef, in)
	if err != nil {
		return PassUpsertResult{}, false, err
	}
	now := s.now()
	var res PassUpsertResult
	created := false
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var inserted string
		err := tx.QueryRow(ctx, `
			INSERT INTO passes (ticket_ref, event_ref, code_hash, short_code, status, version, valid_from, valid_until, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
			ON CONFLICT (ticket_ref) DO NOTHING
			RETURNING ticket_ref`,
			ref, w.eventRef, w.codeHash, w.shortCode, w.status, in.Version, in.ValidFrom, in.ValidUntil, now).Scan(&inserted)
		switch {
		case err == nil:
			created = true
			res.Applied = true
		case errors.Is(err, pgx.ErrNoRows):
			var version int64
			var usedAt *time.Time
			if err := tx.QueryRow(ctx, `SELECT version, used_at FROM passes WHERE ticket_ref = $1 FOR UPDATE`, ref).
				Scan(&version, &usedAt); err != nil {
				return fmt.Errorf("kunci pass: %w", err)
			}
			if in.Version > version {
				status := w.status
				if status == PassActive && usedAt != nil {
					status = PassUsed
				}
				if _, err := tx.Exec(ctx, `
					UPDATE passes SET event_ref = $2, code_hash = $3, short_code = $4, status = $5, version = $6,
					       valid_from = $7, valid_until = $8, updated_at = $9
					WHERE ticket_ref = $1`,
					ref, w.eventRef, w.codeHash, w.shortCode, status, in.Version, in.ValidFrom, in.ValidUntil, now); err != nil {
					return mapPassWriteErr(err)
				}
				res.Applied = true
			}
		default:
			return mapPassWriteErr(err)
		}
		p, err := scanPass(tx.QueryRow(ctx, `SELECT `+passColumns+` FROM passes p WHERE p.ticket_ref = $1`, ref))
		if err != nil {
			return fmt.Errorf("baca pass: %w", err)
		}
		res.Pass = p
		return nil
	})
	if err != nil {
		return PassUpsertResult{}, false, err
	}
	return res, created, nil
}

func mapPassWriteErr(err error) error {
	code, constraint := pgCode(err)
	if code == "23505" && (constraint == "passes_code_hash_key" || constraint == "passes_short_code_key") {
		return newErr(http.StatusUnprocessableEntity, "CODE_TAKEN", "pass_code atau short_code sudah dipakai tiket lain.")
	}
	if code == "23514" {
		return newErr(http.StatusUnprocessableEntity, "UNPROCESSABLE", "Data pass melanggar aturan penyimpanan.")
	}
	return fmt.Errorf("simpan pass: %w", err)
}

// GetPass mengembalikan satu pass.
func (s *Service) GetPass(ctx context.Context, ticketRef string) (Pass, error) {
	ref, ok := NormalizeUUID(ticketRef)
	if !ok {
		return Pass{}, notFound("Pass tidak ditemukan.")
	}
	p, err := scanPass(s.Pool.QueryRow(ctx, `SELECT `+passColumns+` FROM passes p WHERE p.ticket_ref = $1`, ref))
	if errors.Is(err, pgx.ErrNoRows) {
		return Pass{}, notFound("Pass tidak ditemukan.")
	}
	if err != nil {
		return Pass{}, fmt.Errorf("baca pass: %w", err)
	}
	return p, nil
}

// ListPasses mengembalikan pass per event terurut ticket_ref (cursor = ticket_ref terakhir).
func (s *Service) ListPasses(ctx context.Context, eventRef, after string, limit int) (PassList, error) {
	ev, ok := NormalizeUUID(eventRef)
	if !ok {
		return PassList{}, badRequest(FieldError{"event_ref", "Wajib UUID."})
	}
	limit = clampLimit(limit, 200, 500)
	rows, err := s.Pool.Query(ctx, `SELECT `+passColumns+` FROM passes p
		WHERE p.event_ref = $1 AND ($2 = '' OR p.ticket_ref > $2)
		ORDER BY p.ticket_ref LIMIT $3`, ev, after, limit+1)
	if err != nil {
		return PassList{}, fmt.Errorf("daftar pass: %w", err)
	}
	defer rows.Close()
	out := PassList{Items: []Pass{}, Pagination: Pagination{Limit: limit}}
	for rows.Next() {
		p, err := scanPass(rows)
		if err != nil {
			return PassList{}, fmt.Errorf("baca pass: %w", err)
		}
		out.Items = append(out.Items, p)
	}
	if err := rows.Err(); err != nil {
		return PassList{}, fmt.Errorf("daftar pass: %w", err)
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		next := out.Items[limit-1].TicketRef
		out.Pagination.NextCursor = &next
	}
	return out, nil
}
