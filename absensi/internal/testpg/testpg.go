//go:build integration

// Package testpg menyalakan Postgres sekali pakai untuk tes integrasi
// (testcontainers), atau memakai ABSENSI_TEST_DATABASE_URL bila diisi.
// Hanya dikompilasi dengan build tag integration.
package testpg

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// DefaultImage sama dengan image absensi-db di docker-compose.yml.
const DefaultImage = "postgres:18.6-alpine3.24"

// Start mengembalikan DSN dan fungsi penghenti. ABSENSI_TEST_PG_IMAGE boleh
// mengganti image.
func Start(ctx context.Context) (string, func(), error) {
	if dsn := os.Getenv("ABSENSI_TEST_DATABASE_URL"); dsn != "" {
		return dsn, func() {}, nil
	}
	img := os.Getenv("ABSENSI_TEST_PG_IMAGE")
	if img == "" {
		img = DefaultImage
	}
	c, err := testcontainers.Run(ctx, img,
		testcontainers.WithExposedPorts("5432/tcp"),
		testcontainers.WithEnv(map[string]string{
			"POSTGRES_USER": "absensi", "POSTGRES_PASSWORD": "absensi", "POSTGRES_DB": "absensi",
		}),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(90*time.Second),
		),
	)
	stop := func() {
		if c != nil {
			_ = testcontainers.TerminateContainer(c)
		}
	}
	if err != nil {
		stop()
		return "", func() {}, fmt.Errorf("nyalakan postgres: %w", err)
	}
	ep, err := c.PortEndpoint(ctx, "5432/tcp", "")
	if err != nil {
		stop()
		return "", func() {}, fmt.Errorf("endpoint postgres: %w", err)
	}
	return "postgres://absensi:absensi@" + ep + "/absensi?sslmode=disable", stop, nil
}
