package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/absensi/internal/codes"
)

// CoreClientName adalah nama baris klien yang di-bootstrap dari environment.
const CoreClientName = "core"

// Client adalah klien API (sistem core) yang terautentikasi.
type Client struct {
	ID   string
	Name string
}

// CoreClientConfig adalah konfigurasi klien core dari environment.
type CoreClientConfig struct {
	APIKey         string
	WebhookURL     string
	WebhookSecret  string
	PreviousSecret string
}

// BootstrapCoreClient membuat atau memperbarui baris klien "core" dari
// environment. API key hanya disimpan sebagai sha256.
func (s *Service) BootstrapCoreClient(ctx context.Context, c CoreClientConfig) error {
	if c.APIKey == "" || c.WebhookURL == "" || c.WebhookSecret == "" {
		return errors.New("konfigurasi klien core belum lengkap")
	}
	var prev *string
	if c.PreviousSecret != "" {
		prev = &c.PreviousSecret
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO clients (name, api_key_hash, webhook_url, webhook_secret, webhook_secret_previous)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (name) DO UPDATE SET
			api_key_hash = EXCLUDED.api_key_hash,
			webhook_url = EXCLUDED.webhook_url,
			webhook_secret = EXCLUDED.webhook_secret,
			webhook_secret_previous = EXCLUDED.webhook_secret_previous,
			revoked_at = NULL,
			updated_at = now()`,
		CoreClientName, codes.HashString(c.APIKey), c.WebhookURL, c.WebhookSecret, prev)
	if err != nil {
		return fmt.Errorf("bootstrap klien core: %w", err)
	}
	return nil
}

var errBadAPIKey = newErr(http.StatusUnauthorized, "UNAUTHORIZED", "API key tidak sah.")

// AuthenticateClient memverifikasi X-Api-Key. Pencarian memakai sha256 key,
// lalu hash dibandingkan constant-time.
func (s *Service) AuthenticateClient(ctx context.Context, key string) (Client, error) {
	if key == "" {
		return Client{}, errBadAPIKey
	}
	h := codes.HashString(key)
	var c Client
	var stored []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT id::text, name, api_key_hash FROM clients
		WHERE api_key_hash = $1 AND revoked_at IS NULL`, h).Scan(&c.ID, &c.Name, &stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return Client{}, errBadAPIKey
	}
	if err != nil {
		return Client{}, fmt.Errorf("autentikasi klien: %w", err)
	}
	if subtle.ConstantTimeCompare(stored, h) != 1 {
		return Client{}, errBadAPIKey
	}
	return c, nil
}
