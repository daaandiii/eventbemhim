// Package stream adalah SSE "akselerator" (plan §4g): sinyal invalidasi
// {type, id, v} per pemilik (user:<id>) atau org (org:<id>). Autentikasi
// lewat tiket SSE sekali pakai 60 dtk; maksimal 3 stream per user; heartbeat
// ": ping" tiap 20 dtk. Sumber sinyal: koneksi AMQP consume-only dengan queue
// classic server-named exclusive (TTL 60 dtk, max-length 1000). Polling tetap
// jalur utama; SSE boleh diam tanpa membuat UI salah.
package stream

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// Signal adalah payload SSE (hanya ID, tanpa PII).
type Signal struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	V    int64  `json:"v"`
}

// BufferSize adalah buffer per pelanggan; sinyal dibuang bila penuh.
const BufferSize = 16

type subscriber struct{ ch chan Signal }

// Hub merutekan sinyal ke pelanggan per kunci.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[*subscriber]struct{}
}

// NewHub membuat hub kosong.
func NewHub() *Hub { return &Hub{subs: map[string]map[*subscriber]struct{}{}} }

// Subscribe mendaftarkan pelanggan untuk key; panggil cancel saat selesai.
func (h *Hub) Subscribe(key string) (<-chan Signal, func()) {
	s := &subscriber{ch: make(chan Signal, BufferSize)}
	h.mu.Lock()
	if h.subs[key] == nil {
		h.subs[key] = map[*subscriber]struct{}{}
	}
	h.subs[key][s] = struct{}{}
	h.mu.Unlock()
	var once sync.Once
	return s.ch, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs[key], s)
			if len(h.subs[key]) == 0 {
				delete(h.subs, key)
			}
			h.mu.Unlock()
		})
	}
}

// Publish mengirim sig ke semua pelanggan key tanpa memblokir.
func (h *Hub) Publish(key string, sig Signal) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for s := range h.subs[key] {
		select {
		case s.ch <- sig:
			n++
		default: // pelanggan lambat: buang (klien tetap polling)
		}
	}
	return n
}

// Count mengembalikan jumlah pelanggan key.
func (h *Hub) Count(key string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[key])
}

type ticket struct {
	UserID  string
	Key     string
	Expires time.Time
}

// Tickets menyimpan tiket SSE sekali pakai di memori proses api.
type Tickets struct {
	mu  sync.Mutex
	m   map[string]ticket
	TTL time.Duration
	Now func() time.Time
}

// NewTickets membuat penyimpan tiket (TTL 60 dtk).
func NewTickets() *Tickets {
	return &Tickets{m: map[string]ticket{}, TTL: 60 * time.Second, Now: time.Now}
}

// Issue membuat tiket acak 32 byte untuk userID dan kunci hub key.
func (t *Tickets) Issue(userID, key string) (string, time.Time, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	now := t.Now()
	exp := now.Add(t.TTL)
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, v := range t.m {
		if !v.Expires.After(now) {
			delete(t.m, k)
		}
	}
	t.m[tok] = ticket{UserID: userID, Key: key, Expires: exp}
	return tok, exp, nil
}

// Redeem menukar tiket (sekali pakai). false bila tidak ada atau kedaluwarsa.
func (t *Tickets) Redeem(tok string) (ticket, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.m[tok]
	if !ok {
		return ticket{}, false
	}
	delete(t.m, tok)
	if !v.Expires.After(t.Now()) {
		return ticket{}, false
	}
	return v, true
}
