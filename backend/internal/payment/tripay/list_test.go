package tripay_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
)

// BL-58: merchant/transactions untuk rekonsiliasi harian: terbaru dulu, filter
// status, blok pagination, dan created_at.
func TestListTransactionsAgainstFake(t *testing.T) {
	fake := tripaytest.New()
	defer fake.Close()
	c := fake.Client(2 * time.Second)
	ctx := context.Background()
	var refs []string
	for i, ref := range []string{"EBH-a1", "EBH-a2", "EBH-a3"} {
		tx, err := c.Create(ctx, tripay.CreateRequest{Method: "BRIVA", MerchantRef: ref, Amount: 25000, CustomerName: "A",
			CustomerEmail: "a@x.test", OrderItems: []tripay.OrderItem{{Name: "Tiket", Price: 25000, Quantity: 1}},
			ExpiredTime: time.Now().Add(time.Hour).Unix()})
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, tx.Reference)
		if i < 2 {
			fake.SetStatus(tx.Reference, "PAID")
		}
	}
	fake.Inject(tripaytest.Tx{MerchantRef: "INV-luar", Price: 10000, Status: "PAID"})

	pg, err := c.ListTransactions(ctx, "PAID", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Tiga transaksi PAID (dua milik aplikasi + satu asing), terbaru dulu.
	if len(pg.Items) != 2 || pg.LastPage != 2 || pg.Total != 3 || pg.Undecodable != 0 {
		t.Fatalf("halaman 1: %+v", pg)
	}
	if string(pg.Items[0].MerchantRef) != "INV-luar" || pg.Items[1].Reference != refs[1] {
		t.Fatalf("urutan: %s %s", pg.Items[0].MerchantRef, pg.Items[1].Reference)
	}
	if !pg.Items[1].CreatedAt.Valid || !pg.Items[1].PaidAt.Valid || pg.Items[1].Amount.V != 25000+4250 {
		t.Fatalf("isi: %+v", pg.Items[1])
	}
	pg, err = c.ListTransactions(ctx, "PAID", 2, 2)
	if err != nil || len(pg.Items) != 1 || pg.Items[0].Reference != refs[0] {
		t.Fatalf("halaman 2: %v %+v", err, pg)
	}
	if pg, _ := c.ListTransactions(ctx, "UNPAID", 1, 50); len(pg.Items) != 1 || pg.Items[0].Reference != refs[2] {
		t.Fatalf("filter UNPAID: %+v", pg)
	}
	fake.SetTotalDelta(refs[0], -1000)
	if d, _ := c.Detail(ctx, refs[0]); d.Amount.V != 25000+4250-1000 {
		t.Fatalf("SetTotalDelta: %+v", d.Amount)
	}
}

// Satu baris aneh tidak menggagalkan halaman; 404 = halaman kosong; created_at
// berformat aneh dianggap kosong.
func TestListTransactionsTolerant(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("sort") != "desc" || r.URL.Query().Get("status") != "PAID" || r.URL.Query().Get("per_page") != "50" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"success":false,"message":"query"}`))
			return
		}
		w.WriteHeader(status)
		if status != http.StatusOK {
			_, _ = w.Write([]byte(`{"success":false,"message":"Data tidak ditemukan"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"message":"Success","data":[
			{"reference":"T1","merchant_ref":"EBH-1","status":"PAID","amount":"26000","fee_customer":1000,"created_at":"kemarin"},
			{"reference":"T2","merchant_ref":"EBH-2","status":"PAID","amount":{"x":1}}],
			"pagination":{"current_page":1,"last_page":"3","per_page":50,"total_records":"101","next_page":2}}`))
	}))
	defer srv.Close()
	c := tripay.New(srv.URL, "T1", "a", "p", &http.Client{Timeout: 2 * time.Second})
	pg, err := c.ListTransactions(context.Background(), "PAID", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(pg.Items) != 1 || pg.Undecodable != 1 || pg.LastPage != 3 || pg.Total != 101 {
		t.Fatalf("halaman: %+v", pg)
	}
	if pg.Items[0].CreatedAt.Valid || pg.Items[0].Amount.V != 26000 {
		t.Fatalf("baris: %+v", pg.Items[0])
	}
	status = http.StatusNotFound
	pg, err = c.ListTransactions(context.Background(), "PAID", 1, 50)
	if err != nil || len(pg.Items) != 0 {
		t.Fatalf("404: %v %+v", err, pg)
	}
	status = http.StatusInternalServerError
	if _, err := c.ListTransactions(context.Background(), "PAID", 1, 50); err == nil || tripay.IsPermanent(err) ||
		!strings.Contains(err.Error(), "transactions") {
		t.Fatalf("500: %v", err)
	}
	if !tripay.IsNotFound(&tripay.Error{Status: http.StatusNotFound}) || tripay.IsNotFound(&tripay.Error{Status: 400}) {
		t.Fatal("IsNotFound")
	}
}
