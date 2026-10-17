package authn

import (
	"context"
	"errors"
	"testing"
	"time"
)

// holdArgon menahan semua slot argon2id (mensimulasikan hash lain yang sedang
// berjalan); kembalian melepas satu slot per panggilan.
func holdArgon(t *testing.T) func() {
	t.Helper()
	for i := 0; i < ArgonConcurrency; i++ {
		select {
		case argonSlots <- struct{}{}:
		default:
			t.Fatal("slot argon2id sudah terpakai sebelum tes")
		}
	}
	held := ArgonConcurrency
	t.Cleanup(func() {
		for ; held > 0; held-- {
			<-argonSlots
		}
	})
	return func() {
		if held > 0 {
			held--
			<-argonSlots
		}
	}
}

// Slot argon2id penuh: semua jalur (hash, verifikasi, dummy) menjawab ErrBusy
// begitu ctx selesai, tanpa menjalankan argon2id (tanpa alokasi 64 MiB).
func TestArgonBusyWhenSlotsFull(t *testing.T) {
	h, err := HashPassword("rahasia-panjang-123")
	if err != nil {
		t.Fatal(err)
	}
	holdArgon(t)
	short := func() context.Context {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	start := time.Now()
	if _, err := HashPasswordContext(short(), "rahasia-panjang-123"); !errors.Is(err, ErrBusy) {
		t.Fatalf("hash saat penuh: %v", err)
	}
	if ok, err := VerifyPasswordContext(short(), "rahasia-panjang-123", h); ok || !errors.Is(err, ErrBusy) {
		t.Fatalf("verify saat penuh: %v %v", ok, err)
	}
	if err := DummyVerifyContext(short(), "apa saja"); !errors.Is(err, ErrBusy) {
		t.Fatalf("dummy saat penuh: %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("ErrBusy harus mengikuti ctx, bukan menunggu argonMaxWait: %v", d)
	}
	// Hash rusak ditolak tanpa menunggu slot (bukan ErrBusy).
	if _, err := VerifyPasswordContext(short(), "x", "$bcrypt$xx"); !errors.Is(err, ErrBadHash) {
		t.Fatalf("hash asing saat penuh: %v", err)
	}
	// Panggilan yang gagal tidak memakai atau membocorkan slot.
	if len(argonSlots) != ArgonConcurrency {
		t.Fatalf("slot terpakai = %d", len(argonSlots))
	}
}

// Permintaan yang menunggu mendapat slot begitu hash lain selesai.
func TestArgonWaiterProceedsWhenSlotFrees(t *testing.T) {
	release := holdArgon(t)
	done := make(chan error, 1)
	go func() {
		_, err := HashPasswordContext(context.Background(), "rahasia-panjang-123")
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("hash harus menunggu slot, selesai dengan %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("hash setelah slot bebas: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("hash tidak berjalan setelah slot bebas")
	}
	// Slot dikembalikan setelah hash selesai: hanya slot yang masih ditahan tes yang terpakai.
	if len(argonSlots) != ArgonConcurrency-1 {
		t.Fatalf("slot terpakai setelah selesai = %d, mau %d", len(argonSlots), ArgonConcurrency-1)
	}
}

// Slot kosong: ctx yang sudah dibatalkan tidak menghalangi (hash tetap jalan
// sampai selesai; argon2id tidak bisa dihentikan di tengah).
func TestArgonFreeSlotIgnoresCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h, err := HashPasswordContext(ctx, "rahasia-panjang-123")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyPasswordContext(ctx, "rahasia-panjang-123", h); err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
	if err := DummyVerifyContext(ctx, "x"); err != nil {
		t.Fatal(err)
	}
	if len(argonSlots) != 0 {
		t.Fatalf("slot bocor: %d", len(argonSlots))
	}
}
