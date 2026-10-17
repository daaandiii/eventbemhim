//go:build integration

package httpapi

// Tes integrasi paket verifikasi offline (BL-61): GET /scans/offline-pack
// ber-device-key, hanya event perangkat, tanpa kode mentah, ETag/304, batas
// laju, dan gagal tertutup untuk event yang terlalu besar.

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/absensi/internal/ratelimit"
	"github.com/daaandiii/eventbemhim/absensi/internal/service"
)

const offlinePackPath = "/absensi/api/v1/scans/offline-pack"

// Dihitung ulang di tes (bukan memanggil service) agar format kontrak teruji.
func wantCodeHash(code string) string {
	h := sha256.Sum256([]byte(code))
	return hex.EncodeToString(h[:8])
}

func wantShortTag(event, short string) string {
	h := sha256.Sum256([]byte("absensi-offline-v1:" + event + ":" + short))
	return hex.EncodeToString(h[:])[:5]
}

func (e *env) getPack(key, ifNoneMatch string) *httptest.ResponseRecorder {
	e.t.Helper()
	hdr := map[string]string{}
	if key != "" {
		hdr["X-Device-Key"] = key
	}
	if ifNoneMatch != "" {
		hdr["If-None-Match"] = ifNoneMatch
	}
	return e.do(http.MethodGet, offlinePackPath, hdr, nil)
}

func TestIntegrationOfflinePack(t *testing.T) {
	e := newEnv(t, nil)
	event, other := uuid4(), uuid4()
	devA, keyA := e.newDevice(event, "Gerbang A")
	devB, keyB := e.newDevice(event, "Gerbang B")
	_, keyOther := e.newDevice(other, "Gerbang Lain")

	// Satu jendela untuk semua pass event (activePass memakai time.Now per panggilan).
	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	activePass := func(event, code, short string, version int64) passBody {
		p := activePass(event, code, short, version)
		p.ValidFrom, p.ValidUntil = from, from.Add(3*time.Hour)
		return p
	}
	type tc struct{ ref, code, short string }
	p1 := tc{uuid4(), "kode-qr-offline-0000000000000001", "AB12CD31"}
	p2 := tc{uuid4(), "kode-qr-offline-0000000000000002", "AB12CD32"}
	p3 := tc{uuid4(), "kode-qr-offline-0000000000000003", "AB12CD33"}
	p4 := tc{uuid4(), "kode-qr-offline-0000000000000004", "AB12CD34"}
	p5 := tc{uuid4(), "kode-qr-offline-0000000000000005", "AB12CD35"}
	p6 := tc{uuid4(), "kode-qr-offline-0000000000000006", "AB12CD36"}
	for _, p := range []tc{p1, p2, p3, p4, p5} {
		if rec := e.putPass(p.ref, activePass(event, p.code, p.short, 1)); rec.Code != http.StatusCreated {
			t.Fatalf("pass %s: %d %s", p.short, rec.Code, rec.Body.String())
		}
	}
	if rec := e.putPass(p6.ref, activePass(other, p6.code, p6.short, 1)); rec.Code != http.StatusCreated {
		t.Fatalf("pass event lain: %d", rec.Code)
	}
	// p3 dicabut, p4 dihapus (erased, tanpa kode).
	revoked := activePass(event, p3.code, p3.short, 2)
	revoked.Status = service.PassRevoked
	if rec := e.putPass(p3.ref, revoked); rec.Code != http.StatusOK {
		t.Fatalf("cabut: %d %s", rec.Code, rec.Body.String())
	}
	erased := activePass(event, "", "", 2)
	erased.Status, erased.PassCode, erased.ShortCode = service.PassErased, nil, nil
	if rec := e.putPass(p4.ref, erased); rec.Code != http.StatusOK {
		t.Fatalf("hapus: %d %s", rec.Code, rec.Body.String())
	}
	// p2 dipakai di Gerbang B, p5 check-in manual dari panel.
	if _, res := e.scan(keyB, scanCode(p2.code)); res.Result != "VALID" {
		t.Fatalf("scan p2 = %+v", res)
	}
	if rec := e.coreCall(http.MethodPost, "/passes/"+p5.ref+"/checkin", map[string]any{"reason": "Kamera gerbang rusak", "actor_label": "Panel panitia"}); rec.Code != http.StatusOK {
		t.Fatalf("checkin: %d %s", rec.Code, rec.Body.String())
	}

	rec := e.getPack(keyA, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("paket = %d %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	body := rec.Body.String()
	for _, secret := range []string{p1.code, p1.short, p2.ref, p1.ref, "ticket_ref"} {
		if strings.Contains(body, secret) {
			t.Fatalf("paket memuat %q: %s", secret, body)
		}
	}
	pack := decode[service.OfflinePack](t, rec)
	if pack.Format != 1 || pack.EventRef != event || pack.DeviceID != devA || len(pack.Version) != 16 {
		t.Fatalf("kepala paket = %+v", pack)
	}
	if etag := rec.Header().Get("ETag"); etag != `"`+pack.Version+`"` {
		t.Fatalf("ETag = %q, versi %q", etag, pack.Version)
	}
	byCode := map[string]service.OfflinePass{}
	for _, p := range pack.Passes {
		byCode[p.CodeHash] = p
	}
	if len(pack.Passes) != 4 || len(byCode) != 4 {
		t.Fatalf("pass = %+v, want p1, p2, p3, p5 (tanpa erased dan event lain)", pack.Passes)
	}
	if len(pack.Windows) != 1 || !pack.Windows[0].ValidFrom.Equal(from) || !pack.Windows[0].ValidUntil.Equal(from.Add(3*time.Hour)) {
		t.Fatalf("jendela = %+v, want satu jendela bersama", pack.Windows)
	}
	checks := []struct {
		p      tc
		status string
		usedBy string
	}{
		{p1, service.PassActive, ""},
		{p2, service.PassUsed, "Gerbang B"},
		{p3, service.PassRevoked, ""},
		{p5, service.PassUsed, service.PanelLabel},
	}
	for _, c := range checks {
		got, ok := byCode[wantCodeHash(c.p.code)]
		if !ok {
			t.Fatalf("pass %s tidak ada di paket", c.p.short)
		}
		if got.ShortTag != wantShortTag(event, c.p.short) || got.Status != c.status {
			t.Errorf("pass %s = %+v", c.p.short, got)
		}
		label := ""
		if got.UsedBy != nil {
			label = *got.UsedBy
		}
		if label != c.usedBy || (c.status == service.PassUsed) != (got.UsedAt != nil) {
			t.Errorf("pass %s: used_by %q used_at %v", c.p.short, label, got.UsedAt)
		}
	}
	if _, ok := byCode[wantCodeHash(p4.code)]; ok {
		t.Error("pass erased tidak boleh dimuat")
	}
	if _, ok := byCode[wantCodeHash(p6.code)]; ok {
		t.Error("pass event lain tidak boleh dimuat")
	}

	// Perangkat event lain hanya mendapat pass event-nya sendiri.
	otherPack := decode[service.OfflinePack](t, e.getPack(keyOther, ""))
	if otherPack.EventRef != other || len(otherPack.Passes) != 1 || otherPack.Passes[0].CodeHash != wantCodeHash(p6.code) {
		t.Fatalf("paket event lain = %+v", otherPack)
	}

	// If-None-Match versi sama (kuat, lemah, atau daftar) = 304 tanpa body.
	for _, inm := range []string{`"` + pack.Version + `"`, `W/"` + pack.Version + `"`, `"lama", "` + pack.Version + `"`} {
		r := e.getPack(keyA, inm)
		if r.Code != http.StatusNotModified || r.Body.Len() != 0 || r.Header().Get("ETag") != `"`+pack.Version+`"` {
			t.Fatalf("If-None-Match %s = %d %q", inm, r.Code, r.Body.String())
		}
	}
	if r := e.getPack(keyA, `"0000000000000000"`); r.Code != http.StatusOK {
		t.Fatalf("versi lain = %d", r.Code)
	}

	// Pemakaian baru mengubah versi; pass tampil terpakai dengan label perangkat.
	if _, res := e.scan(keyA, scanCode(p1.code)); res.Result != "VALID" {
		t.Fatalf("scan p1 = %+v", res)
	}
	r := e.getPack(keyA, `"`+pack.Version+`"`)
	if r.Code != http.StatusOK {
		t.Fatalf("setelah pemakaian = %d, want 200", r.Code)
	}
	fresh := decode[service.OfflinePack](t, r)
	if fresh.Version == pack.Version {
		t.Fatal("versi harus berubah setelah pass dipakai")
	}
	for _, p := range fresh.Passes {
		if p.CodeHash == wantCodeHash(p1.code) && (p.Status != service.PassUsed || p.UsedBy == nil || *p.UsedBy != "Gerbang A") {
			t.Fatalf("p1 setelah dipakai = %+v", p)
		}
	}

	// Tanpa kunci atau perangkat dicabut: 401 problem+json.
	if r := e.getPack("", ""); r.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa kunci = %d", r.Code)
	}
	if rec := e.coreCall(http.MethodDelete, "/devices/"+devB, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("cabut perangkat: %d", rec.Code)
	}
	r = e.getPack(keyB, "")
	if r.Code != http.StatusUnauthorized || !strings.Contains(r.Body.String(), "DEVICE_REVOKED") {
		t.Fatalf("perangkat dicabut = %d %s", r.Code, r.Body.String())
	}

	// Event lebih besar dari batas: 422, paket tidak pernah dipotong.
	e.svc.OfflinePackLimit = 2
	r = e.getPack(keyA, "")
	if r.Code != http.StatusUnprocessableEntity || r.Header().Get("Content-Type") != "application/problem+json" ||
		!strings.Contains(r.Body.String(), service.CodeOfflinePackTooLarge) || strings.Contains(r.Body.String(), "code_hash") {
		t.Fatalf("paket terlalu besar = %d %s", r.Code, r.Body.String())
	}
}

func TestIntegrationOfflinePackRateLimit(t *testing.T) {
	limits := &Limits{
		DeviceRate:     ratelimit.NewBucket(1000, 1000),
		EnrollFailures: ratelimit.NewFailures(1000, time.Minute),
		PackRate:       ratelimit.NewBucket(1.0/15, 2),
	}
	e := newEnv(t, limits)
	event := uuid4()
	_, keyA := e.newDevice(event, "Gerbang A")
	_, keyB := e.newDevice(event, "Gerbang B")
	for i := 0; i < 2; i++ {
		if r := e.getPack(keyA, ""); r.Code != http.StatusOK {
			t.Fatalf("unduhan %d = %d", i+1, r.Code)
		}
	}
	r := e.getPack(keyA, "")
	if r.Code != http.StatusTooManyRequests || r.Header().Get("Retry-After") == "" || !strings.Contains(r.Body.String(), service.CodeRateLimited) {
		t.Fatalf("unduhan ke-3 = %d %s", r.Code, r.Body.String())
	}
	// Batas per perangkat: perangkat lain tetap bisa mengunduh, dan pemindaian tidak terkena.
	if r := e.getPack(keyB, ""); r.Code != http.StatusOK {
		t.Fatalf("perangkat lain = %d", r.Code)
	}
	if rec, _ := e.scan(keyA, scanCode("kode-qr-tidak-dikenal-000000001")); rec.Code != http.StatusOK {
		t.Fatalf("scan setelah batas paket = %d", rec.Code)
	}
}
