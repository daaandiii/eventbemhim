package authn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

type roleMembership struct{ role string }

func (m roleMembership) IsMember(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return m.role != "", nil
}

func (m roleMembership) MemberRole(context.Context, uuid.UUID, uuid.UUID) (string, bool, error) {
	return m.role, m.role != "", nil
}

type plainMembership struct{}

func (plainMembership) IsMember(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func TestRequireOrgMemberSetsRole(t *testing.T) {
	orgID := uuid.NewV7()
	run := func(m OrgMembership, p *Principal) (httpx.OrgAccess, int) {
		var got httpx.OrgAccess
		r := chi.NewRouter()
		r.With(RequireOrgMember(m)).Get("/orgs/{orgID}", func(w http.ResponseWriter, r *http.Request) {
			got, _ = httpx.OrgAccessFrom(r.Context())
			w.WriteHeader(204)
		})
		req := httptest.NewRequest("GET", "/orgs/"+orgID.String(), nil)
		req = req.WithContext(WithPrincipal(req.Context(), p))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return got, w.Code
	}
	user := &Principal{UserID: uuid.NewV7()}
	if a, code := run(roleMembership{"bendahara"}, user); code != 204 || a.Role != httpx.RoleBendahara || !a.Member || a.Admin {
		t.Fatalf("bendahara: %d %+v", code, a)
	}
	if _, code := run(roleMembership{""}, user); code != 404 {
		t.Fatalf("non-anggota: %d", code)
	}
	admin := &Principal{UserID: uuid.NewV7(), IsAdmin: true}
	if a, code := run(roleMembership{"anggota"}, admin); code != 204 || !a.Admin {
		t.Fatalf("admin: %d %+v", code, a)
	}
	// Implementasi lama (hanya IsMember) diperlakukan sebagai ketua.
	if a, code := run(plainMembership{}, user); code != 204 || a.Role != httpx.RoleKetua {
		t.Fatalf("fallback: %d %+v", code, a)
	}
}
