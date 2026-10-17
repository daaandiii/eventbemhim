package registration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
)

func TestNormalizeCertificateName(t *testing.T) {
	decomposed := "José Ramli" // e + combining acute
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"  Budi   Santoso ", "Budi Santoso", true},
		{decomposed, "José Ramli", true},
		{"Ab", "", false},
		{"Ana", "Ana", true},
		{strings.Repeat("a", 80), strings.Repeat("a", 80), true},
		{strings.Repeat("a", 81), "", false},
		{"Budi​Santoso", "", false}, // zero-width space (Cf)
		{"Budi\nSantoso", "", false},
		{"\xff\xfe", "", false},
	}
	for _, tc := range tests {
		got, ok := NormalizeCertificateName(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("NormalizeCertificateName(%q) = %q, %v; mau %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestMasking(t *testing.T) {
	if got := regview.MaskEmail("andi.wijaya@gmail.com"); got != "an***@gmail.com" {
		t.Fatalf("MaskEmail = %q", got)
	}
	if got := regview.MaskEmail("ab@x.id"); got != "a***@x.id" {
		t.Fatalf("MaskEmail pendek = %q", got)
	}
	if got := regview.MaskEmail("rusak"); got != "***" {
		t.Fatalf("MaskEmail rusak = %q", got)
	}
	npm := "2106123456"
	if got := regview.MaskNPM(&npm); got == nil || *got != "21******56" {
		t.Fatalf("MaskNPM = %v", got)
	}
	if regview.MaskNPM(nil) != nil {
		t.Fatal("MaskNPM nil harus nil")
	}
}

func TestCursorRoundTrip(t *testing.T) {
	c := regview.Cursor{At: time.Date(2026, 10, 17, 1, 2, 3, 456000, time.UTC), ID: uuid.NewV7().String()}
	got, err := regview.DecodeCursor(c.Encode())
	if err != nil || got == nil || !got.At.Equal(c.At) || got.ID != c.ID {
		t.Fatalf("round trip gagal: %v %v", got, err)
	}
	for _, bad := range []string{"!!!", "bm9wZQ", "MTIzfG5vdC11dWlk"} {
		if _, err := regview.DecodeCursor(bad); err == nil {
			t.Fatalf("cursor %q seharusnya ditolak", bad)
		}
	}
	if c, err := regview.DecodeCursor(""); c != nil || err != nil {
		t.Fatal("cursor kosong harus nil")
	}
}

func TestUISourceAndTitles(t *testing.T) {
	cases := map[string]string{"core": "core", "panel": "core", "seed": "core", "google-oidc": "core",
		"tripay": "tripay", "absensi": "absensi", "worker:ticketing": "worker", "smtp": "worker"}
	for in, want := range cases {
		if got := UISource(in); got != want {
			t.Errorf("UISource(%q) = %q, mau %q", in, got, want)
		}
	}
	if ActionTitle("registration.created") != "Pendaftaran dibuat" || ActionTitle("x.y") != "Aktivitas tercatat" {
		t.Fatal("ActionTitle tidak sesuai")
	}
	if relevantForUser("participant360.viewed") || !relevantForUser("payment.paid") || relevantForUser("event.created") {
		t.Fatal("filter aktivitas peserta salah")
	}
	if !relevantForUser("refund.created") || !relevantForUser("refund.completed") || relevantForUser("participants.exported") {
		t.Fatal("kasus pengembalian dana harus tampil di aktivitas peserta, ekspor panitia tidak")
	}
	// Keputusan panitia "tidak dikembalikan" dan persetujuan S&K tampil di feed peserta
	// dengan judul sendiri, bukan judul cadangan.
	if ActionTitle("refund.declined") != "Panitia memutuskan dana tidak dikembalikan" ||
		ActionTitle("consent.terms_accepted") != "Syarat dan Ketentuan disetujui" {
		t.Fatal("judul refund.declined/consent.terms_accepted tidak sesuai")
	}
	if !relevantForUser("refund.declined") || !relevantForUser("consent.terms_accepted") {
		t.Fatal("refund.declined dan consent.terms_accepted harus tampil di aktivitas peserta")
	}
	for action, title := range actionTitles {
		if strings.ContainsAny(title, "—·") {
			t.Errorf("judul %s memakai em-dash atau titik tengah", action)
		}
	}
}

func TestErasedEmailRoundTrip(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	uid := uuid.NewV7()
	enc, err := SealErasedEmail(key, uid, "peserta@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(enc, "peserta") {
		t.Fatal("email_enc tidak boleh memuat email mentah")
	}
	got, err := OpenErasedEmail(key, uid, enc)
	if err != nil || got != "peserta@example.com" {
		t.Fatalf("OpenErasedEmail = %q, %v", got, err)
	}
	if _, err := OpenErasedEmail(key, uuid.NewV7(), enc); err == nil {
		t.Fatal("AAD user_id lain harus gagal")
	}
}

// TestRoutesHavePolicies memastikan rute paket events + registration terdaftar
// lewat Registrar (chi.Walk) dengan policy yang diharapkan dan tanpa konflik.
func TestRoutesHavePolicies(t *testing.T) {
	pass := func(h http.Handler) http.Handler { return h }
	root := chi.NewRouter()
	reg := httpx.NewRegistrar(root, map[httpx.Policy]httpx.Guard{
		httpx.Participant: pass, httpx.OrgMember: httpx.KetuaGuard(pass), httpx.Admin: pass, httpx.Internal: pass,
	})
	d := deps.Deps{}
	events.Register(reg, d)
	Register(reg, d)
	if err := reg.CheckPolicies(); err != nil {
		t.Fatal(err)
	}
	want := map[string]httpx.Policy{
		"GET /api/v1/events":                                            httpx.Public,
		"GET /api/v1/events/{slug}":                                     httpx.Public,
		"POST /api/v1/orgs/{orgID}/events":                              httpx.OrgMember,
		"PATCH /api/v1/orgs/{orgID}/events/{eventId}":                   httpx.OrgMember,
		"POST /api/v1/events/{eventId}/registrations":                   httpx.Participant,
		"POST /api/v1/registrations/{registrationId}/cancel":            httpx.Participant,
		"PATCH /api/v1/me/registrations/{registrationId}":               httpx.Participant,
		"GET /api/v1/tickets/{ticketId}/qr":                             httpx.Participant,
		"GET /api/v1/me/activity":                                       httpx.Participant,
		"GET /api/v1/me/export":                                         httpx.Participant,
		"POST /api/v1/me/erase":                                         httpx.Participant,
		"GET /api/v1/orgs/{orgID}/events/{eventId}/participants":        httpx.OrgMember,
		"GET /api/v1/orgs/{orgID}/events/{eventId}/participants/export": httpx.OrgMember,
		"GET /api/v1/orgs/{orgID}/participants/{userId}/360":            httpx.OrgMember,
		"GET /api/v1/orgs/{orgID}/dashboard":                            httpx.OrgMember,
	}
	for k, p := range want {
		method, route, _ := strings.Cut(k, " ")
		got, ok := reg.PolicyOf(method, route)
		if !ok || got != p {
			t.Errorf("%s: policy %v (ada=%v), mau %v", k, got, ok, p)
		}
	}

	// Paket payment memakai nama param lain ({id}) di posisi yang sama; chi
	// harus tetap merutekan keduanya dengan benar.
	reg.Handle(http.MethodPost, "/registrations/{id}/payments", httpx.Participant, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(299)
		_, _ = w.Write([]byte(chi.URLParam(r, "id")))
	})
	rec := httptest.NewRecorder()
	root.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/registrations/abc/payments", nil))
	if rec.Code != 299 || rec.Body.String() != "abc" {
		t.Fatalf("rute payment: %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	root.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/registrations/abc/cancel", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "problem+json") {
		t.Fatalf("rute cancel tidak sampai handler: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
