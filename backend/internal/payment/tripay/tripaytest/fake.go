// Package tripaytest berisi Fake Tripay (httptest) untuk tes: meniru quirk
// tipe (percent string, min/max null, pay_code numerik, paid_at string),
// galat HTTP 400 berformat JSON, mode down (503), dan create yang lambat.
package tripaytest

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
)

// Kredensial uji (bukan rahasia).
const (
	MerchantCode = "T0001"
	APIKey       = "DEV-fake-api-key"
	PrivateKey   = "fake-private-key-untuk-tes"
)

// CreateMode mengatur perilaku transaction/create.
type CreateMode int

const (
	CreateOK      CreateMode = iota
	CreateReject             // HTTP 400 JSON success:false
	CreateTimeout            // tidur Delay lalu sukses (klien sudah timeout)
	Create500                // HTTP 500
)

// Tx adalah transaksi yang disimpan fake.
type Tx struct {
	Reference   string
	MerchantRef string
	Method      string
	Price       int64
	FeeCustomer int64
	FeeMerchant int64
	Status      string
	ExpiredTime int64
	PaidAt      int64
	CallbackURL string
	ReturnURL   string
}

// Total adalah nominal yang dibayar pelanggan (fee dibebankan ke pelanggan).
func (t Tx) Total() int64 { return t.Price + t.FeeCustomer }

// Server adalah Fake Tripay.
type Server struct {
	*httptest.Server

	mu         sync.Mutex
	txs        map[string]*Tx // reference -> tx
	byRef      map[string]string
	seq        int
	down       bool
	createMode CreateMode
	tag        string // awalan reference unik per instans (provider_ref UNIQUE lintas tes)
	Delay      time.Duration
	Calls      map[string]int
}

// New menyalakan Fake Tripay; ditutup otomatis lewat Close.
func New() *Server {
	s := &Server{txs: map[string]*Tx{}, byRef: map[string]string{}, Calls: map[string]int{}, Delay: 2 * time.Second,
		tag: strconv.FormatInt(time.Now().UnixNano()%1_000_000_000_000, 36)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /merchant/payment-channel", s.channels)
	mux.HandleFunc("POST /transaction/create", s.create)
	mux.HandleFunc("GET /transaction/detail", s.detail)
	mux.HandleFunc("GET /merchant/transactions", s.transactions)
	s.Server = httptest.NewServer(s.guard(mux))
	return s
}

// Client membuat tripay.Client yang mengarah ke fake.
func (s *Server) Client(timeout time.Duration) *tripay.Client {
	return tripay.New(s.URL, MerchantCode, APIKey, PrivateKey, &http.Client{Timeout: timeout})
}

// SetDown mengatur mode down (semua endpoint 503).
func (s *Server) SetDown(v bool) { s.mu.Lock(); s.down = v; s.mu.Unlock() }

// SetCreateMode mengatur perilaku create.
func (s *Server) SetCreateMode(m CreateMode) { s.mu.Lock(); s.createMode = m; s.mu.Unlock() }

// SetStatus mengubah status transaksi (PAID mengisi paid_at).
func (s *Server) SetStatus(reference, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.txs[reference]; ok {
		t.Status = status
		if status == "PAID" && t.PaidAt == 0 {
			t.PaidAt = time.Now().Unix()
		}
	}
}

// ByMerchantRef mengembalikan salinan transaksi berdasarkan merchant_ref.
func (s *Server) ByMerchantRef(ref string) (Tx, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.byRef[ref]
	if !ok {
		return Tx{}, false
	}
	return *s.txs[r], true
}

// Count mengembalikan jumlah panggilan endpoint (mis. "create").
func (s *Server) Count(op string) int { s.mu.Lock(); defer s.mu.Unlock(); return s.Calls[op] }

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		down := s.down
		s.mu.Unlock()
		if down {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "message": "Service Unavailable"})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+APIKey {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"success": false, "message": "Invalid API Key"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// feeFor meniru biaya sandbox: VA Rp4.250 (BCAVA Rp5.500), QRIS Rp750 + 0,7%, e-wallet 3%.
func feeFor(method string, amount int64) int64 {
	switch {
	case method == "BCAVA":
		return 5500
	case strings.HasSuffix(method, "VA"):
		return 4250
	case strings.HasPrefix(method, "QRIS"):
		return 750 + int64(math.Ceil(float64(amount)*0.007))
	default:
		return int64(math.Ceil(float64(amount) * 0.03))
	}
}

func (s *Server) channels(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.Calls["channels"]++
	s.mu.Unlock()
	// Quirk: percent sebagai string, minimum/maximum null, angka sebagai string.
	data := []map[string]any{
		{"group": "Virtual Account", "code": "BRIVA", "name": "BRI Virtual Account", "type": "direct",
			"fee_merchant": map[string]any{"flat": 0, "percent": 0}, "fee_customer": map[string]any{"flat": 4250, "percent": "0.00"},
			"total_fee": map[string]any{"flat": 4250, "percent": "0.00"}, "minimum_fee": nil, "maximum_fee": nil,
			"minimum_amount": 10000, "maximum_amount": "10000000", "icon_url": "https://tripay.co.id/images/briva.png", "active": true},
		{"group": "Virtual Account", "code": "BCAVA", "name": "BCA Virtual Account", "type": "direct",
			"fee_merchant": map[string]any{"flat": 0, "percent": 0}, "fee_customer": map[string]any{"flat": 5500, "percent": 0},
			"total_fee": map[string]any{"flat": 5500, "percent": 0}, "minimum_fee": nil, "maximum_fee": nil,
			"minimum_amount": 10000, "maximum_amount": 10000000, "icon_url": "", "active": true},
		{"group": "E-Wallet", "code": "QRIS", "name": "QRIS", "type": "direct",
			"fee_merchant": map[string]any{"flat": 0, "percent": "0"}, "fee_customer": map[string]any{"flat": 750, "percent": "0.70"},
			"total_fee": map[string]any{"flat": 750, "percent": "0.70"}, "minimum_fee": nil, "maximum_fee": nil,
			"minimum_amount": nil, "maximum_amount": 5000000, "icon_url": "", "active": true},
		{"group": "Convenience Store", "code": "ALFAMART", "name": "Alfamart", "type": "direct",
			"fee_merchant": map[string]any{"flat": 0, "percent": 0}, "fee_customer": map[string]any{"flat": 3500, "percent": 0},
			"total_fee": map[string]any{"flat": 3500, "percent": 0}, "minimum_fee": nil, "maximum_fee": nil,
			"minimum_amount": 10000, "maximum_amount": 2500000, "icon_url": "", "active": false},
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Success", "data": data})
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var req tripay.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Invalid JSON"})
		return
	}
	s.mu.Lock()
	s.Calls["create"]++
	mode, delay := s.createMode, s.Delay
	s.mu.Unlock()
	switch mode {
	case CreateReject:
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Payment channel is not enabled"})
		return
	case Create500:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "message": "Internal Server Error"})
		return
	}
	if req.Signature != tripay.Sign(PrivateKey, MerchantCode, req.MerchantRef, req.Amount) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Invalid signature"})
		return
	}
	var sum int64
	for _, it := range req.OrderItems {
		sum += it.Price * int64(it.Quantity)
	}
	if sum != req.Amount {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Amount mismatch with order items"})
		return
	}
	s.mu.Lock()
	if _, dup := s.byRef[req.MerchantRef]; dup {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Duplicate merchant_ref"})
		return
	}
	s.seq++
	t := &Tx{Reference: fmt.Sprintf("DEV-T%s%05d", s.tag, s.seq), MerchantRef: req.MerchantRef, Method: req.Method,
		Price: req.Amount, FeeCustomer: feeFor(req.Method, req.Amount), Status: "UNPAID", ExpiredTime: req.ExpiredTime,
		CallbackURL: req.CallbackURL, ReturnURL: req.ReturnURL}
	s.txs[t.Reference] = t
	s.byRef[t.MerchantRef] = t.Reference
	body := s.txJSON(t)
	s.mu.Unlock()
	if mode == CreateTimeout {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return // transaksi tetap tercipta di "Tripay" walau klien timeout
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "", "data": body})
}

// txJSON meniru bentuk respons detail/create (s.mu sudah dipegang).
func (s *Server) txJSON(t *Tx) map[string]any {
	var payCode any = ""
	if strings.HasSuffix(t.Method, "VA") {
		n, _ := strconv.ParseInt("8277"+fmt.Sprintf("%08d", s.seq), 10, 64)
		payCode = n // quirk: pay_code numerik
	}
	var paidAt any
	if t.PaidAt > 0 {
		paidAt = strconv.FormatInt(t.PaidAt, 10) // quirk: paid_at string
	}
	m := map[string]any{
		"reference": t.Reference, "merchant_ref": t.MerchantRef, "payment_selection_type": "static",
		"payment_method": t.Method, "payment_name": t.Method, "customer_name": "x", "customer_email": "x",
		"callback_url": t.CallbackURL, "return_url": t.ReturnURL,
		"amount": t.Total(), "fee_merchant": t.FeeMerchant, "fee_customer": t.FeeCustomer,
		"total_fee": t.FeeMerchant + t.FeeCustomer, "amount_received": t.Price - t.FeeMerchant,
		"pay_code": payCode, "pay_url": nil, "checkout_url": "https://tripay.co.id/checkout/" + t.Reference,
		"status": t.Status, "expired_time": t.ExpiredTime, "paid_at": paidAt, "note": nil,
		"instructions": []map[string]any{{"title": "Internet Banking", "steps": []string{"Login", "Bayar <b>{{pay_code}}</b>"}}},
	}
	if strings.HasPrefix(t.Method, "QRIS") {
		m["qr_string"] = "00020101021226" + t.Reference
		m["qr_url"] = "https://tripay.co.id/qr/" + t.Reference
	}
	return m
}

func (s *Server) detail(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Calls["detail"]++
	t, ok := s.txs[r.URL.Query().Get("reference")]
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "Transaction not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "", "data": s.txJSON(t)})
}

func (s *Server) transactions(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Calls["transactions"]++
	data := []map[string]any{}
	if ref, ok := s.byRef[r.URL.Query().Get("merchant_ref")]; ok {
		data = append(data, s.txJSON(s.txs[ref]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Success", "data": data,
		"pagination": map[string]any{"total": len(data)}})
}

// CallbackBody membuat body callback resmi untuk transaksi ref dengan status
// tertentu, beserta signature-nya. deltaTotal menggeser total_amount (uji
// nominal salah).
func (s *Server) CallbackBody(reference, status string, deltaTotal int64) ([]byte, string) {
	s.mu.Lock()
	t := *s.txs[reference]
	s.mu.Unlock()
	return BuildCallback(t, status, deltaTotal, PrivateKey)
}

// BuildCallback membuat body callback payment_status dan signature-nya.
func BuildCallback(t Tx, status string, deltaTotal int64, privateKey string) ([]byte, string) {
	var paidAt any
	if status == "PAID" {
		paidAt = time.Now().Unix()
	}
	body, _ := json.Marshal(map[string]any{
		"reference": t.Reference, "merchant_ref": t.MerchantRef, "payment_method": t.Method,
		"payment_method_code": t.Method, "total_amount": t.Total() + deltaTotal, "fee_merchant": t.FeeMerchant,
		"fee_customer": t.FeeCustomer, "total_fee": t.FeeMerchant + t.FeeCustomer,
		"amount_received": t.Price - t.FeeMerchant + deltaTotal, "is_closed_payment": 1, "status": status,
		"paid_at": paidAt, "note": nil,
	})
	return body, tripay.CallbackSignature(privateKey, body)
}
