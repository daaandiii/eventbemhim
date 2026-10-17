package authn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

// Klaim am (metode masuk sesi) ikut ditandatangani; token lama tanpa klaim
// tetap valid dengan AuthMethod "" (BL-79, ADMIN_REQUIRE_GOOGLE).
func TestSignSessionAuthMethod(t *testing.T) {
	iss := issuer(t, keyA, nil)
	uid := uuid.NewV7()
	tok, _, err := iss.SignSession(uid, 2, MethodGoogle)
	if err != nil {
		t.Fatal(err)
	}
	got, err := iss.ParseToken(tok)
	if err != nil || got.UserID != uid || got.TV != 2 || got.AuthMethod != MethodGoogle {
		t.Fatalf("ParseToken = %+v %v", got, err)
	}
	if id, tv, err := iss.Parse(tok); err != nil || id != uid || tv != 2 {
		t.Fatalf("Parse tetap kompatibel: %v %d %v", id, tv, err)
	}
	legacy, _, err := iss.Sign(uid, 2)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _, _ := jwt.NewParser().ParseUnverified(legacy, &Claims{})
	if c := parsed.Claims.(*Claims); c.AM != "" {
		t.Fatalf("Sign tidak boleh menulis klaim am: %q", c.AM)
	}
	if got, err := iss.ParseToken(legacy); err != nil || got.AuthMethod != "" {
		t.Fatalf("token tanpa am: %+v %v", got, err)
	}
}

type methodLoader struct{ seen *string }

func (m methodLoader) LoadPrincipal(ctx context.Context, id uuid.UUID, _ int) (*Principal, error) {
	*m.seen = AuthMethodFrom(ctx)
	return &Principal{UserID: id}, nil
}

func TestAuthenticatePassesAuthMethod(t *testing.T) {
	iss := issuer(t, keyA, nil)
	var seen string
	var principalMethod string
	h := Authenticate(iss, methodLoader{seen: &seen})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := PrincipalFrom(r.Context()); ok {
			principalMethod = p.AuthMethod
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, method := range []string{MethodGoogle, MethodPassword, ""} {
		tok, _, err := iss.SignSession(uuid.NewV7(), 0, method)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNoContent || seen != method || principalMethod != method {
			t.Fatalf("method %q: status %d, loader melihat %q, principal %q", method, w.Code, seen, principalMethod)
		}
	}
	if AuthMethodFrom(context.Background()) != "" {
		t.Fatal("context kosong harus menghasilkan \"\"")
	}
}
