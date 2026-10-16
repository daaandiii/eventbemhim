package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daaandiii/eventbemhim/absensi/web"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func newTestRouter(db Pinger) http.Handler {
	return NewRouter(Deps{DB: db, Static: web.Static()})
}

func do(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthz(t *testing.T) {
	rec := do(t, newTestRouter(nil), http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestReadyz(t *testing.T) {
	cases := []struct {
		name string
		db   Pinger
		want int
	}{
		{"tanpa DB", nil, http.StatusServiceUnavailable},
		{"DB gagal", fakePinger{err: errors.New("down")}, http.StatusServiceUnavailable},
		{"DB sehat", fakePinger{}, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, newTestRouter(tc.db), http.MethodGet, "/readyz")
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

// GET /status kini memakai core-api-key (kontrak PartnerStatus); tanpa
// kunci dibalas 401 problem+json.
func TestStatusRequiresAPIKey(t *testing.T) {
	rec := do(t, newTestRouter(nil), http.MethodGet, "/absensi/api/v1/status")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("content-type = %q", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	for _, k := range []string{"type", "title", "status", "code", "request_id"} {
		if _, ok := body[k]; !ok {
			t.Fatalf("problem tanpa field %q: %v", k, body)
		}
	}
	if body["code"] != "UNAUTHORIZED" || body["request_id"] == "" {
		t.Fatalf("body = %v", body)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("X-Request-Id tidak diset")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestAPINotFoundIsJSON(t *testing.T) {
	h := newTestRouter(nil)
	for _, path := range []string{"/absensi/api/v1/tidak-ada", "/absensi/api/v2/status", "/tidak-ada"} {
		rec := do(t, h, http.MethodGet, path)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", path, rec.Code)
		}
		ct := rec.Header().Get("Content-Type")
		if path != "/absensi/api/v2/status" && !strings.HasPrefix(ct, "application/json") && ct != "application/problem+json" {
			t.Fatalf("%s: content-type = %q", path, rec.Header().Get("Content-Type"))
		}
	}
}

func TestStatusMethodNotAllowed(t *testing.T) {
	rec := do(t, newTestRouter(nil), http.MethodPost, "/absensi/api/v1/status")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestUI(t *testing.T) {
	h := newTestRouter(nil)
	for _, path := range []string{"/absensi/", "/absensi/pasang"} {
		rec := do(t, h, http.MethodGet, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "<title>Absensi QR untuk Petugas Gerbang</title>") {
			t.Fatalf("%s: judul tidak ditemukan", path)
		}
		if !strings.Contains(body, `lang="id"`) {
			t.Fatalf("%s: lang id tidak ditemukan", path)
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: content-type = %q", path, rec.Header().Get("Content-Type"))
		}
	}
}

func TestUIRedirectAndAssets(t *testing.T) {
	h := newTestRouter(nil)
	rec := do(t, h, http.MethodGet, "/absensi")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/absensi/" {
		t.Fatalf("redirect = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = do(t, h, http.MethodGet, "/absensi/app.css")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("app.css = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	rec = do(t, h, http.MethodGet, "/absensi/tidak-ada.js")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("aset hilang = %d, want 404", rec.Code)
	}
}

// Teks UI tidak boleh memakai em-dash maupun en-dash (aturan mikrocopy).
func TestStaticNoDashes(t *testing.T) {
	for _, name := range []string{"index.html", "app.css"} {
		f, err := web.Static().Open(name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(string(b), "—–") {
			t.Fatalf("%s memuat em-dash/en-dash", name)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := do(t, newTestRouter(nil), http.MethodGet, "/healthz")
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("X-Content-Type-Options tidak diset")
	}
}
