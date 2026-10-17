package payment

import (
	"context"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// stubChannels adalah provider tiruan yang hanya menjawab Channels.
type stubChannels struct {
	Provider
	chs []Channel
}

func (s stubChannels) Channels(context.Context) ([]Channel, error) { return s.chs, nil }

func TestConfigChannelsAllowAll(t *testing.T) {
	base, _ := platform.ParseBaseURL("http://localhost:3017")
	for _, raw := range []string{"*", " * "} {
		c := ConfigFromEnv(func(k string) string {
			if k == "PAYMENT_CHANNELS_ALLOWLIST" {
				return raw
			}
			return ""
		}, base)
		if !c.ChannelsAllowAll || len(c.ChannelsAllowlist) != 0 {
			t.Fatalf("%q: allowAll=%v list=%v", raw, c.ChannelsAllowAll, c.ChannelsAllowlist)
		}
	}
	// Kosong tetap memakai daftar bawaan, bukan semua kanal.
	c := ConfigFromEnv(func(string) string { return "" }, base)
	if c.ChannelsAllowAll || len(c.ChannelsAllowlist) != len(DefaultChannelsAllowlist) {
		t.Fatalf("kosong: allowAll=%v list=%v", c.ChannelsAllowAll, c.ChannelsAllowlist)
	}
}

func TestChannelsAllowAllFollowsTripay(t *testing.T) {
	chs := []Channel{
		{Code: "ALFAMART", Group: "Convenience Store", Active: true, MinAmount: 10000, MaxAmount: 2500000},
		{Code: "OVO", Group: "E-Wallet", Active: true},
		{Code: "PERMATAVA", Group: "Virtual Account", Active: true, MinAmount: 10000},
		{Code: "DANA", Group: "E-Wallet", Active: true},
		{Code: "BRIVA", Group: "Virtual Account", Active: false, MinAmount: 10000},
		{Code: "QRIS_SHOPEEPAY", Group: "E-Wallet", Active: true, MaxAmount: 5000000},
		{Code: "QRIS", Group: "E-Wallet", Active: true, MaxAmount: 5000000},
	}
	s := &Service{Provider: stubChannels{chs: chs}, Cfg: Config{ChannelsAllowAll: true}}
	got, err := s.Channels(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	// BRIVA nonaktif di Tripay dan OVO (wajib nomor HP) tidak tampil; kanal di luar
	// daftar bawaan (PERMATAVA, ALFAMART, QRIS_SHOPEEPAY) ikut tampil.
	want := []string{"QRIS_SHOPEEPAY", "QRIS", "PERMATAVA", "DANA", "ALFAMART"}
	if len(got) != len(want) {
		t.Fatalf("kanal = %v, mau %v", codes(got), want)
	}
	for i, c := range got {
		if c.Code != want[i] {
			t.Fatalf("urutan = %v, mau %v", codes(got), want)
		}
	}
	// Rentang nominal tetap berlaku: Rp5.000 menyaring kanal ber-minimum Rp10.000.
	got, _ = s.Channels(context.Background(), 5000)
	if w := []string{"QRIS_SHOPEEPAY", "QRIS", "DANA"}; len(got) != len(w) || got[2].Code != "DANA" {
		t.Fatalf("filter nominal = %v, mau %v", codes(got), w)
	}
}

func codes(chs []Channel) []string {
	out := make([]string, len(chs))
	for i, c := range chs {
		out[i] = c.Code
	}
	return out
}
