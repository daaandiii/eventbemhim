// Package admin berisi rute administrasi identitas: daftar pengguna, org,
// anggota org, dan permintaan hak subjek (DSR, UU PDP). Semua rute ber-policy
// Admin (admin efektif) dan setiap akses, termasuk baca, dicatat di audit
// (akses admin lintas org). Pemilik: A2-auth. Rute admin lain (system/health,
// queues, audit) milik paket ops/auditapi.
package admin

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

const (
	defaultLimit = 50
	maxLimit     = 200
	source       = "panel"
)

type handler struct {
	db       *db.DB
	admins   []string
	log      *slog.Logger
	now      func() time.Time
	subjects *registration.Subjects // ekspor/hapus atas nama subjek (logika /me/export, /me/erase)
}

// Register mendaftarkan rute admin identitas dan permintaan hak subjek.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &handler{db: d.DB, admins: d.Cfg.AdminEmails, log: d.Log, now: time.Now, subjects: registration.NewSubjects(d)}
	if h.log == nil {
		h.log = slog.Default()
	}
	if d.Clock != nil {
		h.now = d.Clock.Now
	}
	r.Handle(http.MethodGet, "/admin/users", httpx.Admin, h.ready(h.listUsers))
	r.Handle(http.MethodGet, "/admin/orgs", httpx.Admin, h.ready(h.listOrgs))
	r.Handle(http.MethodPost, "/admin/orgs", httpx.Admin, h.ready(h.createOrg))
	r.Handle(http.MethodGet, "/admin/orgs/{orgID}/members", httpx.Admin, h.ready(h.listMembers))
	r.Handle(http.MethodPost, "/admin/orgs/{orgID}/members", httpx.Admin, h.ready(h.addMember))
	r.Handle(http.MethodDelete, "/admin/orgs/{orgID}/members/{userID}", httpx.Admin, h.ready(h.removeMember))
	r.Handle(http.MethodGet, "/admin/dsr-requests", httpx.Admin, h.ready(h.listDSR))
	r.Handle(http.MethodPost, "/admin/dsr-requests", httpx.Admin, h.ready(h.createDSR))
	r.Handle(http.MethodGet, "/admin/dsr-requests/{dsrID}", httpx.Admin, h.ready(h.getDSR))
	r.Handle(http.MethodPatch, "/admin/dsr-requests/{dsrID}", httpx.Admin, h.ready(h.updateDSR))
	r.Handle(http.MethodGet, "/admin/dsr-requests/{dsrID}/export", httpx.Admin, h.ready(h.exportDSR))
	r.Handle(http.MethodPost, "/admin/dsr-requests/{dsrID}/erase", httpx.Admin, h.ready(h.eraseDSR))
}

func (h *handler) ready(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.db == nil || h.db.Pool == nil {
			httpx.Problem(w, r, http.StatusServiceUnavailable, "UNAVAILABLE", "Layanan sedang tidak tersedia. Silakan coba lagi nanti.")
			return
		}
		fn(w, r)
	}
}

func (h *handler) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.log.Error("admin: "+op, slog.String("error", err.Error()), slog.String("request_id", reqctx.RequestID(r.Context())))
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server. Silakan coba lagi.")
}

// entry membuat entri audit dengan pelaku admin dari context.
func entry(ctx context.Context, action string, details map[string]any) audit.Entry {
	e := audit.Entry{ActorType: "admin", SourceSystem: source, Action: action, Details: details}
	if a, ok := reqctx.ActorFrom(ctx); ok && a.Type != "" {
		e.ActorType, e.ActorID = a.Type, a.ID
	}
	return e
}

type pagination struct {
	NextCursor *string `json:"next_cursor"`
	Limit      int     `json:"limit"`
	Total      *int    `json:"total"`
}

// cursor keyset (created_at DESC, id DESC) disandikan base64url("RFC3339Nano|uuid").
type cursor struct {
	At time.Time
	ID string
}

func encodeCursor(at time.Time, id string) *string {
	s := base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id))
	return &s
}

func decodeCursor(raw string) (*cursor, bool) {
	if raw == "" {
		return nil, true
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, false
	}
	ts, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return nil, false
	}
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return nil, false
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil, false
	}
	return &cursor{At: at, ID: id}, true
}

func parseLimit(raw string) (int, bool) {
	if raw == "" {
		return defaultLimit, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxLimit {
		return 0, false
	}
	return n, true
}

type userView struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	FullName      string     `json:"full_name"`
	NPM           *string    `json:"npm"`
	Role          string     `json:"role"`
	EmailVerified bool       `json:"email_verified"`
	HasPassword   bool       `json:"has_password"`
	GoogleLinked  bool       `json:"google_linked"`
	IsDemo        bool       `json:"is_demo"`
	CreatedAt     time.Time  `json:"created_at"`
	ErasedAt      *time.Time `json:"erased_at"`
}

func (h *handler) adminList() []string {
	out := make([]string, 0, len(h.admins))
	for _, a := range h.admins {
		out = append(out, strings.ToLower(strings.TrimSpace(a)))
	}
	return out
}

// listUsers: filter q (email/nama) dan role efektif (admin = email di
// ADMIN_EMAILS dan terverifikasi).
func (h *handler) listUsers(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	limit, ok := parseLimit(qs.Get("limit"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_LIMIT", "Parameter limit harus 1 sampai 200.")
		return
	}
	cur, ok := decodeCursor(qs.Get("cursor"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_CURSOR", "Parameter cursor tidak valid.")
		return
	}
	q := strings.TrimSpace(qs.Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Kata kunci pencarian maksimal 100 karakter.")
		return
	}
	role := qs.Get("role")
	if role != "" && role != "participant" && role != "admin" {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_ROLE", "Parameter role harus participant atau admin.")
		return
	}
	var curAt *time.Time
	var curID *string
	if cur != nil {
		curAt, curID = &cur.At, &cur.ID
	}
	pattern := ""
	if q != "" {
		pattern = "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
	}
	ctx := r.Context()
	admins := h.adminList()
	items := []userView{}
	var next *string
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		rows, err := tx.Query(ctx, `SELECT u.id::text, u.email::text, u.full_name, u.npm,
			u.email_verified_at IS NOT NULL, u.password_hash IS NOT NULL,
			EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.provider = 'google'),
			u.is_demo, u.created_at, u.erased_at
			FROM users u
			WHERE ($1 = '' OR u.email::text ILIKE $1 OR u.full_name ILIKE $1)
			  AND ($2 = '' OR ($2 = 'admin') = (u.email_verified_at IS NOT NULL AND lower(u.email::text) = ANY($3::text[])))
			  AND ($4::timestamptz IS NULL OR (u.created_at, u.id) < ($4::timestamptz, $5::uuid))
			ORDER BY u.created_at DESC, u.id DESC
			LIMIT $6`, pattern, role, admins, curAt, curID, limit+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v userView
			if err := rows.Scan(&v.ID, &v.Email, &v.FullName, &v.NPM, &v.EmailVerified, &v.HasPassword,
				&v.GoogleLinked, &v.IsDemo, &v.CreatedAt, &v.ErasedAt); err != nil {
				return err
			}
			v.Role = "participant"
			if v.EmailVerified && contains(admins, strings.ToLower(v.Email)) {
				v.Role = "admin"
			}
			items = append(items, v)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(items) > limit {
			last := items[limit-1]
			next = encodeCursor(last.CreatedAt, last.ID)
			items = items[:limit]
		}
		tx.Audit(entry(ctx, "admin.users.listed", map[string]any{"filter_q": q != "", "role": role, "count": len(items)}))
		return nil
	})
	if err != nil {
		h.internalError(w, r, "list users", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "pagination": pagination{NextCursor: next, Limit: limit}})
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

type orgView struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	ShortCode   string    `json:"short_code"`
	LogoURL     *string   `json:"logo_url"`
	MemberCount int       `json:"member_count"`
	CreatedAt   time.Time `json:"created_at"`
}

func (h *handler) listOrgs(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	limit, ok := parseLimit(qs.Get("limit"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_LIMIT", "Parameter limit harus 1 sampai 200.")
		return
	}
	cur, ok := decodeCursor(qs.Get("cursor"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_CURSOR", "Parameter cursor tidak valid.")
		return
	}
	var curAt *time.Time
	var curID *string
	if cur != nil {
		curAt, curID = &cur.At, &cur.ID
	}
	ctx := r.Context()
	items := []orgView{}
	var next *string
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		rows, err := tx.Query(ctx, `SELECT o.id::text, o.slug::text, o.name, o.short_code, o.logo,
			(SELECT count(*) FROM org_members m WHERE m.org_id = o.id)::int, o.created_at
			FROM organizations o
			WHERE ($1::timestamptz IS NULL OR (o.created_at, o.id) < ($1::timestamptz, $2::uuid))
			ORDER BY o.created_at DESC, o.id DESC LIMIT $3`, curAt, curID, limit+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v orgView
			if err := rows.Scan(&v.ID, &v.Slug, &v.Name, &v.ShortCode, &v.LogoURL, &v.MemberCount, &v.CreatedAt); err != nil {
				return err
			}
			items = append(items, v)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(items) > limit {
			last := items[limit-1]
			next = encodeCursor(last.CreatedAt, last.ID)
			items = items[:limit]
		}
		tx.Audit(entry(ctx, "admin.orgs.listed", map[string]any{"count": len(items)}))
		return nil
	})
	if err != nil {
		h.internalError(w, r, "list orgs", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "pagination": pagination{NextCursor: next, Limit: limit}})
}

var (
	slugRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)
	shortCodeRe = regexp.MustCompile(`^[A-Z0-9]{2,12}$`)
)

type orgCreate struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	ShortCode string `json:"short_code"`
}

func (h *handler) createOrg(w http.ResponseWriter, r *http.Request) {
	var req orgCreate
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	slug := strings.TrimSpace(req.Slug)
	name := strings.Join(strings.Fields(req.Name), " ")
	code := strings.TrimSpace(req.ShortCode)
	if !slugRe.MatchString(slug) {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_SLUG", "Slug hanya boleh huruf kecil, angka, dan tanda hubung (2 sampai 40 karakter).")
		return
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > 120 {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_NAME", "Nama org harus 1 sampai 120 karakter.")
		return
	}
	if !shortCodeRe.MatchString(code) {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_SHORT_CODE", "Kode singkat hanya boleh huruf kapital dan angka (2 sampai 12 karakter).")
		return
	}
	ctx := r.Context()
	var v orgView
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		now := h.now()
		if err := tx.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4) RETURNING id::text, slug::text, name, short_code, logo, created_at`,
			slug, name, code, now).Scan(&v.ID, &v.Slug, &v.Name, &v.ShortCode, &v.LogoURL, &v.CreatedAt); err != nil {
			return err
		}
		oid, _ := uuid.Parse(v.ID)
		e := entry(ctx, "admin.org.created", map[string]any{"slug": slug, "short_code": code})
		e.EntityType, e.EntityID, e.OrgID = "organization", v.ID, &oid
		tx.Audit(e)
		return nil
	})
	if isUniqueViolation(err) {
		httpx.Problem(w, r, http.StatusConflict, "ORG_EXISTS", "Slug atau kode singkat sudah dipakai org lain.")
		return
	}
	if err != nil {
		h.internalError(w, r, "create org", err)
		return
	}
	httpx.JSON(w, http.StatusCreated, v)
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

type memberView struct {
	OrgID    string    `json:"org_id"`
	UserID   string    `json:"user_id"`
	Email    string    `json:"email"`
	FullName string    `json:"full_name"`
	AddedBy  *string   `json:"added_by"`
	AddedAt  time.Time `json:"added_at"`
}

var errOrgNotFound = errors.New("org tidak ditemukan")

func orgParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "orgID"))
	return id, err == nil
}

func orgExists(ctx context.Context, tx *db.Tx, orgID uuid.UUID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM organizations WHERE id = $1::uuid)`, orgID.String()).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errOrgNotFound
	}
	return nil
}

func orgNotFound(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
}

func (h *handler) listMembers(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgParam(r)
	if !ok {
		orgNotFound(w, r)
		return
	}
	ctx := r.Context()
	items := []memberView{}
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		if err := orgExists(ctx, tx, orgID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT m.org_id::text, m.user_id::text, u.email::text, u.full_name, m.added_by::text, m.added_at
			FROM org_members m JOIN users u ON u.id = m.user_id
			WHERE m.org_id = $1::uuid ORDER BY m.added_at, m.user_id`, orgID.String())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v memberView
			if err := rows.Scan(&v.OrgID, &v.UserID, &v.Email, &v.FullName, &v.AddedBy, &v.AddedAt); err != nil {
				return err
			}
			items = append(items, v)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		e := entry(ctx, "admin.org_members.listed", map[string]any{"count": len(items)})
		e.EntityType, e.EntityID, e.OrgID = "organization", orgID.String(), &orgID
		tx.Audit(e)
		return nil
	})
	if errors.Is(err, errOrgNotFound) {
		orgNotFound(w, r)
		return
	}
	if err != nil {
		h.internalError(w, r, "list members", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "pagination": pagination{Limit: max(len(items), 1)}})
}

type memberCreate struct {
	Email string `json:"email"`
}

var (
	errUserNotEligible = errors.New("pengguna tidak memenuhi syarat")
	errAlreadyMember   = errors.New("sudah anggota")
)

func (h *handler) addMember(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgParam(r)
	if !ok {
		orgNotFound(w, r)
		return
	}
	var req memberCreate
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || len(email) > 254 || !strings.Contains(email, "@") {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_EMAIL", "Format email tidak valid.")
		return
	}
	ctx := r.Context()
	actor, _ := reqctx.ActorFrom(ctx)
	var v memberView
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		if err := orgExists(ctx, tx, orgID); err != nil {
			return err
		}
		var userText, fullName, emailOut string
		err := tx.QueryRow(ctx, `SELECT id::text, full_name, email::text FROM users
			WHERE email = $1 AND erased_at IS NULL AND email_verified_at IS NOT NULL`, email).Scan(&userText, &fullName, &emailOut)
		if errors.Is(err, pgx.ErrNoRows) {
			return errUserNotEligible
		}
		if err != nil {
			return err
		}
		var addedBy any
		if _, perr := uuid.Parse(actor.ID); perr == nil {
			addedBy = actor.ID
		}
		err = tx.QueryRow(ctx, `INSERT INTO org_members (org_id, user_id, added_by, added_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4) ON CONFLICT DO NOTHING
			RETURNING org_id::text, user_id::text, added_by::text, added_at`,
			orgID.String(), userText, addedBy, h.now()).Scan(&v.OrgID, &v.UserID, &v.AddedBy, &v.AddedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return errAlreadyMember
		}
		if err != nil {
			return err
		}
		v.Email, v.FullName = emailOut, fullName
		uid, _ := uuid.Parse(userText)
		e := entry(ctx, "admin.org_member.added", nil)
		e.EntityType, e.EntityID, e.OrgID, e.SubjectUserID = "org_member", orgID.String()+"/"+userText, &orgID, &uid
		tx.Audit(e)
		return nil
	})
	switch {
	case errors.Is(err, errOrgNotFound):
		orgNotFound(w, r)
	case errors.Is(err, errUserNotEligible):
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "USER_NOT_ELIGIBLE", "Pengguna dengan email tersebut belum terdaftar atau belum memverifikasi email.")
	case errors.Is(err, errAlreadyMember):
		httpx.Problem(w, r, http.StatusConflict, "ALREADY_MEMBER", "Pengguna sudah menjadi anggota org ini.")
	case err != nil:
		h.internalError(w, r, "add member", err)
	default:
		httpx.JSON(w, http.StatusCreated, v)
	}
}

var errNotMember = errors.New("bukan anggota")

func (h *handler) removeMember(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgParam(r)
	if !ok {
		orgNotFound(w, r)
		return
	}
	userID, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Anggota tidak ditemukan.")
		return
	}
	ctx := r.Context()
	err = h.db.InTx(ctx, func(tx *db.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM org_members WHERE org_id = $1::uuid AND user_id = $2::uuid`, orgID.String(), userID.String())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotMember
		}
		e := entry(ctx, "admin.org_member.removed", nil)
		e.EntityType, e.EntityID, e.OrgID, e.SubjectUserID = "org_member", orgID.String()+"/"+userID.String(), &orgID, &userID
		tx.Audit(e)
		return nil
	})
	if errors.Is(err, errNotMember) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Anggota tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "remove member", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
