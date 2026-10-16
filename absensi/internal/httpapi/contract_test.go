package httpapi

import (
	"bufio"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestRoutesMatchOpenAPI memastikan routes() sama persis dengan operasi
// paths di api/openapi.yaml (path, metode, dan x-authz). Parser baris
// sederhana cukup karena berkas kontrak berformat tetap (indentasi 2 spasi).
func TestRoutesMatchOpenAPI(t *testing.T) {
	f, err := os.Open("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	pathRe := regexp.MustCompile(`^  "(/absensi/api/v1/[^"]+)":\s*$`)
	methodRe := regexp.MustCompile(`^    (get|put|post|delete|patch):\s*$`)
	authzRe := regexp.MustCompile(`^      x-authz:\s*(\S+)\s*$`)

	spec := map[string]string{}
	var path, method string
	inPaths := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "paths:":
			inPaths = true
			continue
		case inPaths && len(line) > 0 && line[0] != ' ' && line[0] != '#':
			inPaths = false
		}
		if !inPaths {
			continue
		}
		if m := pathRe.FindStringSubmatch(line); m != nil {
			path, method = m[1], ""
			continue
		}
		if m := methodRe.FindStringSubmatch(line); m != nil {
			method = strings.ToUpper(m[1])
			continue
		}
		if m := authzRe.FindStringSubmatch(line); m != nil && path != "" && method != "" {
			spec[method+" "+path] = m[1]
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(spec) == 0 {
		t.Fatal("tidak ada operasi terbaca dari openapi.yaml")
	}

	got := map[string]string{}
	for _, rt := range routes() {
		got[rt.Method+" /absensi/api/v1"+rt.Pattern] = rt.Authz
	}
	for k, authz := range spec {
		g, ok := got[k]
		if !ok {
			t.Errorf("operasi kontrak %s belum diimplementasikan", k)
			continue
		}
		if g != authz {
			t.Errorf("%s: x-authz kontrak %q, routes() %q", k, authz, g)
		}
	}
	for k := range got {
		if _, ok := spec[k]; !ok {
			t.Errorf("rute %s tidak ada di kontrak", k)
		}
	}
}
