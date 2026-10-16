package migrations_test

import (
	"database/sql"
	"io/fs"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/daaandiii/eventbemhim/absensi/migrations"
)

func TestEmbeddedMigrationsDiscoverable(t *testing.T) {
	// sql.Open tidak membuka koneksi; NewProvider hanya mengumpulkan sumber migrasi.
	db, err := sql.Open("pgx", "postgres://u:p@127.0.0.1:1/x?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	src := p.ListSources()
	if len(src) == 0 || src[0].Version != 1 {
		t.Fatalf("sumber migrasi = %+v", src)
	}
}

func TestInitSchemaContract(t *testing.T) {
	b, err := fs.ReadFile(migrations.FS, "00001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(b)
	must := []string{
		"-- +goose Up",
		"-- +goose Down",
		"CREATE TABLE clients",
		"CREATE TABLE devices",
		"CREATE TABLE enroll_tokens",
		"CREATE TABLE passes",
		"CREATE TABLE scans",
		"CREATE TABLE webhook_deliveries",
		"ticket_ref     text        PRIMARY KEY",
		"UNIQUE (device_id, client_scan_id)",
		"CREATE UNIQUE INDEX scans_pass_valid_uq ON scans (pass_id) WHERE result = 'valid'",
	}
	for _, s := range must {
		if !strings.Contains(sqlText, s) {
			t.Errorf("00001_init.sql tidak memuat %q", s)
		}
	}
	if strings.Index(sqlText, "-- +goose Up") > strings.Index(sqlText, "-- +goose Down") {
		t.Error("urutan anotasi goose salah")
	}
}
