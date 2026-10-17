package tripay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Int64 menerima angka JSON (bulat/pecahan), string berisi angka, atau null.
// Valid false bila null/kosong.
type Int64 struct {
	V     int64
	Valid bool
}

// UnmarshalJSON mengurai nilai toleran tipe.
func (n *Int64) UnmarshalJSON(b []byte) error {
	*n = Int64{}
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	s := string(b)
	if b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		*n = Int64{V: v, Valid: true}
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Errorf("tripay: angka tidak valid %q", s)
	}
	*n = Int64{V: int64(math.Round(f)), Valid: true}
	return nil
}

// Float menerima number atau string berisi angka (mis. percent "0.70").
type Float struct {
	V     float64
	Valid bool
}

// UnmarshalJSON mengurai nilai toleran tipe.
func (n *Float) UnmarshalJSON(b []byte) error {
	*n = Float{}
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	s := string(b)
	if b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("tripay: angka tidak valid %q", s)
	}
	*n = Float{V: f, Valid: true}
	return nil
}

// String menerima string, angka (mis. pay_code numerik), atau null.
type String string

// UnmarshalJSON mengurai nilai toleran tipe.
func (s *String) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*s = ""
		return nil
	}
	if b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = String(v)
		return nil
	}
	if b[0] == '{' || b[0] == '[' {
		return fmt.Errorf("tripay: diharapkan string, dapat %s", string(b[:1]))
	}
	// Angka atau boolean: pakai representasi literal JSON apa adanya.
	*s = String(string(b))
	return nil
}

// Time menerima unix detik (angka atau string angka), string tanggal
// "2006-01-02 15:04:05" (WIB) / RFC 3339, atau null.
type Time struct {
	T     time.Time
	Valid bool
}

var wib = time.FixedZone("WIB", 7*3600)

// UnmarshalJSON mengurai nilai toleran tipe.
func (t *Time) UnmarshalJSON(b []byte) error {
	*t = Time{}
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	s := string(b)
	if b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
	}
	s = strings.TrimSpace(s)
	if s == "" || s == "0" {
		return nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		*t = Time{T: time.Unix(v, 0).UTC(), Valid: true}
		return nil
	}
	if v, err := time.Parse(time.RFC3339, s); err == nil {
		*t = Time{T: v.UTC(), Valid: true}
		return nil
	}
	if v, err := time.ParseInLocation("2006-01-02 15:04:05", s, wib); err == nil {
		*t = Time{T: v.UTC(), Valid: true}
		return nil
	}
	return fmt.Errorf("tripay: waktu tidak valid %q", s)
}

// LenientTime seperti Time, tetapi tidak pernah menggagalkan decode: format yang
// tidak dikenal dianggap kosong (Valid false). Dipakai untuk field informasional
// (created_at) agar satu nilai aneh tidak menggagalkan rekonsiliasi.
type LenientTime struct{ Time }

// UnmarshalJSON mengurai nilai toleran tipe tanpa galat.
func (t *LenientTime) UnmarshalJSON(b []byte) error {
	if err := t.Time.UnmarshalJSON(b); err != nil {
		t.Time = Time{}
	}
	return nil
}

// Pagination adalah blok pagination respons daftar Tripay (toleran tipe; field
// lain seperti offset dan next_page diabaikan).
type Pagination struct {
	CurrentPage  Int64 `json:"current_page"`
	LastPage     Int64 `json:"last_page"`
	PerPage      Int64 `json:"per_page"`
	TotalRecords Int64 `json:"total_records"`
}

// Fee adalah komponen biaya kanal (flat + persen).
type Fee struct {
	Flat    Int64 `json:"flat"`
	Percent Float `json:"percent"`
}

// Channel adalah satu kanal dari merchant/payment-channel.
type Channel struct {
	Group         string `json:"group"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	FeeMerchant   Fee    `json:"fee_merchant"`
	FeeCustomer   Fee    `json:"fee_customer"`
	TotalFee      Fee    `json:"total_fee"`
	MinimumFee    Int64  `json:"minimum_fee"`
	MaximumFee    Int64  `json:"maximum_fee"`
	MinimumAmount Int64  `json:"minimum_amount"`
	MaximumAmount Int64  `json:"maximum_amount"`
	IconURL       string `json:"icon_url"`
	Active        bool   `json:"active"`
}

// Instruction adalah langkah bayar (teks; allow_html diabaikan).
type Instruction struct {
	Title string   `json:"title"`
	Steps []string `json:"steps"`
}

// Transaction adalah data transaksi dari create, detail, atau daftar
// merchant/transactions. Pada merchant T38300 fee dibebankan ke pelanggan:
// Amount = harga + fee_customer.
type Transaction struct {
	Reference      string        `json:"reference"`
	MerchantRef    String        `json:"merchant_ref"`
	PaymentMethod  string        `json:"payment_method"`
	PaymentName    string        `json:"payment_name"`
	Amount         Int64         `json:"amount"`
	FeeMerchant    Int64         `json:"fee_merchant"`
	FeeCustomer    Int64         `json:"fee_customer"`
	TotalFee       Int64         `json:"total_fee"`
	AmountReceived Int64         `json:"amount_received"`
	PayCode        String        `json:"pay_code"`
	PayURL         String        `json:"pay_url"`
	CheckoutURL    String        `json:"checkout_url"`
	Status         string        `json:"status"`
	ExpiredTime    Time          `json:"expired_time"`
	PaidAt         Time          `json:"paid_at"`
	CreatedAt      LenientTime   `json:"created_at"`
	QRString       String        `json:"qr_string"`
	QRURL          String        `json:"qr_url"`
	Note           String        `json:"note"`
	Instructions   []Instruction `json:"instructions"`
}

// Callback adalah body callback payment_status (struktur resmi).
type Callback struct {
	Reference         string `json:"reference"`
	MerchantRef       String `json:"merchant_ref"`
	PaymentMethod     string `json:"payment_method"`
	PaymentMethodCode string `json:"payment_method_code"`
	TotalAmount       Int64  `json:"total_amount"`
	FeeMerchant       Int64  `json:"fee_merchant"`
	FeeCustomer       Int64  `json:"fee_customer"`
	TotalFee          Int64  `json:"total_fee"`
	AmountReceived    Int64  `json:"amount_received"`
	IsClosedPayment   Int64  `json:"is_closed_payment"`
	Status            string `json:"status"`
	PaidAt            Time   `json:"paid_at"`
	Note              String `json:"note"`
}

// envelope adalah bungkus respons Tripay; galat tetap JSON walau non-2xx.
// Pagination hanya ada pada respons daftar (merchant/transactions).
type envelope struct {
	Success    bool            `json:"success"`
	Message    string          `json:"message"`
	Data       json.RawMessage `json:"data"`
	Pagination json.RawMessage `json:"pagination"`

	status int // kode HTTP respons (bukan dari JSON)
}
