package authn

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// Parameter argon2id (PHC): m=64MiB, t=1, p=2.
const (
	argonMemory  = 64 * 1024
	argonTime    = 1
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16
)

// Batas konkurensi argon2id. Setiap hash atau verifikasi memegang argonMemory
// (64 MiB) selama berjalan, sedangkan kontainer api dibatasi mem_limit 256m
// tanpa swap: tiga sampai empat hash bersamaan cukup untuk OOM-kill api. Gateway
// juga membatasi dua permintaan argon2 bersamaan, tetapi slot gateway bisa lepas
// sebelum hash di api selesai (klien memutus koneksi), jadi batas ini dipegang
// proses sendiri selama hash benar-benar berjalan.
const (
	// ArgonConcurrency adalah jumlah hash/verifikasi argon2id yang boleh berjalan bersamaan.
	ArgonConcurrency = 2
	// argonMaxWait adalah lama maksimal menunggu slot sebelum ErrBusy.
	argonMaxWait = 10 * time.Second
)

// ErrBadHash dikembalikan bila string PHC tidak bisa diurai.
var ErrBadHash = errors.New("format hash kata sandi tidak dikenal")

// ErrBusy dikembalikan bila slot argon2id tidak didapat dalam argonMaxWait atau
// ctx selesai saat menunggu. Bukan kata sandi salah: jawab 503 + Retry-After.
var ErrBusy = errors.New("pemrosesan kata sandi sedang penuh")

var b64 = base64.RawStdEncoding

// argonSlots adalah semafor proses untuk semua pemanggilan argon2id.
var argonSlots = make(chan struct{}, ArgonConcurrency)

// acquireArgon menunggu slot argon2id paling lama argonMaxWait atau sampai ctx
// selesai. Pemanggil wajib releaseArgon bila nil.
func acquireArgon(ctx context.Context) error {
	select {
	case argonSlots <- struct{}{}:
		return nil
	default:
	}
	t := time.NewTimer(argonMaxWait)
	defer t.Stop()
	select {
	case argonSlots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ErrBusy
	case <-t.C:
		return ErrBusy
	}
}

func releaseArgon() { <-argonSlots }

// HashPassword menghasilkan string PHC argon2id (menunggu slot tanpa batas ctx).
func HashPassword(password string) (string, error) {
	return HashPasswordContext(context.Background(), password)
}

// HashPasswordContext menghasilkan string PHC argon2id; ErrBusy bila slot
// argon2id tidak didapat sebelum ctx selesai atau argonMaxWait.
func HashPasswordContext(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	if err := acquireArgon(ctx); err != nil {
		return "", err
	}
	defer releaseArgon()
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword membandingkan password dengan hash PHC (waktu konstan).
func VerifyPassword(password, phc string) (bool, error) {
	return VerifyPasswordContext(context.Background(), password, phc)
}

// VerifyPasswordContext membandingkan password dengan hash PHC (waktu konstan).
// ErrBusy (bukan sandi salah) bila slot argon2id tidak didapat.
func VerifyPasswordContext(ctx context.Context, password, phc string) (bool, error) {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, ErrBadHash
	}
	var ver int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &ver); err != nil || ver != argon2.Version {
		return false, ErrBadHash
	}
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || t == 0 || p == 0 || m > 1<<20 || t > 16 {
		return false, ErrBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, ErrBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 || len(want) > 128 {
		return false, ErrBadHash
	}
	if err := acquireArgon(ctx); err != nil {
		return false, err
	}
	defer releaseArgon()
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummySalt adalah salt tetap untuk DummyVerify (hasilnya tidak pernah disimpan).
var dummySalt = []byte("eventbemhim-dmy!")

// DummyVerify menjalankan argon2id palsu (parameter sama dengan hash baru) agar
// waktu respons login untuk akun tidak ada sama dengan akun ada.
func DummyVerify(password string) {
	_ = DummyVerifyContext(context.Background(), password)
}

// DummyVerifyContext seperti DummyVerify; ErrBusy bila slot argon2id tidak
// didapat (pemanggil menjawab sama seperti VerifyPasswordContext yang sibuk).
func DummyVerifyContext(ctx context.Context, password string) error {
	if err := acquireArgon(ctx); err != nil {
		return err
	}
	defer releaseArgon()
	_ = argon2.IDKey([]byte(password), dummySalt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return nil
}
