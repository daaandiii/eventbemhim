package ratelimit

import (
	"testing"
	"time"
)

func TestBucketThreePerSecond(t *testing.T) {
	b := NewBucket(3, 3)
	now := time.Unix(1000, 0)
	for i := 0; i < 3; i++ {
		if ok, _ := b.Allow("dev-1", now); !ok {
			t.Fatalf("permintaan ke-%d seharusnya lolos", i+1)
		}
	}
	ok, wait := b.Allow("dev-1", now)
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("permintaan ke-4 dalam 1 dtk: ok=%v wait=%v", ok, wait)
	}
	// Perangkat lain tidak terpengaruh.
	if ok, _ := b.Allow("dev-2", now); !ok {
		t.Fatal("perangkat lain seharusnya lolos")
	}
	// Setelah 1/3 detik, satu token terisi lagi.
	if ok, _ := b.Allow("dev-1", now.Add(340*time.Millisecond)); !ok {
		t.Fatal("token seharusnya terisi lagi")
	}
}

func TestFailuresEleventhBlocked(t *testing.T) {
	f := NewFailures(10, time.Minute)
	now := time.Unix(2000, 0)
	for i := 0; i < 10; i++ {
		if ok, _ := f.Allow("dev-1", now); !ok {
			t.Fatalf("percobaan ke-%d seharusnya boleh", i+1)
		}
		f.Record("dev-1", now.Add(time.Duration(i)*time.Second))
	}
	ok, wait := f.Allow("dev-1", now.Add(10*time.Second))
	if ok {
		t.Fatal("percobaan ke-11 seharusnya ditolak")
	}
	if wait != 50*time.Second {
		t.Fatalf("retryAfter = %v, want 50s", wait)
	}
	if ok, _ := f.Allow("dev-2", now); !ok {
		t.Fatal("perangkat lain seharusnya boleh")
	}
	// Kegagalan tertua keluar jendela setelah 60 dtk.
	if ok, _ := f.Allow("dev-1", now.Add(60*time.Second)); !ok {
		t.Fatal("seharusnya boleh lagi setelah jendela bergeser")
	}
}
