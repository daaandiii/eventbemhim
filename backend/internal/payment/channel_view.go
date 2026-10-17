package payment

import (
	"math"
	"strings"
)

// phoneRequired adalah kanal Tripay yang mewajibkan customer_phone saat
// transaksi dibuat (OVO push notification). Core meneruskan nomor HP yang sudah
// divalidasi untuk kanal ini (tanpa menyimpannya); di mode allowlist "*" kanal ini
// tetap disembunyikan sampai web menampilkan isian nomor HP.
var phoneRequired = map[string]bool{"OVO": true}

// redirectChannels adalah kanal yang dibayar lewat halaman/aplikasi mitra
// (checkout_url/pay_url), bukan kode bayar langsung.
var redirectChannels = map[string]bool{"DANA": true, "SHOPEEPAY": true, "OVO": true, "LINKAJA": true}

// Kelompok kanal yang dinormalisasi server (field group_key, BL-66).
const (
	GroupQRIS    = "qris"
	GroupVA      = "va"
	GroupEWallet = "ewallet"
	GroupRetail  = "retail"
	GroupOther   = "other"
)

// retailChannels adalah gerai ritel yang dikenal walau grup Tripay-nya berubah nama.
var retailChannels = map[string]bool{"ALFAMART": true, "ALFAMIDI": true, "INDOMARET": true}

// GroupKey menormalkan grup kanal Tripay ("E-Wallet", "Virtual Account",
// "Convenience Store", ...) menjadi qris | va | ewallet | retail | other. Kode
// QRIS* selalu qris walau Tripay mengelompokkannya ke E-Wallet.
func GroupKey(c Channel) string {
	g := strings.ToLower(c.Group)
	switch {
	case strings.HasPrefix(c.Code, "QRIS") || strings.Contains(g, "qris"):
		return GroupQRIS
	case strings.Contains(g, "virtual"):
		return GroupVA
	case strings.Contains(g, "wallet"):
		return GroupEWallet
	case retailChannels[c.Code] || strings.Contains(g, "convenience") || strings.Contains(g, "retail") || strings.Contains(g, "store"):
		return GroupRetail
	}
	return GroupOther
}

// groupRank adalah urutan kelompok pada mode allowlist "*": gerai ritel paling akhir.
var groupRank = map[string]int{GroupQRIS: 0, GroupVA: 1, GroupEWallet: 2, GroupOther: 3, GroupRetail: 4}

// ChannelView adalah bentuk publik kanal (skema PaymentChannel di OpenAPI).
type ChannelView struct {
	Code             string  `json:"code"`
	Name             string  `json:"name"`
	Group            string  `json:"group"`
	GroupKey         string  `json:"group_key"`
	Type             string  `json:"type"`
	FeeFlatIDR       int64   `json:"fee_flat_idr"`
	FeePercent       float64 `json:"fee_percent"`
	FeeCustomerIDR   *int64  `json:"fee_customer_idr,omitempty"`
	FeeMinimumIDR    *int64  `json:"fee_minimum_idr"` // minimum_fee kanal; null = tanpa batas (BL-65)
	FeeMaximumIDR    *int64  `json:"fee_maximum_idr"` // maximum_fee kanal; null = tanpa batas
	MinimumAmountIDR *int64  `json:"minimum_amount_idr"`
	MaximumAmountIDR *int64  `json:"maximum_amount_idr"`
	IconURL          *string `json:"icon_url"`
	ExpiryMinutes    int     `json:"expiry_minutes"`
	RequiresPhone    bool    `json:"requires_phone"`
}

// EstimateFee menghitung biaya pelanggan untuk amount: flat + ceil(amount ×
// persen / 100), lalu dijepit ke batas biaya kanal (BL-65). Minimum hanya
// berlaku bila pelanggan menanggung biaya kanal seluruhnya (fee_merchant nol dan
// fee_customer tidak nol); maksimum selalu menjadi batas atas.
func EstimateFee(c Channel, amount int64) int64 {
	fee := c.FeeFlat
	if amount > 0 && c.FeePercent > 0 {
		// Toleransi kecil agar galat pembulatan float (mis. 175.00000000000003) tidak
		// menaikkan biaya satu rupiah.
		fee += int64(math.Ceil(float64(amount)*c.FeePercent/100 - 1e-6))
	}
	customerPays := c.FeeFlat > 0 || c.FeePercent > 0
	if c.MinFee > 0 && customerPays && !c.MerchantFee && fee < c.MinFee {
		fee = c.MinFee
	}
	if c.MaxFee > 0 && fee > c.MaxFee {
		fee = c.MaxFee
	}
	return fee
}

// ViewChannels memetakan kanal netral vendor ke bentuk publik. amount > 0
// mengisi fee_customer_idr.
func (c Config) ViewChannels(chs []Channel, amount int64) []ChannelView {
	out := make([]ChannelView, 0, len(chs))
	for _, ch := range chs {
		v := ChannelView{Code: ch.Code, Name: ch.Name, Group: ch.Group, GroupKey: GroupKey(ch), Type: "direct",
			FeeFlatIDR: ch.FeeFlat, FeePercent: ch.FeePercent,
			ExpiryMinutes: int(c.ExpiryFor(ch.Code).Minutes()), RequiresPhone: phoneRequired[ch.Code]}
		if redirectChannels[ch.Code] {
			v.Type = "redirect"
		}
		if amount > 0 {
			fee := EstimateFee(ch, amount)
			v.FeeCustomerIDR = &fee
		}
		if ch.MinFee > 0 {
			n := ch.MinFee
			v.FeeMinimumIDR = &n
		}
		if ch.MaxFee > 0 {
			n := ch.MaxFee
			v.FeeMaximumIDR = &n
		}
		if ch.MinAmount > 0 {
			n := ch.MinAmount
			v.MinimumAmountIDR = &n
		}
		if ch.MaxAmount > 0 {
			n := ch.MaxAmount
			v.MaximumAmountIDR = &n
		}
		if ch.IconURL != "" {
			u := ch.IconURL
			v.IconURL = &u
		}
		out = append(out, v)
	}
	return out
}
