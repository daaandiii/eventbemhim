# ADR-0002: Payment gateway Tripay (sandbox) di balik `payment.Provider`

- **Status:** Diterima (keputusan user; dikonsultasikan ke dosen sebelum pengumpulan)
- **Tanggal:** 2026-10-17
- **Terkait:** [ADR-0001](0001-monolith-first-dan-mitra-terpisah.md), [ADR-0004](0004-audit-trail-rantai-hmac.md), [KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md), [PLAN.md §2](../PLAN.md#2-keputusan)

## Konteks

- Ketentuan dosen (bagian Teknologi): "Payment sandbox: Midtrans/Xendit mode sandbox (Kelompok 1 dan 3)". Kata yang dipakai adalah anjuran untuk sandbox, sementara Kelompok 3 wajib "Integrasikan payment gateway sandbox".
- **User memilih Tripay** (mode sandbox) sebagai keputusan final: akun merchant Tripay sudah dimiliki user, dan user berencana menguji mode produksi sendiri. Sesuai catatan prioritas di [KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md), keputusan user berlaku, dan perbedaannya wajib dijelaskan di laporan.
- Payment gateway adalah sistem eksternal dengan model data, status, dan *quirk* sendiri (mis. tipe field yang berubah-ubah: `paid_at` bisa int, string, atau null). Domain inti tidak boleh ikut terikat pada model vendor.
- P4 mengajarkan strategi migrasi **Branch by Abstraction**: buat lapisan abstraksi, lalu ganti implementasi di baliknya.

## Keputusan

1. Domain pembayaran memakai interface netral vendor `payment.Provider` dengan empat operasi:
   - `Channels`: daftar kanal aktif (di-cache 5 menit, difilter rentang nominal dan `PAYMENT_CHANNELS_ALLOWLIST`);
   - `Create`: membuat transaksi (closed payment) dengan `merchant_ref`, nominal, waktu kedaluwarsa absolut, dan `callback_url` per transaksi;
   - `Status`: membaca status lewat `transaction/detail`;
   - `ParseCallback`: memverifikasi dan menerjemahkan callback menjadi status domain.
2. Satu adapter saja: `payment/tripay`, berperan sebagai **Anti-Corruption Layer**:
   - tanda tangan create = `HMAC-SHA256(private key, merchant_code + merchant_ref + amount)`;
   - callback: header `X-Callback-Event: payment_status` dan `X-Callback-Signature` = HMAC-SHA256 atas **body mentah**, dibandingkan konstan-waktu; body dibatasi 64 KiB;
   - decoder toleran tipe; respons mentah disimpan setelah diredaksi; callback disimpan di `payment_callbacks` dengan UNIQUE(reference, status) untuk idempotensi;
   - `TRIPAY_CALLBACK_VERIFY=detail` (produksi) membuat core mengonfirmasi ulang status lewat `transaction/detail` sebelum menerima callback.
3. Mesin status milik core: `payments.status` `CREATING → UNPAID → PAID | EXPIRED | FAILED`, `CREATING → CREATE_FAILED`, `PAID → REFUND`; `registrations.status` `pending_payment → confirmed | expired | cancelled`. Adapter menerjemahkan respons vendor ke status ini, lalu satu fungsi `ApplyProviderStatus` dipakai bersama oleh callback, sweeper, dan tombol "Cek status". Nama dan format field vendor tidak bocor ke luar adapter.
4. **Tidak ada endpoint simulasi pembayaran di biner produksi.** Simulasi memakai `cmd/tripaysim` (menandatangani body dengan private key) dan simulator di dashboard Tripay.
5. Adapter Midtrans/Xendit **tidak dibangun**. Jalur penggantiannya didokumentasikan sebagai Branch by Abstraction (lihat Konsekuensi).

## Alternatif yang dipertimbangkan

| Alternatif | Catatan |
|---|---|
| Midtrans sandbox (anjuran dosen) | Didukung secara arsitektur lewat `payment.Provider`, tetapi bukan pilihan user. Dapat ditambahkan sebagai adapter kedua tanpa mengubah domain. |
| Xendit sandbox (anjuran dosen) | Sama seperti Midtrans. |
| Memanggil API Tripay langsung dari logika pendaftaran | Domain terikat ke model vendor; ganti vendor berarti mengubah banyak kode; melanggar prinsip ACL. |
| Endpoint "tandai lunas" untuk demo | Celah keamanan bila terbawa ke produksi; ditolak. Demo memakai simulator resmi Tripay atau `tripaysim`. |

## Konsekuensi

**Positif**
- Domain pendaftaran, tiket, dan ledger tidak mengenal Tripay; kontrak vendor terkurung di satu paket yang bisa diuji dengan *Fake Tripay*.
- Jalur ganti vendor sesuai P4 (**Branch by Abstraction**):
  1. abstraksi `payment.Provider` sudah ada;
  2. tambahkan adapter `payment/midtrans` di balik interface yang sama;
  3. pilih adapter lewat konfigurasi; jalankan **Parallel Run** di sandbox (bandingkan status kedua vendor untuk transaksi uji);
  4. pindahkan trafik, lalu hapus adapter lama bila tidak diperlukan.

**Negatif dan mitigasi**
- Berbeda dari anjuran dosen. Mitigasi: dijelaskan di Bab 3.3 dan 3.4 laporan, serta dikonsultasikan ke dosen ([langkah manual butir 8](../ops/manual-steps.md)).
- Callback Tripay datang dari IP tertentu dan melewati Cloudflare. Mitigasi: IP Access Rule Allow atau Bot Fight Mode dimatikan ([cloudflare.md](../ops/cloudflare.md)); `TRIPAY_CALLBACK_IP_ALLOWLIST` kosong berarti log saja.
- Kredensial Tripay pernah muncul di transkrip chat. Mitigasi: rotasi sebelum URL dibagikan ke peserta nyata ([runbook.md](../ops/runbook.md#rotasi-kredensial)).
