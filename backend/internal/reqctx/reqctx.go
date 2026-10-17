// Package reqctx menyimpan metadata per request di context: request_id,
// correlation_id, IP klien yang sudah dipotong (/24 atau /48), dan aktor.
// Audit dan outbox membaca nilai dari sini, tidak pernah dari body request.
package reqctx

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

type ctxKey int

const (
	ctxKeyClientIP ctxKey = iota + 1
	ctxKeyActor
)

// Actor adalah pelaku yang diturunkan dari kredensial terautentikasi.
type Actor struct {
	Type string // user|admin|system|tripay|absensi|worker:<nama>
	ID   string
}

// RequestID mengembalikan request_id dari context ("" bila tidak ada).
func RequestID(ctx context.Context) string { return platform.RequestIDFrom(ctx) }

// CorrelationID mengembalikan correlation_id dari context ("" bila tidak ada).
func CorrelationID(ctx context.Context) string { return platform.CorrelationIDFrom(ctx) }

// WithRequestID menyimpan request_id (dipakai worker saat memproses pesan).
func WithRequestID(ctx context.Context, id string) context.Context {
	return platform.WithRequestID(ctx, id)
}

// WithCorrelationID menyimpan correlation_id (dipakai worker saat memproses pesan).
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return platform.WithCorrelationID(ctx, id)
}

// WithClientIP menyimpan IP klien dalam bentuk terpotong.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, ctxKeyClientIP, TruncateIP(ip))
}

// ClientIP mengembalikan IP klien terpotong ("" bila tidak ada).
func ClientIP(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyClientIP).(string)
	return v
}

// WithActor menyimpan aktor terautentikasi.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, ctxKeyActor, a)
}

// ActorFrom mengambil aktor dari context.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(ctxKeyActor).(Actor)
	return a, ok
}

// TruncateIP memotong IPv4 ke /24 dan IPv6 ke /48, lalu mengembalikan bentuk
// prefix (mis. "203.0.113.0/24"). Masukan tidak valid menghasilkan "".
func TruncateIP(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if p, err := netip.ParsePrefix(s); err == nil {
		s = p.Addr().String()
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	addr, err := netip.ParseAddr(strings.Trim(s, "[]"))
	if err != nil {
		return ""
	}
	addr = addr.Unmap().WithZone("")
	bits := 48
	if addr.Is4() {
		bits = 24
	}
	p, err := addr.Prefix(bits)
	if err != nil {
		return ""
	}
	return p.String()
}

// BroadPrefixes mengembalikan prefix tepercaya yang mencakup lebih dari satu
// alamat. Proxy tepercaya backend semestinya hanya IP gateway (/32 atau /128):
// dengan subnet, kontainer lain di subnet itu bisa memalsukan X-Forwarded-For.
func BroadPrefixes(trusted []netip.Prefix) []netip.Prefix {
	var out []netip.Prefix
	for _, p := range trusted {
		if p.Bits() < p.Addr().BitLen() {
			out = append(out, p)
		}
	}
	return out
}

// ClientIPMiddleware menentukan IP klien. Bila RemoteAddr termasuk proxy
// tepercaya (IP gateway), entri X-Forwarded-For paling kanan yang tidak
// tepercaya dipakai; selain itu RemoteAddr. Hasilnya disimpan terpotong.
func ClientIPMiddleware(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r, trusted)
			next.ServeHTTP(w, r.WithContext(WithClientIP(r.Context(), ip)))
		})
	}
}

func clientIP(r *http.Request, trusted []netip.Prefix) string {
	remote := r.RemoteAddr
	if host, _, err := net.SplitHostPort(remote); err == nil {
		remote = host
	}
	if !isTrusted(remote, trusted) {
		return remote
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		cand := strings.TrimSpace(parts[i])
		if cand == "" {
			continue
		}
		if !isTrusted(cand, trusted) {
			return cand
		}
	}
	return remote
}

func isTrusted(ip string, trusted []netip.Prefix) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}
