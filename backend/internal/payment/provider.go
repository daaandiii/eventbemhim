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
	Active     bool    `json:"-"`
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
	Instructions   []Instruction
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
			MinAmount: c.MinimumAmount.V, MaxAmount: c.MaximumAmount.V, Active: c.Active})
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
	for _, in := range t.Instructions {
		out.Instructions = append(out.Instructions, Instruction{Title: in.Title, Steps: in.Steps})
	}
	return out
}

// Create memanggil transaction/create.
func (p *TripayProvider) Create(ctx context.Context, in CreateInput) (*Txn, error) {
	t, err := p.C.Create(ctx, tripay.CreateRequest{
		Method: in.Method, MerchantRef: in.MerchantRef, Amount: in.Amount,
		CustomerName: in.CustomerName, CustomerEmail: in.CustomerEmail,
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
