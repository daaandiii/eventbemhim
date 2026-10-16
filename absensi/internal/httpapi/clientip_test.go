package httpapi

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestClientIPTrustsXRealIPOnlyFromTrustedProxy(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.30.17.0/24")}
	cases := []struct {
		name, remote, header, want string
	}{
		{"gateway tepercaya", "172.30.17.5:40000", "203.0.113.9", "203.0.113.9"},
		{"service internal memalsukan header", "172.30.18.7:40000", "203.0.113.9", "172.30.18.7"},
		{"tanpa header dari gateway", "172.30.17.5:40000", "", "172.30.17.5"},
		{"header bukan IP", "172.30.17.5:40000", "bukan-ip", "172.30.17.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/absensi/api/v1/devices/enroll", nil)
			r.RemoteAddr = tc.remote
			if tc.header != "" {
				r.Header.Set("X-Real-IP", tc.header)
			}
			if got := clientIP(r, trusted); got != tc.want {
				t.Fatalf("clientIP = %q, mau %q", got, tc.want)
			}
		})
	}
}

func TestClientIPWithoutTrustedProxiesIgnoresHeader(t *testing.T) {
	r := httptest.NewRequest("POST", "/absensi/api/v1/devices/enroll", nil)
	r.RemoteAddr = "10.0.0.2:5555"
	r.Header.Set("X-Real-IP", "198.51.100.1")
	if got := clientIP(r, nil); got != "10.0.0.2" {
		t.Fatalf("clientIP = %q, mau 10.0.0.2", got)
	}
}

func TestDefaultLimitsGlobalEnrollIsTarpitOnly(t *testing.T) {
	l := DefaultLimits()
	if l.EnrollGlobal == nil || l.EnrollTarpit <= 0 {
		t.Fatal("EnrollGlobal + EnrollTarpit wajib ada untuk deteksi lonjakan kegagalan global")
	}
	now := time.Now()
	for i := 0; i < 30; i++ {
		l.EnrollGlobal.Record(enrollGlobalKey, now)
	}
	// Ambang terlewati -> Allow false; handler hanya memakai ini untuk tarpit + log
	// pada respons GAGAL, tidak pernah untuk menolak pemasangan sebelum token diperiksa.
	if ok, _ := l.EnrollGlobal.Allow(enrollGlobalKey, now); ok {
		t.Fatal("setelah 30 kegagalan global dalam semenit, ambang harus terlewati")
	}
}
