package payment

import "context"

// FallbackMinPriceIDR adalah harga minimum event berbayar bila kanal tidak
// mencantumkan minimum atau daftar kanal belum bisa dimuat: minimum kanal Tripay
// yang teramati di produksi (Rp1.000).
const FallbackMinPriceIDR int64 = 1000

// channelMin adalah minimum efektif kanal (FallbackMinPriceIDR bila tidak dicantumkan).
func channelMin(c Channel) int64 {
	if c.MinAmount > 0 {
		return c.MinAmount
	}
	return FallbackMinPriceIDR
}

// PriceAllowed adalah validasi murni harga tiket (BL-66): 0 (gratis) atau di dalam
// rentang minimum/maksimum minimal satu kanal. chs sebaiknya hasil
// Service.Channels(ctx, 0) (allowlist/"*" dan aktif, tanpa saringan nominal).
// Daftar kosong berarti hanya batas bawah FallbackMinPriceIDR yang diperiksa.
func PriceAllowed(price int64, chs []Channel) bool {
	switch {
	case price == 0:
		return true
	case price < 0:
		return false
	case len(chs) == 0:
		return price >= FallbackMinPriceIDR
	}
	for _, c := range chs {
		if price >= channelMin(c) && (c.MaxAmount <= 0 || price <= c.MaxAmount) {
			return true
		}
	}
	return false
}

// PriceBounds mengembalikan minimum terendah dan maksimum tertinggi dari kanal
// untuk pesan galat (maks 0 = tanpa batas atas). Daftar kosong: FallbackMinPriceIDR, 0.
func PriceBounds(chs []Channel) (lo, hi int64) {
	if len(chs) == 0 {
		return FallbackMinPriceIDR, 0
	}
	lo = channelMin(chs[0])
	for _, c := range chs {
		lo = min(lo, channelMin(c))
		if c.MaxAmount <= 0 {
			hi = -1
		} else if hi >= 0 {
			hi = max(hi, c.MaxAmount)
		}
	}
	return lo, max(hi, 0)
}

// CheckPrice memvalidasi harga terhadap kanal yang sedang ditawarkan. Bila kanal
// tidak bisa dimuat (Tripay belum dikonfigurasi atau sedang gangguan), hanya batas
// bawah FallbackMinPriceIDR yang diperiksa agar penyimpanan event tidak macet.
func (s *Service) CheckPrice(ctx context.Context, price int64) (ok bool, lo, hi int64) {
	chs, err := s.Channels(ctx, 0)
	if err != nil {
		chs = nil
	}
	lo, hi = PriceBounds(chs)
	return PriceAllowed(price, chs), lo, hi
}
