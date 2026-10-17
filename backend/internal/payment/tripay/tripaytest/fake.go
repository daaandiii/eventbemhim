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
	"slices"
	"sort"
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
	CreateOK           CreateMode = iota
	CreateReject                  // HTTP 400 JSON success:false
	CreateTimeout                 // tidur Delay lalu sukses (klien sudah timeout)
	Create500                     // HTTP 500
	CreateUnauthorized            // HTTP 401 (kredensial merchant ditolak)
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
	CreatedAt   int64 // unix detik; diisi saat create/Inject
	TotalDelta  int64 // menggeser amount (total) di detail/daftar (uji nominal tidak cocok)
	seq         int   // urutan pembuatan (daftar terbaru dulu)
}

// Total adalah nominal yang dibayar pelanggan (fee dibebankan ke pelanggan).
func (t Tx) Total() int64 { return t.Price + t.FeeCustomer }

// Server adalah Fake Tripay.
type Server struct {
	*httptest.Server

	mu          sync.Mutex
	txs         map[string]*Tx // reference -> tx
	byRef       map[string]string
	seq         int
	down        bool
	createMode  CreateMode
	rateLimited int    // jumlah create berikutnya yang dibalas 429
	lastPhone   string // customer_phone pada create terakhir
	tag         string // awalan reference unik per instans (provider_ref UNIQUE lintas tes)
	Delay       time.Duration
	Calls       map[string]int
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

// SetRateLimited membuat n create berikutnya dibalas HTTP 429 (Retry-After: 1).
func (s *Server) SetRateLimited(n int) { s.mu.Lock(); s.rateLimited = n; s.mu.Unlock() }

// LastCustomerPhone mengembalikan customer_phone pada create terakhir ("" bila tidak dikirim).
func (s *Server) LastCustomerPhone() string { s.mu.Lock(); defer s.mu.Unlock(); return s.lastPhone }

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

// SetTotalDelta menggeser amount (total) dan amount_received transaksi pada
// respons detail dan daftar, untuk menguji nominal yang tidak cocok.
func (s *Server) SetTotalDelta(reference string, delta int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.txs[reference]; ok {
		t.TotalDelta = delta
	}
}

// Inject menyimpan transaksi langsung di fake (mis. transaksi merchant_ref asing
// atau milik instans lain) lalu mengembalikan reference-nya. Status kosong =
// UNPAID; PAID tanpa PaidAt diisi waktu sekarang.
func (s *Server) Inject(t Tx) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	if t.Reference == "" {
		t.Reference = fmt.Sprintf("DEV-T%s%05d", s.tag, s.seq)
	}
	if t.Status == "" {
		t.Status = "UNPAID"
	}
	if t.CreatedAt == 0 {
		t.CreatedAt = time.Now().Unix()
	}
	if t.Status == "PAID" && t.PaidAt == 0 {
		t.PaidAt = time.Now().Unix()
	}
	if t.Method == "" {
		t.Method = "BRIVA"
	}
	t.seq = s.seq
	s.txs[t.Reference] = &t
	if t.MerchantRef != "" {
		s.byRef[t.MerchantRef] = t.Reference
	}
	return t.Reference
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
		// OVO aktif tetapi wajib customer_phone; hanya tampil bila ada di allowlist eksplisit.
		{"group": "E-Wallet", "code": "OVO", "name": "OVO", "type": "direct",
			"fee_merchant": map[string]any{"flat": 0, "percent": 0}, "fee_customer": map[string]any{"flat": 0, "percent": "3.00"},
			"total_fee": map[string]any{"flat": 0, "percent": "3.00"}, "minimum_fee": nil, "maximum_fee": nil,
			"minimum_amount": 1000, "maximum_amount": 2000000, "icon_url": "", "active": true},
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
	limited := s.rateLimited > 0
	if limited {
		s.rateLimited--
	}
	s.lastPhone = req.CustomerPhone
	s.mu.Unlock()
	if limited {
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"success": false, "message": "Too Many Requests"})
		return
	}
	switch mode {
	case CreateReject:
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Payment channel is not enabled"})
		return
	case Create500:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "message": "Internal Server Error"})
		return
	case CreateUnauthorized:
		writeJSON(w, http.StatusUnauthorized, map[string]any{"success": false, "message": "Invalid API Key"})
		return
	}
	if req.Method == "OVO" && req.CustomerPhone == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "customer_phone is required"})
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
		CallbackURL: req.CallbackURL, ReturnURL: req.ReturnURL, CreatedAt: time.Now().Unix(), seq: s.seq}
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
		"amount": t.Total() + t.TotalDelta, "fee_merchant": t.FeeMerchant, "fee_customer": t.FeeCustomer,
		"total_fee": t.FeeMerchant + t.FeeCustomer, "amount_received": t.Price - t.FeeMerchant + t.TotalDelta,
		"pay_code": payCode, "pay_url": nil, "checkout_url": "https://tripay.co.id/checkout/" + t.Reference,
		"status": t.Status, "expired_time": t.ExpiredTime, "paid_at": paidAt, "note": nil, "created_at": t.CreatedAt,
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
	q := r.URL.Query()
	data := []map[string]any{}
	if q.Has("merchant_ref") {
		if ref, ok := s.byRef[q.Get("merchant_ref")]; ok {
			data = append(data, s.txJSON(s.txs[ref]))
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Success", "data": data,
			"pagination": map[string]any{"total": len(data)}})
		return
	}
	// Daftar: filter status, urut terbaru dulu (sort=desc, bawaan Tripay), paginasi
	// page/per_page (per_page maks 50) dengan blok pagination seperti Tripay.
	s.Calls["transactions_list"]++
	list := make([]*Tx, 0, len(s.txs))
	for _, t := range s.txs {
		if st := q.Get("status"); st == "" || t.Status == st {
			list = append(list, t)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].seq > list[j].seq })
	if q.Get("sort") == "asc" {
		slices.Reverse(list)
	}
	page, _ := strconv.Atoi(q.Get("page"))
	page = max(page, 1)
	per, _ := strconv.Atoi(q.Get("per_page"))
	if per <= 0 {
		per = 25
	}
	per = min(per, 50)
	from := min((page-1)*per, len(list))
	to := min(from+per, len(list))
	for _, t := range list[from:to] {
		data = append(data, s.txJSON(t))
	}
	last := max(1, (len(list)+per-1)/per)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Success", "data": data,
		"pagination": map[string]any{"sort": "desc", "offset": map[string]any{"from": from + 1, "to": to},
			"current_page": page, "previous_page": nil, "next_page": nil, "last_page": last,
			"per_page": per, "total_records": len(list)}})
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
