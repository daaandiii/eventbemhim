// Package ratelimit berisi pembatas laju in-memory per kunci (perangkat atau
// IP). Layanan absensi berjalan satu instans di prototipe, jadi state di
// memori cukup; kunci kedaluwarsa dibersihkan secara berkala.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

// Bucket adalah token bucket per kunci: rate token per detik, kapasitas burst.
type Bucket struct {
	rate  float64
	burst float64

	mu      sync.Mutex
	entries map[string]*bucketEntry
	sweeps  int
}

type bucketEntry struct {
	tokens float64
	last   time.Time
}

// NewBucket membuat token bucket dengan laju rate/detik dan kapasitas burst.
func NewBucket(rate float64, burst int) *Bucket {
	return &Bucket{rate: rate, burst: float64(burst), entries: map[string]*bucketEntry{}}
}

// Allow mengambil satu token untuk key. Bila habis, ok=false dan retryAfter
// berisi perkiraan waktu tunggu.
func (b *Bucket) Allow(key string, now time.Time) (ok bool, retryAfter time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sweep(now)
	e := b.entries[key]
	if e == nil {
		e = &bucketEntry{tokens: b.burst, last: now}
		b.entries[key] = e
	}
	if el := now.Sub(e.last).Seconds(); el > 0 {
		e.tokens = math.Min(b.burst, e.tokens+el*b.rate)
		e.last = now
	}
	if e.tokens >= 1 {
		e.tokens--
		return true, 0
	}
	wait := time.Duration((1 - e.tokens) / b.rate * float64(time.Second))
	return false, wait
}

func (b *Bucket) sweep(now time.Time) {
	b.sweeps++
	if b.sweeps%1024 != 0 {
		return
	}
	full := time.Duration(b.burst/b.rate*float64(time.Second)) + time.Second
	for k, e := range b.entries {
		if now.Sub(e.last) > full {
			delete(b.entries, k)
		}
	}
}

// Failures menghitung kegagalan per kunci dalam jendela geser. Setelah limit
// kegagalan dalam window, Allow menolak sampai kegagalan tertua keluar jendela.
type Failures struct {
	limit  int
	window time.Duration

	mu      sync.Mutex
	entries map[string][]time.Time
	sweeps  int
}

// NewFailures membuat penghitung kegagalan limit per window.
func NewFailures(limit int, window time.Duration) *Failures {
	return &Failures{limit: limit, window: window, entries: map[string][]time.Time{}}
}

// Allow melaporkan apakah key masih boleh mencoba.
func (f *Failures) Allow(key string, now time.Time) (ok bool, retryAfter time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sweep(now)
	ts := f.prune(key, now)
	if len(ts) < f.limit {
		return true, 0
	}
	return false, ts[0].Add(f.window).Sub(now)
}

// Record mencatat satu kegagalan untuk key.
func (f *Failures) Record(key string, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ts := f.prune(key, now)
	f.entries[key] = append(ts, now)
}

func (f *Failures) prune(key string, now time.Time) []time.Time {
	ts := f.entries[key]
	i := 0
	for i < len(ts) && now.Sub(ts[i]) >= f.window {
		i++
	}
	ts = ts[i:]
	if len(ts) == 0 {
		delete(f.entries, key)
		return nil
	}
	f.entries[key] = ts
	return ts
}

func (f *Failures) sweep(now time.Time) {
	f.sweeps++
	if f.sweeps%1024 != 0 {
		return
	}
	for k := range f.entries {
		f.prune(k, now)
	}
}
