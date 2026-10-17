package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/app"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

func TestRouterPolicies(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := newRouter(log, fakeDB{}, routerOpts{mount: func(r *httpx.Registrar) {
		app.Routes(r, deps.Deps{Log: log})
		r.Handle(http.MethodGet, "/uji-peserta", httpx.Participant, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
		r.HandleOrg(http.MethodGet, "/orgs/{orgID}/uji-x", httpx.AllRoles, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	}})
	for path, want := range map[string]int{"/api/v1/uji-peserta": 401, "/api/v1/orgs/abc/uji-x": 401, "/api/v1/ping": 200} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Errorf("%s: status %d, want %d", path, w.Code, want)
		}
	}
}

func TestCrossOriginProtection(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := newRouter(log, fakeDB{}, routerOpts{origin: "http://localhost:3017", mount: func(r *httpx.Registrar) {
		r.Handle(http.MethodPost, "/uji-post", httpx.Public, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	}})
	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"tanpa header (server-ke-server)", nil, 204},
		{"same-origin", map[string]string{"Sec-Fetch-Site": "same-origin"}, 204},
		{"origin tepercaya", map[string]string{"Origin": "http://localhost:3017", "Sec-Fetch-Site": "cross-site"}, 204},
		{"lintas situs", map[string]string{"Origin": "https://jahat.example", "Sec-Fetch-Site": "cross-site"}, 403},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/uji-post", nil)
		for k, v := range c.headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.want)
		}
	}
}
