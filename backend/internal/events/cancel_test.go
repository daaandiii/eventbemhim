package events

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestNormalizeCancelReason(t *testing.T) {
	ok := map[string]string{
		"  Pembicara berhalangan hadir  ": "Pembicara berhalangan hadir",
		"Hujan":                           "Hujan",
		"Baris satu\r\nbaris dua":         "Baris satu\nbaris dua",
		strings.Repeat("a", 500):          strings.Repeat("a", 500),
		strings.Repeat("é", 500):          strings.Repeat("é", 500), // dihitung per karakter, bukan byte
	}
	for in, want := range ok {
		got, valid := normalizeCancelReason(in)
		if !valid || got != want {
			t.Errorf("normalizeCancelReason(%q) = %q, %v; mau %q", in, got, valid, want)
		}
	}
	for _, in := range []string{"", "    ", "Ujan", " a b ", strings.Repeat("a", 501), "Alasan\tdengan tab",
		"Alasan\u200bzero width", "Alasan \u202ebalik", "Alasan \x00 nol", "\xff\xfe bukan utf8"} {
		if got, valid := normalizeCancelReason(in); valid {
			t.Errorf("normalizeCancelReason(%q) harus ditolak, dapat %q", in, got)
		}
	}
}

func TestCheckCancellable(t *testing.T) {
	for _, st := range []string{"draft", "published"} {
		if err := checkCancellable(st); err != nil {
			t.Errorf("%s harus bisa dibatalkan: %v", st, err)
		}
	}
	for st, code := range map[string]string{"cancelled": "EVENT_ALREADY_CANCELLED", "closed": "EVENT_ALREADY_CLOSED"} {
		var ce *conflictError
		if err := checkCancellable(st); !errors.As(err, &ce) || ce.code != code {
			t.Errorf("%s: dapat %v, mau %s", st, err, code)
		}
	}
}

func TestRetryCancel(t *testing.T) {
	n := 0
	if err := retryCancel(func() error { n++; return errCancelStale }); !errors.Is(err, errCancelStale) || n != cancelAttempts {
		t.Fatalf("cakupan selalu berubah: %v setelah %d percobaan", err, n)
	}
	n = 0
	err := retryCancel(func() error {
		n++
		if n == 1 {
			return &pgconn.PgError{Code: "40P01"}
		}
		return nil
	})
	if err != nil || n != 2 {
		t.Fatalf("deadlock harus diulang lalu sukses: %v setelah %d percobaan", err, n)
	}
	n = 0
	boom := errors.New("gagal lain")
	if err := retryCancel(func() error { n++; return boom }); !errors.Is(err, boom) || n != 1 {
		t.Fatalf("galat lain tidak boleh diulang: %v setelah %d percobaan", err, n)
	}
}

func TestCancelScopeHelpers(t *testing.T) {
	empty := &cancelScope{attended: map[string]bool{}}
	if ids := empty.regIDs(false); ids == nil || len(ids) != 0 {
		t.Fatal("regIDs kosong harus slice non-nil (nil dikirim pgx sebagai NULL)")
	}
	if ids := empty.ticketIDs(); ids == nil {
		t.Fatal("ticketIDs kosong harus slice non-nil")
	}
	sc := &cancelScope{
		regs: []scopeReg{{ID: "a", Status: "confirmed"}, {ID: "b", Status: "pending_payment"},
			{ID: "c", Status: "expired"}, {ID: "d", Status: "confirmed"}},
		attended: map[string]bool{"a": true, "c": true},
	}
	if got := strings.Join(sc.regIDs(true), ","); got != "a,b,d" {
		t.Fatalf("regIDs aktif = %s", got)
	}
	if got := strings.Join(sc.regIDs(false), ","); got != "a,b,c,d" {
		t.Fatalf("regIDs semua = %s", got)
	}
	if sc.count("confirmed") != 2 || sc.count("pending_payment") != 1 {
		t.Fatal("count per status salah")
	}
	if n := sc.attendedActive(); n != 1 {
		t.Fatalf("hadir aktif = %d, mau 1 (registrasi expired tidak dihitung)", n)
	}
}

func TestCancelMessages(t *testing.T) {
	ends := time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)
	full := cancelMessages(CancelInfo{Status: "published", EndsAt: ends, Ended: true, Confirmed: 3, PendingPayment: 1,
		Attended: 1, TicketsActive: 3, AttemptsActive: 1, PaidPayments: 2, PaidTotalIDR: 50_000})
	joined := strings.Join(full, "\n")
	for _, want := range []string{"3 pendaftaran terkonfirmasi dan 1 pendaftaran", "3 tiket", "Rp50.000",
		"pengecualian pengembalian dana", "1 kode pembayaran", "1 peserta sudah tercatat hadir", "Tutup event", "17.00 WIB",
		"tidak dapat diurungkan"} {
		if !strings.Contains(joined, want) {
			t.Errorf("pesan tidak memuat %q:\n%s", want, joined)
		}
	}
	// Tidak menjanjikan refund (kebijakan 17-10) dan tanpa em-dash di UI.
	for _, bad := range []string{"—", "akan dikembalikan", "dana dikembalikan"} {
		if strings.Contains(joined, bad) {
			t.Errorf("pesan memuat %q:\n%s", bad, joined)
		}
	}
	if m := cancelMessages(CancelInfo{Status: "draft"}); !strings.Contains(m[0], "Belum ada pendaftar aktif") || len(m) != 2 {
		t.Fatalf("draft tanpa pendaftar: %v", m)
	}
	at := ends.Add(-time.Hour)
	if m := cancelMessages(CancelInfo{Status: "cancelled", CancelledAt: &at}); len(m) != 1 || !strings.Contains(m[0], "sudah dibatalkan pada") {
		t.Fatalf("sudah batal: %v", m)
	}
	if m := cancelMessages(CancelInfo{Status: "closed"}); len(m) != 1 || !strings.Contains(m[0], "sudah ditutup") {
		t.Fatalf("sudah ditutup: %v", m)
	}
}

func TestCancelResultJSONDatar(t *testing.T) {
	reason := "Pembicara berhalangan hadir"
	at := time.Date(2026, 10, 17, 3, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	e := row{Title: "Seminar", Status: "cancelled", Signatories: []Signatory{}, CancelledAt: &at, CancelReason: &reason}
	b, err := json.Marshal(CancelResult{Event: e.full(), CancelSummary: CancelSummary{RegistrationsCancelled: 3, RefundsCreated: 2,
		RefundTotalIDR: 50_000}})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if m["refunds_created"] != float64(2) || m["refund_total_idr"] != float64(50_000) || m["registrations_cancelled"] != float64(3) {
		t.Fatalf("ringkasan harus datar di tingkat atas: %s", b)
	}
	ev, _ := m["event"].(map[string]any)
	if ev == nil || ev["cancel_reason"] != reason || ev["cancelled_at"] != "2026-10-16T20:00:00Z" {
		t.Fatalf("event: %v", ev)
	}
	// Event lain: kedua field tetap ada (null) agar klien tidak menebak.
	b, _ = json.Marshal(row{Title: "Seminar", Signatories: []Signatory{}}.full())
	if s := string(b); !strings.Contains(s, `"cancel_reason":null`) || !strings.Contains(s, `"cancelled_at":null`) {
		t.Fatalf("event tanpa pembatalan: %s", s)
	}
}
