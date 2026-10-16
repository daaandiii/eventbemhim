// Package rabbitinit menyiapkan vhost dan user RabbitMQ lewat management HTTP API.
// Idempoten: semua operasi memakai PUT sehingga aman dijalankan berulang
// (password user selalu disetel ulang sesuai .env).
package rabbitinit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

const (
	VHost       = "eventbem"
	AppUser     = "eventbem_app"
	MonitorUser = "eventbem_monitor"
)

// Config berisi kredensial admin dan password user yang akan dibuat.
type Config struct {
	MgmtURL         string
	AdminUser       string
	AdminPass       platform.Secret
	AppPassword     platform.Secret
	MonitorPassword platform.Secret
	WaitTimeout     time.Duration
}

// FromEnv membaca RABBITMQ_MGMT_URL, RABBITMQ_DEFAULT_USER/PASS,
// RABBITMQ_APP_PASSWORD, dan RABBITMQ_MONITOR_PASSWORD. Error hanya memuat nama variabel.
func FromEnv(get platform.Getenv) (Config, error) {
	c := Config{
		MgmtURL:         strings.TrimRight(strings.TrimSpace(get("RABBITMQ_MGMT_URL")), "/"),
		AdminUser:       strings.TrimSpace(get("RABBITMQ_DEFAULT_USER")),
		AdminPass:       platform.Secret(get("RABBITMQ_DEFAULT_PASS")),
		AppPassword:     platform.Secret(get("RABBITMQ_APP_PASSWORD")),
		MonitorPassword: platform.Secret(get("RABBITMQ_MONITOR_PASSWORD")),
		WaitTimeout:     120 * time.Second,
	}
	if c.MgmtURL == "" {
		c.MgmtURL = "http://rabbitmq:15672"
	}
	var missing []string
	if c.AdminUser == "" {
		missing = append(missing, "RABBITMQ_DEFAULT_USER")
	}
	for name, v := range map[string]platform.Secret{
		"RABBITMQ_DEFAULT_PASS":     c.AdminPass,
		"RABBITMQ_APP_PASSWORD":     c.AppPassword,
		"RABBITMQ_MONITOR_PASSWORD": c.MonitorPassword,
	} {
		if v.IsZero() {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return c, errors.New("variabel wajib hilang: " + strings.Join(missing, ", "))
	}
	if u, err := url.Parse(c.MgmtURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return c, errors.New("format tidak valid: RABBITMQ_MGMT_URL")
	}
	return c, nil
}

type client struct {
	base string
	user string
	pass platform.Secret
	http *http.Client
}

func (c *client) do(ctx context.Context, method, path string, body any) (int, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return 0, err
	}
	req.SetBasicAuth(c.user, c.pass.Reveal())
	req.Header.Set("User-Agent", "eventbemhim-worker/rabbit-init")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, nil
}

func (c *client) put(ctx context.Context, path string, body any) error {
	code, err := c.do(ctx, http.MethodPut, path, body)
	if err != nil {
		return fmt.Errorf("PUT %s: %w", path, err)
	}
	if code != http.StatusCreated && code != http.StatusNoContent && code != http.StatusOK {
		return fmt.Errorf("PUT %s: status %d", path, code)
	}
	return nil
}

// Run menunggu management API siap lalu membuat vhost, user, dan izin.
func Run(ctx context.Context, log *slog.Logger, cfg Config) error {
	c := &client{base: cfg.MgmtURL, user: cfg.AdminUser, pass: cfg.AdminPass, http: &http.Client{Timeout: 10 * time.Second}}

	deadline := time.Now().Add(cfg.WaitTimeout)
	delay := time.Second
	for {
		code, err := c.do(ctx, http.MethodGet, "/api/overview", nil)
		if err == nil && code == http.StatusOK {
			break
		}
		if err == nil && (code == http.StatusUnauthorized || code == http.StatusForbidden) {
			return fmt.Errorf("management API menolak kredensial admin (status %d)", code)
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("management API tidak siap: %w", err)
			}
			return fmt.Errorf("management API tidak siap: status %d", code)
		}
		log.Info("menunggu management API RabbitMQ", slog.Duration("retry_in", delay))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 5*time.Second)
	}

	vh := url.PathEscape(VHost)
	steps := []struct {
		desc string
		path string
		body any
	}{
		{"vhost " + VHost, "/api/vhosts/" + vh, map[string]any{"description": "Eventbemhim", "tags": ""}},
		{"user " + AppUser, "/api/users/" + url.PathEscape(AppUser), map[string]string{"password": cfg.AppPassword.Reveal(), "tags": ""}},
		{"izin " + AppUser, "/api/permissions/" + vh + "/" + url.PathEscape(AppUser), map[string]string{"configure": ".*", "write": ".*", "read": ".*"}},
		{"user " + MonitorUser, "/api/users/" + url.PathEscape(MonitorUser), map[string]string{"password": cfg.MonitorPassword.Reveal(), "tags": "monitoring"}},
		{"izin " + MonitorUser, "/api/permissions/" + vh + "/" + url.PathEscape(MonitorUser), map[string]string{"configure": "^$", "write": "^$", "read": ".*"}},
	}
	for _, s := range steps {
		if err := c.put(ctx, s.path, s.body); err != nil {
			return fmt.Errorf("%s: %w", s.desc, err)
		}
		log.Info("rabbit-init ok", slog.String("step", s.desc))
	}
	return nil
}
