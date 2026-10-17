// Package payment mengelola attempt pembayaran (Tripay lewat interface netral
// Provider), callback ber-HMAC, mesin status tunggal ApplyProviderStatus,
// sweeper, dan refund (docs/PLAN.md §4a, §4b). Lock DB tidak pernah dipegang
// selama I/O jaringan; urutan kunci baku registrations -> payments -> tickets -> events.
package payment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
)

// Status payment (CHECK di 00030).
const (
	StatusCreating     = "CREATING"
	StatusUnpaid       = "UNPAID"
	StatusPaid         = "PAID"
	StatusExpired      = "EXPIRED"
	StatusFailed       = "FAILED"
	StatusCreateFailed = "CREATE_FAILED"
	StatusRefund       = "REFUND"
)

// Channel adalah kanal bayar netral vendor (biaya = biaya pelanggan).
type Channel struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Group      string  `json:"group"`
	IconURL    string  `json:"icon_url,omitempty"`
	FeeFlat    int64   `json:"fee_flat"`
	FeePercent float64 `json:"fee_percent"`
	MinAmount  int64   `json:"min_amount,omitempty"` // 0 = tanpa batas
	MaxAmount  int64   `json:"max_amount,omitempty"` // 0 = tanpa batas
	// MinFee/MaxFee: batas biaya kanal (minimum_fee/maximum_fee Tripay); 0 = tanpa batas (BL-65).
	MinFee int64 `json:"min_fee,omitempty"`
	MaxFee int64 `json:"max_fee,omitempty"`
	// MerchantFee: sebagian biaya kanal ditanggung merchant (fee_merchant tidak nol),
	// sehingga biaya minimum tidak otomatis dibebankan ke pelanggan.
	MerchantFee bool `json:"-"`
	Active      bool `json:"-"`
}

// CreateInput adalah permintaan membuat transaksi.
type CreateInput struct {
	Method        string
	MerchantRef   string
	Amount        int64 // harga tiket (Σ price × qty)
	ItemSKU       string
	ItemName      string
	CustomerName  string
	CustomerEmail string
	// CustomerPhone hanya diisi untuk kanal yang mewajibkan nomor HP (sudah
	// divalidasi, bentuk 08xx). Tidak pernah disimpan atau dicatat di log.
	CustomerPhone string
	CallbackURL   string
	ReturnURL     string
	ExpiresAt     time.Time
}

// Instruction adalah langkah bayar (teks biasa).
type Instruction struct {
	Title string   `json:"title"`
	Steps []string `json:"steps"`
}

// Txn adalah transaksi menurut provider. TotalAmount = yang dibayar pelanggan
// (harga + fee_customer pada merchant T38300).
type Txn struct {
	Reference      string
	MerchantRef    string
	Method         string
	Status         string
	TotalAmount    int64
	FeeMerchant    int64
	FeeCustomer    int64
	TotalFee       int64
	AmountReceived int64
	HasAmounts     bool // TotalAmount dan FeeCustomer ada di respons
	HasReceived    bool // AmountReceived dan TotalFee ada di respons
	PayCode        string
	CheckoutURL    string
	PayURL         string
	QRString       string
	QRURL          string
	ExpiresAt      time.Time
	PaidAt         time.Time
	CreatedAt      time.Time // dari daftar transaksi (rekonsiliasi); nol bila tidak ada
	Instructions   []Instruction
}

// TxnPage adalah satu halaman daftar transaksi merchant (terbaru dulu).
type TxnPage struct {
	Items       []Txn
	Undecodable int // baris yang gagal diurai (dilewati)
	LastPage    int // 0 = tidak diketahui
}

// TxnLister adalah kemampuan opsional Provider untuk mendaftar transaksi
// merchant, dipakai rekonsiliasi harian (BL-58).
type TxnLister interface {
	ListTransactions(ctx context.Context, status string, page, perPage int) (*TxnPage, error)
}

// Callback adalah callback status yang SUDAH terverifikasi signature-nya.
type Callback struct {
	Event string
	Txn
	Note string
}

// Provider adalah interface netral payment gateway (Branch by Abstraction;
// satu adapter: tripay).
type Provider interface {
	Name() string
	Channels(ctx context.Context) ([]Channel, error)
	Create(ctx context.Context, in CreateInput) (*Txn, error)
	// Status membaca status lewat transaction/detail.
	Status(ctx context.Context, reference string) (*Txn, error)
	// Lookup mencari transaksi berdasarkan merchant_ref (rekonsiliasi create
	// yang timeout). nil, nil bila tidak ada.
	Lookup(ctx context.Context, merchantRef string) (*Txn, error)
	// ParseCallback memverifikasi signature atas byte mentah body lalu
	// mengurai payload dari byte yang sama.
	ParseCallback(h http.Header, body []byte) (*Callback, error)
}

// Galat callback.
var (
	ErrInvalidSignature  = errors.New("payment: signature callback tidak valid")
	ErrUnsupportedEvent  = errors.New("payment: X-Callback-Event tidak didukung")
	ErrMalformedCallback = errors.New("payment: body callback tidak valid")
)

// IsPermanent: penolakan permanen provider (4xx / success:false) -> CREATE_FAILED.
func IsPermanent(err error) bool { return tripay.IsPermanent(err) }

// IsAuthError: provider menolak kredensial merchant (401/403). Masalah konfigurasi,
// bukan metode: peserta melihat 503 PAYMENT_UNAVAILABLE, admin melihat log ERROR.
func IsAuthError(err error) bool { return tripay.IsAuthError(err) }

// IsRateLimited: provider membatasi laju (429); galat sementara.
func IsRateLimited(err error) bool { return tripay.IsRateLimited(err) }

// RetryAfter: jeda yang diminta provider pada 429 (0 bila tidak ada).
func RetryAfter(err error) time.Duration { return tripay.RetryAfterOf(err) }

// IsNotFound: provider tidak mengenal transaksi itu (404).
func IsNotFound(err error) bool { return tripay.IsNotFound(err) }

// TripayProvider adalah adapter Provider untuk Tripay.
type TripayProvider struct {
	C *tripay.Client
}

// Name mengembalikan "tripay".
func (p *TripayProvider) Name() string { return "tripay" }

// Channels mengembalikan kanal (cache 5 mnt di klien).
func (p *TripayProvider) Channels(ctx context.Context) ([]Channel, error) {
	list, err := p.C.Channels(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Channel, 0, len(list))
	for _, c := range list {
		out = append(out, Channel{Code: c.Code, Name: c.Name, Group: c.Group, IconURL: c.IconURL,
			FeeFlat: c.FeeCustomer.Flat.V, FeePercent: c.FeeCustomer.Percent.V,
			MinAmount: c.MinimumAmount.V, MaxAmount: c.MaximumAmount.V,
			MinFee: max(c.MinimumFee.V, 0), MaxFee: max(c.MaximumFee.V, 0),
			MerchantFee: c.FeeMerchant.Flat.V > 0 || c.FeeMerchant.Percent.V > 0, Active: c.Active})
	}
	return out, nil
}

// ListTransactions memanggil merchant/transactions (terbaru dulu) untuk rekonsiliasi.
func (p *TripayProvider) ListTransactions(ctx context.Context, status string, page, perPage int) (*TxnPage, error) {
	pg, err := p.C.ListTransactions(ctx, status, page, perPage)
	if err != nil {
		return nil, err
	}
	out := &TxnPage{Undecodable: pg.Undecodable, LastPage: pg.LastPage, Items: make([]Txn, 0, len(pg.Items))}
	for i := range pg.Items {
		out.Items = append(out.Items, *fromTripay(&pg.Items[i]))
	}
	return out, nil
}

func fromTripay(t *tripay.Transaction) *Txn {
	out := &Txn{
		Reference: t.Reference, MerchantRef: string(t.MerchantRef), Method: t.PaymentMethod, Status: strings.ToUpper(t.Status),
		TotalAmount: t.Amount.V, FeeMerchant: t.FeeMerchant.V, FeeCustomer: t.FeeCustomer.V, TotalFee: t.TotalFee.V,
		AmountReceived: t.AmountReceived.V, HasAmounts: t.Amount.Valid && t.FeeCustomer.Valid,
		HasReceived: t.AmountReceived.Valid && t.TotalFee.Valid,
		PayCode:     string(t.PayCode), CheckoutURL: string(t.CheckoutURL), PayURL: string(t.PayURL),
		QRString: string(t.QRString), QRURL: string(t.QRURL),
	}
	if t.ExpiredTime.Valid {
		out.ExpiresAt = t.ExpiredTime.T
	}
	if t.PaidAt.Valid {
		out.PaidAt = t.PaidAt.T
	}
	if t.CreatedAt.Valid {
		out.CreatedAt = t.CreatedAt.T
	}
	for _, in := range t.Instructions {
		out.Instructions = append(out.Instructions, Instruction{Title: in.Title, Steps: in.Steps})
	}
	return out
}

// Create memanggil transaction/create.
func (p *TripayProvider) Create(ctx context.Context, in CreateInput) (*Txn, error) {
	t, err := p.C.Create(ctx, tripay.CreateRequest{
		Method: in.Method, MerchantRef: in.MerchantRef, Amount: in.Amount,
		CustomerName: in.CustomerName, CustomerEmail: in.CustomerEmail, CustomerPhone: in.CustomerPhone,
		OrderItems:  []tripay.OrderItem{{SKU: in.ItemSKU, Name: in.ItemName, Price: in.Amount, Quantity: 1}},
		CallbackURL: in.CallbackURL, ReturnURL: in.ReturnURL, ExpiredTime: in.ExpiresAt.Unix(),
	})
	if err != nil {
		return nil, err
	}
	return fromTripay(t), nil
}

// Status memanggil transaction/detail.
func (p *TripayProvider) Status(ctx context.Context, reference string) (*Txn, error) {
	t, err := p.C.Detail(ctx, reference)
	if err != nil {
		return nil, err
	}
	return fromTripay(t), nil
}

// Lookup memanggil merchant/transactions?merchant_ref=.
func (p *TripayProvider) Lookup(ctx context.Context, merchantRef string) (*Txn, error) {
	t, err := p.C.FindByMerchantRef(ctx, merchantRef)
	if err != nil || t == nil {
		return nil, err
	}
	return fromTripay(t), nil
}

// ParseCallback memverifikasi X-Callback-Signature (hmac.Equal atas byte
// mentah) dan X-Callback-Event, lalu json.Unmarshal dari byte yang sama.
func (p *TripayProvider) ParseCallback(h http.Header, body []byte) (*Callback, error) {
	if !tripay.VerifyCallbackSignature(p.C.PrivateKey, body, h.Get("X-Callback-Signature")) {
		return nil, ErrInvalidSignature
	}
	event := strings.TrimSpace(h.Get("X-Callback-Event"))
	if event != "payment_status" {
		return &Callback{Event: event}, ErrUnsupportedEvent
	}
	var cb tripay.Callback
	if err := json.Unmarshal(body, &cb); err != nil {
		return &Callback{Event: event}, ErrMalformedCallback
	}
	if cb.Reference == "" && cb.MerchantRef == "" {
		return &Callback{Event: event}, ErrMalformedCallback
	}
	out := &Callback{Event: event, Note: string(cb.Note), Txn: Txn{
		Reference: cb.Reference, MerchantRef: string(cb.MerchantRef), Method: cb.PaymentMethodCode,
		Status: strings.ToUpper(strings.TrimSpace(cb.Status)), TotalAmount: cb.TotalAmount.V,
		FeeMerchant: cb.FeeMerchant.V, FeeCustomer: cb.FeeCustomer.V, TotalFee: cb.TotalFee.V,
		AmountReceived: cb.AmountReceived.V, HasAmounts: cb.TotalAmount.Valid && cb.FeeCustomer.Valid,
		HasReceived: cb.AmountReceived.Valid && cb.TotalFee.Valid,
	}}
	if cb.PaidAt.Valid {
		out.PaidAt = cb.PaidAt.T
	}
	return out, nil
}
