// Package authn berisi primitif autentikasi: JWT HS256 ber-kid, hash kata
// sandi argon2id, OTP 6 digit (HMAC + AES-GCM), refresh token, cookie, dan
// middleware Authenticate/Require*.
package authn

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

// AccessTTL adalah umur access token.
const AccessTTL = 15 * time.Minute

// Leeway toleransi jam saat validasi.
const Leeway = 30 * time.Second

// MinKeyLen panjang minimum kunci HS256.
const MinKeyLen = 32

// ErrInvalidToken dikembalikan untuk token apa pun yang tidak valid.
var ErrInvalidToken = errors.New("token tidak valid")

// Metode masuk sesi (klaim "am" access token dan refresh_tokens.auth_method).
// Dipakai kebijakan ADMIN_REQUIRE_GOOGLE; token lama tanpa klaim bernilai "".
const (
	MethodPassword = "password"
	MethodGoogle   = "google"
)

// Claims berisi sub + tv (token version) + am (metode masuk sesi) plus klaim standar.
type Claims struct {
	TV int    `json:"tv"`
	AM string `json:"am,omitempty"`
	jwt.RegisteredClaims
}

// Token adalah isi access token yang sudah diverifikasi.
type Token struct {
	UserID     uuid.UUID
	TV         int
	AuthMethod string // MethodPassword, MethodGoogle, atau "" (token tanpa klaim am)
}

// Issuer menandatangani dan memverifikasi access token.
type Issuer struct {
	signKid  string
	keys     map[string][]byte
	issuer   string
	audience string
	now      func() time.Time
}

// ParseSigningKeys mengurai "kid:hex,kid2:hex"; kunci pertama menandatangani.
func ParseSigningKeys(spec string) (string, map[string][]byte, error) {
	keys := map[string][]byte{}
	first := ""
	for i, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kid, val, ok := strings.Cut(part, ":")
		if !ok {
			kid, val = fmt.Sprintf("k%d", i+1), part
		}
		key, err := hex.DecodeString(strings.TrimSpace(val))
		if err != nil {
			key = []byte(strings.TrimSpace(val))
		}
		kid = strings.TrimSpace(kid)
		if kid == "" || len(key) < MinKeyLen {
			return "", nil, fmt.Errorf("JWT_SIGNING_KEYS entri ke-%d tidak valid (kid kosong atau < %d byte)", i+1, MinKeyLen)
		}
		if _, dup := keys[kid]; dup {
			return "", nil, fmt.Errorf("JWT_SIGNING_KEYS kid %q duplikat", kid)
		}
		keys[kid] = key
		if first == "" {
			first = kid
		}
	}
	if first == "" {
		return "", nil, errors.New("JWT_SIGNING_KEYS kosong")
	}
	return first, keys, nil
}

// NewIssuer membuat Issuer. issuer dan audience biasanya PUBLIC_BASE_URL.
// now nil memakai time.Now.
func NewIssuer(spec, issuer, audience string, now func() time.Time) (*Issuer, error) {
	kid, keys, err := ParseSigningKeys(spec)
	if err != nil {
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	return &Issuer{signKid: kid, keys: keys, issuer: issuer, audience: audience, now: now}, nil
}

// Sign membuat access token untuk userID dengan token version tv (tanpa klaim am).
func (i *Issuer) Sign(userID uuid.UUID, tv int) (string, time.Time, error) {
	return i.SignSession(userID, tv, "")
}

// SignSession sama dengan Sign ditambah klaim am = metode masuk sesi
// (MethodPassword/MethodGoogle; "" = tanpa klaim).
func (i *Issuer) SignSession(userID uuid.UUID, tv int, method string) (string, time.Time, error) {
	now := i.now()
	exp := now.Add(AccessTTL)
	c := Claims{
		TV: tv,
		AM: method,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			Issuer:    i.issuer,
			Audience:  jwt.ClaimStrings{i.audience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	t.Header["kid"] = i.signKid
	s, err := t.SignedString(i.keys[i.signKid])
	if err != nil {
		return "", time.Time{}, err
	}
	return s, exp, nil
}

// Parse memverifikasi token (metode HS256, kid dikenal, issuer, audience,
// exp wajib, leeway 30 dtk) dan mengembalikan userID serta tv.
func (i *Issuer) Parse(token string) (uuid.UUID, int, error) {
	t, err := i.ParseToken(token)
	if err != nil {
		return uuid.Nil(), 0, err
	}
	return t.UserID, t.TV, nil
}

// ParseToken memverifikasi token seperti Parse dan juga mengembalikan klaim am.
func (i *Issuer) ParseToken(token string) (Token, error) {
	var c Claims
	_, err := jwt.ParseWithClaims(token, &c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		key, ok := i.keys[kid]
		if !ok {
			return nil, ErrInvalidToken
		}
		return key, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(i.issuer),
		jwt.WithAudience(i.audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(Leeway),
		jwt.WithTimeFunc(i.now),
	)
	if err != nil {
		return Token{}, ErrInvalidToken
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return Token{}, ErrInvalidToken
	}
	return Token{UserID: id, TV: c.TV, AuthMethod: c.AM}, nil
}
