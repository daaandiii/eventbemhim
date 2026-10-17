package ledger

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNeutralizeCSV(t *testing.T) {
	cases := map[string]string{
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+1":                "'+1",
		"-2+3":              "'-2+3",
		"@SUM(A1)":          "'@SUM(A1)",
		"\tx":               "'\tx",
		"\rx":               "'\rx",
		"Sponsor BEM":       "Sponsor BEM",
		"":                  "",
		"12000":             "12000",
	}
	for in, want := range cases {
		if got := NeutralizeCSV(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestEntryValidate(t *testing.T) {
	ok := Entry{OrgID: "o", Amount: 1, Direction: DirIn, Kind: KindSponsor, SourceType: SourceManual, SourceID: "s"}
	if err := ok.validate(); err != nil {
		t.Fatal(err)
	}
	bad := []Entry{
		{OrgID: "", Amount: 1, Direction: DirIn, Kind: KindSponsor, SourceType: "m", SourceID: "s"},
		{OrgID: "o", Amount: 0, Direction: DirIn, Kind: KindSponsor, SourceType: "m", SourceID: "s"},
		{OrgID: "o", Amount: -5, Direction: DirIn, Kind: KindSponsor, SourceType: "m", SourceID: "s"},
		{OrgID: "o", Amount: 1, Direction: "x", Kind: KindSponsor, SourceType: "m", SourceID: "s"},
		{OrgID: "o", Amount: 1, Direction: DirOut, Kind: "bonus", SourceType: "m", SourceID: "s"},
		{OrgID: "o", Amount: 1, Direction: DirOut, Kind: KindExpense, SourceType: "", SourceID: "s"},
	}
	for i, e := range bad {
		if err := e.validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("#%d harus invalid", i)
		}
	}
}

func TestEntryValidatePayout(t *testing.T) {
	base := Entry{OrgID: "o", Amount: 1, Direction: DirOut, Kind: KindPayout, SourceType: SourceManual, SourceID: "s"}
	if err := base.validate(); !errors.Is(err, ErrInvalid) {
		t.Fatal("payout tanpa sumber dana harus invalid")
	}
	for _, src := range []string{FundsMerchant, FundsManual} {
		e := base
		e.FundsSource = src
		if err := e.validate(); err != nil {
			t.Fatalf("payout %s: %v", src, err)
		}
	}
	e := base
	e.FundsSource = "kas"
	if err := e.validate(); !errors.Is(err, ErrInvalid) {
		t.Fatal("sumber dana tak dikenal harus invalid")
	}
	sp := Entry{OrgID: "o", Amount: 1, Direction: DirIn, Kind: KindSponsor, SourceType: SourceManual, SourceID: "s", FundsSource: "x"}
	if err := sp.validate(); !errors.Is(err, ErrInvalid) {
		t.Fatal("sumber dana tak dikenal pada jenis lain juga invalid")
	}
}

func TestValidateDecision(t *testing.T) {
	d, err := validateDecision(decisionReq{Decision: "refunded", Note: "  transfer BCA  "})
	if err != nil || d.Method != defaultRefundMethod || d.Note != "transfer BCA" {
		t.Fatalf("refunded bawaan: %+v %v", d, err)
	}
	if _, err := validateDecision(decisionReq{Decision: "refunded", Method: strings.Repeat("a", 51), Note: "x"}); err == nil || err.code != "INVALID_METHOD" {
		t.Fatalf("metode 51 karakter harus ditolak: %v", err)
	}
	if d, err := validateDecision(decisionReq{Decision: "refunded", Method: strings.Repeat("é", 50), Note: "x"}); err != nil || d.Method == "" {
		t.Fatalf("metode 50 rune harus diterima: %v", err)
	}
	d, err = validateDecision(decisionReq{Decision: "not_refunded", Method: "transfer", Note: "Peserta tetap hadir"})
	if err != nil || d.Method != "" || d.Note != "Peserta tetap hadir" {
		t.Fatalf("not_refunded mengabaikan metode: %+v %v", d, err)
	}
	if _, err := validateDecision(decisionReq{Decision: "not_refunded", Note: "  "}); err == nil || err.code != "NOTE_REQUIRED" ||
		!strings.Contains(err.detail, "Alasan") {
		t.Fatalf("alasan wajib: %v", err)
	}
	if _, err := validateDecision(decisionReq{Decision: "refund", Note: "x"}); err == nil || err.code != "INVALID_DECISION" {
		t.Fatalf("keputusan tak dikenal: %v", err)
	}
	if _, err := validateDecision(decisionReq{Decision: "refunded", Note: strings.Repeat("a", 501)}); err == nil {
		t.Fatal("catatan 501 karakter harus ditolak")
	}
}

func TestRefundCursorAndQuery(t *testing.T) {
	at := time.Date(2026, 10, 17, 3, 4, 5, 123456789, time.UTC)
	c := refundCursor{At: at, ID: "0192f0a1-b2c3-7d5e-8f90-a1b2c3d4e5f6"}
	got, err := decodeRefundCursor(c.encode())
	if err != nil || !got.At.Equal(at) || got.ID != c.ID {
		t.Fatalf("cursor bolak-balik: %+v %v", got, err)
	}
	for _, bad := range []string{"%%%", "YWJj", base64URL("2026-10-17T00:00:00Z|bukan-uuid"), base64URL("bukan-waktu|0192f0a1-b2c3-7d5e-8f90-a1b2c3d4e5f6")} {
		if _, err := decodeRefundCursor(bad); err == nil {
			t.Errorf("cursor %q harus ditolak", bad)
		}
	}
	cases := []struct {
		q     string
		ok    bool
		limit int
	}{
		{"", true, RefundListDefaultLimit},
		{"status=declined&limit=200", true, 200},
		{"status=completed&limit=1", true, 1},
		{"limit=0", false, 0},
		{"limit=201", false, 0},
		{"status=selesai", false, 0},
		{"cursor=%25%25", false, 0},
	}
	for _, tc := range cases {
		r := httptest.NewRequest(http.MethodGet, "/x?"+tc.q, nil)
		_, limit, _, ok := parseRefundQuery(r)
		if ok != tc.ok || (ok && limit != tc.limit) {
			t.Errorf("%q: ok=%v limit=%d", tc.q, ok, limit)
		}
	}
}

func base64URL(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func TestLabelsAndStatus(t *testing.T) {
	if RefundReasonLabel("duplicate_payment") != "Pembayaran ganda" || RefundReasonLabel("x_baru") != "x_baru" {
		t.Fatal("label alasan")
	}
	if RefundStatusLabel(RefundStatusDeclined) != "Tidak dikembalikan" {
		t.Fatal("label status")
	}
	cases := map[[2]string]string{
		{"PAID", ""}:          ReportStatusPaid,
		{"PAID", "pending"}:   ReportStatusRefundPending,
		{"PAID", "completed"}: ReportStatusRefunded,
		{"PAID", "declined"}:  ReportStatusRefundDeclined,
		{"REFUND", ""}:        ReportStatusRefunded,
		{"REFUND", "pending"}: ReportStatusRefunded,
	}
	for in, want := range cases {
		if got := ReportStatus(in[0], in[1]); got != want {
			t.Errorf("ReportStatus%v = %s, mau %s", in, got, want)
		}
	}
}

func TestPayClassAndSourceLabel(t *testing.T) {
	f, tr := false, true
	cases := []struct {
		provider  string
		sandbox   *bool
		simulated bool
		want      string
	}{
		{"manual", nil, false, PayClassManual},
		{"tripay", &f, false, PayClassOnline},
		{"tripay", &tr, false, PayClassSandbox},
		{"tripay", nil, false, PayClassSandbox}, // baris lama sebelum 00092 = sandbox
		{"tripay", &f, true, PayClassSandbox},
		{"seed", &f, false, PayClassSandbox},
	}
	for _, tc := range cases {
		if got := PayClass(tc.provider, tc.sandbox, tc.simulated); got != tc.want {
			t.Errorf("PayClass(%s,%v,%v) = %s, mau %s", tc.provider, tc.sandbox, tc.simulated, got, tc.want)
		}
	}
	if SourceLabel(PayClassManual, "manual", "transfer") != "Transfer (dicatat panitia)" ||
		SourceLabel(PayClassManual, "manual", "cash") != "Tunai (dicatat panitia)" ||
		SourceLabel(PayClassOnline, "tripay", "") != "Tripay" ||
		!strings.Contains(SourceLabel(PayClassSandbox, "tripay", ""), "sandbox") ||
		!strings.Contains(SourceLabel(PayClassSandbox, "seed", ""), "simulasi") {
		t.Fatal("label sumber")
	}
}

func TestFormatRupiah(t *testing.T) {
	cases := map[int64]string{0: "Rp0", 999: "Rp999", 1000: "Rp1.000", 25000: "Rp25.000", 1234567: "Rp1.234.567", -4250: "-Rp4.250"}
	for in, want := range cases {
		if got := formatRupiah(in); got != want {
			t.Errorf("formatRupiah(%d) = %s, mau %s", in, got, want)
		}
	}
}

func TestWritePaymentReportCSV(t *testing.T) {
	paid := time.Date(2026, 10, 17, 3, 0, 0, 0, time.UTC)
	ref := "T123"
	reason := "Pembayaran ganda"
	var b bytes.Buffer
	err := writePaymentReportCSV(&b, []PaymentReportRow{{No: 1, Name: "=HYPERLINK(\"x\")", SourceLabel: "Tripay", Method: "QRIS",
		MerchantRef: "EBH-1", ProviderRef: &ref, PriceIDR: 25000, FeeCustomerIDR: 750, TotalIDR: 25750, FeeMerchantIDR: 0,
		NetIDR: 25000, PaidAt: &paid, StatusLabel: "Lunas", RefundReasonLabel: &reason}}, time.FixedZone("WIB", 7*3600))
	if err != nil {
		t.Fatal(err)
	}
	s := b.String()
	if !strings.HasPrefix(s, csvBOM+"No,Nama,Sumber,") {
		t.Fatalf("BOM/header: %q", s[:40])
	}
	if !strings.Contains(s, `"'=HYPERLINK(""x"")"`) || !strings.Contains(s, "2026-10-17 10:00:00") ||
		!strings.Contains(s, "25000,750,25750,0,25000") || !strings.Contains(s, "\r\n") {
		t.Fatalf("baris CSV: %q", s)
	}
}

func TestValidNote(t *testing.T) {
	if _, ok := validNote("   "); ok {
		t.Fatal("catatan kosong harus ditolak")
	}
	if n, ok := validNote("  sudah transfer BCA  "); !ok || n != "sudah transfer BCA" {
		t.Fatal(n)
	}
}
