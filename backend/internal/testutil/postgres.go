//go:build integration

package testutil

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // driver database/sql "pgx" untuk goose
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/daaandiii/eventbemhim/backend/migrations"
)

// PostgresImage sama dengan image compose (dipin; tanpa unduhan tambahan).
const PostgresImage = "postgres:18.6-alpine3.24@sha256:77f585114c32fbca283dc835b0596f4e52b51b4c6662d7810b2f4084f60a1873"

// Password khusus kontainer tes sekali pakai (bukan rahasia deploy).
const (
	superPassword = "postgres-test-only"
	ownerPassword = "owner-test-only"
	appPassword   = "app-test-only"
)

// Postgres adalah satu instans Postgres tes yang sudah dimigrasi.
type Postgres struct {
	// App adalah pool sebagai eventbem_app (hak least privilege seperti produksi).
	App *pgxpool.Pool
	// AppDSN, OwnerDSN (eventbem_owner, pemilik DB) dan SuperDSN (superuser, DB postgres).
	AppDSN   string
	OwnerDSN string
	SuperDSN string
}

// StartPostgres menyalakan Postgres sekali pakai, membuat role/DB seperti deploy/db-init.sh,
// menjalankan semua migrasi sebagai owner, lalu mengembalikan pool app dan DSN owner.
// Kontainer dan pool dibersihkan otomatis lewat t.Cleanup.
func StartPostgres(t testing.TB) (*pgxpool.Pool, string) {
	t.Helper()
	pg := Start(t)
	return pg.App, pg.OwnerDSN
}

// Start sama dengan StartPostgres tetapi mengembalikan semua DSN.
func Start(t testing.TB) *Postgres {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	// Image ryuk tidak tersedia lokal (tanpa unduhan tambahan); pembersihan lewat t.Cleanup.
	// Set TESTCONTAINERS_RYUK_DISABLED=false secara eksplisit untuk mengaktifkannya.
	if os.Getenv("TESTCONTAINERS_RYUK_DISABLED") == "" {
		_ = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")
	}

	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        PostgresImage,
			ExposedPorts: []string{"5432/tcp"},
			Env: map[string]string{
				"POSTGRES_USER":     "postgres",
				"POSTGRES_PASSWORD": superPassword,
				"POSTGRES_DB":       "postgres",
			},
			// Data tes boleh hilang: matikan fsync agar cepat.
			Cmd: []string{"postgres", "-c", "fsync=off", "-c", "synchronous_commit=off", "-c", "full_page_writes=off"},
			WaitingFor: wait.ForAll(
				// Muncul 2x: server sementara initdb lalu server final.
				wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute),
				wait.ForListeningPort("5432/tcp"),
			),
		},
		Started: true,
	})
	if c != nil {
		t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	}
	if err != nil {
		t.Fatalf("testutil: gagal menyalakan postgres: %v", err)
	}
	hostPort, err := c.PortEndpoint(ctx, "5432/tcp", "")
	if err != nil {
		t.Fatalf("testutil: port postgres: %v", err)
	}

	pg := &Postgres{
		SuperDSN: fmt.Sprintf("postgres://postgres:%s@%s/postgres?sslmode=disable", superPassword, hostPort),
		OwnerDSN: fmt.Sprintf("postgres://eventbem_owner:%s@%s/eventbem?sslmode=disable", ownerPassword, hostPort),
		AppDSN:   fmt.Sprintf("postgres://eventbem_app:%s@%s/eventbem?sslmode=disable", appPassword, hostPort),
	}
	if err := bootstrap(ctx, pg.SuperDSN); err != nil {
		t.Fatalf("testutil: bootstrap role/DB: %v", err)
	}
	if err := MigrateUp(ctx, pg.OwnerDSN); err != nil {
		t.Fatalf("testutil: migrasi: %v", err)
	}
	pool, err := pgxpool.New(ctx, pg.AppDSN)
	if err != nil {
		t.Fatalf("testutil: pool app: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("testutil: ping app: %v", err)
	}
	pg.App = pool
	return pg
}

// bootstrap meniru deploy/db-init.sh: role owner/app NOSUPERUSER, DB eventbem milik owner,
// CONNECT hanya untuk app.
func bootstrap(ctx context.Context, superDSN string) error {
	conn, err := pgx.Connect(ctx, superDSN)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	stmts := []string{
		fmt.Sprintf("CREATE ROLE eventbem_owner WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD '%s'", ownerPassword),
		fmt.Sprintf("CREATE ROLE eventbem_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD '%s'", appPassword),
		"CREATE DATABASE eventbem OWNER eventbem_owner",
		"REVOKE ALL ON DATABASE eventbem FROM PUBLIC",
		"GRANT CONNECT ON DATABASE eventbem TO eventbem_app",
	}
	for _, s := range stmts {
		if _, err := conn.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

// withProvider membuka provider goose atas migrations.FS dengan DSN owner.
func withProvider(ctx context.Context, ownerDSN string, fn func(p *goose.Provider) error) error {
	db, err := sql.Open("pgx", ownerDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		return err
	}
	return fn(p)
}

// MigrateUp menerapkan semua migrasi yang belum diterapkan.
func MigrateUp(ctx context.Context, ownerDSN string) error {
	return withProvider(ctx, ownerDSN, func(p *goose.Provider) error {
		_, err := p.Up(ctx)
		if errors.Is(err, goose.ErrNoNextVersion) {
			return nil
		}
		return err
	})
}

// MigrateDownAll membatalkan semua migrasi (sampai versi 0).
func MigrateDownAll(ctx context.Context, ownerDSN string) error {
	return withProvider(ctx, ownerDSN, func(p *goose.Provider) error {
		_, err := p.DownTo(ctx, 0)
		return err
	})
}

// Conn membuka koneksi tunggal (mis. sebagai owner) yang ditutup otomatis.
func Conn(t testing.TB, dsn string) *pgx.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("testutil: koneksi: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}
