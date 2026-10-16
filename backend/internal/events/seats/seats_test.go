package seats

import (
	"errors"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	now := time.Date(2026, 10, 17, 3, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	base := Event{Status: "published", StartsAt: now.Add(time.Hour), EndsAt: now.Add(3 * time.Hour), Capacity: 2, Taken: 1}
	with := func(f func(*Event)) Event { e := base; f(&e); return e }
	tests := []struct {
		name   string
		e      Event
		ignore bool
		want   error
	}{
		{"ok", base, false, nil},
		{"draft", with(func(e *Event) { e.Status = "draft" }), false, ErrNotPublished},
		{"cancelled", with(func(e *Event) { e.Status = "cancelled" }), false, ErrNotPublished},
		{"belum dibuka", with(func(e *Event) { e.RegistrationOpensAt = at(time.Minute) }), false, ErrNotOpen},
		{"ditutup eksplisit", with(func(e *Event) { e.RegistrationClosesAt = at(-time.Second) }), false, ErrClosed},
		{"default tutup di ends_at", with(func(e *Event) { e.EndsAt = now }), false, ErrClosed},
		{"berlangsung masih boleh", with(func(e *Event) { e.StartsAt = now.Add(-time.Hour) }), false, nil},
		{"penuh", with(func(e *Event) { e.Taken = 2 }), false, ErrFull},
		{"abaikan jendela tetap cek kuota", with(func(e *Event) { e.RegistrationClosesAt = at(-time.Hour); e.Taken = 2 }), true, ErrFull},
		{"abaikan jendela", with(func(e *Event) { e.RegistrationClosesAt = at(-time.Hour) }), true, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := Check(tc.e, now, tc.ignore); !errors.Is(err, tc.want) {
				t.Fatalf("Check = %v, mau %v", err, tc.want)
			}
		})
	}
}
