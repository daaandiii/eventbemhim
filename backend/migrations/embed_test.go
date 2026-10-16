package migrations

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedInit(t *testing.T) {
	b, err := fs.ReadFile(FS, "00001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"-- +goose Up",
		"-- +goose Down",
		"CREATE EXTENSION IF NOT EXISTS citext",
		"GRANT USAGE ON SCHEMA public TO eventbem_app",
		"ALTER DEFAULT PRIVILEGES FOR ROLE eventbem_owner IN SCHEMA public",
		"GRANT USAGE, SELECT ON SEQUENCES TO eventbem_app",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("00001_init.sql tidak berisi %q", want)
		}
	}
}
