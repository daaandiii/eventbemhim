// Package tripay adalah adapter (ACL) ke API Tripay: signature create,
// verifikasi callback, klien REST (kanal, create, detail, pencarian
// merchant_ref), dan decoder yang toleran terhadap quirk tipe Tripay
// (docs/PLAN.md §4a, §16).
package tripay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// Sign menghitung signature transaction/create:
// hex(HMAC-SHA256(privateKey, merchantCode + merchantRef + amount)).
func Sign(privateKey, merchantCode, merchantRef string, amount int64) string {
	m := hmac.New(sha256.New, []byte(privateKey))
	m.Write([]byte(merchantCode + merchantRef + strconv.FormatInt(amount, 10)))
	return hex.EncodeToString(m.Sum(nil))
}

// CallbackSignature menghitung hex(HMAC-SHA256(privateKey, rawBody)) untuk
// header X-Callback-Signature (dipakai tripaysim dan fake server).
func CallbackSignature(privateKey string, rawBody []byte) string {
	m := hmac.New(sha256.New, []byte(privateKey))
	m.Write(rawBody)
	return hex.EncodeToString(m.Sum(nil))
}

// VerifyCallbackSignature memeriksa header X-Callback-Signature terhadap byte
// mentah body: header di-trim, di-lowercase, di-hex-decode, lalu dibandingkan
// dengan HMAC byte mentah memakai hmac.Equal (waktu konstan).
func VerifyCallbackSignature(privateKey string, rawBody []byte, header string) bool {
	if privateKey == "" {
		return false
	}
	got, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(header)))
	if err != nil || len(got) != sha256.Size {
		return false
	}
	m := hmac.New(sha256.New, []byte(privateKey))
	m.Write(rawBody)
	return hmac.Equal(got, m.Sum(nil))
}
