package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// memberGuard meniru authn.RequireOrgMember: mengisi OrgAccess dari header uji.
func memberGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := r.Header.Get("X-Role")
		if role == "none" {
			Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
			return
		}
		pr, ok := ParseRole(role)
		a := OrgAccess{Role: pr, Member: ok, Admin: role == "admin"}
		next.ServeHTTP(w, r.WithContext(WithOrgAccess(r.Context(), a)))
	})
}

func TestOrgRoleSet(t *testing.T) {
	s := OrgRole(RoleKetua, RoleBendahara)
	if !s.Has(RoleKetua) || !s.Has(RoleBendahara) || s.Has(RoleAnggota) || s.String() != "ketua,bendahara" {
		t.Fatalf("set: %v", s)
	}
	if len(AllRoles.List()) != 5 {
		t.Fatal("AllRoles harus berisi 5 peran")
	}
	if _, ok := ParseRole("admin"); ok {
		t.Fatal("admin bukan peran org")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("peran tidak dikenal harus panic")
		}
	}()
	OrgRole("bos")
}

func TestHandleOrgEnforcesRoles(t *testing.T) {
	r := chi.NewRouter()
	reg := NewRegistrar(r, map[Policy]Guard{OrgMember: memberGuard})
	reg.HandleOrg("POST", "/orgs/{orgID}/ledger/payout", OrgRole(RoleKetua, RoleBendahara), noop)
	cases := map[string]int{"ketua": 204, "bendahara": 204, "sekretaris": 403, "gerbang": 403, "anggota": 403, "admin": 204, "none": 404, "": 403}
	for role, want := range cases {
		req := httptest.NewRequest("POST", "/api/v1/orgs/x/ledger/payout", nil)
		req.Header.Set("X-Role", role)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("peran %q: %d, want %d", role, w.Code, want)
		}
		if want == 403 {
			var body map[string]any
			_ = json.Unmarshal(w.Body.Bytes(), &body)
			if body["code"] != "FORBIDDEN_ROLE" || w.Header().Get("Content-Type") != "application/problem+json" ||
				!strings.Contains(body["detail"].(string), "Hubungi ketua") {
				t.Errorf("peran %q: problem %v", role, body)
			}
		}
	}
	if s, ok := reg.OrgRolesOf("POST", "/api/v1/orgs/{orgID}/ledger/payout"); !ok || s != OrgRole(RoleKetua, RoleBendahara) {
		t.Fatal("peran tidak tercatat")
	}
}

func TestOrgMemberRequiresHandleOrg(t *testing.T) {
	reg := NewRegistrar(chi.NewRouter(), map[Policy]Guard{OrgMember: memberGuard})
	for name, fn := range map[string]func(){
		"Handle OrgMember": func() { reg.Handle("GET", "/orgs/{orgID}/a", OrgMember, noop) },
		"peran kosong":     func() { reg.HandleOrg("GET", "/orgs/{orgID}/b", 0, noop) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: harus panic", name)
				}
			}()
			fn()
		}()
	}
}

func TestCheckPoliciesOrgRoles(t *testing.T) {
	r := chi.NewRouter()
	reg := NewRegistrar(r, map[Policy]Guard{OrgMember: memberGuard, Participant: deny})
	reg.HandleOrg("GET", "/orgs/{orgID}/events", AllRoles, noop)
	if err := reg.CheckPolicies(); err != nil {
		t.Fatalf("rute org ber-peran: %v", err)
	}
	// Rute di bawah /orgs/{orgID} dengan policy lain tidak boleh lolos.
	reg.Handle("GET", "/orgs/{orgID}/bocor", Participant, noop)
	err := reg.CheckPolicies()
	if err == nil || !strings.Contains(err.Error(), "GET /api/v1/orgs/{orgID}/bocor") || !strings.Contains(err.Error(), "peran") {
		t.Fatalf("rute org tanpa peran harus terdeteksi: %v", err)
	}
}
