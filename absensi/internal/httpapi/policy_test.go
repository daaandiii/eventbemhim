package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// Setiap rute API wajib punya kebijakan otorisasi yang dikenal, dan daftar
// rute yang terpasang di router sama persis dengan routes().
func TestEveryRouteHasPolicy(t *testing.T) {
	want := map[string]string{}
	for _, rt := range routes() {
		switch rt.Authz {
		case AuthzPublic, AuthzCoreAPI, AuthzDeviceKey:
		default:
			t.Fatalf("rute %s %s: kebijakan %q tidak dikenal", rt.Method, rt.Pattern, rt.Authz)
		}
		want[rt.Method+" /absensi/api/v1"+rt.Pattern] = rt.Authz
	}
	if len(want) != 14 {
		t.Fatalf("jumlah operasi = %d, want 14 (kontrak)", len(want))
	}
	h := newTestRouter(nil).(chi.Routes)
	got := map[string]bool{}
	err := chi.Walk(h, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(strings.ReplaceAll(route, "/*/", "/"), "/")
		if strings.HasPrefix(route, "/absensi/api/v1/") {
			key := method + " " + route
			if _, ok := want[key]; !ok {
				t.Errorf("rute %s terpasang tanpa kebijakan di routes()", key)
			}
			got[key] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for k := range want {
		if !got[k] {
			t.Errorf("rute %s tidak terpasang", k)
		}
	}
}

// Tanpa kredensial, rute core-api-key dan device-key membalas 401 sebelum
// menyentuh DB.
func TestRoutesRejectMissingCredentials(t *testing.T) {
	h := newTestRouter(nil)
	for _, rt := range routes() {
		if rt.Authz == AuthzPublic {
			continue
		}
		path := "/absensi/api/v1" + strings.NewReplacer(
			"{ticket_ref}", "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a11",
			"{device_id}", "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a12",
			"{delivery_id}", "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a13",
		).Replace(rt.Pattern)
		req := httptest.NewRequest(rt.Method, path, strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", rt.Method, path, rec.Code)
			continue
		}
		var p map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p["code"] != "UNAUTHORIZED" {
			t.Errorf("%s %s: body = %s", rt.Method, path, rec.Body.String())
		}
	}
}

// Rute publik (enroll) tanpa layanan membalas 503, bukan panik.
func TestEnrollWithoutServiceIsUnavailable(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/absensi/api/v1/devices/enroll", strings.NewReader(`{"enroll_code":"AB12CD34"}`))
	rec := httptest.NewRecorder()
	newTestRouter(nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestProblemSlugsMatchContract(t *testing.T) {
	cases := map[int]string{400: "badrequest", 401: "unauthorized", 404: "notfound", 409: "conflict", 422: "unprocessable", 429: "toomanyrequests", 500: "internalerror"}
	for status, want := range cases {
		if got := problemSlug(status); got != want {
			t.Errorf("problemSlug(%d) = %q, want %q", status, got, want)
		}
	}
}

func TestClientIP(t *testing.T) {
	// 10.0.0.5 berperan sebagai gateway tepercaya; lihat clientip_test.go untuk kasus tak tepercaya.
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.5:1234"
	if got := clientIP(req, trusted); got != "10.0.0.5" {
		t.Fatalf("clientIP = %q", got)
	}
	req.Header.Set("X-Real-IP", "203.0.113.7")
	if got := clientIP(req, trusted); got != "203.0.113.7" {
		t.Fatalf("clientIP dengan X-Real-IP = %q", got)
	}
	req.Header.Set("X-Real-IP", "bukan-ip")
	if got := clientIP(req, trusted); got != "10.0.0.5" {
		t.Fatalf("clientIP dengan X-Real-IP rusak = %q", got)
	}
}
