package events

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
)

// VAMinPriceIDR: di bawah harga ini kanal Virtual Account tidak tersedia
// (minimum kanal VA Tripay Rp10.000). Batas bawah harga berbayar mengikuti
// paket pembayaran (payment.FallbackMinPriceIDR / payment.CheckPrice).
const VAMinPriceIDR int64 = 10_000

// priceCheckTimeout membatasi pemuatan daftar kanal Tripay (cache 5 mnt di
// klien) saat validasi harga; gagal/timeout = hanya batas bawah yang diperiksa.
const priceCheckTimeout = 3 * time.Second

// pricer adalah bagian payment.Service untuk validasi harga (BL-66).
type pricer interface {
	CheckPrice(ctx context.Context, price int64) (ok bool, lo, hi int64)
}

// Kode peringatan non-blocking pada respons buat/ubah event (skema EventWarning).
const (
	WarnPriceBelowMinimum   = "PRICE_BELOW_MINIMUM"
	WarnPriceNoVA           = "PRICE_NO_VIRTUAL_ACCOUNT"
	WarnTicketWindowsResync = "TICKET_WINDOWS_RESYNC"
	WarnGateDevicesExpire   = "GATE_DEVICES_EXPIRE_EARLY"
	WarnGateDevicesUnknown  = "GATE_DEVICES_UNCHECKED"
)

// gateCheckTimeout membatasi panggilan ke mitra absensi setelah commit (best effort).
const gateCheckTimeout = 3 * time.Second

// Warning adalah peringatan non-blocking (skema EventWarning).
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// checkNewPrice memvalidasi harga baru (buat event, atau harga yang diubah)
// dengan fungsi paket pembayaran: 0 (gratis) atau di dalam rentang minimal
// satu kanal aktif; bila kanal tidak bisa dimuat, minimal
// payment.FallbackMinPriceIDR. Dipanggil di luar transaksi DB (bisa memanggil
// Tripay). Harga lama yang tidak diubah tidak divalidasi ulang agar event lama
// tetap bisa disunting.
func (h *handler) checkNewPrice(ctx context.Context, price int64) error {
	if price <= 0 {
		return nil // negatif ditolak validate; 0 = gratis
	}
	ok, lo, hi := payment.PriceAllowed(price, nil), payment.FallbackMinPriceIDR, int64(0)
	if h.prices != nil {
		ctx, cancel := context.WithTimeout(ctx, priceCheckTimeout)
		defer cancel()
		ok, lo, hi = h.prices.CheckPrice(ctx, price)
	}
	if ok {
		return nil
	}
	if hi > 0 {
		return invalid("INVALID_PRICE", "Harga harus Rp0 (gratis) atau antara "+idfmt.Rupiah(lo)+" dan "+idfmt.Rupiah(hi)+
			" sesuai kanal pembayaran yang aktif.")
	}
	return invalid("INVALID_PRICE", "Harga harus Rp0 (gratis) atau minimal "+idfmt.Rupiah(lo)+".")
}

// priceWarnings menjelaskan dampak harga ke kanal pembayaran.
func priceWarnings(price int64) []Warning {
	switch {
	case price <= 0:
		return nil
	case price < payment.FallbackMinPriceIDR:
		return []Warning{{WarnPriceBelowMinimum, "Harga di bawah " + idfmt.Rupiah(payment.FallbackMinPriceIDR) +
			" tidak dapat dibayar lewat kanal mana pun. Ubah harga menjadi Rp0 (gratis) atau minimal " +
			idfmt.Rupiah(payment.FallbackMinPriceIDR) + "."}}
	case price < VAMinPriceIDR:
		return []Warning{{WarnPriceNoVA, "Harga di bawah " + idfmt.Rupiah(VAMinPriceIDR) +
			": kanal Virtual Account tidak tersedia. Peserta membayar lewat kanal lain seperti QRIS atau e-wallet."}}
	}
	return nil
}

// minuteChanged bernilai true bila dua waktu berbeda pada tingkat menit
// (form panel hanya presisi menit; selisih detik tidak diberitahukan ke peserta).
func minuteChanged(a, b time.Time) bool {
	return !a.Truncate(time.Minute).Equal(b.Truncate(time.Minute))
}

// gateWindowUntil adalah akhir jendela pass dan perangkat gerbang bawaan:
// ends_at + close_grace (sama dengan attendance.GateWindow dan absensisync).
func gateWindowUntil(endsAt time.Time, graceMin int) time.Time {
	return endsAt.Add(time.Duration(graceMin) * time.Minute)
}

// devicesExpiringBefore menghitung perangkat aktif/menunggu pasang yang masa
// berlakunya habis sebelum until (mitra menolak perangkat setelah valid_until).
func devicesExpiringBefore(devs []absensiclient.Device, until time.Time) int {
	n := 0
	for _, d := range devs {
		if d.Status == "revoked" || d.Status == "expired" || d.RevokedAt != nil {
			continue
		}
		if d.ValidUntil.Before(until) {
			n++
		}
	}
	return n
}

// gateWarnings memeriksa perangkat gerbang event di mitra setelah jadwal
// berubah. Perangkat tidak ikut bergeser (jendelanya ditetapkan saat dibuat),
// jadi panitia diminta memasang ulang perangkat yang akan kedaluwarsa. Mitra
// tidak terjangkau: peringatan umum. Mitra belum dikonfigurasi: tidak ada
// perangkat yang mungkin dibuat, tanpa peringatan.
func (h *handler) gateWarnings(ctx context.Context, eventID string, until time.Time) []Warning {
	if h.d.Absensi == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gateCheckTimeout)
	defer cancel()
	list, err := h.d.Absensi.ListDevices(ctx, absensiclient.ListDevicesParams{EventRef: eventID, Limit: 200})
	if err != nil {
		h.d.Log.WarnContext(ctx, "events: cek perangkat gerbang gagal", slog.String("event_id", eventID), slog.String("error", err.Error()))
		return []Warning{{WarnGateDevicesUnknown, "Jadwal berubah, tetapi perangkat gerbang belum dapat diperiksa. " +
			"Buka menu Gerbang: perangkat yang sudah dipasang tetap memakai masa berlaku lama dan mungkin perlu dicabut lalu dipasang ulang."}}
	}
	if n := devicesExpiringBefore(list.Items, until); n > 0 {
		return []Warning{{WarnGateDevicesExpire, strconv.Itoa(n) + " perangkat gerbang akan kedaluwarsa sebelum jadwal baru selesai (" +
			idfmt.TanggalJam(until) + "). Cabut lalu pasang ulang perangkat tersebut di menu Gerbang."}}
	}
	return nil
}
