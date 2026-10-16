package ledger

import (
	"errors"
	"testing"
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

func TestValidNote(t *testing.T) {
	if _, ok := validNote("   "); ok {
		t.Fatal("catatan kosong harus ditolak")
	}
	if n, ok := validNote("  sudah transfer BCA  "); !ok || n != "sudah transfer BCA" {
		t.Fatal(n)
	}
}
