package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/absensi/internal/codes"
)

// Status perangkat (diturunkan, tidak disimpan).
const (
	DevicePendingEnroll = "pending_enroll"
	DeviceActive        = "active"
	DeviceRevoked       = "revoked"
	DeviceExpired       = "expired"
)

// deviceKeyBytes adalah panjang token perangkat.
const deviceKeyBytes = 32

// Device adalah perangkat gerbang.
type Device struct {
	ID         string
	EventRef   string
	Label      string
	ValidFrom  time.Time
	ValidUntil time.Time
	Enrolled   bool
	RevokedAt  *time.Time
	LastSeenAt *time.Time
	CreatedAt  time.Time
}

// DeviceView adalah skema Device di kontrak.
type DeviceView struct {
	ID         string     `json:"id"`
	EventRef   string     `json:"event_ref"`
	Label      string     `json:"label"`
	Status     string     `json:"status"`
	ValidFrom  time.Time  `json:"valid_from"`
	ValidUntil time.Time  `json:"valid_until"`
	RevokedAt  *time.Time `json:"revoked_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Status menurunkan status perangkat pada waktu now.
func (d Device) Status(now time.Time) string {
	switch {
	case d.RevokedAt != nil:
		return DeviceRevoked
	case !now.Before(d.ValidUntil):
		return DeviceExpired
	case !d.Enrolled:
		return DevicePendingEnroll
	default:
		return DeviceActive
	}
}

// View mengubah Device ke bentuk kontrak.
func (d Device) View(now time.Time) DeviceView {
	return DeviceView{
		ID: d.ID, EventRef: d.EventRef, Label: d.Label, Status: d.Status(now),
		ValidFrom: d.ValidFrom.UTC(), ValidUntil: d.ValidUntil.UTC(),
		RevokedAt: utcPtr(d.RevokedAt), LastSeenAt: utcPtr(d.LastSeenAt), CreatedAt: d.CreatedAt.UTC(),
	}
}

const deviceColumns = `id::text, event_ref, label, valid_from, valid_until, key_hash IS NOT NULL, revoked_at, last_seen_at, created_at`

func scanDevice(row pgx.Row) (Device, error) {
	var d Device
	err := row.Scan(&d.ID, &d.EventRef, &d.Label, &d.ValidFrom, &d.ValidUntil, &d.Enrolled, &d.RevokedAt, &d.LastSeenAt, &d.CreatedAt)
	return d, err
}

// DeviceCreate adalah body POST /devices.
type DeviceCreate struct {
	EventRef   string    `json:"event_ref"`
	Label      string    `json:"label"`
	ValidFrom  time.Time `json:"valid_from"`
	ValidUntil time.Time `json:"valid_until"`
}

// DeviceCreated adalah balasan POST /devices.
type DeviceCreated struct {
	Device          DeviceView `json:"device"`
	EnrollToken     string     `json:"enroll_token"`
	EnrollCode      string     `json:"enroll_code"`
	EnrollExpiresAt time.Time  `json:"enroll_expires_at"`
}

// CreateDevice mendaftarkan perangkat untuk satu event dan membuat token
// pemasangan sekali pakai (TTL 15 menit) beserta kode 8 karakter.
func (s *Service) CreateDevice(ctx context.Context, in DeviceCreate) (DeviceCreated, error) {
	var fields []FieldError
	ev, ok := NormalizeUUID(in.EventRef)
	if !ok {
		fields = append(fields, FieldError{"event_ref", "Harus UUID."})
	}
	label := strings.TrimSpace(in.Label)
	if n := utf8.RuneCountInString(label); n < 2 || n > 40 {
		fields = append(fields, FieldError{"label", "Wajib 2 sampai 40 karakter."})
	}
	if in.ValidFrom.IsZero() {
		fields = append(fields, FieldError{"valid_from", "Wajib diisi (RFC 3339)."})
	}
	if in.ValidUntil.IsZero() {
		fields = append(fields, FieldError{"valid_until", "Wajib diisi (RFC 3339)."})
	}
	if len(fields) > 0 {
		return DeviceCreated{}, badRequest(fields...)
	}
	now := s.now()
	if !in.ValidUntil.After(in.ValidFrom) {
		return DeviceCreated{}, newErr(http.StatusUnprocessableEntity, "INVALID_WINDOW", "valid_until harus setelah valid_from.")
	}
	if !in.ValidUntil.After(now) {
		return DeviceCreated{}, newErr(http.StatusUnprocessableEntity, "WINDOW_PASSED", "Jendela tugas perangkat sudah lewat.")
	}

	var out DeviceCreated
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		token, _, err := codes.NewToken(32)
		if err != nil {
			return DeviceCreated{}, err
		}
		code, err := codes.NewShortCode()
		if err != nil {
			return DeviceCreated{}, err
		}
		expires := now.Add(EnrollTTL)
		lastErr = s.inTx(ctx, func(tx pgx.Tx) error {
			d, err := scanDevice(tx.QueryRow(ctx, `
				INSERT INTO devices (event_ref, label, valid_from, valid_until, created_at)
				VALUES ($1, $2, $3, $4, $5)
				RETURNING `+deviceColumns, ev, label, in.ValidFrom, in.ValidUntil, now))
			if err != nil {
				return fmt.Errorf("simpan perangkat: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO enroll_tokens (device_id, token_hash, code_hash, expires_at, created_at)
				VALUES ($1, $2, $3, $4, $5)`,
				d.ID, codes.HashString(token), codes.HashString(code), expires, now); err != nil {
				return err
			}
			out = DeviceCreated{Device: d.View(now), EnrollToken: token, EnrollCode: code, EnrollExpiresAt: expires}
			return nil
		})
		if c, _ := pgCode(lastErr); c == "23505" {
			continue // tabrakan kode pemasangan (sangat jarang): bangkitkan ulang
		}
		break
	}
	if lastErr != nil {
		return DeviceCreated{}, fmt.Errorf("buat perangkat: %w", lastErr)
	}
	return out, nil
}

// DeviceList adalah balasan GET /devices.
type DeviceList struct {
	Items      []DeviceView `json:"items"`
	Pagination Pagination   `json:"pagination"`
}

// ListDevices mengembalikan perangkat terbaru dulu, dengan filter opsional.
func (s *Service) ListDevices(ctx context.Context, eventRef, status, cursor string, limit int) (DeviceList, error) {
	now := s.now()
	limit = clampLimit(limit, 50, 200)
	args := []any{now}
	where := []string{"TRUE"}
	if eventRef != "" {
		ev, ok := NormalizeUUID(eventRef)
		if !ok {
			return DeviceList{}, badRequest(FieldError{"event_ref", "Harus UUID."})
		}
		args = append(args, ev)
		where = append(where, fmt.Sprintf("event_ref = $%d", len(args)))
	}
	switch status {
	case "":
	case DeviceRevoked:
		where = append(where, "revoked_at IS NOT NULL")
	case DeviceExpired:
		where = append(where, "revoked_at IS NULL AND valid_until <= $1")
	case DevicePendingEnroll:
		where = append(where, "revoked_at IS NULL AND valid_until > $1 AND key_hash IS NULL")
	case DeviceActive:
		where = append(where, "revoked_at IS NULL AND valid_until > $1 AND key_hash IS NOT NULL")
	default:
		return DeviceList{}, badRequest(FieldError{"status", "Harus pending_enroll, active, revoked, atau expired."})
	}
	cur, ok := decodeCursor(cursor)
	if !ok {
		return DeviceList{}, badRequest(FieldError{"cursor", "Cursor tidak valid."})
	}
	if cur != nil {
		args = append(args, cur.At, cur.ID)
		where = append(where, fmt.Sprintf("(created_at, id) < ($%d, $%d::uuid)", len(args)-1, len(args)))
	}
	args = append(args, limit+1)
	q := `SELECT ` + deviceColumns + ` FROM devices WHERE $1::timestamptz IS NOT NULL AND ` + strings.Join(where, " AND ") +
		fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return DeviceList{}, fmt.Errorf("daftar perangkat: %w", err)
	}
	defer rows.Close()
	var devs []Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return DeviceList{}, fmt.Errorf("baca perangkat: %w", err)
		}
		devs = append(devs, d)
	}
	if err := rows.Err(); err != nil {
		return DeviceList{}, fmt.Errorf("daftar perangkat: %w", err)
	}
	out := DeviceList{Items: []DeviceView{}, Pagination: Pagination{Limit: limit}}
	if len(devs) > limit {
		devs = devs[:limit]
		last := devs[limit-1]
		next := encodeCursor(last.CreatedAt, last.ID)
		out.Pagination.NextCursor = &next
	}
	for _, d := range devs {
		out.Items = append(out.Items, d.View(now))
	}
	return out, nil
}

// RevokeDevice mencabut perangkat seketika (idempoten).
func (s *Service) RevokeDevice(ctx context.Context, deviceID string) error {
	id, ok := NormalizeUUID(deviceID)
	if !ok {
		return notFound("Perangkat tidak ditemukan.")
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE devices SET revoked_at = COALESCE(revoked_at, $2) WHERE id = $1`, id, s.now())
	if err != nil {
		return fmt.Errorf("cabut perangkat: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return notFound("Perangkat tidak ditemukan.")
	}
	return nil
}

// EnrollInput adalah body POST /devices/enroll (isi salah satu).
type EnrollInput struct {
	EnrollToken *string `json:"enroll_token"`
	EnrollCode  *string `json:"enroll_code"`
}

// EnrollResult adalah balasan POST /devices/enroll.
type EnrollResult struct {
	DeviceID   string    `json:"device_id"`
	DeviceKey  string    `json:"device_key"`
	EventRef   string    `json:"event_ref"`
	Label      string    `json:"label"`
	ValidFrom  time.Time `json:"valid_from"`
	ValidUntil time.Time `json:"valid_until"`
}

var (
	errEnrollInvalid = newErr(http.StatusUnauthorized, "ENROLL_INVALID", "Token atau kode pemasangan tidak dikenal. Minta kode baru ke panitia.")
	errEnrollExpired = newErr(http.StatusUnauthorized, "ENROLL_EXPIRED", "Token pemasangan sudah kedaluwarsa. Minta kode baru ke panitia.")
	errEnrollUsed    = newErr(http.StatusConflict, "ENROLL_USED", "Token pemasangan sudah dipakai. Minta kode baru ke panitia.")
	errDeviceRevoked = newErr(http.StatusUnauthorized, "DEVICE_REVOKED", "Perangkat ini sudah dicabut panitia.")
	errDeviceExpired = newErr(http.StatusUnauthorized, "DEVICE_EXPIRED", "Masa tugas perangkat ini sudah berakhir.")
	errDeviceKey     = newErr(http.StatusUnauthorized, "DEVICE_KEY_INVALID", "Kunci perangkat tidak dikenal. Pasang ulang perangkat ini.")
)

// IsEnrollFailure melaporkan apakah err adalah kegagalan pemasangan yang
// dihitung pembatas percobaan per IP.
func IsEnrollFailure(err error) bool {
	e, ok := AsError(err)
	return ok && (e.Status == http.StatusUnauthorized || e.Status == http.StatusConflict)
}

// Enroll menukar token/kode pemasangan sekali pakai dengan token perangkat
// 32 byte. Server hanya menyimpan sha256 token perangkat.
func (s *Service) Enroll(ctx context.Context, in EnrollInput) (EnrollResult, error) {
	hasToken := in.EnrollToken != nil && *in.EnrollToken != ""
	hasCode := in.EnrollCode != nil && *in.EnrollCode != ""
	if hasToken == hasCode {
		return EnrollResult{}, badRequest(FieldError{"enroll_token", "Isi salah satu: enroll_token atau enroll_code."})
	}
	var col string
	var h []byte
	if hasToken {
		if len(*in.EnrollToken) < 16 || len(*in.EnrollToken) > 256 {
			return EnrollResult{}, badRequest(FieldError{"enroll_token", "Format token tidak valid."})
		}
		col, h = "token_hash", codes.HashString(strings.TrimSpace(*in.EnrollToken))
	} else {
		code, err := codes.NormalizeShortCode(*in.EnrollCode)
		if err != nil {
			return EnrollResult{}, badRequest(FieldError{"enroll_code", "Kode pemasangan harus 8 karakter."})
		}
		col, h = "code_hash", codes.HashString(code)
	}
	now := s.now()
	var out EnrollResult
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var tokenID string
		var expires time.Time
		var usedAt *time.Time
		var d Device
		err := tx.QueryRow(ctx, `
			SELECT t.id::text, t.expires_at, t.used_at,
			       d.id::text, d.event_ref, d.label, d.valid_from, d.valid_until, d.key_hash IS NOT NULL, d.revoked_at, d.last_seen_at, d.created_at
			FROM enroll_tokens t JOIN devices d ON d.id = t.device_id
			WHERE t.`+col+` = $1
			FOR UPDATE OF t, d`, h).Scan(&tokenID, &expires, &usedAt,
			&d.ID, &d.EventRef, &d.Label, &d.ValidFrom, &d.ValidUntil, &d.Enrolled, &d.RevokedAt, &d.LastSeenAt, &d.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return errEnrollInvalid
		}
		if err != nil {
			return fmt.Errorf("cari token pemasangan: %w", err)
		}
		switch {
		case usedAt != nil || d.Enrolled:
			return errEnrollUsed
		case !now.Before(expires):
			return errEnrollExpired
		case d.RevokedAt != nil:
			return errDeviceRevoked
		case !now.Before(d.ValidUntil):
			return errDeviceExpired
		}
		key, raw, err := codes.NewToken(deviceKeyBytes)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE devices SET key_hash = $2, enrolled_at = $3, last_seen_at = $3 WHERE id = $1`,
			d.ID, codes.Hash(raw), now); err != nil {
			return fmt.Errorf("aktifkan perangkat: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE enroll_tokens SET used_at = $2 WHERE id = $1`, tokenID, now); err != nil {
			return fmt.Errorf("tandai token: %w", err)
		}
		out = EnrollResult{
			DeviceID: d.ID, DeviceKey: key, EventRef: d.EventRef, Label: d.Label,
			ValidFrom: d.ValidFrom.UTC(), ValidUntil: d.ValidUntil.UTC(),
		}
		return nil
	})
	if err != nil {
		return EnrollResult{}, err
	}
	return out, nil
}

// AuthenticateDevice memverifikasi X-Device-Key (base64url 32 byte).
func (s *Service) AuthenticateDevice(ctx context.Context, key string) (Device, error) {
	raw, err := codes.DecodeToken(key, deviceKeyBytes)
	if err != nil {
		return Device{}, errDeviceKey
	}
	h := codes.Hash(raw)
	var stored []byte
	var d Device
	err = s.Pool.QueryRow(ctx, `SELECT key_hash, `+deviceColumns+` FROM devices WHERE key_hash = $1`, h).
		Scan(&stored, &d.ID, &d.EventRef, &d.Label, &d.ValidFrom, &d.ValidUntil, &d.Enrolled, &d.RevokedAt, &d.LastSeenAt, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, errDeviceKey
	}
	if err != nil {
		return Device{}, fmt.Errorf("autentikasi perangkat: %w", err)
	}
	if subtle.ConstantTimeCompare(stored, h) != 1 {
		return Device{}, errDeviceKey
	}
	now := s.now()
	if d.RevokedAt != nil {
		return Device{}, errDeviceRevoked
	}
	if now.After(d.ValidUntil.Add(DeviceGrace)) {
		return Device{}, errDeviceExpired
	}
	if d.LastSeenAt == nil || now.Sub(*d.LastSeenAt) > 10*time.Second {
		if _, err := s.Pool.Exec(ctx, `UPDATE devices SET last_seen_at = $2 WHERE id = $1`, d.ID, now); err != nil {
			s.Logger.Warn("gagal memperbarui last_seen_at", "error", err.Error())
		}
	}
	return d, nil
}
