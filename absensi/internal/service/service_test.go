package service

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func strp(s string) *string { return &s }

func TestEffectiveTime(t *testing.T) {
	recv := time.Date(2026, 10, 17, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		scanned time.Time
		want    time.Time
	}{
		{"kosong", time.Time{}, recv},
		{"mundur 5 jam", recv.Add(-5 * time.Hour), recv.Add(-5 * time.Hour)},
		{"mundur tepat 6 jam", recv.Add(-6 * time.Hour), recv.Add(-6 * time.Hour)},
		{"mundur 7 jam", recv.Add(-7 * time.Hour), recv},
		{"maju 1 menit", recv.Add(time.Minute), recv.Add(time.Minute)},
		{"maju 3 menit", recv.Add(3 * time.Minute), recv},
	}
	for _, tc := range cases {
		if got := EffectiveTime(tc.scanned, recv); !got.Equal(tc.want) {
			t.Errorf("%s: EffectiveTime = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestClassify(t *testing.T) {
	now := time.Date(2026, 10, 17, 2, 12, 0, 0, time.UTC)
	dev := "dev-a"
	other := "dev-b"
	sc := scanner{deviceID: &dev, label: "Gerbang A", eventRef: "ev-1"}
	used := now.Add(-10 * time.Second)
	base := passInfo{ticketRef: "t1", eventRef: "ev-1", status: PassActive, validFrom: now.Add(-time.Hour), validUntil: now.Add(time.Hour)}

	with := func(f func(p *passInfo)) *passInfo { p := base; f(&p); return &p }
	cases := []struct {
		name string
		p    *passInfo
		eff  time.Time
		want string
		ok   bool
	}{
		{"tidak dikenal", nil, now, ResultTidakDikenal, true},
		{"salah event", with(func(p *passInfo) { p.eventRef = "ev-2" }), now, ResultSalahEvent, true},
		{"dicabut", with(func(p *passInfo) { p.status = PassRevoked }), now, ResultDicabut, true},
		{"dihapus", with(func(p *passInfo) { p.status = PassErased }), now, ResultDicabut, true},
		{"perangkat sama baru saja", with(func(p *passInfo) { p.status = PassUsed; p.usedAt = &used; p.firstDeviceID = &dev }), now, ResultAlreadyRecorded, true},
		{"perangkat sama lewat 30 dtk", with(func(p *passInfo) { p.status = PassUsed; p.usedAt = &used; p.firstDeviceID = &dev }), now.Add(time.Minute), ResultDuplikat, true},
		{"perangkat lain", with(func(p *passInfo) { p.status = PassUsed; p.usedAt = &used; p.firstDeviceID = &other }), now, ResultDuplikat, true},
		{"belum dibuka", base2(base, now.Add(time.Hour), now.Add(2*time.Hour)), now, ResultBelumDibuka, true},
		{"kedaluwarsa", base2(base, now.Add(-2*time.Hour), now.Add(-time.Hour)), now, ResultKedaluwarsa, true},
		{"aktif dalam jendela = balapan", &base, now, "", false},
	}
	for _, tc := range cases {
		got, _, ok := classify(tc.p, sc, tc.eff)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: classify = %q,%v; want %q,%v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func base2(p passInfo, from, until time.Time) *passInfo {
	p.validFrom, p.validUntil = from, until
	return &p
}

func TestMessageDuplikatWIB(t *testing.T) {
	used := time.Date(2026, 10, 17, 2, 12, 0, 0, time.UTC) // 09.12 WIB
	got := Message(ResultDuplikat, &used, strp("Gerbang A"), nil)
	if got != "Sudah dipakai pukul 09.12 WIB di Gerbang A." {
		t.Fatalf("pesan DUPLIKAT = %q", got)
	}
	for _, r := range []string{ResultValid, ResultAlreadyRecorded, ResultSalahEvent, ResultDicabut, ResultBelumDibuka,
		ResultKedaluwarsa, ResultTidakDikenal, ResultInvalidFormat} {
		m := Message(r, nil, nil, &used)
		if m == "" || strings.ContainsAny(m, "—–") {
			t.Errorf("pesan %s = %q (kosong atau memuat dash)", r, m)
		}
	}
	if !strings.Contains(Message(ResultTidakDikenal, nil, nil, nil), "meja panitia") {
		t.Fatal("TIDAK_DIKENAL harus mengarahkan ke meja panitia")
	}
}

func TestMessageJendelaWIB(t *testing.T) {
	from := time.Date(2026, 10, 16, 23, 0, 0, 0, time.UTC)   // 17/10 06.00 WIB
	until := time.Date(2026, 10, 17, 11, 30, 0, 0, time.UTC) // 17/10 18.30 WIB
	if got := Message(ResultBelumDibuka, nil, nil, &from, &until); got != "Tiket baru berlaku mulai 17/10 pukul 06.00 WIB." {
		t.Fatalf("BELUM_DIBUKA = %q", got)
	}
	if got := Message(ResultKedaluwarsa, nil, nil, &from, &until); got != "Masa berlaku tiket berakhir 17/10 pukul 18.30 WIB. Arahkan ke meja panitia." {
		t.Fatalf("KEDALUWARSA = %q", got)
	}
	if got := Message(ResultKedaluwarsa, nil, nil, nil); !strings.Contains(got, "meja panitia") {
		t.Fatalf("KEDALUWARSA tanpa jendela = %q", got)
	}
}

func TestIsManualFailure(t *testing.T) {
	// Hanya tebakan kode yang dihitung kunci input manual (BL-69).
	for _, r := range []string{ResultTidakDikenal, ResultInvalidFormat} {
		if !isManualFailure(r) {
			t.Errorf("%s seharusnya dihitung gagal", r)
		}
	}
	// Hasil yang membuktikan kode itu ada tidak boleh mengunci input manual.
	for _, r := range []string{
		ResultValid, ResultAlreadyRecorded, ResultDuplikat, ResultSalahEvent,
		ResultDicabut, ResultBelumDibuka, ResultKedaluwarsa,
	} {
		if isManualFailure(r) {
			t.Errorf("%s tidak boleh dihitung gagal", r)
		}
	}
}

func TestValidatePassUpsert(t *testing.T) {
	from := time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC)
	ok := PassUpsert{
		EventRef: "6B0F8A52-0C1E-4C5E-9D3E-0C9B6F1F0A11", PassCode: strp("kode-qr-rahasia-0001"), ShortCode: strp("ab12-cd34"),
		ValidFrom: from, ValidUntil: from.Add(time.Hour), Status: PassActive, Version: 1,
	}
	ref, w, err := validatePassUpsert("6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a99", ok)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if ref != "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a99" || w.eventRef != "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a11" || *w.shortCode != "AB12CD34" || len(w.codeHash) != 32 {
		t.Fatalf("hasil validasi = %q %+v", ref, w)
	}

	erased := ok
	erased.Status, erased.PassCode, erased.ShortCode = PassErased, nil, nil
	if _, w, err := validatePassUpsert("6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a99", erased); err != nil || w.codeHash != nil || w.shortCode != nil {
		t.Fatalf("erased harus tanpa kode: %+v %v", w, err)
	}

	bad := []func(p *PassUpsert){
		func(p *PassUpsert) { p.EventRef = "evt-1" },
		func(p *PassUpsert) { p.Status = "used" },
		func(p *PassUpsert) { p.Version = 0 },
		func(p *PassUpsert) { p.PassCode = strp("pendek") },
		func(p *PassUpsert) { p.ShortCode = strp("UUUUUUUU") },
		func(p *PassUpsert) { p.ShortCode = nil },
		func(p *PassUpsert) { p.ValidFrom = time.Time{} },
	}
	for i, f := range bad {
		in := ok
		f(&in)
		_, _, err := validatePassUpsert("6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a99", in)
		if e, isErr := AsError(err); !isErr || e.Status != http.StatusBadRequest {
			t.Errorf("kasus %d: galat = %v, want 400", i, err)
		}
	}
	win := ok
	win.ValidUntil = win.ValidFrom
	if _, _, err := validatePassUpsert("6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a99", win); err == nil {
		t.Fatal("jendela terbalik seharusnya 422")
	} else if e, _ := AsError(err); e.Status != http.StatusUnprocessableEntity {
		t.Fatalf("jendela terbalik = %d", e.Status)
	}
	if _, _, err := validatePassUpsert("bukan-uuid", ok); err == nil {
		t.Fatal("ticket_ref bukan UUID seharusnya ditolak")
	}
}

func TestDeviceStatus(t *testing.T) {
	now := time.Now()
	rev := now.Add(-time.Minute)
	d := Device{ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)}
	if d.Status(now) != DevicePendingEnroll {
		t.Fatal("belum enroll = pending_enroll")
	}
	d.Enrolled = true
	if d.Status(now) != DeviceActive {
		t.Fatal("enroll = active")
	}
	if d.Status(now.Add(2*time.Hour)) != DeviceExpired {
		t.Fatal("lewat valid_until = expired")
	}
	d.RevokedAt = &rev
	if d.Status(now) != DeviceRevoked {
		t.Fatal("dicabut = revoked")
	}
}

func TestCursorRoundTrip(t *testing.T) {
	at := time.Date(2026, 10, 17, 1, 2, 3, 456789000, time.UTC)
	c, ok := decodeCursor(encodeCursor(at, "6B0F8A52-0C1E-4C5E-9D3E-0C9B6F1F0A11"))
	if !ok || c == nil || !c.At.Equal(at) || c.ID != "6b0f8a52-0c1e-4c5e-9d3e-0c9b6f1f0a11" {
		t.Fatalf("cursor = %+v %v", c, ok)
	}
	if c, ok := decodeCursor(""); !ok || c != nil {
		t.Fatal("cursor kosong harus nil, ok")
	}
	for _, bad := range []string{"!!!", "YWJj", encodeCursor(at, "bukan-uuid")} {
		if _, ok := decodeCursor(bad); ok {
			t.Errorf("cursor %q seharusnya ditolak", bad)
		}
	}
}

func TestRandomUUID(t *testing.T) {
	u, err := randomUUID()
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := NormalizeUUID(u); !ok || n != u || u[14] != '4' {
		t.Fatalf("randomUUID = %q", u)
	}
}
