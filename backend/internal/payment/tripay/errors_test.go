package tripay_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
)

// BL-63: 401/403 = kredensial ditolak (permanen, bukan salah metode); 429 = sementara
// dengan Retry-After; 4xx lain tetap permanen.
func TestErrorClassification(t *testing.T) {
	status := http.StatusTooManyRequests
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "7")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"success":false,"message":"x"}`))
	}))
	defer srv.Close()
	c := tripay.New(srv.URL, "T1", "a", "p", &http.Client{Timeout: 2 * time.Second})
	call := func() error {
		_, err := c.Create(context.Background(), tripay.CreateRequest{Method: "QRIS", MerchantRef: "EBH-1", Amount: 1000})
		return err
	}

	err := call()
	if tripay.IsPermanent(err) || !tripay.IsRateLimited(err) || tripay.IsAuthError(err) || tripay.RetryAfterOf(err) != 7*time.Second {
		t.Fatalf("429: permanen=%v rate=%v auth=%v retry=%v", tripay.IsPermanent(err), tripay.IsRateLimited(err),
			tripay.IsAuthError(err), tripay.RetryAfterOf(err))
	}
	for _, st := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		status = st
		err = call()
		if !tripay.IsPermanent(err) || !tripay.IsAuthError(err) || tripay.IsRateLimited(err) {
			t.Fatalf("%d: permanen=%v auth=%v", st, tripay.IsPermanent(err), tripay.IsAuthError(err))
		}
	}
	status = http.StatusBadRequest
	if err = call(); !tripay.IsPermanent(err) || tripay.IsAuthError(err) || tripay.IsRateLimited(err) {
		t.Fatalf("400: %v", err)
	}
	if tripay.IsRateLimited(nil) || tripay.IsAuthError(nil) || tripay.RetryAfterOf(nil) != 0 {
		t.Fatal("nil bukan galat")
	}
}

// Fake: 429 sebanyak n kali lalu normal; nomor HP yang dikirim terekam.
func TestFakeRateLimitAndPhone(t *testing.T) {
	fake := tripaytest.New()
	defer fake.Close()
	c := fake.Client(2 * time.Second)
	fake.SetRateLimited(1)
	req := tripay.CreateRequest{Method: "OVO", MerchantRef: "EBH-OVO-1", Amount: 25000, CustomerPhone: "081234567890",
		OrderItems: []tripay.OrderItem{{Name: "Tiket", Price: 25000, Quantity: 1}}}
	if _, err := c.Create(context.Background(), req); !tripay.IsRateLimited(err) || tripay.RetryAfterOf(err) != time.Second {
		t.Fatalf("429 pertama: %v", err)
	}
	if _, err := c.Create(context.Background(), req); err != nil {
		t.Fatalf("create kedua: %v", err)
	}
	if got := fake.LastCustomerPhone(); got != "081234567890" {
		t.Fatalf("customer_phone = %q", got)
	}
	req.MerchantRef, req.CustomerPhone = "EBH-OVO-2", ""
	if _, err := c.Create(context.Background(), req); !tripay.IsPermanent(err) {
		t.Fatalf("OVO tanpa HP harus ditolak: %v", err)
	}
}
