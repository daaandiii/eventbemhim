package payment

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay/tripaytest"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// TestSecurity_ChannelsPublikDicache: GET /payments/channels publik (tanpa autentikasi) tidak
// boleh memicu satu panggilan keluar ke Tripay per request (OWASP API4 2023: kuota API key
// merchant). Regresi atas cache di tripay.Client (ChannelCacheTTL).
func TestSecurity_ChannelsPublikDicache(t *testing.T) {
	fake := tripaytest.New()
	t.Cleanup(fake.Close)
	base, _ := platform.ParseBaseURL("http://localhost:3017")
	cfg := ConfigFromEnv(func(string) string { return "" }, base)
	cfg.ChannelsAllowlist = []string{"QRIS", "BRIVA"}
	svc := &Service{Provider: &TripayProvider{C: fake.Client(2 * time.Second)}, Cfg: cfg}
	r := chi.NewRouter()
	deny := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	}
	reg := httpx.NewRegistrar(r, map[httpx.Policy]httpx.Guard{httpx.Participant: deny, httpx.OrgMember: deny,
		httpx.Admin: deny, httpx.Internal: deny})
	Routes(reg, svc)
	for i := range 20 {
		q := ""
		if i%2 == 1 {
			q = "?amount=25000"
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/payments/channels"+q, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("permintaan anonim #%d: status %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if n := fake.Count("channels"); n != 1 {
		t.Fatalf("20 permintaan anonim memicu %d panggilan Tripay, mau 1", n)
	}
}

// TestSecurity_AuditCallbackDitolakDisampel: callback bersignature salah diaudit maksimal sekali
// per jendela; jumlah yang ditahan dilaporkan pada entri berikutnya.
func TestSecurity_AuditCallbackDitolakDisampel(t *testing.T) {
	a := &auditSampler{every: time.Minute}
	t0 := time.Date(2026, 10, 17, 6, 0, 0, 0, time.UTC)
	if ok, n := a.allow(t0); !ok || n != 0 {
		t.Fatalf("entri pertama harus diaudit: ok=%v n=%d", ok, n)
	}
	for i := range 5 {
		if ok, _ := a.allow(t0.Add(time.Duration(i+1) * time.Second)); ok {
			t.Fatalf("permintaan #%d di jendela yang sama tidak boleh diaudit", i+1)
		}
	}
	if ok, n := a.allow(t0.Add(time.Minute)); !ok || n != 5 {
		t.Fatalf("setelah jendela: ok=%v suppressed=%d, mau true/5", ok, n)
	}
	// Jam mundur (mis. koreksi NTP) tidak boleh menahan audit selamanya.
	if ok, _ := a.allow(t0); !ok {
		t.Fatal("jam mundur harus membuka jendela baru")
	}
}
