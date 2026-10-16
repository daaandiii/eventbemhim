package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestRunUnknownCommand(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"terbang"}, envMap(nil), &out, &errb); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errb.String(), "perintah tidak dikenal") {
		t.Fatalf("stderr = %q", errb.String())
	}
}

func TestRunHelp(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"help"}, envMap(nil), &out, &errb); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "healthcheck") {
		t.Fatalf("stdout = %q", out.String())
	}
}

func TestServeRejectsMissingConfig(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"serve"}, envMap(nil), &out, &errb); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errb.String(), "ABSENSI_DATABASE_URL") {
		t.Fatalf("stderr = %q", errb.String())
	}
}

func TestHealthcheckCommand(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	srv.Listener = ln
	srv.Start()
	defer srv.Close()

	_, port, _ := net.SplitHostPort(ln.Addr().String())
	var out, errb bytes.Buffer
	if code := run([]string{"healthcheck"}, envMap(map[string]string{"HTTP_ADDR": ":" + port}), &out, &errb); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, errb.String())
	}

	srv.Close()
	errb.Reset()
	if code := run([]string{"healthcheck"}, envMap(map[string]string{"HTTP_ADDR": ":" + port}), &out, &errb); code != 1 {
		t.Fatalf("server mati: exit = %d, want 1", code)
	}
}
