package authn

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"uuid"
)

// NewCode membuat OTP 6 digit acak seragam (crypto/rand).
func NewCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// CodeMAC = HMAC-SHA256(key, user|purpose|code). Disimpan di auth_codes.code_mac.
func CodeMAC(key []byte, userID uuid.UUID, purpose, code string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(userID.String() + "|" + purpose + "|" + code))
	return m.Sum(nil)
}

// CheckCode membandingkan code dengan MAC tersimpan (waktu konstan).
func CheckCode(key []byte, userID uuid.UUID, purpose, code string, mac []byte) bool {
	return hmac.Equal(CodeMAC(key, userID, purpose, code), mac)
}

// DeriveKey menurunkan sub-kunci 32 byte dari master untuk satu keperluan.
func DeriveKey(master []byte, label string) []byte {
	m := hmac.New(sha256.New, master)
	m.Write([]byte("eventbemhim/" + label))
	return m.Sum(nil)
}

// ErrOpen dikembalikan bila ciphertext rusak atau kunci salah.
var ErrOpen = errors.New("data terenkripsi tidak valid")

// Seal mengenkripsi plaintext dengan AES-256-GCM; keluaran = nonce||ciphertext.
func Seal(key, plaintext, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, aad), nil
}

// Open membalik Seal.
func Open(key, sealed, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, ErrOpen
	}
	pt, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], aad)
	if err != nil {
		return nil, ErrOpen
	}
	return pt, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("kunci AES harus 32 byte")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// SealCode mengenkripsi OTP untuk auth_codes.code_enc (kunci turunan
// AUTH_CODE_KEY, AAD = id auth_code) agar worker bisa mengirim email.
func SealCode(authCodeKey []byte, authCodeID uuid.UUID, code string) ([]byte, error) {
	return Seal(DeriveKey(authCodeKey, "auth-code-enc"), []byte(code), []byte(authCodeID.String()))
}

// OpenCode membalik SealCode.
func OpenCode(authCodeKey []byte, authCodeID uuid.UUID, sealed []byte) (string, error) {
	pt, err := Open(DeriveKey(authCodeKey, "auth-code-enc"), sealed, []byte(authCodeID.String()))
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// Sealer mengenkripsi nilai kecil (JSON) untuk cookie OAuth (state, nonce,
// PKCE verifier) dengan kunci turunan OAUTH_COOKIE_KEY.
type Sealer struct {
	key []byte
}

// NewSealer membuat Sealer dari kunci master (≥32 byte).
func NewSealer(master []byte) (*Sealer, error) {
	if len(master) < 32 {
		return nil, errors.New("OAUTH_COOKIE_KEY minimal 32 byte")
	}
	return &Sealer{key: DeriveKey(master, "oauth-cookie")}, nil
}

// Seal menyerialisasi v ke JSON lalu mengenkripsinya (base64url).
func (s *Sealer) Seal(name string, v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	out, err := Seal(s.key, b, []byte(name))
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(out), nil
}

// Open mendekripsi nilai cookie name ke dst.
func (s *Sealer) Open(name, value string, dst any) error {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return ErrOpen
	}
	pt, err := Open(s.key, raw, []byte(name))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(pt, dst); err != nil {
		return ErrOpen
	}
	return nil
}

// NewRefreshToken membuat refresh token acak 32 byte (base64url) dan hash sha256-nya.
func NewRefreshToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashRefreshToken(token), nil
}

// HashRefreshToken menghitung sha256 token (disimpan di DB, token mentah tidak).
func HashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ParseKey mengurai kunci tunggal (AUTH_CODE_KEY, OAUTH_COOKIE_KEY): hex bila
// valid, selain itu byte mentah; minimal 32 byte. name hanya untuk pesan error.
func ParseKey(name, value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	key, err := hex.DecodeString(value)
	if err != nil {
		key = []byte(value)
	}
	if len(key) < 32 {
		return nil, fmt.Errorf("%s kosong atau kurang dari 32 byte", name)
	}
	return key, nil
}
