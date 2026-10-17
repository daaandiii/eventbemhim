package tripay_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
)

// Vektor resmi Tripay (docs/PLAN.md §16), dihitung ulang dengan openssl.
func TestSignOfficialVector(t *testing.T) {
	got := tripay.Sign("ytf6ooi2gmlNPfpchd94jDOk8hRWOu", "T0001", "INV55567", 1500000)
	want := "9f167eba844d1fcb369404e2bda53702e2f78f7aa12e91da6715414e65b8c86a"
	if got != want {
		t.Fatalf("Sign = %s, want %s", got, want)
	}
}

func TestVerifyCallbackSignature(t *testing.T) {
	body := []byte(`{"reference":"T1","status":"PAID"}`)
	sig := tripay.CallbackSignature("k", body)
	cases := []struct {
		name   string
		header string
		key    string
		body   []byte
		want   bool
	}{
		{"valid", sig, "k", body, true},
		{"uppercase+spasi", "  " + strings.ToUpper(sig) + "\n", "k", body, true},
		{"kunci salah", sig, "k2", body, false},
		{"body diubah", sig, "k", []byte(`{"reference":"T1","status":"PAID" }`), false},
		{"bukan hex", "zz" + sig[2:], "k", body, false},
		{"terpotong", sig[:10], "k", body, false},
		{"kosong", "", "k", body, false},
		{"kunci kosong", sig, "", body, false},
	}
	for _, c := range cases {
		if got := tripay.VerifyCallbackSignature(c.key, c.body, c.header); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestTolerantDecoder(t *testing.T) {
	raw := `{"reference":"R1","merchant_ref":null,"amount":"25750","fee_merchant":0,"fee_customer":750.0,
		"total_fee":"750","amount_received":25000,"pay_code":827712345678,"status":"PAID",
		"expired_time":1760000000,"paid_at":"1760000100","note":null,"qr_string":null}`
	var tx tripay.Transaction
	if err := json.Unmarshal([]byte(raw), &tx); err != nil {
		t.Fatal(err)
	}
	if tx.Amount.V != 25750 || tx.FeeCustomer.V != 750 || tx.TotalFee.V != 750 || !tx.FeeMerchant.Valid {
		t.Fatalf("angka: %+v", tx)
	}
	if tx.PayCode != "827712345678" || tx.MerchantRef != "" || tx.Note != "" {
		t.Fatalf("string: %+v", tx)
	}
	if !tx.PaidAt.Valid || tx.PaidAt.T.Unix() != 1760000100 || tx.ExpiredTime.T.Unix() != 1760000000 {
		t.Fatalf("waktu: %+v %+v", tx.PaidAt, tx.ExpiredTime)
	}

	var cb tripay.Callback
	if err := json.Unmarshal([]byte(`{"paid_at":1760000100,"is_closed_payment":1,"total_amount":10000}`), &cb); err != nil {
		t.Fatal(err)
	}
	if cb.PaidAt.T.Unix() != 1760000100 || cb.IsClosedPayment.V != 1 {
		t.Fatalf("callback: %+v", cb)
	}
	if err := json.Unmarshal([]byte(`{"paid_at":"2026-10-17 05:00:00"}`), &cb); err != nil {
		t.Fatal(err)
	}
	if cb.PaidAt.T.UTC().Hour() != 22 {
		t.Fatalf("paid_at WIB: %v", cb.PaidAt.T)
	}
	if err := json.Unmarshal([]byte(`{"paid_at":null}`), &cb); err != nil || cb.PaidAt.Valid {
		t.Fatalf("paid_at null: %v %+v", err, cb.PaidAt)
	}

	var ch tripay.Channel
	if err := json.Unmarshal([]byte(`{"code":"QRIS","fee_customer":{"flat":750,"percent":"0.70"},"minimum_amount":null,"maximum_amount":"5000000","active":true}`), &ch); err != nil {
		t.Fatal(err)
	}
	if ch.FeeCustomer.Percent.V != 0.70 || ch.MinimumAmount.Valid || ch.MaximumAmount.V != 5000000 {
		t.Fatalf("channel: %+v", ch)
	}
}

func TestClientAgainstFake(t *testing.T) {
	fake := tripaytest.New()
	defer fake.Close()
	c := fake.Client(2 * time.Second)
	ctx := context.Background()

	// BRIVA, BCAVA, QRIS, ALFAMART (nonaktif), OVO (wajib nomor HP).
	chs, err := c.Channels(ctx)
	if err != nil || len(chs) != 5 {
		t.Fatalf("channels: %v %d", err, len(chs))
	}
	if _, err := c.Channels(ctx); err != nil {
		t.Fatal(err)
	}
	if n := fake.Count("channels"); n != 1 {
		t.Fatalf("cache 5 mnt tidak dipakai: %d panggilan", n)
	}

	req := tripay.CreateRequest{Method: "BRIVA", MerchantRef: "EBH-0001", Amount: 25000, CustomerName: "A", CustomerEmail: "a@x.test",
		OrderItems: []tripay.OrderItem{{SKU: "ev", Name: "Tiket", Price: 25000, Quantity: 1}}, ExpiredTime: time.Now().Add(time.Hour).Unix()}
	tx, err := c.Create(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	// Fee dibebankan ke pelanggan: amount = harga + fee_customer.
	if tx.Amount.V != 25000+4250 || tx.FeeCustomer.V != 4250 || tx.PayCode == "" || tx.Status != "UNPAID" {
		t.Fatalf("create: %+v", tx)
	}
	if tx.Amount.V-tx.FeeCustomer.V != 25000 {
		t.Fatal("cek nominal gagal")
	}

	got, err := c.Detail(ctx, tx.Reference)
	if err != nil || got.Reference != tx.Reference {
		t.Fatalf("detail: %v %+v", err, got)
	}
	fake.SetStatus(tx.Reference, "PAID")
	got, _ = c.Detail(ctx, tx.Reference)
	if got.Status != "PAID" || !got.PaidAt.Valid {
		t.Fatalf("detail PAID: %+v", got)
	}
	found, err := c.FindByMerchantRef(ctx, "EBH-0001")
	if err != nil || found == nil || found.Reference != tx.Reference {
		t.Fatalf("find: %v %+v", err, found)
	}
	none, err := c.FindByMerchantRef(ctx, "EBH-none")
	if err != nil || none != nil {
		t.Fatalf("find none: %v %+v", err, none)
	}

	// 400 JSON -> permanen.
	fake.SetCreateMode(tripaytest.CreateReject)
	req.MerchantRef = "EBH-0002"
	_, err = c.Create(ctx, req)
	if !tripay.IsPermanent(err) || !strings.Contains(err.Error(), "not enabled") {
		t.Fatalf("reject: %v", err)
	}
	// 500 -> transien.
	fake.SetCreateMode(tripaytest.Create500)
	_, err = c.Create(ctx, req)
	if err == nil || tripay.IsPermanent(err) {
		t.Fatalf("500: %v", err)
	}
	// Timeout -> transien.
	fake.SetCreateMode(tripaytest.CreateTimeout)
	fake.Delay = time.Second
	slow := fake.Client(100 * time.Millisecond)
	req.MerchantRef = "EBH-0003"
	_, err = slow.Create(ctx, req)
	var te *tripay.Error
	if err == nil || tripay.IsPermanent(err) || !errors.As(err, &te) {
		t.Fatalf("timeout: %v", err)
	}
	// Down: 503 transien; cache kanal lama tetap dipakai.
	fake.SetDown(true)
	if _, err := c.Detail(ctx, tx.Reference); err == nil || tripay.IsPermanent(err) {
		t.Fatalf("down: %v", err)
	}
	if chs, err := c.Channels(ctx); err != nil || len(chs) == 0 {
		t.Fatalf("channels saat down: %v", err)
	}
}
