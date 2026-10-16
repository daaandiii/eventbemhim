package stream

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
)

func TestHubPublishAndDrop(t *testing.T) {
	h := NewHub()
	ch, cancel := h.Subscribe("user:1")
	if n := h.Publish("user:1", Signal{Type: "a", ID: "1"}); n != 1 {
		t.Fatalf("n = %d", n)
	}
	if got := <-ch; got.Type != "a" {
		t.Fatalf("got %+v", got)
	}
	for range BufferSize + 5 {
		h.Publish("user:1", Signal{Type: "x"})
	}
	if len(ch) != BufferSize {
		t.Fatalf("buffer = %d", len(ch))
	}
	if h.Publish("user:2", Signal{}) != 0 {
		t.Fatal("kunci lain tidak boleh menerima")
	}
	cancel()
	cancel()
	if h.Count("user:1") != 0 {
		t.Fatal("pelanggan belum dilepas")
	}
}

func TestTicketsSingleUseAndExpiry(t *testing.T) {
	now := time.Now()
	ts := NewTickets()
	ts.Now = func() time.Time { return now }
	tok, _, err := ts.Issue("u1", "user:u1")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := ts.Redeem(tok); !ok || v.Key != "user:u1" {
		t.Fatal("redeem pertama harus berhasil")
	}
	if _, ok := ts.Redeem(tok); ok {
		t.Fatal("tiket hanya sekali pakai")
	}
	tok2, _, _ := ts.Issue("u1", "user:u1")
	now = now.Add(61 * time.Second)
	if _, ok := ts.Redeem(tok2); ok {
		t.Fatal("tiket kedaluwarsa harus ditolak")
	}
}

func TestStreamEndToEnd(t *testing.T) {
	s := NewService(deps.Deps{})
	s.Heartbeat = 50 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(s.handleStream))
	defer srv.Close()

	// Tiket lewat handler (principal di context).
	uid := uuid.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/stream/ticket", nil)
	req = req.WithContext(authn.WithPrincipal(req.Context(), &authn.Principal{UserID: uid}))
	s.handleTicket(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status tiket %d", rec.Code)
	}
	var tr ticketResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil || tr.Ticket == "" {
		t.Fatalf("respons tiket: %s", rec.Body.String())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	sreq, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"?ticket="+tr.Ticket, nil)
	resp, err := http.DefaultClient.Do(sreq)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("X-Accel-Buffering") != "no" ||
		!strings.Contains(resp.Header.Get("Cache-Control"), "no-transform") {
		t.Fatalf("status %d header %v", resp.StatusCode, resp.Header)
	}
	sc := bufio.NewScanner(resp.Body)
	waitLine := func(prefix string) string {
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), prefix) {
				return sc.Text()
			}
		}
		t.Fatalf("baris %q tidak muncul: %v", prefix, sc.Err())
		return ""
	}
	waitLine(": terhubung")
	waitLine(": ping")
	for s.Hub.Count("user:"+uid.String()) == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	s.Hub.Publish("user:"+uid.String(), Signal{Type: "ticket.issued", ID: "t1", V: 7})
	line := waitLine("data: ")
	if !strings.Contains(line, `"type":"ticket.issued"`) || !strings.Contains(line, `"v":7`) {
		t.Fatalf("data = %s", line)
	}

	// Tiket yang sama tidak bisa dipakai ulang.
	r2, _ := http.Get(srv.URL + "?ticket=" + tr.Ticket)
	if r2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("pakai ulang: %d", r2.StatusCode)
	}
	r2.Body.Close()
}

func TestMaxStreamsPerUser(t *testing.T) {
	s := NewService(deps.Deps{})
	for range 3 {
		if !s.acquire("u") {
			t.Fatal("3 stream pertama harus diterima")
		}
	}
	if s.acquire("u") {
		t.Fatal("stream ke-4 harus ditolak")
	}
	s.release("u")
	if !s.acquire("u") {
		t.Fatal("setelah dilepas harus diterima")
	}
}

func TestPayloadKey(t *testing.T) {
	for _, typ := range Whitelist {
		if payloadKey(typ) == "" {
			t.Errorf("%s tanpa payload key", typ)
		}
	}
	if payloadKey("auth.reset_requested") != "" {
		t.Error("event auth tidak boleh diteruskan")
	}
}
