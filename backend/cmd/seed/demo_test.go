package main

import (
	"strings"
	"testing"
	"time"
)

func TestPlanEventA(t *testing.T) {
	plan := planEventA()
	count := map[string]int{}
	attended, prevAttendedRun, maxRun := 0, 0, 0
	users := map[int]bool{}
	for _, p := range plan {
		count[p.Status]++
		if users[p.User] {
			t.Fatalf("peserta %d terdaftar dua kali", p.User)
		}
		users[p.User] = true
		if p.Attended {
			if p.Status != "confirmed" {
				t.Fatalf("hadir tanpa lunas: %+v", p)
			}
			attended++
			prevAttendedRun++
			maxRun = max(maxRun, prevAttendedRun)
		} else {
			prevAttendedRun = 0
		}
	}
	if len(plan) != 120 || count["confirmed"] != 95 || count["pending_payment"] != 10 || count["expired"] != 15 || attended != 87 {
		t.Fatalf("sebaran Event A salah: total=%d %v hadir=%d", len(plan), count, attended)
	}
	if maxRun >= 87 {
		t.Errorf("yang tidak hadir harus tersebar, bukan berkelompok di akhir")
	}
	if taken := count["confirmed"] + count["pending_payment"]; taken > demoEvents[0].Capacity {
		t.Errorf("kursi terpakai %d melebihi kapasitas %d", taken, demoEvents[0].Capacity)
	}
}

func TestPlanEventD(t *testing.T) {
	plan := planEventD()
	att := 0
	seen := map[int]bool{}
	for _, p := range plan {
		if p.Status != "confirmed" {
			t.Fatalf("Event D hanya confirmed: %+v", p)
		}
		if seen[p.User] {
			t.Fatalf("peserta ganda %d", p.User)
		}
		seen[p.User] = true
		if p.User >= bulkParticipants {
			t.Fatalf("indeks peserta di luar jangkauan: %d", p.User)
		}
		if p.Attended {
			att++
		}
	}
	if len(plan) != eventDRegistered || att != eventDAttended || !plan[0].Attended || plan[0].User != -1 {
		t.Fatalf("Event D: registrasi=%d hadir=%d (peserta demo utama harus hadir)", len(plan), att)
	}
}

func TestLedgerPlan(t *testing.T) {
	sponsor, expense, found := 0, 0, false
	for _, l := range eventALedger {
		switch l.Kind {
		case "sponsor":
			sponsor++
		case "expense":
			expense++
		}
		if l.Amount <= 0 {
			t.Errorf("nominal harus positif: %+v", l)
		}
		if l.Key == reversalOf {
			found = true
		}
	}
	if sponsor != 2 || expense != 3 || !found {
		t.Fatalf("ledger: sponsor=%d pengeluaran=%d pembalikan-ada=%v", sponsor, expense, found)
	}
	// 95 x 25.000 + 2.000.000 sponsor - 1.400.000 pengeluaran + 200.000 pembalikan.
	if got := expectedEventANet(25000); got != 3_175_000 {
		t.Fatalf("saldo bersih Event A = %d, mau 3.175.000", got)
	}
}

func TestBulkUsersAndHelpers(t *testing.T) {
	seen := map[string]bool{}
	for i := range bulkParticipants {
		email, name := bulkUser(i)
		if !strings.HasSuffix(email, "@example.com") || name == "" || seen[email] {
			t.Fatalf("peserta massal tidak valid: %q %q", email, name)
		}
		seen[email] = true
	}
	ref, err := merchantRef()
	if err != nil || len(ref) != 36 || !strings.HasPrefix(ref, "EBH-") {
		t.Fatalf("merchant_ref = %q (%v)", ref, err)
	}
	env := func(v string) func(string) string { return func(string) string { return v } }
	for in, want := range map[string]int{"": 8, "12": 12, "0": 8, "abc": 8, "100": 8} {
		if got := eventHours(env(in)); got != want {
			t.Errorf("eventHours(%q) = %d, mau %d", in, got, want)
		}
	}
	day := time.Date(2026, 10, 17, 1, 0, 0, 0, time.UTC)
	a1, b1 := deterministicSeed(day)
	a2, b2 := deterministicSeed(day.Add(3 * time.Hour))
	if a1 != a2 || b1 != b2 {
		t.Errorf("seed PRNG harus stabil dalam satu hari")
	}
}
