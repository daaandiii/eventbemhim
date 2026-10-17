package org

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Kelola anggota org oleh ketua (BL-60). Invarian: org yang punya anggota
// selalu punya minimal satu ketua (409 LAST_KETUA). Setiap perubahan
// mengunci baris organizations (FOR UPDATE) sehingga dua ketua yang saling
// menurunkan/mengeluarkan bersamaan diserialkan dan salah satunya ditolak.

// Member adalah anggota org beserta perannya (skema OrgMember).
type Member struct {
	OrgID    string    `json:"org_id"`
	UserID   string    `json:"user_id"`
	Email    string    `json:"email"`
	FullName string    `json:"full_name"`
	Role     string    `json:"role"`
	AddedBy  *string   `json:"added_by"`
	AddedAt  time.Time `json:"added_at"`
}

// Galat kelola anggota (dipetakan ke problem oleh WriteMemberError).
var (
	ErrUserNotEligible = errors.New("pengguna tidak memenuhi syarat")
	ErrAlreadyMember   = errors.New("sudah anggota")
	ErrNotMember       = errors.New("bukan anggota")
	ErrLastKetua       = errors.New("ketua terakhir")
)

// Tx adalah subset db.Tx yang dipakai operasi anggota.
type Tx interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// LockOrg mengunci baris org (FOR UPDATE); ErrNotFound bila tidak ada.
func LockOrg(ctx context.Context, tx Tx, orgID uuid.UUID) error {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM organizations WHERE id = $1::uuid FOR UPDATE`, orgID.String()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// KetuaCount menghitung ketua org.
func KetuaCount(ctx context.Context, tx Tx, orgID uuid.UUID) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*)::int FROM org_members WHERE org_id = $1::uuid AND role = 'ketua'`, orgID.String()).Scan(&n)
	return n, err
}

const memberCols = `m.org_id::text, m.user_id::text, u.email::text, u.full_name, m.role, m.added_by::text, m.added_at`

func scanMember(row pgx.Row) (Member, error) {
	var v Member
	err := row.Scan(&v.OrgID, &v.UserID, &v.Email, &v.FullName, &v.Role, &v.AddedBy, &v.AddedAt)
	return v, err
}

// ListMembers memuat anggota org (urut peran lalu waktu bergabung).
func ListMembers(ctx context.Context, tx Tx, orgID uuid.UUID) ([]Member, error) {
	rows, err := tx.Query(ctx, `SELECT `+memberCols+`
		FROM org_members m JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1::uuid
		ORDER BY array_position(ARRAY['ketua','bendahara','sekretaris','gerbang','anggota'], m.role), m.added_at, m.user_id`,
		orgID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Member{}
	for rows.Next() {
		v, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func getMember(ctx context.Context, tx Tx, orgID, userID uuid.UUID, lock bool) (Member, error) {
	q := `SELECT ` + memberCols + ` FROM org_members m JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1::uuid AND m.user_id = $2::uuid`
	if lock {
		q += ` FOR UPDATE OF m`
	}
	v, err := scanMember(tx.QueryRow(ctx, q, orgID.String(), userID.String()))
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrNotMember
	}
	return v, err
}

// AddMember menambahkan akun terverifikasi (berdasarkan email) sebagai anggota.
// Pemanggil sudah mengunci org (LockOrg).
func AddMember(ctx context.Context, tx Tx, orgID uuid.UUID, email string, role httpx.Role, addedBy *uuid.UUID, now time.Time) (Member, error) {
	var userText string
	err := tx.QueryRow(ctx, `SELECT id::text FROM users
		WHERE email = $1 AND erased_at IS NULL AND email_verified_at IS NOT NULL`, email).Scan(&userText)
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrUserNotEligible
	}
	if err != nil {
		return Member{}, err
	}
	var by any
	if addedBy != nil {
		by = addedBy.String()
	}
	var inserted string
	err = tx.QueryRow(ctx, `INSERT INTO org_members (org_id, user_id, added_by, added_at, role)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5) ON CONFLICT DO NOTHING RETURNING user_id::text`,
		orgID.String(), userText, by, now, string(role)).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrAlreadyMember
	}
	if err != nil {
		return Member{}, err
	}
	uid, err := uuid.Parse(userText)
	if err != nil {
		return Member{}, err
	}
	return getMember(ctx, tx, orgID, uid, false)
}

// NormalizeEmail merapikan email isian; "" bila formatnya tidak valid.
func NormalizeEmail(s string) string {
	email := strings.ToLower(strings.TrimSpace(s))
	if email == "" || len(email) > 254 || !strings.Contains(email, "@") {
		return ""
	}
	return email
}

type membersHandler struct{ d deps.Deps }

func (h *membersHandler) ready(w http.ResponseWriter, r *http.Request) bool {
	if h.d.DB == nil {
		httpx.Problem(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Layanan sedang tidak tersedia. Silakan coba lagi.")
		return false
	}
	return true
}

func (h *membersHandler) now() time.Time {
	if h.d.Clock != nil {
		return h.d.Clock.Now()
	}
	return time.Now()
}

func (h *membersHandler) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	if h.d.Log != nil {
		h.d.Log.ErrorContext(r.Context(), "org members: "+op, "err", err)
	}
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server. Silakan coba lagi.")
}

// WriteMemberError memetakan galat anggota ke problem; false bila bukan galat anggota.
func WriteMemberError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
	case errors.Is(err, ErrNotMember):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Anggota tidak ditemukan.")
	case errors.Is(err, ErrUserNotEligible):
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "USER_NOT_ELIGIBLE", "Pengguna dengan email tersebut belum terdaftar atau belum memverifikasi email.")
	case errors.Is(err, ErrAlreadyMember):
		httpx.Problem(w, r, http.StatusConflict, "ALREADY_MEMBER", "Pengguna sudah menjadi anggota organisasi ini.")
	case errors.Is(err, ErrLastKetua):
		httpx.Problem(w, r, http.StatusConflict, "LAST_KETUA", "Organisasi wajib memiliki minimal satu ketua. Tetapkan ketua lain terlebih dahulu.")
	default:
		return false
	}
	return true
}

func invalidRole(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_ROLE", "Pilih peran: ketua, bendahara, sekretaris, gerbang, atau anggota.")
}

func orgIDParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "orgID"))
	return id, err == nil
}

// actor mengembalikan aktor audit dan ID pengguna pelaku (nil bila bukan UUID).
func actor(ctx context.Context) (string, string, *uuid.UUID) {
	a, _ := reqctx.ActorFrom(ctx)
	typ := a.Type
	if typ == "" {
		typ = "user"
	}
	if id, err := uuid.Parse(a.ID); err == nil {
		return typ, a.ID, &id
	}
	return typ, a.ID, nil
}

func memberEntry(ctx context.Context, action string, orgID, userID uuid.UUID, details map[string]any) audit.Entry {
	typ, id, _ := actor(ctx)
	oid, uid := orgID, userID
	return audit.Entry{ActorType: typ, ActorID: id, SourceSystem: "panel", Action: action,
		EntityType: "org_member", EntityID: orgID.String() + "/" + userID.String(),
		OrgID: &oid, SubjectUserID: &uid, Details: details}
}

func (h *membersHandler) list(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	orgID, ok := orgIDParam(r)
	if !ok {
		WriteMemberError(w, r, ErrNotFound)
		return
	}
	var items []Member
	err := h.d.DB.InTx(r.Context(), func(tx *db.Tx) error {
		var err error
		items, err = ListMembers(r.Context(), tx, orgID)
		return err
	})
	if err != nil {
		h.internalError(w, r, "list", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items,
		"pagination": map[string]any{"next_cursor": nil, "limit": max(len(items), 1), "total": len(items)}})
}

type memberAddReq struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

func (h *membersHandler) add(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	orgID, ok := orgIDParam(r)
	if !ok {
		WriteMemberError(w, r, ErrNotFound)
		return
	}
	var req memberAddReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	email := NormalizeEmail(req.Email)
	if email == "" {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_EMAIL", "Format email tidak valid.")
		return
	}
	role, ok := httpx.ParseRole(req.Role)
	if !ok {
		invalidRole(w, r)
		return
	}
	ctx := r.Context()
	_, _, by := actor(ctx)
	var v Member
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		if err := LockOrg(ctx, tx, orgID); err != nil {
			return err
		}
		var err error
		if v, err = AddMember(ctx, tx, orgID, email, role, by, h.now()); err != nil {
			return err
		}
		uid, _ := uuid.Parse(v.UserID)
		tx.Audit(memberEntry(ctx, "org.member_added", orgID, uid, map[string]any{"role": string(role)}))
		return nil
	})
	if err != nil {
		if !WriteMemberError(w, r, err) {
			h.internalError(w, r, "add", err)
		}
		return
	}
	httpx.JSON(w, http.StatusCreated, v)
}

type memberRoleReq struct {
	Role string `json:"role"`
}

func userIDParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		WriteMemberError(w, r, ErrNotMember)
		return uuid.UUID{}, false
	}
	return id, true
}

func (h *membersHandler) updateRole(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	orgID, ok := orgIDParam(r)
	if !ok {
		WriteMemberError(w, r, ErrNotFound)
		return
	}
	userID, ok := userIDParam(w, r)
	if !ok {
		return
	}
	var req memberRoleReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	role, ok := httpx.ParseRole(req.Role)
	if !ok {
		invalidRole(w, r)
		return
	}
	ctx := r.Context()
	var v Member
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		if err := LockOrg(ctx, tx, orgID); err != nil {
			return err
		}
		cur, err := getMember(ctx, tx, orgID, userID, true)
		if err != nil {
			return err
		}
		if cur.Role == string(role) {
			v = cur
			return nil
		}
		if cur.Role == string(httpx.RoleKetua) {
			n, err := KetuaCount(ctx, tx, orgID)
			if err != nil {
				return err
			}
			if n <= 1 {
				return ErrLastKetua
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE org_members SET role = $3 WHERE org_id = $1::uuid AND user_id = $2::uuid`,
			orgID.String(), userID.String(), string(role)); err != nil {
			return err
		}
		tx.Audit(memberEntry(ctx, "org.member_role_changed", orgID, userID, map[string]any{"from": cur.Role, "to": string(role)}))
		v = cur
		v.Role = string(role)
		return nil
	})
	if err != nil {
		if !WriteMemberError(w, r, err) {
			h.internalError(w, r, "update role", err)
		}
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *membersHandler) remove(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	orgID, ok := orgIDParam(r)
	if !ok {
		WriteMemberError(w, r, ErrNotFound)
		return
	}
	userID, ok := userIDParam(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		if err := LockOrg(ctx, tx, orgID); err != nil {
			return err
		}
		cur, err := getMember(ctx, tx, orgID, userID, true)
		if err != nil {
			return err
		}
		if cur.Role == string(httpx.RoleKetua) {
			n, err := KetuaCount(ctx, tx, orgID)
			if err != nil {
				return err
			}
			if n <= 1 {
				return ErrLastKetua
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM org_members WHERE org_id = $1::uuid AND user_id = $2::uuid`,
			orgID.String(), userID.String()); err != nil {
			return err
		}
		tx.Audit(memberEntry(ctx, "org.member_removed", orgID, userID, map[string]any{"role": cur.Role}))
		return nil
	})
	if err != nil {
		if !WriteMemberError(w, r, err) {
			h.internalError(w, r, "remove", err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
