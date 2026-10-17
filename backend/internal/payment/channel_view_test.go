package payment

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestViewChannelsBentukOpenAPI(t *testing.T) {
	c := Config{ShortExpiry: 45 * time.Minute, LongExpiry: 120 * time.Minute}
	chs := []Channel{
		{Code: "QRIS", Name: "QRIS", Group: "E-Wallet", FeeFlat: 750, FeePercent: 0.7, MinAmount: 1000, IconURL: "https://x/q.png"},
		{Code: "OVO", Name: "OVO", Group: "E-Wallet", FeePercent: 3},
		{Code: "BRIVA", Name: "BRI VA", Group: "Virtual Account", FeeFlat: 4250},
	}
	v := c.ViewChannels(chs, 25000)
	if len(v) != 3 {
		t.Fatalf("len = %d", len(v))
	}
	if v[0].Type != "direct" || v[0].FeeCustomerIDR == nil || *v[0].FeeCustomerIDR != 750+175 || v[0].ExpiryMinutes != 45 ||
		v[0].MinimumAmountIDR == nil || *v[0].MinimumAmountIDR != 1000 || v[0].MaximumAmountIDR != nil || v[0].IconURL == nil {
		t.Fatalf("QRIS = %+v", v[0])
	}
	if !v[1].RequiresPhone || v[1].Type != "redirect" || v[1].IconURL != nil {
		t.Fatalf("OVO harus wajib nomor HP dan redirect: %+v", v[1])
	}
	if v[2].RequiresPhone || v[2].ExpiryMinutes != 120 || *v[2].FeeCustomerIDR != 4250 {
		t.Fatalf("BRIVA = %+v", v[2])
	}
	b, _ := json.Marshal(v[2])
	for _, k := range []string{`"fee_flat_idr":4250`, `"requires_phone":false`, `"minimum_amount_idr":null`, `"icon_url":null`, `"type":"direct"`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("JSON %s tanpa %s", b, k)
		}
	}
	if nv := c.ViewChannels(chs[:1], 0); nv[0].FeeCustomerIDR != nil {
		t.Fatal("tanpa amount, fee_customer_idr dihilangkan")
	}
}

func TestViewFillContract(t *testing.T) {
	fee, total, ref := int64(750), int64(25750), "T123"
	now := time.Now()
	v := View{Amount: 25000, FeeCustomer: &fee, TotalAmount: &total, Reference: &ref, SupersededAt: &now}
	v.fillContract()
	if v.AmountIDR != 25000 || v.TotalIDR != 25750 || v.FeeCustomerIDR == nil || *v.FeeCustomerIDR != 750 ||
		v.ProviderRef == nil || *v.ProviderRef != "T123" || !v.Superseded {
		t.Fatalf("kontrak = %+v", v)
	}
	v2 := View{Amount: 25000, FeeCustomer: &fee}
	v2.fillContract()
	if v2.TotalIDR != 25750 || v2.Superseded {
		t.Fatalf("total tanpa total_amount = %+v", v2)
	}
	v3 := View{Amount: 15000}
	v3.fillContract()
	if v3.TotalIDR != 15000 || v3.FeeCustomerIDR != nil {
		t.Fatalf("tanpa biaya = %+v", v3)
	}
}
