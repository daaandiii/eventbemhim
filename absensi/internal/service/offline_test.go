package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/absensi/internal/codes"
)

// Vektor yang sama dipakai absensi/web/tests/core.test.mjs: hash di server
// dan di pemindai wajib identik, kalau tidak semua tiket tampil "tidak ada
// di daftar" saat offline.
const (
	vecPassCode  = "ABCDEFGHJKMNPQRSTVWXYZ0123456789"
	vecCodeHash  = "b93d45a3e2f3a36c"
	vecEventRef  = "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a11"
	vecShortCode = "K7Q29MXA"
	vecShortTag  = "a8bdb"
)

func TestOfflineHashVectors(t *testing.T) {
	if got := OfflineCodeHash(codes.HashString(vecPassCode)); got != vecCodeHash {
		t.Fatalf("OfflineCodeHash = %q, want %q", got, vecCodeHash)
	}
	if got := OfflineShortTag(vecEventRef, vecShortCode); got != vecShortTag {
		t.Fatalf("OfflineShortTag = %q, want %q", got, vecShortTag)
	}
	if OfflineCodeHash(nil) != "" || OfflineCodeHash([]byte("pendek")) != "" {
		t.Fatal("hash tidak lengkap harus kosong")
	}
	// Tag terikat event: kode yang sama di event lain memberi tag lain.
	if OfflineShortTag("6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a12", vecShortCode) == vecShortTag {
		t.Fatal("tag harus bergantung pada event_ref")
	}
}

func offlineRowFor(code, short, status string, from, until time.Time) offlineRow {
	return offlineRow{codeHash: codes.HashString(code), shortCode: short, status: status, validFrom: from, validUntil: until}
}

func TestBuildOfflinePack(t *testing.T) {
	now := time.Date(2026, 10, 17, 2, 0, 0, 0, time.UTC)
	from, until := now.Add(-time.Hour), now.Add(8*time.Hour)
	used := now.Add(-10 * time.Minute)
	dev := Device{ID: "dev-1", EventRef: vecEventRef, Label: "Gerbang A"}

	active := offlineRowFor(vecPassCode, vecShortCode, PassActive, from, until)
	byDevice := offlineRowFor("kode-qr-terpakai-0000000000000001", "AB12CD34", PassUsed, from, until)
	byDevice.usedAt, byDevice.usedBy = &used, strp("Gerbang B")
	byPanel := offlineRowFor("kode-qr-terpakai-0000000000000002", "AB12CD35", PassUsed, from, until)
	byPanel.usedAt = &used
	revoked := offlineRowFor("kode-qr-dicabut-00000000000000003", "AB12CD36", PassRevoked, from, until)
	// Jendela lain (mis. tiket hari kedua) dikelompokkan terpisah.
	day2 := offlineRowFor("kode-qr-hari-kedua-000000000000004", "AB12CD37", PassActive, from.Add(24*time.Hour), until.Add(24*time.Hour))
	// Baris rusak atau erased tidak dimuat.
	erased := offlineRow{status: PassErased, validFrom: from, validUntil: until}
	badShort := offlineRowFor("kode-qr-rusak-000000000000000005", "UUUUUUUU", PassActive, from, until)

	pack, err := buildOfflinePack(dev, []offlineRow{active, byDevice, byPanel, revoked, day2, erased, badShort}, now)
	if err != nil {
		t.Fatal(err)
	}
	if pack.Format != OfflinePackFormat || pack.EventRef != vecEventRef || pack.DeviceID != "dev-1" || !pack.GeneratedAt.Equal(now) {
		t.Fatalf("kepala paket = %+v", pack)
	}
	if len(pack.Windows) != 2 || !pack.Windows[0].ValidFrom.Equal(from) || !pack.Windows[1].ValidFrom.Equal(from.Add(24*time.Hour)) {
		t.Fatalf("jendela = %+v", pack.Windows)
	}
	if len(pack.Passes) != 5 {
		t.Fatalf("jumlah pass = %d, want 5 (erased dan rusak dibuang)", len(pack.Passes))
	}
	p0 := pack.Passes[0]
	if p0.CodeHash != vecCodeHash || p0.ShortTag != vecShortTag || p0.Window != 0 || p0.Status != PassActive || p0.UsedAt != nil || p0.UsedBy != nil {
		t.Fatalf("pass aktif = %+v", p0)
	}
	if p := pack.Passes[1]; p.Status != PassUsed || p.UsedAt == nil || !p.UsedAt.Equal(used) || p.UsedBy == nil || *p.UsedBy != "Gerbang B" {
		t.Fatalf("pass terpakai perangkat = %+v", p)
	}
	if p := pack.Passes[2]; p.UsedBy == nil || *p.UsedBy != PanelLabel {
		t.Fatalf("check-in panel harus berlabel %q: %+v", PanelLabel, p)
	}
	if p := pack.Passes[3]; p.Status != PassRevoked || p.UsedBy != nil {
		t.Fatalf("pass dicabut = %+v", p)
	}
	if p := pack.Passes[4]; p.Window != 1 {
		t.Fatalf("pass hari kedua = %+v", p)
	}

	// Tanpa data pribadi dan tanpa kode mentah di JSON.
	raw, err := json.Marshal(pack)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, secret := range []string{vecPassCode, vecShortCode, "AB12CD34", "kode-qr", "ticket_ref"} {
		if strings.Contains(body, secret) {
			t.Errorf("paket memuat %q: %s", secret, body)
		}
	}
	full := sha256.Sum256([]byte(vecPassCode))
	if strings.Contains(body, hex.EncodeToString(full[:8+1])) || !strings.Contains(body, `"code_hash":"`+vecCodeHash+`"`) {
		t.Errorf("code_hash harus tepat awalan 64 bit: %s", body)
	}

	// Versi deterministik, tidak bergantung generated_at, berubah bila isi berubah.
	again, _ := buildOfflinePack(dev, []offlineRow{active, byDevice, byPanel, revoked, day2}, now.Add(time.Hour))
	if again.Version != pack.Version || len(pack.Version) != 16 {
		t.Fatalf("versi = %q dan %q, harus sama", pack.Version, again.Version)
	}
	usedNow := active
	usedNow.status, usedNow.usedAt, usedNow.usedBy = PassUsed, &now, strp("Gerbang C")
	changed, _ := buildOfflinePack(dev, []offlineRow{usedNow, byDevice, byPanel, revoked, day2}, now)
	if changed.Version == pack.Version {
		t.Fatal("versi harus berubah setelah pass dipakai")
	}

	empty, err := buildOfflinePack(dev, nil, now)
	if err != nil || len(empty.Passes) != 0 || empty.Windows == nil || empty.Passes == nil || empty.Version == "" {
		t.Fatalf("paket kosong = %+v %v", empty, err)
	}
	if b, _ := json.Marshal(empty); !strings.Contains(string(b), `"windows":[]`) || !strings.Contains(string(b), `"passes":[]`) {
		t.Fatalf("paket kosong harus berisi array kosong, bukan null: %s", b)
	}
}
