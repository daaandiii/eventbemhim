package admin

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

func TestCursorRoundTrip(t *testing.T) {
	at := time.Date(2026, 10, 17, 5, 0, 0, 123456000, time.FixedZone("WIB", 7*3600))
	id := uuid.NewV7().String()
	c, ok := decodeCursor(*encodeCursor(at, id))
	if !ok || !c.At.Equal(at) || c.ID != id {
		t.Fatalf("cursor = %+v %v", c, ok)
	}
	for _, bad := range []string{"!!", "YWJj", "MjAyNi0xMC0xN3xub3QtdXVpZA"} {
		if _, ok := decodeCursor(bad); ok {
			t.Errorf("cursor %q harus ditolak", bad)
		}
	}
	if c, ok := decodeCursor(""); !ok || c != nil {
		t.Fatal("cursor kosong = halaman pertama")
	}
}

func TestParseLimit(t *testing.T) {
	for in, want := range map[string]int{"": defaultLimit, "1": 1, "200": 200} {
		if got, ok := parseLimit(in); !ok || got != want {
			t.Errorf("parseLimit(%q) = %d %v", in, got, ok)
		}
	}
	for _, bad := range []string{"0", "201", "-1", "x"} {
		if _, ok := parseLimit(bad); ok {
			t.Errorf("parseLimit(%q) harus ditolak", bad)
		}
	}
}

func TestSlugAndShortCode(t *testing.T) {
	if !slugRe.MatchString("hima-ti") || slugRe.MatchString("-hima") || slugRe.MatchString("H") || slugRe.MatchString("Hima") {
		t.Fatal("validasi slug salah")
	}
	if !shortCodeRe.MatchString("BEM") || shortCodeRe.MatchString("bem") || shortCodeRe.MatchString("B") {
		t.Fatal("validasi short_code salah")
	}
}

// Semua rute admin ber-policy Admin: anon 401, non-admin 403, tanpa DB 503.
func TestRoutesRequireAdmin(t *testing.T) {
	r := chi.NewRouter()
	reg := httpx.NewRegistrar(r, authn.Guards(nil))
	Register(reg, deps.Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err := reg.CheckPolicies(); err != nil {
		t.Fatal(err)
	}
	org := uuid.NewV7().String()
	paths := []struct{ method, path string }{
		{"GET", "/api/v1/admin/users"},
		{"GET", "/api/v1/admin/orgs"},
		{"POST", "/api/v1/admin/orgs"},
		{"GET", "/api/v1/admin/orgs/" + org + "/members"},
		{"POST", "/api/v1/admin/orgs/" + org + "/members"},
		{"DELETE", "/api/v1/admin/orgs/" + org + "/members/" + uuid.NewV7().String()},
		{"GET", "/api/v1/admin/dsr-requests"},
		{"POST", "/api/v1/admin/dsr-requests"},
		{"GET", "/api/v1/admin/dsr-requests/" + org},
		{"PATCH", "/api/v1/admin/dsr-requests/" + org},
		{"GET", "/api/v1/admin/dsr-requests/" + org + "/export"},
		{"POST", "/api/v1/admin/dsr-requests/" + org + "/erase"},
	}
	serve := func(method, path string, p *authn.Principal) int {
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		if p != nil {
			req = req.WithContext(authn.WithPrincipal(req.Context(), p))
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, p := range paths {
		if c := serve(p.method, p.path, nil); c != http.StatusUnauthorized {
			t.Errorf("%s %s anon = %d", p.method, p.path, c)
		}
		if c := serve(p.method, p.path, &authn.Principal{UserID: uuid.NewV7(), Verified: true}); c != http.StatusForbidden {
			t.Errorf("%s %s peserta = %d", p.method, p.path, c)
		}
		if c := serve(p.method, p.path, &authn.Principal{UserID: uuid.NewV7(), Verified: true, IsAdmin: true}); c != http.StatusServiceUnavailable {
			t.Errorf("%s %s admin tanpa DB = %d", p.method, p.path, c)
		}
	}
}
