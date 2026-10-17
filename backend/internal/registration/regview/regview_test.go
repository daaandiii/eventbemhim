package regview

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestNormalizeShortCode(t *testing.T) {
	ok := map[string]string{
		"ABCD1234":    "ABCD1234",
		"abcd-1234":   "ABCD1234",
		" abcd 1234 ": "ABCD1234",
		"AB_CD_12_34": "ABCD1234",
		"oO1lLiI0":    "00111110",
		"zzzzzzzz":    "ZZZZZZZZ",
	}
	for in, want := range ok {
		if got, valid := NormalizeShortCode(in); !valid || got != want {
			t.Errorf("NormalizeShortCode(%q) = %q, %v; mau %q", in, got, valid, want)
		}
	}
	for _, in := range []string{"", "ABCD123", "ABCD12345", "ABCDU123", "Budi Santoso", "budi@example.com", "ABCD123é", "ÄBCD1234"} {
		if got, valid := NormalizeShortCode(in); valid {
			t.Errorf("NormalizeShortCode(%q) = %q harus ditolak", in, got)
		}
	}
}

func TestAttendanceFilter(t *testing.T) {
	for _, v := range []string{"", AttendanceNone, AttendancePresent} {
		if !ValidAttendance(v) {
			t.Errorf("%q harus sah", v)
		}
	}
	for _, v := range []string{"true", "hadir", "NONE", " present"} {
		if ValidAttendance(v) {
			t.Errorf("%q harus ditolak", v)
		}
	}
	if AttendanceSQL("") != "" || AttendanceSQL("x") != "" {
		t.Fatal("tanpa filter harus tanpa kondisi")
	}
	if !strings.Contains(AttendanceSQL(AttendancePresent), "a.id IS NOT NULL") ||
		!strings.Contains(AttendanceSQL(AttendanceNone), "a.id IS NULL") {
		t.Fatal("kondisi filter kehadiran tidak sesuai")
	}
	if _, err := Load(t.Context(), nil, Filter{Attendance: "semua"}, time.Now(), ""); err == nil {
		t.Fatal("filter kehadiran tidak dikenal harus ditolak sebelum query")
	}
}

func TestRefundsJSON(t *testing.T) {
	for _, raw := range [][]byte{nil, []byte("null"), []byte("[]")} {
		got, err := refundsJSON(raw)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("%q: harus slice kosong non-nil, dapat %v %v", raw, got, err)
		}
	}
	raw := []byte(`[{"id":"0192f0c4-0000-7000-8000-000000000001","payment_id":"0192f0c4-0000-7000-8000-000000000002",
		"merchant_ref":"EBH-0192f0c400007000800000000000000a","status":"completed","reason":"duplicate_payment",
		"amount_idr":25000,"payment_total_idr":29250,"created_at":"2026-10-17T10:00:00.123456+07:00",
		"completed_at":"2026-10-17T12:30:00+07:00"},
		{"id":"0192f0c4-0000-7000-8000-000000000003","payment_id":"0192f0c4-0000-7000-8000-000000000004",
		"merchant_ref":"EBH-0192f0c400007000800000000000000b","status":"pending","reason":"late_payment_full",
		"amount_idr":25000,"payment_total_idr":25000,"created_at":"2026-10-17T03:05:00+00:00","completed_at":null}]`)
	got, err := refundsJSON(raw)
	if err != nil || len(got) != 2 {
		t.Fatalf("refundsJSON: %v %v", got, err)
	}
	if got[0].CreatedAt.Location() != time.UTC || !got[0].CreatedAt.Equal(time.Date(2026, 10, 17, 3, 0, 0, 123456000, time.UTC)) {
		t.Fatalf("created_at harus UTC: %v", got[0].CreatedAt)
	}
	if got[0].CompletedAt == nil || got[0].CompletedAt.Location() != time.UTC || got[0].CompletedAt.Hour() != 5 {
		t.Fatalf("completed_at harus UTC: %v", got[0].CompletedAt)
	}
	if got[0].AmountIDR != 25000 || got[0].PaymentTotalIDR != 29250 || got[0].Reason != "duplicate_payment" {
		t.Fatalf("isi refund: %+v", got[0])
	}
	if got[1].CompletedAt != nil || got[1].Status != "pending" {
		t.Fatalf("refund pending: %+v", got[1])
	}
	if _, err := refundsJSON([]byte(`{`)); err == nil {
		t.Fatal("JSON rusak harus galat")
	}
}

func TestInstructionsJSON(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"nil", nil, "[]"},
		{"null JSON", []byte("null"), "[]"},
		{"objek", []byte(`{"a":1}`), "[]"},
		{"rusak", []byte(`[`), "[]"},
		{"array kosong", []byte(`[]`), "[]"},
		{"array", []byte(`[{"title":"ATM BRI","steps":["Masukkan kartu"]}]`), `[{"title":"ATM BRI","steps":["Masukkan kartu"]}]`},
	}
	for _, c := range cases {
		if got := string(instructionsJSON(c.in)); got != c.want {
			t.Errorf("%s: dapat %s, harap %s", c.name, got, c.want)
		}
	}
}

func TestRefundDecisionNoteAndUnderReview(t *testing.T) {
	raw := []byte(`[{"id":"0192f0c4-0000-7000-8000-000000000001","payment_id":"0192f0c4-0000-7000-8000-000000000002",
		"merchant_ref":"EBH-a","status":"declined","reason":"late_payment_full","amount_idr":25000,"payment_total_idr":25000,
		"created_at":"2026-10-17T03:00:00Z","completed_at":null,"decision_note":"Pembayaran masuk setelah event selesai"},
		{"id":"0192f0c4-0000-7000-8000-000000000003","payment_id":"0192f0c4-0000-7000-8000-000000000004",
		"merchant_ref":"EBH-b","status":"pending","reason":"duplicate_payment","amount_idr":25000,"payment_total_idr":25000,
		"created_at":"2026-10-17T03:05:00Z","completed_at":null,"decision_note":null}]`)
	got, err := refundsJSON(raw)
	if err != nil || len(got) != 2 {
		t.Fatalf("refundsJSON: %v %v", got, err)
	}
	if got[0].DecisionNote == nil || *got[0].DecisionNote != "Pembayaran masuk setelah event selesai" {
		t.Fatalf("decision_note declined: %v", got[0].DecisionNote)
	}
	if got[1].DecisionNote != nil {
		t.Fatalf("decision_note pending harus null: %v", *got[1].DecisionNote)
	}
	b, _ := json.Marshal(got[1])
	if !strings.Contains(string(b), `"decision_note":null`) || strings.Contains(string(b), `"note"`) {
		t.Fatalf("JSON refund: %s", b)
	}
	b, _ = json.Marshal(Registration{Refunds: []Refund{}, PaymentUnderReview: true})
	if !strings.Contains(string(b), `"payment_under_review":true`) {
		t.Fatalf("JSON registrasi tanpa payment_under_review: %s", b)
	}
	if got := UnderReviewSQL("pp"); got != "(pp.needs_review AND pp.status NOT IN ('PAID', 'REFUND'))" {
		t.Fatalf("UnderReviewSQL = %s", got)
	}
	// Pemilihan attempt read model mendahulukan attempt yang ditahan untuk ditinjau
	// (setelah attempt yang mengonfirmasi) agar tidak tertutup attempt aktif (BL-58).
	sql := baseSelect()
	iReview := strings.Index(sql, `(`+UnderReviewSQL("pp")+`) DESC`)
	iActive := strings.Index(sql, `(pp.status IN ('CREATING', 'UNPAID') AND pp.superseded_at IS NULL) DESC`)
	if iReview < 0 || iActive < 0 || iReview > iActive {
		t.Fatal("urutan attempt: tinjauan harus sebelum attempt aktif")
	}
	if !strings.Contains(sql, "CASE WHEN f.status = 'declined' THEN NULLIF(btrim(f.note), '') END") {
		t.Fatal("decision_note harus hanya untuk declined (catatan transfer completed bersifat internal)")
	}
}
