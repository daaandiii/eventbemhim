package events

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	base := func() row {
		return row{Title: "Seminar", StartsAt: now, EndsAt: now.Add(2 * time.Hour), Capacity: 10, GraceMin: 120, Signatories: []Signatory{}}
	}
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	long := strings.Repeat("x", 161)
	tests := []struct {
		name string
		mut  func(*row)
		code string
	}{
		{"ok", func(*row) {}, ""},
		{"judul kosong", func(e *row) { e.Title = "  " }, "INVALID_TITLE"},
		{"judul panjang", func(e *row) { e.Title = long }, "INVALID_TITLE"},
		{"selesai sebelum mulai", func(e *row) { e.EndsAt = e.StartsAt }, "INVALID_SCHEDULE"},
		{"timezone salah", func(e *row) { e.Timezone = "Mars/Olympus" }, "INVALID_TIMEZONE"},
		{"jendela terbalik", func(e *row) { e.RegOpens = at(time.Hour); e.RegCloses = at(-time.Hour) }, "INVALID_REGISTRATION_WINDOW"},
		{"tutup setelah selesai", func(e *row) { e.RegCloses = at(3 * time.Hour) }, "INVALID_REGISTRATION_WINDOW"},
		{"kapasitas nol", func(e *row) { e.Capacity = 0 }, "INVALID_CAPACITY"},
		{"harga negatif", func(e *row) { e.PriceIDR = -1 }, "INVALID_PRICE"},
		{"grace terlalu besar", func(e *row) { e.GraceMin = 1441 }, "INVALID_CLOSE_GRACE"},
		{"tiga penandatangan", func(e *row) { e.Signatories = make([]Signatory, 3) }, "INVALID_SIGNATORIES"},
		{"penandatangan kosong", func(e *row) { e.Signatories = []Signatory{{Name: "A"}} }, "INVALID_SIGNATORIES"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := base()
			tc.mut(&e)
			err := validate(&e)
			var fe *fieldError
			switch {
			case tc.code == "" && err != nil:
				t.Fatalf("validate = %v, mau nil", err)
			case tc.code != "" && (!errors.As(err, &fe) || fe.code != tc.code):
				t.Fatalf("validate = %v, mau %s", err, tc.code)
			}
		})
	}
	e := base()
	_ = validate(&e)
	if e.Timezone != "Asia/Jakarta" {
		t.Fatalf("timezone default = %q", e.Timezone)
	}
}

func TestRefCondAndCursor(t *testing.T) {
	h := &handler{}
	if _, _, ok := h.refCond("seminar-ai"); ok {
		t.Fatal("slug tanpa kolom slug harus ditolak")
	}
	if cond, _, ok := h.refCond("0199f0a0-0000-7000-8000-000000000001"); !ok || !strings.Contains(cond, "e.id") {
		t.Fatal("UUID harus dicari lewat id")
	}
	h.slugCol = true
	if cond, _, ok := h.refCond("seminar-ai"); !ok || !strings.Contains(cond, "e.slug") {
		t.Fatal("slug harus dicari lewat kolom slug")
	}
	if _, _, ok := h.refCond("Bukan Slug!"); ok {
		t.Fatal("slug tidak valid harus ditolak")
	}
	n, ok := parseOffset(*offsetCursor(150))
	if !ok || n != 150 {
		t.Fatalf("offset cursor = %d %v", n, ok)
	}
	if _, ok := parseOffset("xx"); ok {
		t.Fatal("cursor rusak harus ditolak")
	}
}

func TestOptFieldsDistinguishNull(t *testing.T) {
	var req updateReq
	if err := json.Unmarshal([]byte(`{"version":2,"venue":null,"registration_closes_at":"2026-10-20T10:00:00+07:00"}`), &req); err != nil {
		t.Fatal(err)
	}
	if !req.Venue.Set || req.Venue.Val != nil {
		t.Fatal("venue null harus Set=true, Val=nil")
	}
	if req.Description.Set {
		t.Fatal("description absen harus Set=false")
	}
	if !req.RegistrationClosesAt.Set || req.RegistrationClosesAt.Val == nil || req.RegistrationClosesAt.Val.Location() != time.UTC ||
		req.RegistrationClosesAt.Val.Hour() != 3 {
		t.Fatalf("registration_closes_at = %v", req.RegistrationClosesAt.Val)
	}
}
