// Package absensiclient adalah anti-corruption layer core ke sistem mitra absensi.
// Kontrak: absensi/api/openapi.yaml (path berprefix /absensi/api/v1, auth header X-Api-Key).
// Klien hanya memakai jaringan privat compose (ABSENSI_BASE_URL=http://absensi:8080).
package absensiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultTimeout adalah batas total satu panggilan HTTP ke mitra.
	DefaultTimeout = 10 * time.Second
	// DefaultUserAgent dikirim di setiap permintaan.
	DefaultUserAgent = "eventbemhim-core/1 absensiclient"

	apiPrefix       = "/absensi/api/v1"
	maxResponseBody = 1 << 20 // 1 MiB
)

// Client memanggil REST mitra absensi. Aman dipakai bersamaan dari banyak goroutine.
type Client struct {
	baseURL    string
	apiKey     string
	userAgent  string
	http       *http.Client
	headerFunc func(ctx context.Context, h http.Header)
}

// Option mengubah konfigurasi Client.
type Option func(*Client)

// WithHTTPClient memakai http.Client sendiri (mis. transport tes). Timeout-nya dipakai apa adanya.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.http = hc
		}
	}
}

// WithUserAgent mengganti User-Agent bawaan.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		if ua != "" {
			c.userAgent = ua
		}
	}
}

// WithHeaderFunc menambah header per permintaan dari context (mis. X-Request-Id, X-Correlation-Id).
func WithHeaderFunc(fn func(ctx context.Context, h http.Header)) Option {
	return func(c *Client) { c.headerFunc = fn }
}

// New membuat klien. baseURL contoh "http://absensi:8080" (tanpa /absensi/api/v1).
func New(baseURL, apiKey string, opts ...Option) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("absensiclient: ABSENSI_BASE_URL tidak valid")
	}
	if apiKey == "" {
		return nil, errors.New("absensiclient: ABSENSI_API_KEY kosong")
	}
	c := &Client{
		baseURL:   strings.TrimRight(u.String(), "/"),
		apiKey:    apiKey,
		userAgent: DefaultUserAgent,
		http:      &http.Client{Timeout: DefaultTimeout},
	}
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

// PutPass melakukan upsert pass berversi (PUT /passes/{ticket_ref}).
// 201 = pass baru (Created=true); 200 = diperbarui atau versi tersimpan dikembalikan (Applied=false).
func (c *Client) PutPass(ctx context.Context, ticketRef string, in PassUpsert) (*PassUpsertResult, error) {
	var out PassUpsertResult
	status, err := c.do(ctx, "upsertPass", http.MethodPut, "/passes/"+url.PathEscape(ticketRef), nil, in, &out, http.StatusOK, http.StatusCreated)
	if err != nil {
		return nil, err
	}
	out.Created = status == http.StatusCreated
	return &out, nil
}

// GetPass mengambil status satu pass. Pass yang tidak ada → galat yang memenuhi errors.Is(err, ErrNotFound).
func (c *Client) GetPass(ctx context.Context, ticketRef string) (*Pass, error) {
	var out Pass
	if _, err := c.do(ctx, "getPass", http.MethodGet, "/passes/"+url.PathEscape(ticketRef), nil, nil, &out, http.StatusOK); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListPasses mengambil satu halaman pass per event (deteksi drift), cursor = ticket_ref terakhir.
func (c *Client) ListPasses(ctx context.Context, p ListPassesParams) (*PassList, error) {
	q := url.Values{}
	q.Set("event_ref", p.EventRef)
	setIf(q, "after", p.After)
	setLimit(q, p.Limit)
	var out PassList
	if _, err := c.do(ctx, "listPasses", http.MethodGet, "/passes", q, nil, &out, http.StatusOK); err != nil {
		return nil, err
	}
	return &out, nil
}

// CheckinPass mencatat check-in manual dari panel core (entry_method=manual, idempoten di mitra).
func (c *Client) CheckinPass(ctx context.Context, ticketRef string, in CheckinRequest) (*ScanResult, error) {
	var out ScanResult
	if _, err := c.do(ctx, "checkinPass", http.MethodPost, "/passes/"+url.PathEscape(ticketRef)+"/checkin", nil, in, &out, http.StatusOK); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateDevice membuat perangkat gerbang dan token pemasangan sekali pakai.
func (c *Client) CreateDevice(ctx context.Context, in DeviceCreate) (*DeviceCreated, error) {
	var out DeviceCreated
	if _, err := c.do(ctx, "createDevice", http.MethodPost, "/devices", nil, in, &out, http.StatusCreated); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListDevices mengambil satu halaman perangkat (filter event/status opsional).
func (c *Client) ListDevices(ctx context.Context, p ListDevicesParams) (*DeviceList, error) {
	q := url.Values{}
	setIf(q, "event_ref", p.EventRef)
	setIf(q, "status", p.Status)
	setIf(q, "cursor", p.Cursor)
	setLimit(q, p.Limit)
	var out DeviceList
	if _, err := c.do(ctx, "listDevices", http.MethodGet, "/devices", q, nil, &out, http.StatusOK); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteDevice mencabut perangkat (DELETE /devices/{id}, 204).
func (c *Client) DeleteDevice(ctx context.Context, deviceID string) error {
	_, err := c.do(ctx, "revokeDevice", http.MethodDelete, "/devices/"+url.PathEscape(deviceID), nil, nil, nil, http.StatusNoContent)
	return err
}

// RecentScans mengambil pemindaian terbaru suatu event (limit 1..200, 0 = bawaan server).
func (c *Client) RecentScans(ctx context.Context, eventRef string, limit int) ([]RecentScan, error) {
	q := url.Values{}
	setIf(q, "event_ref", eventRef)
	setLimit(q, limit)
	var out struct {
		Items []RecentScan `json:"items"`
	}
	if _, err := c.do(ctx, "listRecentScans", http.MethodGet, "/scans/recent", q, nil, &out, http.StatusOK); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// ListDeliveries mengambil satu halaman pengiriman webhook mitra → core.
func (c *Client) ListDeliveries(ctx context.Context, p ListDeliveriesParams) (*WebhookDeliveryList, error) {
	q := url.Values{}
	setIf(q, "status", p.Status)
	setIf(q, "cursor", p.Cursor)
	setLimit(q, p.Limit)
	var out WebhookDeliveryList
	if _, err := c.do(ctx, "listWebhookDeliveries", http.MethodGet, "/webhook-deliveries", q, nil, &out, http.StatusOK); err != nil {
		return nil, err
	}
	return &out, nil
}

// RetryDelivery menjadwalkan ulang satu pengiriman webhook (202).
func (c *Client) RetryDelivery(ctx context.Context, deliveryID string) (*WebhookDelivery, error) {
	var out WebhookDelivery
	if _, err := c.do(ctx, "retryWebhookDelivery", http.MethodPost, "/webhook-deliveries/"+url.PathEscape(deliveryID)+"/retry", nil, nil, &out, http.StatusAccepted); err != nil {
		return nil, err
	}
	return &out, nil
}

// Status mengambil kesehatan mitra untuk panel Integrasi.
func (c *Client) Status(ctx context.Context) (*PartnerStatus, error) {
	var out PartnerStatus
	if _, err := c.do(ctx, "getPartnerStatus", http.MethodGet, "/status", nil, nil, &out, http.StatusOK); err != nil {
		return nil, err
	}
	return &out, nil
}

func setIf(q url.Values, k, v string) {
	if v != "" {
		q.Set(k, v)
	}
}

func setLimit(q url.Values, limit int) {
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
}

// do mengirim satu permintaan dan men-decode respons sukses ke out (boleh nil).
func (c *Client) do(ctx context.Context, op, method, path string, q url.Values, in, out any, okStatus ...int) (int, error) {
	u := c.baseURL + apiPrefix + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, fmt.Errorf("absensiclient %s: encode: %w", op, err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return 0, fmt.Errorf("absensiclient %s: %w", op, err)
	}
	req.Header.Set("X-Api-Key", c.apiKey)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json, application/problem+json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.headerFunc != nil {
		c.headerFunc(ctx, req.Header)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, &TransportError{Op: op, Err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return resp.StatusCode, &TransportError{Op: op, Err: err}
	}

	for _, s := range okStatus {
		if resp.StatusCode != s {
			continue
		}
		if out != nil && len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, out); err != nil {
				return resp.StatusCode, &DecodeError{Op: op, StatusCode: resp.StatusCode, Err: err}
			}
		}
		return resp.StatusCode, nil
	}
	return resp.StatusCode, newAPIError(op, resp, raw)
}
