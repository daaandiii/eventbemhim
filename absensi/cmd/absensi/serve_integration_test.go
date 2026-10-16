//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/absensi/internal/testpg"
	"github.com/daaandiii/eventbemhim/absensi/internal/webhook"
)

// TestServeEndToEnd menjalankan "absensi serve" sungguhan: migrasi, bootstrap
// klien core dari env, HTTP, dan dispatcher yang dibangunkan setelah scan.
func TestServeEndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dsn, stop, err := testpg.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	const apiKey = "kunci-api-core-e2e-0123456789abcdef"
	const secret = "rahasia-webhook-e2e-0123456789abcdef"
	type hook struct {
		h    http.Header
		body []byte
	}
	hooks := make(chan hook, 4)
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		hooks <- hook{r.Header.Clone(), b}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer core.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	env := map[string]string{
		"ABSENSI_DATABASE_URL":   dsn,
		"HTTP_ADDR":              addr,
		"ABSENSI_API_KEY":        apiKey,
		"ABSENSI_WEBHOOK_SECRET": secret,
		"CORE_WEBHOOK_URL":       core.URL + "/api/v1/webhooks/absensi",
		"LOG_LEVEL":              "warn",
	}
	srvCtx, stopSrv := context.WithCancel(ctx)
	done := make(chan int, 1)
	go func() { done <- serveContext(srvCtx, func(k string) string { return env[k] }, io.Discard, io.Discard) }()

	base := "http://" + addr
	deadline := time.Now().Add(60 * time.Second)
	for {
		resp, err := http.Get(base + "/readyz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("server tidak siap")
		}
		time.Sleep(200 * time.Millisecond)
	}

	call := func(method, path string, hdr map[string]string, body any, out any) int {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequestWithContext(ctx, method, base+path, rd)
		req.Header.Set("Content-Type", "application/json")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		if out != nil {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode
	}
	key := map[string]string{"X-Api-Key": apiKey}
	now := time.Now().UTC()
	ev, ref := "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a01", "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a02"

	if st := call(http.MethodPut, "/absensi/api/v1/passes/"+ref, key, map[string]any{
		"event_ref": ev, "pass_code": "kode-qr-e2e-rahasia-0001", "short_code": "E2E2E2E2",
		"valid_from": now.Add(-time.Hour), "valid_until": now.Add(time.Hour), "status": "active", "version": 1,
	}, nil); st != http.StatusCreated {
		t.Fatalf("PUT pass = %d", st)
	}
	var created struct {
		EnrollToken string `json:"enroll_token"`
	}
	if st := call(http.MethodPost, "/absensi/api/v1/devices", key, map[string]any{
		"event_ref": ev, "label": "Gerbang E2E", "valid_from": now.Add(-time.Hour), "valid_until": now.Add(time.Hour),
	}, &created); st != http.StatusCreated {
		t.Fatalf("POST devices = %d", st)
	}
	var enrolled struct {
		DeviceKey string `json:"device_key"`
	}
	if st := call(http.MethodPost, "/absensi/api/v1/devices/enroll", nil, map[string]any{"enroll_token": created.EnrollToken}, &enrolled); st != http.StatusCreated {
		t.Fatalf("enroll = %d", st)
	}
	var res struct {
		Result string `json:"result"`
	}
	if st := call(http.MethodPost, "/absensi/api/v1/scans", map[string]string{"X-Device-Key": enrolled.DeviceKey}, map[string]any{
		"client_scan_id": "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a03", "code": "kode-qr-e2e-rahasia-0001", "scanned_at": now,
	}, &res); st != http.StatusOK || res.Result != "VALID" {
		t.Fatalf("scan = %d %+v", st, res)
	}

	select {
	case h := <-hooks:
		id, ts := h.h.Get("webhook-id"), h.h.Get("webhook-timestamp")
		if !webhook.Verify([]byte(secret), id, ts, h.h.Get("webhook-signature"), h.body, time.Now(), 5*time.Minute) {
			t.Fatalf("tanda tangan webhook tidak valid: %s", h.body)
		}
		var evt struct {
			Type string `json:"type"`
			Data struct {
				TicketRef string `json:"ticket_ref"`
			} `json:"data"`
		}
		if err := json.Unmarshal(h.body, &evt); err != nil || evt.Type != "scan.accepted" || evt.Data.TicketRef != ref {
			t.Fatalf("payload = %s", h.body)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("webhook tidak sampai ke core")
	}

	var status struct {
		DB      string `json:"db"`
		Webhook struct {
			Pending int `json:"pending"`
		} `json:"webhook"`
	}
	for i := 0; i < 50; i++ {
		call(http.MethodGet, "/absensi/api/v1/status", key, nil, &status)
		if status.Webhook.Pending == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if status.DB != "ok" || status.Webhook.Pending != 0 {
		t.Fatalf("status = %+v", status)
	}

	stopSrv()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("serve keluar dengan kode %d", code)
		}
	case <-time.After(30 * time.Second):
		t.Fatal(fmt.Sprint("serve tidak berhenti"))
	}
}
