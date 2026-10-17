package main

import (
	"bufio"
	"io"
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/app"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

var paramRe = regexp.MustCompile(`\{[^}]*\}`)

func normRoute(method, path string) string {
	return strings.ToUpper(method) + " " + paramRe.ReplaceAllString(path, "{}")
}

// openapiOrgRoles membaca x-org-roles per operasi dari api/openapi.yaml
// (parser baris: path 2 spasi, metode 4 spasi, ekstensi 6 spasi).
func openapiOrgRoles(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pathRe := regexp.MustCompile(`^  "?(/api/v1/[^":]*)"?:\s*$`)
	methodRe := regexp.MustCompile(`^    (get|post|put|patch|delete):\s*$`)
	rolesRe := regexp.MustCompile(`^      x-org-roles:\s*\[(.*)\]\s*$`)
	authzRe := regexp.MustCompile(`^      x-authz:\s*(\S+)\s*$`)
	out := map[string]string{}
	var path, method string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if m := pathRe.FindStringSubmatch(l); m != nil {
			path = m[1]
		} else if m := methodRe.FindStringSubmatch(l); m != nil {
			method = m[1]
		} else if m := authzRe.FindStringSubmatch(l); m != nil && m[1] == "org-member" {
			out[normRoute(method, path)] = "" // wajib punya x-org-roles
		} else if m := rolesRe.FindStringSubmatch(l); m != nil {
			parts := strings.Split(m[1], ",")
			for i := range parts {
				parts[i] = strings.TrimSpace(parts[i])
			}
			out[normRoute(method, path)] = strings.Join(parts, ",")
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestOrgRoleMatrix memastikan setiap rute panel org terdaftar dengan
// himpunan peran (BL-60) dan sama persis dengan x-org-roles di openapi.yaml.
func TestOrgRoleMatrix(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var reg *httpx.Registrar
	newRouter(log, fakeDB{}, routerOpts{mount: func(r *httpx.Registrar) {
		app.Routes(r, deps.Deps{Log: log})
		reg = r
	}})
	server := map[string]string{}
	for k, s := range reg.OrgRoutes() {
		method, path, _ := strings.Cut(k, " ")
		server[normRoute(method, path)] = s.String()
	}
	if len(server) < 50 {
		t.Fatalf("rute org terlalu sedikit (%d); app.Routes berubah?", len(server))
	}
	spec := openapiOrgRoles(t)
	var keys []string
	for k := range server {
		keys = append(keys, k)
	}
	for k := range spec {
		if _, ok := server[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		s, inServer := server[k]
		o, inSpec := spec[k]
		switch {
		case !inSpec:
			t.Errorf("%s: tidak ada di openapi.yaml (x-authz org-member + x-org-roles)", k)
		case !inServer:
			t.Errorf("%s: ada di openapi.yaml tetapi tidak terdaftar di server", k)
		case o == "":
			t.Errorf("%s: openapi.yaml tanpa x-org-roles", k)
		case s != o:
			t.Errorf("%s: peran server %q, openapi %q", k, s, o)
		}
	}
	// Kebijakan inti BL-60.
	must := map[string]string{
		"POST /api/v1/orgs/{}/ledger/payout":                "ketua,bendahara",
		"GET /api/v1/orgs/{}/ledger/export":                 "ketua,bendahara",
		"POST /api/v1/orgs/{}/refunds/{}/decide":            "ketua,bendahara",
		"POST /api/v1/orgs/{}/events/{}/close":              "ketua",
		"POST /api/v1/orgs/{}/events/{}/cancel":             "ketua",
		"POST /api/v1/orgs/{}/members":                      "ketua",
		"PATCH /api/v1/orgs/{}/members/{}":                  "ketua",
		"DELETE /api/v1/orgs/{}/members/{}":                 "ketua",
		"GET /api/v1/orgs/{}/events/{}/participants/export": "ketua,sekretaris",
		"POST /api/v1/orgs/{}/events/{}/gates":              "ketua,gerbang",
		"POST /api/v1/orgs/{}/events/{}/attendances/manual": "ketua,gerbang",
		"GET /api/v1/orgs/{}/dashboard":                     "ketua,bendahara,sekretaris,gerbang,anggota",
		"GET /api/v1/orgs/{}/members":                       "ketua,bendahara,sekretaris,gerbang,anggota",
	}
	for k, want := range must {
		if server[k] != want {
			t.Errorf("%s: %q, want %q", k, server[k], want)
		}
	}
}
