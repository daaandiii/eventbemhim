// Package org berisi akses keanggotaan organisasi (tenant). Panitia = anggota
// org; RequireOrgMember (authn) memanggil Membership.IsMember per request.
// Pemilik: A2-auth.
package org

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

// Register mendaftarkan rute kelola anggota org (BL-60). Rute panel
// /orgs/{orgID}/... lain milik paket domain masing-masing.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &membersHandler{d: d}
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/members", httpx.AllRoles, h.list)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/members", httpx.OrgRole(httpx.RoleKetua), h.add)
	r.HandleOrg(http.MethodPatch, "/orgs/{orgID}/members/{userID}", httpx.OrgRole(httpx.RoleKetua), h.updateRole)
	r.HandleOrg(http.MethodDelete, "/orgs/{orgID}/members/{userID}", httpx.OrgRole(httpx.RoleKetua), h.remove)
}

// Querier adalah subset pgxpool.Pool/db.Tx yang dipakai paket ini.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// AuditFunc menulis satu entri audit di tx terpisah (db.DB.WriteAuditStandalone).
type AuditFunc func(ctx context.Context, e audit.Entry) error

// Membership mengimplementasi authn.OrgMembership dengan cek ke DB per
// request (tanpa cache, sehingga pencabutan anggota langsung berlaku).
type Membership struct {
	q     Querier
	audit AuditFunc
}

// NewMembership membuat Membership di atas DB aplikasi. Admin efektif yang
// bukan anggota boleh mengakses org yang ada, dan setiap akses itu diaudit
// (admin.cross_org_access); bila audit gagal, akses ditolak (fail-closed).
func NewMembership(d *db.DB) *Membership {
	return &Membership{q: d.Pool, audit: d.WriteAuditStandalone}
}

// NewMembershipWith membuat Membership di atas Querier apa pun. audit nil
// berarti admin non-anggota diperlakukan seperti pengguna lain (404).
func NewMembershipWith(q Querier, audit AuditFunc) *Membership {
	return &Membership{q: q, audit: audit}
}

// IsMember bernilai true bila userID anggota orgID, atau bila principal
// request adalah admin efektif (userID yang sama) dan org ada; akses admin
// lintas org itu dicatat di audit.
func (m *Membership) IsMember(ctx context.Context, orgID, userID uuid.UUID) (bool, error) {
	_, ok, err := m.MemberRole(ctx, orgID, userID)
	return ok, err
}

// MemberRole (authn.OrgRoleResolver) mengembalikan peran userID di orgID.
// Admin efektif non-anggota pada org yang ada mendapat member=true dengan
// role "" setelah aksesnya diaudit (admin.cross_org_access); audit gagal =
// akses ditolak (fail-closed).
func (m *Membership) MemberRole(ctx context.Context, orgID, userID uuid.UUID) (string, bool, error) {
	var role *string
	var exists bool
	err := m.q.QueryRow(ctx, `SELECT
		(SELECT role FROM org_members WHERE org_id = $1::uuid AND user_id = $2::uuid),
		EXISTS (SELECT 1 FROM organizations WHERE id = $1::uuid)`,
		orgID.String(), userID.String()).Scan(&role, &exists)
	if err != nil {
		return "", false, err
	}
	if role != nil {
		return *role, true, nil
	}
	p, ok := authn.PrincipalFrom(ctx)
	if !exists || m.audit == nil || !ok || !p.IsAdmin || p.UserID != userID {
		return "", false, nil
	}
	oid, uid := orgID, userID
	if err := m.audit(ctx, audit.Entry{
		ActorType: "admin", ActorID: userID.String(), SourceSystem: "panel", Action: "admin.cross_org_access",
		EntityType: "organization", EntityID: orgID.String(), SubjectUserID: &uid, OrgID: &oid,
	}); err != nil {
		return "", false, err
	}
	return "", true, nil
}

// Org adalah ringkasan organisasi.
type Org struct {
	ID        uuid.UUID
	Slug      string
	Name      string
	ShortCode string
	Logo      *string
	CreatedAt time.Time
}

// ErrNotFound dikembalikan Get bila org tidak ada.
var ErrNotFound = errors.New("org tidak ditemukan")

// Get memuat org berdasarkan id.
func Get(ctx context.Context, q Querier, orgID uuid.UUID) (Org, error) {
	var o Org
	var id string
	err := q.QueryRow(ctx, `SELECT id::text, slug::text, name, short_code, logo, created_at
		FROM organizations WHERE id = $1::uuid`, orgID.String()).
		Scan(&id, &o.Slug, &o.Name, &o.ShortCode, &o.Logo, &o.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Org{}, ErrNotFound
	}
	if err != nil {
		return Org{}, err
	}
	o.ID, err = uuid.Parse(id)
	return o, err
}
