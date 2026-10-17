package events

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/events/contact"
)

func strp(s string) *string { return &s }

// fakePricer meniru payment.Service.CheckPrice dengan rentang kanal tetap.
type fakePricer struct{ lo, hi int64 }

func (f fakePricer) CheckPrice(_ context.Context, price int64) (bool, int64, int64) {
	return price == 0 || (price >= f.lo && (f.hi == 0 || price <= f.hi)), f.lo, f.hi
}

func TestCheckNewPriceDanPeringatan(t *testing.T) {
	ctx := context.Background()
	h := &handler{} // tanpa pricer: batas bawah payment.FallbackMinPriceIDR
	for _, p := range []int64{0, 1_000, 9_999, 10_000, 25_000} {
		if err := h.checkNewPrice(ctx, p); err != nil {
			t.Errorf("harga %d harus diterima: %v", p, err)
		}
	}
	for _, p := range []int64{1, 500, 999} {
		var fe *fieldError
		if err := h.checkNewPrice(ctx, p); !errors.As(err, &fe) || fe.code != "INVALID_PRICE" || !strings.Contains(fe.detail, "Rp1.000") {
			t.Errorf("harga %d harus ditolak INVALID_PRICE, dapat %v", p, err)
		}
	}
	// Dengan kanal aktif (paket pembayaran): rentang kanal dipakai, pesan memuat batas atas.
	h.prices = fakePricer{lo: 1_000, hi: 5_000_000}
	var fe *fieldError
	if err := h.checkNewPrice(ctx, 6_000_000); !errors.As(err, &fe) || !strings.Contains(fe.detail, "Rp5.000.000") {
		t.Fatalf("di atas maksimum kanal: %v", err)
	}
	if err := h.checkNewPrice(ctx, 2_500); err != nil {
		t.Fatalf("di dalam rentang kanal: %v", err)
	}
	codes := func(ws []Warning) string {
		var s []string
		for _, w := range ws {
			s = append(s, w.Code)
			if strings.Contains(w.Message, "—") {
				t.Errorf("pesan memuat em-dash: %q", w.Message)
			}
		}
		return strings.Join(s, ",")
	}
	cases := map[int64]string{0: "", 500: WarnPriceBelowMinimum, 1_000: WarnPriceNoVA, 9_999: WarnPriceNoVA, 10_000: "", 50_000: ""}
	for p, want := range cases {
		if got := codes(priceWarnings(p)); got != want {
			t.Errorf("priceWarnings(%d) = %q, mau %q", p, got, want)
		}
	}
}

func TestMinuteChanged(t *testing.T) {
	a := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	if minuteChanged(a, a.Add(30*time.Second)) {
		t.Fatal("selisih detik bukan perubahan jadwal")
	}
	if !minuteChanged(a, a.Add(time.Minute)) || !minuteChanged(a, a.Add(-time.Second)) {
		t.Fatal("selisih menit harus terdeteksi")
	}
}

func TestDevicesExpiringBefore(t *testing.T) {
	until := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	now := until.Add(-24 * time.Hour)
	devs := []absensiclient.Device{
		{ID: "a", Status: "active", ValidUntil: until.Add(-time.Hour)},         // kedaluwarsa lebih awal
		{ID: "b", Status: "pending_enroll", ValidUntil: until.Add(-time.Hour)}, // belum dipasang, tetap dihitung
		{ID: "c", Status: "active", ValidUntil: until},                         // tepat sampai akhir jendela
		{ID: "d", Status: "revoked", ValidUntil: until.Add(-time.Hour), RevokedAt: &now},
		{ID: "e", Status: "expired", ValidUntil: now},
		{ID: "f", Status: "active", ValidUntil: until.Add(time.Hour)},
	}
	if n := devicesExpiringBefore(devs, until); n != 2 {
		t.Fatalf("perangkat terdampak = %d, mau 2", n)
	}
	if n := devicesExpiringBefore(nil, until); n != 0 {
		t.Fatalf("tanpa perangkat = %d", n)
	}
	if got := gateWindowUntil(until, 90); !got.Equal(until.Add(90 * time.Minute)) {
		t.Fatalf("gateWindowUntil = %v", got)
	}
}

func TestValidateContact(t *testing.T) {
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	base := func() row {
		return row{Title: "Seminar", StartsAt: now, EndsAt: now.Add(2 * time.Hour), Capacity: 10, GraceMin: 120, Signatories: []Signatory{}}
	}
	e := base()
	e.Contact = contact.Fields{Name: strp("  Rina  W "), WhatsApp: strp("0812-3456-7890"), Email: strp(" cp@bem.id "),
		GroupLink: strp("HTTPS://chat.whatsapp.com/abc")}
	if err := validate(&e); err != nil {
		t.Fatalf("kontak valid ditolak: %v", err)
	}
	if *e.Contact.Name != "Rina W" || *e.Contact.WhatsApp != "+6281234567890" || *e.Contact.Email != "cp@bem.id" ||
		*e.Contact.GroupLink != "https://chat.whatsapp.com/abc" {
		t.Fatalf("normalisasi kontak: %+v", e.Contact)
	}
	e = base()
	e.Contact = contact.Fields{Name: strp("   "), Email: strp("")}
	if err := validate(&e); err != nil || e.Contact.Name != nil || e.Contact.Email != nil {
		t.Fatalf("string kosong harus menjadi nil: %v %+v", err, e.Contact)
	}
	bad := map[string]contact.Fields{
		"INVALID_CONTACT_NAME":     {Name: strp("R")},
		"INVALID_CONTACT_WHATSAPP": {WhatsApp: strp("021-555-1234")},
		"INVALID_CONTACT_EMAIL":    {Email: strp("bukan-email")},
		"INVALID_GROUP_LINK":       {GroupLink: strp("http://chat.whatsapp.com/abc")},
	}
	for code, f := range bad {
		e := base()
		e.Contact = f
		var fe *fieldError
		if err := validate(&e); !errors.As(err, &fe) || fe.code != code {
			t.Errorf("%s: dapat %v", code, err)
		}
	}
}

func TestContactChangesTanpaNilai(t *testing.T) {
	cur := contact.Fields{Name: strp("A B"), WhatsApp: strp("+6281234567890")}
	next := contact.Fields{Name: strp("A B"), Email: strp("cp@x.id")}
	got := strings.Join(contactChanges(cur, next), ",")
	if got != "contact_whatsapp,contact_email" {
		t.Fatalf("contactChanges = %q", got)
	}
	if len(contactChanges(cur, cur)) != 0 {
		t.Fatal("tanpa perubahan harus kosong")
	}
}

func TestUpdateReqKontakNullVsAbsen(t *testing.T) {
	var req updateReq
	if err := json.Unmarshal([]byte(`{"version":3,"contact_email":null,"group_link":"https://t.me/x"}`), &req); err != nil {
		t.Fatal(err)
	}
	if !req.ContactEmail.Set || req.ContactEmail.Val != nil {
		t.Fatal("contact_email null harus Set=true, Val=nil (dikosongkan)")
	}
	if req.ContactName.Set || req.ContactWhatsApp.Set {
		t.Fatal("field kontak yang absen harus Set=false (tidak diubah)")
	}
	if !req.GroupLink.Set || req.GroupLink.Val == nil || *req.GroupLink.Val != "https://t.me/x" {
		t.Fatalf("group_link = %+v", req.GroupLink)
	}
}

func TestEventJSONKontakDanWarnings(t *testing.T) {
	e := row{Title: "Seminar", Signatories: []Signatory{},
		OrgContact: contact.Fields{Name: strp("Sekretariat"), WhatsApp: strp("+6281234567890")}}
	b, _ := json.Marshal(e.full())
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if _, ok := m["warnings"]; ok {
		t.Fatal("warnings tanpa isi harus dihilangkan dari respons GET")
	}
	if m["contact_name"] != nil {
		t.Fatalf("contact_name event harus null (cadangan org hanya di contact): %v", m["contact_name"])
	}
	c, _ := m["contact"].(map[string]any)
	if c == nil || c["name"] != "Sekretariat" || c["whatsapp_url"] != "https://wa.me/6281234567890" {
		t.Fatalf("contact = %v", m["contact"])
	}
}
