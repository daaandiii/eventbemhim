package audit

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
	"time"
	"uuid"
)

const testKey = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func keyring(t *testing.T) *Keyring {
	t.Helper()
	kr, err := ParseKeys(testKey)
	if err != nil {
		t.Fatal(err)
	}
	return kr
}

func TestCanonicalPayloadStable(t *testing.T) {
	ts := time.Date(2026, 10, 17, 4, 5, 6, 123456789, time.UTC).Truncate(time.Microsecond)
	r := Row{
		Seq: 7, TS: ts, ActorType: "user", ActorID: "u1", SourceSystem: "core", Action: "event.created",
		EntityType: "event", EntityID: "e1", SubjectUserID: "", OrgID: "o1", EventID: "",
		RequestID: "req-1", IPTrunc: "203.0.113.0/24", DetailsText: `{"a":1}`, PrevMAC: []byte{0xab, 0xcd},
	}
	got, err := canonicalPayload(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `[7,1792209906123456,"user","u1","core","event.created","event","e1","","o1","","req-1","203.0.113.0/24","{\"a\":1}","abcd"]`
	if string(got) != want {
		t.Fatalf("canonicalPayload berubah:\n got %s\nwant %s", got, want)
	}
	// Zona waktu tidak memengaruhi payload (UnixMicro).
	jkt, _ := time.LoadLocation("Asia/Jakarta")
	r2 := r
	r2.TS = ts.In(jkt)
	got2, _ := canonicalPayload(r2)
	if !bytes.Equal(got, got2) {
		t.Fatal("payload bergantung pada zona waktu")
	}
	// correlation_id dan kid tidak ikut payload (sesuai plan-delta §8(3)).
	r3 := r
	r3.CorrelationID, r3.Kid = "other", "k9"
	got3, _ := canonicalPayload(r3)
	if !bytes.Equal(got, got3) {
		t.Fatal("correlation_id/kid tidak boleh memengaruhi payload")
	}
}

func TestCanonicalDetailsSorted(t *testing.T) {
	a, _ := canonicalDetails(map[string]any{"b": 2, "a": "x", "c": []any{1}})
	b, _ := canonicalDetails(map[string]any{"c": []any{1}, "a": "x", "b": 2})
	if a != b || a != `{"a":"x","b":2,"c":[1]}` {
		t.Fatalf("details tidak kanonis: %s vs %s", a, b)
	}
	if e, _ := canonicalDetails(nil); e != "{}" {
		t.Fatalf("details nil = %q", e)
	}
}

func TestParseKeys(t *testing.T) {
	kr := keyring(t)
	if kr.SignKid() != "k1" {
		t.Fatalf("kid = %q", kr.SignKid())
	}
	if _, err := ParseKeys(""); err == nil {
		t.Fatal("kunci kosong harus ditolak")
	}
	if _, err := ParseKeys("k1:abcd"); err == nil {
		t.Fatal("kunci pendek harus ditolak")
	}
	_, err := ParseKeys("k1:00")
	if err == nil || strings.Contains(err.Error(), "00") && strings.Contains(err.Error(), "k1:00") {
		t.Fatal("error tidak boleh memuat nilai kunci")
	}
	plain, err := ParseKeys(strings.Repeat("ab", 32))
	if err != nil || plain.SignKid() != "k1" {
		t.Fatalf("kunci tanpa kid: %v", err)
	}
	two, err := ParseKeys("new:" + strings.Repeat("cd", 32) + ",old:" + strings.Repeat("ef", 32))
	if err != nil || two.SignKid() != "new" {
		t.Fatalf("dua kunci: %v", err)
	}
}

func buildChain(t *testing.T, kr *Keyring, n int) []Row {
	t.Helper()
	items := make([]Pending, n)
	for i := range items {
		sub := uuid.NewV7()
		items[i] = Pending{Entry: Entry{ActorType: "user", ActorID: "u", SourceSystem: "core",
			Action: "x.did", SubjectUserID: &sub, Details: map[string]any{"i": i}}, RequestID: "r"}
	}
	rows, err := buildRows(items, time.Now().UTC().Truncate(time.Microsecond))
	if err != nil {
		t.Fatal(err)
	}
	// Dua batch berurutan seperti dua tx: batch kedua menyambung MAC ekor batch pertama.
	half := n / 2
	if err := kr.sealRows(rows[:half], 1, GenesisMAC); err != nil {
		t.Fatal(err)
	}
	prev := GenesisMAC
	if half > 0 {
		prev = rows[half-1].MAC
	}
	if err := kr.sealRows(rows[half:], int64(half)+1, prev); err != nil {
		t.Fatal(err)
	}
	return rows
}

func headOf(rows []Row) Head {
	if len(rows) == 0 {
		return Head{Seq: 0, LastMAC: GenesisMAC}
	}
	return Head{Seq: rows[len(rows)-1].Seq, LastMAC: rows[len(rows)-1].MAC}
}

func TestVerifyIntactChain(t *testing.T) {
	kr := keyring(t)
	rows := buildChain(t, kr, 10)
	res := evaluate(kr, rows, headOf(rows), []checkpoint{{Seq: 8, MAC: rows[7].MAC}})
	if !res.Valid() || res.ValidUntilSeq != 10 || res.FirstBrokenSeq != 0 {
		t.Fatalf("rantai utuh dianggap rusak: %+v", res)
	}
	empty := evaluate(kr, nil, headOf(nil), nil)
	if !empty.Valid() || empty.ValidUntilSeq != 0 {
		t.Fatalf("rantai kosong: %+v", empty)
	}
}

func TestVerifyDetectsModification(t *testing.T) {
	kr := keyring(t)
	cases := map[string]func(rows []Row){
		"details": func(rows []Row) { rows[4].DetailsText = `{"i":99}` },
		"actor":   func(rows []Row) { rows[4].ActorID = "attacker" },
		"ts":      func(rows []Row) { rows[4].TS = rows[4].TS.Add(time.Microsecond) },
		"ip":      func(rows []Row) { rows[4].IPTrunc = "198.51.100.0/24" },
		"mac":     func(rows []Row) { rows[4].MAC[0] ^= 1 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			rows := buildChain(t, kr, 10)
			head := headOf(rows)
			mutate(rows)
			res := evaluate(kr, rows, head, nil)
			if res.FirstBrokenSeq != 5 || res.ValidUntilSeq != 4 {
				t.Fatalf("perubahan seq 5 tidak terdeteksi tepat: %+v", res)
			}
		})
	}
}

func TestVerifyDetectsDeletionAndGap(t *testing.T) {
	kr := keyring(t)
	rows := buildChain(t, kr, 10)
	head := headOf(rows)
	cut := append(append([]Row{}, rows[:3]...), rows[4:]...) // hapus seq 4
	res := evaluate(kr, cut, head, nil)
	if res.FirstBrokenSeq != 4 || res.ValidUntilSeq != 3 {
		t.Fatalf("baris hilang tidak terdeteksi: %+v", res)
	}
}

func TestVerifyDetectsTruncatedTail(t *testing.T) {
	kr := keyring(t)
	rows := buildChain(t, kr, 10)
	cp := []checkpoint{{Seq: 9, MAC: rows[8].MAC}}

	// Ekor dipotong, head masih menunjuk seq 10.
	res := evaluate(kr, rows[:7], headOf(rows), cp)
	if res.FirstBrokenSeq != 8 || res.Valid() {
		t.Fatalf("ekor terpotong (head utuh) tidak terdeteksi: %+v", res)
	}
	// Ekor dipotong DAN head ikut diturunkan: checkpoint yang menangkap.
	res = evaluate(kr, rows[:7], headOf(rows[:7]), cp)
	if res.CheckpointOK || res.FirstBrokenSeq != 8 {
		t.Fatalf("ekor terpotong (head diturunkan) tidak terdeteksi checkpoint: %+v", res)
	}
	// Checkpoint dengan MAC berbeda (rantai ditulis ulang).
	bad := []checkpoint{{Seq: 5, MAC: bytes.Repeat([]byte{1}, 32)}}
	res = evaluate(kr, rows, headOf(rows), bad)
	if res.CheckpointOK {
		t.Fatalf("checkpoint tidak cocok tidak terdeteksi: %+v", res)
	}
}

func TestVerifyRejectsWrongKey(t *testing.T) {
	kr := keyring(t)
	rows := buildChain(t, kr, 3)
	other, _ := ParseKeys("k1:" + hex.EncodeToString(bytes.Repeat([]byte{9}, 32)))
	if res := other.VerifyRows(rows); res.FirstBrokenSeq != 1 {
		t.Fatalf("kunci lain harus gagal di seq 1: %+v", res)
	}
}

func TestBuildRowsValidates(t *testing.T) {
	if _, err := buildRows([]Pending{{Entry: Entry{Action: "x"}}}, time.Now()); err == nil {
		t.Fatal("entri tanpa actor_type/source_system harus ditolak")
	}
}
