package payment

import "math"

// phoneRequired adalah kanal Tripay yang mewajibkan customer_phone saat
// transaksi dibuat (OVO push notification). Core belum mengirim nomor HP, jadi
// UI memakai penanda ini untuk menonaktifkan kanal tersebut atau meminta nomor.
var phoneRequired = map[string]bool{"OVO": true}

// redirectChannels adalah kanal yang dibayar lewat halaman/aplikasi mitra
// (checkout_url/pay_url), bukan kode bayar langsung.
var redirectChannels = map[string]bool{"DANA": true, "SHOPEEPAY": true, "OVO": true, "LINKAJA": true}

// ChannelView adalah bentuk publik kanal (skema PaymentChannel di OpenAPI).
type ChannelView struct {
	Code             string  `json:"code"`
	Name             string  `json:"name"`
	Group            string  `json:"group"`
	Type             string  `json:"type"`
	FeeFlatIDR       int64   `json:"fee_flat_idr"`
	FeePercent       float64 `json:"fee_percent"`
	FeeCustomerIDR   *int64  `json:"fee_customer_idr,omitempty"`
	MinimumAmountIDR *int64  `json:"minimum_amount_idr"`
	MaximumAmountIDR *int64  `json:"maximum_amount_idr"`
	IconURL          *string `json:"icon_url"`
	ExpiryMinutes    int     `json:"expiry_minutes"`
	RequiresPhone    bool    `json:"requires_phone"`
}

// EstimateFee menghitung biaya pelanggan untuk amount: flat + ceil(amount × persen / 100).
func EstimateFee(c Channel, amount int64) int64 {
	if amount <= 0 {
		return c.FeeFlat
	}
	return c.FeeFlat + int64(math.Ceil(float64(amount)*c.FeePercent/100))
}

// ViewChannels memetakan kanal netral vendor ke bentuk publik. amount > 0
// mengisi fee_customer_idr.
func (c Config) ViewChannels(chs []Channel, amount int64) []ChannelView {
	out := make([]ChannelView, 0, len(chs))
	for _, ch := range chs {
		v := ChannelView{Code: ch.Code, Name: ch.Name, Group: ch.Group, Type: "direct",
			FeeFlatIDR: ch.FeeFlat, FeePercent: ch.FeePercent,
			ExpiryMinutes: int(c.ExpiryFor(ch.Code).Minutes()), RequiresPhone: phoneRequired[ch.Code]}
		if redirectChannels[ch.Code] {
			v.Type = "redirect"
		}
		if amount > 0 {
			fee := EstimateFee(ch, amount)
			v.FeeCustomerIDR = &fee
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
