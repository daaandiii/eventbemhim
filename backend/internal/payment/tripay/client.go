package tripay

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
	"sync"
	"time"
)

// DefaultBaseURL adalah endpoint sandbox. Produksi: https://tripay.co.id/api
// (jangan payment.tripay.co.id yang 302).
const DefaultBaseURL = "https://tripay.co.id/api-sandbox"

// ChannelCacheTTL adalah umur cache merchant/payment-channel.
const ChannelCacheTTL = 5 * time.Minute

const userAgent = "eventbemhim-core/1.0 (+tripay-adapter)"

// maxResponseBytes membatasi body respons Tripay yang dibaca.
const maxResponseBytes = 1 << 20

// Error adalah galat dari Tripay. Permanent true untuk HTTP 4xx (kecuali 429)
// atau success:false (attempt dianggap CREATE_FAILED); false untuk 429, timeout,
// 5xx, galat jaringan, atau galat parse (galat sementara).
type Error struct {
	Op         string
	Status     int
	Message    string
	Permanent  bool
	RetryAfter time.Duration // dari header Retry-After pada 429 (0 bila tidak ada)
	Err        error
}

func (e *Error) Error() string {
	msg := e.Message
	if e.Err != nil {
		msg = e.Err.Error()
	}
	return fmt.Sprintf("tripay %s: status %d: %s", e.Op, e.Status, msg)
}

func (e *Error) Unwrap() error { return e.Err }

// IsPermanent melaporkan apakah err adalah penolakan permanen Tripay.
func IsPermanent(err error) bool {
	var te *Error
	return errors.As(err, &te) && te.Permanent
}

// IsAuthError melaporkan HTTP 401/403 dari Tripay: kredensial merchant ditolak
// atau tidak cocok dengan TRIPAY_BASE_URL (sandbox vs produksi). Bukan salah peserta.
func IsAuthError(err error) bool {
	var te *Error
	return errors.As(err, &te) && (te.Status == http.StatusUnauthorized || te.Status == http.StatusForbidden)
}

// IsRateLimited melaporkan HTTP 429 dari Tripay (galat sementara; permintaan
// ditolak sebelum diproses).
func IsRateLimited(err error) bool {
	var te *Error
	return errors.As(err, &te) && te.Status == http.StatusTooManyRequests
}

// IsNotFound melaporkan HTTP 404 dari Tripay (mis. reference yang tidak dikenal
// di transaction/detail): transaksi tidak ada di Tripay.
func IsNotFound(err error) bool {
	var te *Error
	return errors.As(err, &te) && te.Status == http.StatusNotFound
}

// RetryAfterOf mengembalikan jeda Retry-After dari galat 429 (0 bila tidak ada).
func RetryAfterOf(err error) time.Duration {
	var te *Error
	if errors.As(err, &te) {
		return te.RetryAfter
	}
	return 0
}

// parseRetryAfter membaca Retry-After berbentuk detik (bentuk tanggal diabaikan).
func parseRetryAfter(v string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0
	}
	return time.Duration(min(n, 3600)) * time.Second
}

// Client adalah klien REST Tripay.
type Client struct {
	BaseURL      string
	MerchantCode string
	APIKey       string
	PrivateKey   string
	HTTP         *http.Client
	Now          func() time.Time

	mu        sync.Mutex
	channels  []Channel
	fetchedAt time.Time
}

// New membuat klien. hc nil berarti klien dengan timeout 15 dtk.
func New(baseURL, merchantCode, apiKey, privateKey string, hc *http.Client) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		MerchantCode: merchantCode,
		APIKey:       apiKey,
		PrivateKey:   privateKey,
		HTTP:         hc,
		Now:          time.Now,
	}
}

func (c *Client) do(ctx context.Context, op, method, path string, query url.Values, body any, out any) error {
	env, err := c.call(ctx, op, method, path, query, body)
	if err != nil {
		return err
	}
	if out != nil {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return &Error{Op: op, Status: env.status, Err: fmt.Errorf("data tidak valid: %w", err)}
		}
	}
	return nil
}

// call mengirim permintaan dan mengembalikan bungkus respons yang sukses
// (data belum diurai).
func (c *Client) call(ctx context.Context, op, method, path string, query url.Values, body any) (*envelope, error) {
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, &Error{Op: op, Permanent: true, Err: err}
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return nil, &Error{Op: op, Permanent: true, Err: err}
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, &Error{Op: op, Err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, &Error{Op: op, Status: resp.StatusCode, Err: err}
	}
	var env envelope
	jsonErr := json.Unmarshal(raw, &env)
	switch {
	case resp.StatusCode >= 500:
		return nil, &Error{Op: op, Status: resp.StatusCode, Message: env.Message}
	case resp.StatusCode == http.StatusTooManyRequests:
		// Dibatasi Tripay: sementara, bukan penolakan metode.
		return nil, &Error{Op: op, Status: resp.StatusCode, Message: env.Message, RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	case resp.StatusCode >= 400:
		return nil, &Error{Op: op, Status: resp.StatusCode, Message: env.Message, Permanent: true}
	case jsonErr != nil:
		return nil, &Error{Op: op, Status: resp.StatusCode, Err: fmt.Errorf("respons bukan JSON: %w", jsonErr)}
	case !env.Success:
		return nil, &Error{Op: op, Status: resp.StatusCode, Message: env.Message, Permanent: true}
	}
	env.status = resp.StatusCode
	return &env, nil
}

// Channels mengembalikan kanal merchant (cache 5 mnt). Bila refresh gagal dan
// cache lama masih ada, cache lama dipakai.
func (c *Client) Channels(ctx context.Context) ([]Channel, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.Now()
	if c.channels != nil && now.Sub(c.fetchedAt) < ChannelCacheTTL {
		return c.channels, nil
	}
	var list []Channel
	if err := c.do(ctx, "payment-channel", http.MethodGet, "/merchant/payment-channel", nil, nil, &list); err != nil {
		if c.channels != nil {
			return c.channels, nil
		}
		return nil, err
	}
	if list == nil {
		list = []Channel{}
	}
	c.channels, c.fetchedAt = list, now
	return list, nil
}

// OrderItem adalah satu baris order_items.
type OrderItem struct {
	SKU      string `json:"sku,omitempty"`
	Name     string `json:"name"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
}

// CreateRequest adalah body transaction/create (closed payment).
type CreateRequest struct {
	Method        string      `json:"method"`
	MerchantRef   string      `json:"merchant_ref"`
	Amount        int64       `json:"amount"`
	CustomerName  string      `json:"customer_name"`
	CustomerEmail string      `json:"customer_email"`
	CustomerPhone string      `json:"customer_phone,omitempty"`
	OrderItems    []OrderItem `json:"order_items"`
	CallbackURL   string      `json:"callback_url,omitempty"`
	ReturnURL     string      `json:"return_url,omitempty"`
	ExpiredTime   int64       `json:"expired_time"`
	Signature     string      `json:"signature"`
}

// Create memanggil transaction/create. Signature dihitung di sini.
func (c *Client) Create(ctx context.Context, req CreateRequest) (*Transaction, error) {
	req.Signature = Sign(c.PrivateKey, c.MerchantCode, req.MerchantRef, req.Amount)
	var tx Transaction
	if err := c.do(ctx, "create", http.MethodPost, "/transaction/create", nil, req, &tx); err != nil {
		return nil, err
	}
	if tx.Reference == "" {
		return nil, &Error{Op: "create", Status: http.StatusOK, Err: errors.New("reference kosong")}
	}
	return &tx, nil
}

// Detail memanggil transaction/detail (sumber status yang dipakai; check-status
// tidak dipakai).
func (c *Client) Detail(ctx context.Context, reference string) (*Transaction, error) {
	var tx Transaction
	q := url.Values{"reference": {reference}}
	if err := c.do(ctx, "detail", http.MethodGet, "/transaction/detail", q, nil, &tx); err != nil {
		return nil, err
	}
	return &tx, nil
}

// FindByMerchantRef mencari transaksi lewat merchant/transactions?merchant_ref=
// (rekonsiliasi create yang timeout). Mengembalikan nil, nil bila tidak ada.
func (c *Client) FindByMerchantRef(ctx context.Context, merchantRef string) (*Transaction, error) {
	var list []Transaction
	q := url.Values{"merchant_ref": {merchantRef}, "per_page": {"10"}}
	if err := c.do(ctx, "transactions", http.MethodGet, "/merchant/transactions", q, nil, &list); err != nil {
		var te *Error
		// Sebagian respons "tidak ada data" berupa 404/success:false.
		if errors.As(err, &te) && te.Permanent && te.Status == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	for i := range list {
		if string(list[i].MerchantRef) == merchantRef {
			return &list[i], nil
		}
	}
	return nil, nil
}

// TransactionPage adalah satu halaman merchant/transactions. Baris yang gagal
// diurai dilewati dan dihitung di Undecodable agar satu baris aneh tidak
// menggagalkan rekonsiliasi.
type TransactionPage struct {
	Items       []Transaction
	Undecodable int
	Page        int
	LastPage    int // 0 = tidak diketahui (tanpa blok pagination)
	Total       int // -1 = tidak diketahui
}

// ListTransactions memanggil merchant/transactions?page=&per_page=&sort=desc
// (terbaru dulu), opsional difilter status, untuk rekonsiliasi harian. Respons
// 404 "tidak ada data" dianggap halaman kosong.
func (c *Client) ListTransactions(ctx context.Context, status string, page, perPage int) (*TransactionPage, error) {
	q := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(perPage)}, "sort": {"desc"}}
	if status != "" {
		q.Set("status", status)
	}
	out := &TransactionPage{Page: page, Total: -1}
	env, err := c.call(ctx, "transactions", http.MethodGet, "/merchant/transactions", q, nil)
	if err != nil {
		if IsNotFound(err) {
			return out, nil
		}
		return nil, err
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(env.Data, &raws); err != nil {
		return nil, &Error{Op: "transactions", Status: env.status, Err: fmt.Errorf("data tidak valid: %w", err)}
	}
	out.Items = make([]Transaction, 0, len(raws))
	for _, raw := range raws {
		var tx Transaction
		if err := json.Unmarshal(raw, &tx); err != nil {
			out.Undecodable++
			continue
		}
		out.Items = append(out.Items, tx)
	}
	var p Pagination
	if len(env.Pagination) > 0 && json.Unmarshal(env.Pagination, &p) == nil {
		if p.LastPage.Valid && p.LastPage.V > 0 {
			out.LastPage = int(p.LastPage.V)
		}
		if p.TotalRecords.Valid {
			out.Total = int(p.TotalRecords.V)
		}
	}
	return out, nil
}
