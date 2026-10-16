package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func noop(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }

func deny(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { Problem(w, r, 401, "UNAUTHENTICATED", "Silakan masuk.") })
}

func TestHandleRequiresPolicyAndGuard(t *testing.T) {
	reg := NewRegistrar(chi.NewRouter(), nil)
	mustPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: harus panic", name)
			}
		}()
		fn()
	}
	mustPanic("policy nol", func() { reg.Handle("GET", "/a", Policy(0), noop) })
	mustPanic("guard participant belum ada", func() { reg.Handle("GET", "/b", Participant, noop) })
	reg.Handle("GET", "/c", Public, noop)
	mustPanic("duplikat", func() { reg.Handle("GET", "/c", Public, noop) })
}

func TestGuardApplied(t *testing.T) {
	r := chi.NewRouter()
	reg := NewRegistrar(r, map[Policy]Guard{Participant: deny})
	reg.Handle("GET", "/me", Participant, noop)
	reg.Handle("POST", "/api/v1/payments/callback/tripay", HMACTripay, noop)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/me", nil))
	if w.Code != 401 || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("guard tidak dipasang: %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/payments/callback/tripay", nil))
	if w.Code != 204 {
		t.Fatalf("prefix ganda/rute hilang: %d", w.Code)
	}
	if p, ok := reg.PolicyOf("POST", "/api/v1/payments/callback/tripay"); !ok || p != HMACTripay {
		t.Fatal("policy tidak tercatat")
	}
}

func TestCheckPoliciesWalk(t *testing.T) {
	r := chi.NewRouter()
	reg := NewRegistrar(r, nil)
	reg.Handle("GET", "/events/{id}", Public, noop)
	r.Get("/healthz", noop) // di luar /api/v1: diabaikan
	if err := reg.CheckPolicies(); err != nil {
		t.Fatalf("semua rute ber-policy: %v", err)
	}
	r.Get("/api/v1/bocor", noop) // didaftarkan langsung tanpa policy
	err := reg.CheckPolicies()
	if err == nil || !strings.Contains(err.Error(), "GET /api/v1/bocor") {
		t.Fatalf("rute tanpa policy harus terdeteksi: %v", err)
	}
}

func TestProblem(t *testing.T) {
	w := httptest.NewRecorder()
	Problem(w, httptest.NewRequest("GET", "/", nil), 404, "EVENT_NOT_FOUND", "Acara tidak ditemukan.")
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 404 || body["type"] != "/problems/event-not-found" || body["code"] != "EVENT_NOT_FOUND" ||
		body["title"] != "Tidak ditemukan" || body["status"] != float64(404) {
		t.Fatalf("problem: %d %v", w.Code, body)
	}
}

type input struct {
	Name string `json:"name"`
}

func TestDecode(t *testing.T) {
	req := func(body, ct string) *http.Request {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		if ct != "" {
			r.Header.Set("Content-Type", ct)
		}
		return r
	}
	var in input
	if err := Decode(req(`{"name":"a"}`, "application/json"), &in); err != nil || in.Name != "a" {
		t.Fatalf("decode valid: %v", err)
	}
	cases := map[string]struct {
		body, ct string
		status   int
	}{
		"field asing":   {`{"name":"a","role":"admin"}`, "application/json", 400},
		"dua nilai":     {`{"name":"a"}{"name":"b"}`, "application/json", 400},
		"bukan json":    {`name=a`, "application/x-www-form-urlencoded", 415},
		"rusak":         {`{"name":`, "application/json", 400},
		"terlalu besar": {`{"name":"` + strings.Repeat("x", MaxBodyBytes) + `"}`, "application/json", 413},
	}
	for name, c := range cases {
		err := Decode(req(c.body, c.ct), &input{})
		de, ok := err.(*DecodeError)
		if !ok || de.Status != c.status {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	w := httptest.NewRecorder()
	if DecodeOrProblem(w, req(`{"x":1}`, "application/json"), &input{}) || w.Code != 400 {
		t.Fatalf("DecodeOrProblem: %d", w.Code)
	}
}
