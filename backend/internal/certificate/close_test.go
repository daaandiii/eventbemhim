package certificate

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckManualClose(t *testing.T) {
	start := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC) // 09.00 WIB
	end := start.Add(3 * time.Hour)
	cases := []struct {
		name    string
		now     time.Time
		confirm bool
		want    error
	}{
		{"sebelum mulai ditolak walau dikonfirmasi", start.Add(-time.Minute), true, ErrNotStarted},
		{"berlangsung tanpa konfirmasi", start.Add(time.Hour), false, ErrEarlyCloseUnconfirmed},
		{"berlangsung dengan konfirmasi", start.Add(time.Hour), true, nil},
		{"tepat saat mulai butuh konfirmasi", start, false, ErrEarlyCloseUnconfirmed},
		{"tepat saat selesai tanpa konfirmasi", end, false, nil},
		{"masa tenggang tanpa konfirmasi", end.Add(30 * time.Minute), false, nil},
	}
	for _, tc := range cases {
		err := CheckManualClose(tc.now, start, end, tc.confirm)
		if (tc.want == nil && err != nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: dapat %v, mau %v", tc.name, err, tc.want)
		}
	}
	var ee *EarlyCloseError
	if err := CheckManualClose(start.Add(time.Hour), start, end, false); !errors.As(err, &ee) || !ee.EndsAt.Equal(end) {
		t.Fatalf("EarlyCloseError harus membawa ends_at: %v", err)
	}
	if d := earlyCloseDetail(end); !strings.Contains(d, "12.00 WIB") || strings.Contains(d, "—") {
		t.Fatalf("pesan tutup lebih awal: %q", d)
	}
}

func TestDecodeCloseRequest(t *testing.T) {
	cases := []struct {
		body    string
		confirm bool
		legacy  bool
		bad     bool
	}{
		{"", false, true, false},
		{"   ", false, true, false},
		{"{}", false, true, false},
		{`{"acknowledged":true,"note":"abaikan"}`, false, true, false}, // field lama diabaikan
		{`{"confirm_early":true}`, true, false, false},
		{`{"confirm_early":false}`, false, false, false}, // eksplisit false bukan klien lama
		{`{"confirm_early":null}`, false, true, false},
		{`{"confirm_early":"true"}`, false, false, true}, // tipe salah ditolak
		{`{"confirm_early":`, false, false, true},
	}
	for _, tc := range cases {
		req := httptest.NewRequest("POST", "/x", strings.NewReader(tc.body))
		got, err := decodeCloseRequest(req)
		if (err != nil) != tc.bad {
			t.Errorf("body %q: galat %v", tc.body, err)
			continue
		}
		if tc.bad {
			continue
		}
		confirm := got.ConfirmEarly != nil && *got.ConfirmEarly
		if confirm != tc.confirm || (got.ConfirmEarly == nil) != tc.legacy {
			t.Errorf("body %q: dapat %+v", tc.body, got)
		}
	}
}

func TestEffectiveConfirm(t *testing.T) {
	cases := []struct {
		name   string
		opts   CloseOptions
		strict bool
		want   bool
		mode   string
	}{
		{"eksplisit true", CloseOptions{ConfirmEarly: true}, false, true, "explicit"},
		{"eksplisit true mode ketat", CloseOptions{ConfirmEarly: true}, true, true, "explicit"},
		{"klien lama masa kompatibilitas", CloseOptions{LegacyClient: true}, false, true, "legacy"},
		{"klien lama mode ketat", CloseOptions{LegacyClient: true}, true, false, "none"},
		{"eksplisit false", CloseOptions{}, false, false, "none"},
	}
	for _, tc := range cases {
		got, mode := effectiveConfirm(tc.opts, tc.strict)
		if got != tc.want || mode != tc.mode {
			t.Errorf("%s: dapat %v %q", tc.name, got, mode)
		}
	}
}

func TestCloseMessages(t *testing.T) {
	start := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC)
	ci := CloseInfo{Status: "published", StartsAt: start, EndsAt: start.Add(3 * time.Hour), Attended: 4, Absent: 1}

	ci.CanClose, ci.EarlyClose = false, false
	msgs := closeMessages(ci, start.Add(-time.Hour))
	if !strings.Contains(msgs[0], "belum dimulai") || !strings.Contains(msgs[0], "09.00 WIB") {
		t.Fatalf("pesan sebelum mulai: %v", msgs)
	}
	ci.CanClose, ci.EarlyClose = true, true
	msgs = closeMessages(ci, start.Add(time.Hour))
	if !strings.Contains(msgs[0], "belum selesai") || !strings.Contains(msgs[0], "mencabut semua perangkat gerbang") {
		t.Fatalf("pesan tutup lebih awal: %v", msgs)
	}
	ci.EarlyClose = false
	msgs = closeMessages(ci, start.Add(4*time.Hour))
	if !strings.HasPrefix(msgs[0], "4 peserta hadir") {
		t.Fatalf("setelah selesai tanpa peringatan: %v", msgs)
	}
	for _, m := range msgs {
		if strings.Contains(m, "—") {
			t.Fatalf("pesan memuat em-dash: %q", m)
		}
	}
}

func TestNameNeedsCheckSQL(t *testing.T) {
	s := NameNeedsCheckSQL("c.recipient_name")
	for _, want := range []string{"btrim(coalesce(c.recipient_name, ''))", "lower(", "upper(", "position(' ' in", "char_length("} {
		if !strings.Contains(s, want) {
			t.Fatalf("predikat tidak memuat %q: %s", want, s)
		}
	}
	if strings.Count(s, "(") != strings.Count(s, ")") {
		t.Fatalf("kurung tidak seimbang: %s", s)
	}
}
