// Command tripaysim mengirim callback Tripay bertanda tangan HMAC ke core
// untuk demo lokal dan uji (docs/PLAN.md §4a): POST JSON dengan header
// X-Callback-Event: payment_status dan X-Callback-Signature = hex
// HMAC-SHA256(private_key, body). Body mengikuti struktur resmi dengan
// note=SIMULATED-tripaysim.
//
// Contoh:
//
//	go run ./cmd/tripaysim -merchant-ref EBH-... -reference DEV-T123 -amount 25000 -fee-customer 4250 -scenario paid
//	go run ./cmd/tripaysim -reference DEV-T123 -fetch -scenario replay   # data diambil dari transaction/detail
//
// Kunci dibaca dari env TRIPAY_PRIVATE_KEY (dan TRIPAY_API_KEY untuk -fetch);
// nilainya tidak pernah dicetak.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
)

const defaultURL = "http://127.0.0.1:3017/api/v1/payments/callback/tripay"

type options struct {
	url, scenario, merchantRef, reference, method, baseURL string
	amount, feeCustomer, feeMerchant                       int64
	fetch                                                  bool
	count                                                  int
	interval                                               time.Duration
}

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "tripaysim:", err)
		os.Exit(1)
	}
}

func parseFlags(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("tripaysim", flag.ContinueOnError)
	fs.StringVar(&o.url, "url", defaultURL, "URL callback core")
	fs.StringVar(&o.scenario, "scenario", "paid", "paid | expired | failed | refund | wrong-amount | replay")
	fs.StringVar(&o.merchantRef, "merchant-ref", "", "merchant_ref (EBH-...)")
	fs.StringVar(&o.reference, "reference", "", "reference Tripay")
	fs.StringVar(&o.method, "method", "QRIS", "kode kanal")
	fs.Int64Var(&o.amount, "amount", 0, "harga tiket (amount pesanan)")
	fs.Int64Var(&o.feeCustomer, "fee-customer", 0, "fee yang dibebankan ke pelanggan")
	fs.Int64Var(&o.feeMerchant, "fee-merchant", 0, "fee yang ditanggung merchant")
	fs.BoolVar(&o.fetch, "fetch", false, "ambil data dari transaction/detail (butuh TRIPAY_API_KEY)")
	fs.StringVar(&o.baseURL, "tripay-base-url", "", "base URL API Tripay (default env TRIPAY_BASE_URL atau sandbox)")
	fs.IntVar(&o.count, "count", 0, "jumlah kirim (default 1; replay 3)")
	fs.DurationVar(&o.interval, "interval", 500*time.Millisecond, "jeda antar kirim")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	o.scenario = strings.ToLower(strings.TrimSpace(o.scenario))
	switch o.scenario {
	case "paid", "expired", "failed", "refund", "wrong-amount", "replay":
	default:
		return o, fmt.Errorf("skenario tidak dikenal: %s", o.scenario)
	}
	if o.count <= 0 {
		o.count = 1
		if o.scenario == "replay" {
			o.count = 3
		}
	}
	return o, nil
}

// buildBody membuat body callback resmi untuk skenario.
func buildBody(o options) ([]byte, error) {
	status := map[string]string{"paid": "PAID", "replay": "PAID", "wrong-amount": "PAID",
		"expired": "EXPIRED", "failed": "FAILED", "refund": "REFUND"}[o.scenario]
	total := o.amount + o.feeCustomer
	received := o.amount - o.feeMerchant
	if o.scenario == "wrong-amount" {
		total -= 1000
		received -= 1000
	}
	var paidAt any
	if status == "PAID" || status == "REFUND" {
		paidAt = time.Now().Unix()
	}
	return json.Marshal(map[string]any{
		"reference": o.reference, "merchant_ref": o.merchantRef, "payment_method": o.method,
		"payment_method_code": o.method, "total_amount": total, "fee_merchant": o.feeMerchant,
		"fee_customer": o.feeCustomer, "total_fee": o.feeMerchant + o.feeCustomer, "amount_received": received,
		"is_closed_payment": 1, "status": status, "paid_at": paidAt, "note": "SIMULATED-tripaysim",
	})
}

func run(args []string, getenv func(string) string, out io.Writer) error {
	o, err := parseFlags(args)
	if err != nil {
		return err
	}
	key := strings.TrimSpace(getenv("TRIPAY_PRIVATE_KEY"))
	if key == "" {
		return errors.New("TRIPAY_PRIVATE_KEY kosong")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if o.fetch {
		if o.reference == "" {
			return errors.New("-fetch butuh -reference")
		}
		base := o.baseURL
		if base == "" {
			base = getenv("TRIPAY_BASE_URL")
		}
		c := tripay.New(base, getenv("TRIPAY_MERCHANT_CODE"), getenv("TRIPAY_API_KEY"), key, nil)
		tx, err := c.Detail(ctx, o.reference)
		if err != nil {
			return fmt.Errorf("transaction/detail: %w", err)
		}
		o.merchantRef = string(tx.MerchantRef)
		o.method = tx.PaymentMethod
		o.feeCustomer, o.feeMerchant = tx.FeeCustomer.V, tx.FeeMerchant.V
		o.amount = tx.Amount.V - tx.FeeCustomer.V // amount respons = harga + fee_customer
	}
	if o.merchantRef == "" || o.reference == "" || o.amount <= 0 {
		return errors.New("wajib: -merchant-ref, -reference, -amount (atau -reference + -fetch)")
	}
	body, err := buildBody(o)
	if err != nil {
		return err
	}
	sig := tripay.CallbackSignature(key, body)
	hc := &http.Client{Timeout: 15 * time.Second}
	for i := 1; i <= o.count; i++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Callback-Event", "payment_status")
		req.Header.Set("X-Callback-Signature", sig)
		req.Header.Set("User-Agent", "tripaysim/1.0")
		resp, err := hc.Do(req)
		if err != nil {
			return fmt.Errorf("kirim #%d: %w", i, err)
		}
		reply, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		fmt.Fprintf(out, "#%d %s %s -> HTTP %d %s\n", i, o.scenario, o.merchantRef, resp.StatusCode, strings.TrimSpace(string(reply)))
		if i < o.count {
			time.Sleep(o.interval)
		}
	}
	return nil
}
