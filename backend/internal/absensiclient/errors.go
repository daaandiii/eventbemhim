package absensiclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
)

// Sentinel untuk errors.Is terhadap *APIError.
var (
	ErrUnauthorized = errors.New("absensiclient: API key ditolak mitra")
	ErrNotFound     = errors.New("absensiclient: tidak ditemukan di mitra")
	ErrInvalid      = errors.New("absensiclient: permintaan ditolak mitra (validasi)")
	ErrConflict     = errors.New("absensiclient: konflik di mitra")
	ErrRateLimited  = errors.New("absensiclient: dibatasi mitra")
	ErrServer       = errors.New("absensiclient: galat server mitra")
)

// FieldError adalah satu galat validasi per field (Problem.errors).
type FieldError struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message,omitempty"`
}

// APIError adalah balasan non-sukses dari mitra (application/problem+json bila tersedia).
type APIError struct {
	Op         string
	StatusCode int
	Type       string       `json:"type"`
	Title      string       `json:"title"`
	Detail     string       `json:"detail"`
	Code       string       `json:"code"`
	RequestID  string       `json:"request_id"`
	Errors     []FieldError `json:"errors"`
}

func (e *APIError) Error() string {
	msg := fmt.Sprintf("absensiclient %s: HTTP %d", e.Op, e.StatusCode)
	if e.Code != "" {
		msg += " " + e.Code
	}
	if e.Detail != "" {
		msg += ": " + e.Detail
	} else if e.Title != "" {
		msg += ": " + e.Title
	}
	return msg
}

// Is memetakan status HTTP ke sentinel (errors.Is(err, ErrNotFound), dst.).
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden
	case ErrNotFound:
		return e.StatusCode == http.StatusNotFound
	case ErrInvalid:
		return e.StatusCode == http.StatusBadRequest || e.StatusCode == http.StatusUnprocessableEntity
	case ErrConflict:
		return e.StatusCode == http.StatusConflict
	case ErrRateLimited:
		return e.StatusCode == http.StatusTooManyRequests
	case ErrServer:
		return e.StatusCode >= 500
	}
	return false
}

func newAPIError(op string, resp *http.Response, raw []byte) *APIError {
	e := &APIError{}
	// Body bukan problem+json (mis. dari proxy) diabaikan; status tetap tercatat.
	_ = json.Unmarshal(raw, e)
	e.Op = op
	e.StatusCode = resp.StatusCode
	if e.RequestID == "" {
		e.RequestID = resp.Header.Get("X-Request-Id")
	}
	return e
}

// TransportError adalah kegagalan jaringan/timeout sebelum balasan lengkap diterima.
type TransportError struct {
	Op  string
	Err error
}

func (e *TransportError) Error() string {
	return "absensiclient " + e.Op + ": transport: " + e.Err.Error()
}
func (e *TransportError) Unwrap() error { return e.Err }

// Timeout bernilai true bila penyebabnya batas waktu.
func (e *TransportError) Timeout() bool {
	if errors.Is(e.Err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(e.Err, &ne) && ne.Timeout()
}

// DecodeError adalah balasan sukses yang body-nya tidak sesuai kontrak.
type DecodeError struct {
	Op         string
	StatusCode int
	Err        error
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf("absensiclient %s: decode HTTP %d: %v", e.Op, e.StatusCode, e.Err)
}
func (e *DecodeError) Unwrap() error { return e.Err }

// IsRetryable bernilai true untuk galat sementara (transport, timeout, 429, 5xx) yang layak
// dicoba ulang oleh consumer/sweeper. Galat 4xx lain bersifat permanen.
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var te *TransportError
	if errors.As(err, &te) {
		return true
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.StatusCode == http.StatusTooManyRequests || ae.StatusCode >= 500
	}
	var de *DecodeError
	return errors.As(err, &de)
}
