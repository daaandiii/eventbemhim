package reqctx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestTruncateIP(t *testing.T) {
	cases := map[string]string{
		"203.0.113.77":                "203.0.113.0/24",
		"203.0.113.77:5555":           "203.0.113.0/24",
		"::ffff:198.51.100.9":         "198.51.100.0/24",
		"2001:db8:abcd:1234::1":       "2001:db8:abcd::/48",
		"[2001:db8:abcd:1234::1]:443": "2001:db8:abcd::/48",
		"fe80::1%eth0":                "fe80::/48",
		"":                            "",
		"bukan-ip":                    "",
	}
	for in, want := range cases {
		if got := TruncateIP(in); got != want {
			t.Errorf("TruncateIP(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClientIPMiddleware(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}
	var got string
	h := ClientIPMiddleware(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = ClientIP(r.Context())
	}))
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "172.18.0.5:1234"
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 9.9.9.9, 172.18.0.2")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got != "9.9.9.0/24" {
		t.Fatalf("XFF dari gateway: %q", got)
	}
	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "8.8.8.8:1234"
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got != "8.8.8.0/24" {
		t.Fatalf("XFF dari klien tak tepercaya harus diabaikan: %q", got)
	}
}

func TestActorAndIDs(t *testing.T) {
	ctx := WithCorrelationID(WithRequestID(context.Background(), "r1"), "c1")
	ctx = WithActor(ctx, Actor{Type: "user", ID: "u1"})
	if RequestID(ctx) != "r1" || CorrelationID(ctx) != "c1" {
		t.Fatal("id")
	}
	if a, ok := ActorFrom(ctx); !ok || a.ID != "u1" {
		t.Fatal("actor")
	}
	if _, ok := ActorFrom(context.Background()); ok {
		t.Fatal("actor kosong")
	}
}
