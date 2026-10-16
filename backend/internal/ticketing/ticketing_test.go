package ticketing

import (
	"context"
	"regexp"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

var (
	codeRe  = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{32}$`)
	shortRe = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{8}$`)
)

func TestNewCodesFormat(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		code, short, err := NewCodes()
		if err != nil {
			t.Fatal(err)
		}
		if !codeRe.MatchString(code) {
			t.Fatalf("kode %q tidak sesuai CHECK tickets.code", code)
		}
		if !shortRe.MatchString(short) {
			t.Fatalf("short_code %q tidak sesuai CHECK tickets.short_code", short)
		}
		if seen[code] {
			t.Fatal("kode berulang")
		}
		seen[code] = true
	}
}

func TestConsumerSpec(t *testing.T) {
	c := Consumer(depsZero())
	if c.Queue != mq.QueueTicketing || c.Prefetch != 10 || c.Handle == nil {
		t.Fatalf("consumer = %+v", c)
	}
	if len(c.Bindings) != 1 || c.Bindings[0] != outbox.TicketRequested {
		t.Fatalf("bindings = %v", c.Bindings)
	}
}

func TestHandleRejectsBadPayload(t *testing.T) {
	s := &Service{}
	err := s.Handle(context.Background(), mq.Message{ID: "m1", Type: outbox.TicketRequested, Payload: map[string]any{"registration_id": "x"}})
	if !mq.IsPermanent(err) {
		t.Fatalf("err = %v, mau permanen", err)
	}
	err = s.Handle(context.Background(), mq.Message{ID: "m1", Type: "lain"})
	if !mq.IsPermanent(err) {
		t.Fatalf("tipe asing: err = %v, mau permanen", err)
	}
}
