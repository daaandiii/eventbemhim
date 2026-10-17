package httpx

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// Role adalah peran panitia di satu org (kolom org_members.role, BL-60).
type Role string

// Peran panitia. Matriks rute per peran: docs/decisions/bl-60-rbac.md.
const (
	RoleKetua      Role = "ketua"
	RoleBendahara  Role = "bendahara"
	RoleSekretaris Role = "sekretaris"
	RoleGerbang    Role = "gerbang"
	RoleAnggota    Role = "anggota"
)

// Roles adalah semua peran, urut dari yang paling luas haknya.
var Roles = []Role{RoleKetua, RoleBendahara, RoleSekretaris, RoleGerbang, RoleAnggota}

// ParseRole memvalidasi teks peran.
func ParseRole(s string) (Role, bool) {
	for _, r := range Roles {
		if string(r) == s {
			return r, true
		}
	}
	return "", false
}

// Label adalah nama peran untuk pengguna.
func (r Role) Label() string {
	switch r {
	case RoleKetua:
		return "Ketua"
	case RoleBendahara:
		return "Bendahara"
	case RoleSekretaris:
		return "Sekretaris"
	case RoleGerbang:
		return "Gerbang"
	case RoleAnggota:
		return "Anggota"
	}
	return string(r)
}

// RoleSet adalah himpunan peran yang boleh memakai satu rute org.
type RoleSet uint8

func roleBit(r Role) RoleSet {
	for i, x := range Roles {
		if x == r {
			return 1 << i
		}
	}
	return 0
}

// OrgRole membangun himpunan peran untuk HandleOrg. Peran tidak dikenal panic.
func OrgRole(roles ...Role) RoleSet {
	var s RoleSet
	for _, r := range roles {
		b := roleBit(r)
		if b == 0 {
			panic("httpx: peran tidak dikenal " + string(r))
		}
		s |= b
	}
	return s
}

// AllRoles adalah himpunan semua peran (tampilan baca).
var AllRoles = OrgRole(Roles...)

// Has bernilai true bila r termasuk himpunan.
func (s RoleSet) Has(r Role) bool { b := roleBit(r); return b != 0 && s&b != 0 }

// List mengembalikan peran dalam himpunan (urut Roles).
func (s RoleSet) List() []Role {
	var out []Role
	for _, r := range Roles {
		if s.Has(r) {
			out = append(out, r)
		}
	}
	return out
}

func (s RoleSet) String() string {
	parts := make([]string, 0, len(Roles))
	for _, r := range s.List() {
		parts = append(parts, string(r))
	}
	return strings.Join(parts, ",")
}

// OrgAccess adalah hasil pemeriksaan keanggotaan org untuk request ini,
// diisi guard OrgMember (authn.RequireOrgMember) dan dibaca pemeriksa peran.
type OrgAccess struct {
	Role   Role // "" bila admin non-anggota
	Member bool
	Admin  bool // admin efektif: lolos semua peran
}

type orgAccessKey struct{}

// WithOrgAccess menyimpan OrgAccess di context.
func WithOrgAccess(ctx context.Context, a OrgAccess) context.Context {
	return context.WithValue(ctx, orgAccessKey{}, a)
}

// OrgAccessFrom mengambil OrgAccess dari context.
func OrgAccessFrom(ctx context.Context) (OrgAccess, bool) {
	a, ok := ctx.Value(orgAccessKey{}).(OrgAccess)
	return a, ok
}

// RequireRoles memeriksa peran org (setelah guard keanggotaan). Tanpa
// OrgAccess di context (guard tidak mengisi) request ditolak (fail-closed).
func RequireRoles(s RoleSet, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := OrgAccessFrom(r.Context())
		if ok && (a.Admin || (a.Member && s.Has(a.Role))) {
			next.ServeHTTP(w, r)
			return
		}
		detail := "Peran Anda di organisasi ini tidak mengizinkan tindakan ini. Hubungi ketua organisasi."
		if ok && a.Member && a.Role != "" {
			detail = fmt.Sprintf("Peran Anda di organisasi ini (%s) tidak mengizinkan tindakan ini. Hubungi ketua organisasi.", a.Role.Label())
		}
		Problem(w, r, http.StatusForbidden, "FORBIDDEN_ROLE", detail)
	})
}

// HandleOrg mendaftarkan rute panel org (policy OrgMember) dengan himpunan
// peran yang boleh memakainya. Himpunan kosong panic.
func (r *Registrar) HandleOrg(method, pattern string, roles RoleSet, h http.HandlerFunc) {
	if roles == 0 {
		panic(fmt.Sprintf("httpx: rute org %s %s tanpa peran", method, pattern))
	}
	r.handle(method, pattern, OrgMember, RequireRoles(roles, h))
	r.orgRoles[strings.ToUpper(method)+" "+fullPattern(pattern)] = roles
}

// OrgRolesOf mengembalikan himpunan peran rute org terdaftar.
func (r *Registrar) OrgRolesOf(method, fullRoute string) (RoleSet, bool) {
	s, ok := r.orgRoles[strings.ToUpper(method)+" "+fullRoute]
	return s, ok
}

// OrgRoutes mengembalikan semua rute org terdaftar ("METHOD /api/v1/...") beserta perannya.
func (r *Registrar) OrgRoutes() map[string]RoleSet {
	out := make(map[string]RoleSet, len(r.orgRoles))
	for k, v := range r.orgRoles {
		out[k] = v
	}
	return out
}

// KetuaGuard membungkus guard uji OrgMember agar request yang lolos
// membawa OrgAccess ketua (dipakai tes paket domain yang memalsukan guard
// keanggotaan). Guard produksi (authn.RequireOrgMember) mengisi OrgAccess sendiri.
func KetuaGuard(g Guard) Guard {
	return func(next http.Handler) http.Handler {
		return g(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := WithOrgAccess(r.Context(), OrgAccess{Role: RoleKetua, Member: true})
			next.ServeHTTP(w, r.WithContext(ctx))
		}))
	}
}
