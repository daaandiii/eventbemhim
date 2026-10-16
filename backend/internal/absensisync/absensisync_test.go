package absensisync

import (
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

func TestPassStatus(t *testing.T) {
	code := "X"
	cases := []struct {
		name               string
		erased             bool
		code               *string
		ticket, reg, event string
		want               absensiclient.PassStatus
	}{
		{"aktif", false, &code, "issued", "confirmed", "published", absensiclient.PassActive},
		{"sudah dipakai tetap aktif", false, &code, "used", "confirmed", "closed", absensiclient.PassActive},
		{"void", false, &code, "void", "refunded", "published", absensiclient.PassRevoked},
		{"pendaftaran batal", false, &code, "issued", "cancelled", "published", absensiclient.PassRevoked},
		{"event batal", false, &code, "issued", "confirmed", "cancelled", absensiclient.PassRevoked},
		{"dihapus", true, &code, "issued", "confirmed", "published", absensiclient.PassErased},
		{"kode kosong", false, nil, "void", "confirmed", "published", absensiclient.PassErased},
	}
	for _, c := range cases {
		if got := PassStatus(c.erased, c.code, c.ticket, c.reg, c.event); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestTicketQuery(t *testing.T) {
	for typ, key := range map[string]string{
		outbox.TicketIssued: "ticket_id", outbox.TicketRevoked: "ticket_id",
		outbox.RegistrationCancelled: "registration_id", outbox.UserErased: "user_id",
	} {
		q, id, err := TicketQuery(mq.Message{Type: typ, Payload: map[string]any{key: "abc"}})
		if err != nil || q == "" || id != "abc" {
			t.Errorf("%s: q=%q id=%q err=%v", typ, q, id, err)
		}
	}
	if _, _, err := TicketQuery(mq.Message{Type: "lain"}); err == nil {
		t.Error("tipe asing harus galat")
	}
}

func TestConsumerSpec(t *testing.T) {
	c := Consumer(deps.Deps{})
	if c.Queue != mq.QueueAbsensiSync || c.Prefetch != 5 || c.Handle == nil || len(c.Bindings) != 4 {
		t.Fatalf("consumer = %+v", c)
	}
}
