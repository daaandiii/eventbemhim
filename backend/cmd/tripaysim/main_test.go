package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
)

const testKey = "kunci-uji-tripaysim"

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestReplaySendsThreeSignedCallbacks(t *testing.T) {
	var n atomic.Int32
	var last map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("X-Callback-Event") != "payment_status" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("header salah: %v", r.Header)
		}
		if !tripay.VerifyCallbackSignature(testKey, body, r.Header.Get("X-Callback-Signature")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.Unmarshal(body, &last)
		n.Add(1)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	var out bytes.Buffer
	args := []string{"-url", srv.URL, "-scenario", "replay", "-merchant-ref", "EBH-00000000000000000000000000000001",
		"-reference", "DEV-T1", "-amount", "25000", "-fee-customer", "4250", "-interval", "1ms"}
	if err := run(args, env(map[string]string{"TRIPAY_PRIVATE_KEY": testKey}), &out); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 3 {
		t.Fatalf("replay harus 3x, dapat %d", n.Load())
	}
	if last["status"] != "PAID" || last["note"] != "SIMULATED-tripaysim" || last["total_amount"].(float64) != 29250 ||
		last["amount_received"].(float64) != 25000 {
		t.Fatalf("body: %v", last)
	}
	if strings.Count(out.String(), "HTTP 200") != 3 {
		t.Fatalf("output: %s", out.String())
	}
}

func TestBuildBodyScenarios(t *testing.T) {
	base := options{merchantRef: "EBH-x", reference: "R", method: "BRIVA", amount: 25000, feeCustomer: 4250}
	for scen, want := range map[string]string{"paid": "PAID", "expired": "EXPIRED", "failed": "FAILED", "refund": "REFUND", "wrong-amount": "PAID"} {
		o := base
		o.scenario = scen
		b, err := buildBody(o)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		if m["status"] != want {
			t.Errorf("%s: status %v", scen, m["status"])
		}
		total := int64(m["total_amount"].(float64))
		if scen == "wrong-amount" && total-4250 == 25000 {
			t.Errorf("wrong-amount harus mengubah nominal")
		}
		if scen != "wrong-amount" && total-4250 != 25000 {
			t.Errorf("%s: nominal %d", scen, total)
		}
	}
	if _, err := parseFlags([]string{"-scenario", "aneh"}); err == nil {
		t.Fatal("skenario tidak dikenal harus ditolak")
	}
	if err := run([]string{"-merchant-ref", "x"}, env(nil), io.Discard); err == nil {
		t.Fatal("tanpa TRIPAY_PRIVATE_KEY harus gagal")
	}
}
