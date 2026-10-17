# Keputusan web fase 2b: checkout

Tanggal: 2026-10-17. Jalur: checkout. Kontrak: `eventbemhim-prod/backend/api/openapi.yaml` plus
`backend/internal/payment/{attempt,terms,receipt}.go` dan `registration/regview/regview.go`.

1. **Banner sandbox (BL-06, BL-11).** `SandboxBanner` sekarang memeriksa mode sendiri lewat
   `usePaymentMode()` (GET /payments/mode, staleTime 1 jam, gcTime 24 jam). Banner hanya muncul bila
   mode `sandbox`. Saat memuat, saat galat, atau saat mode lain, banner tidak muncul. Prop `mode`
   bisa diisi pemanggil: checkout memakai `payment_mode` dari daftar kanal bila sudah ada di cache.
   Tampilan tanpa pengecekan dipindah ke `SandboxNotice`. Tes lama di `components.test.tsx` diubah ke
   `SandboxNotice`, dan `pages.test.tsx` memakai `findByRole` karena banner sekarang muncul async.
   `RootLayout.tsx` (bukan wilayah jalur ini) masih membungkusnya dengan `config.certOfficial ? null :`.
   Gerbang itu sebaiknya dihapus orkestrator supaya hanya mode server yang menentukan.
2. **Meta description** `index.html`: "EventBEMHIM: pendaftaran, pembayaran, tiket, dan absensi QR
   untuk event BEM dan HIM UNIPI." Kata "sandbox" dan "prototipe" tidak dipakai.
3. **Persetujuan S&K.** Checkbox tidak tercentang di awal dan berada di pemilih kanal. Tombol
   "Lanjutkan" aktif setelah kanal dipilih. Bila checkbox belum dicentang, galat inline muncul dan
   fokus pindah ke checkbox, jadi tes lama "toBeEnabled" tetap berlaku. Tautan /syarat dan
   /kebijakan-refund dibuka di tab baru dengan teks sr-only "(tab baru)". Setiap POST mengirim
   `terms_version: TERMS_VERSION`. Galat 422 INVALID_TERMS_VERSION menampilkan alert dengan langkah
   lanjut dan tombol "Muat ulang halaman".
4. **Nomor HP.** Isian hanya muncul bila `selected.requires_phone === true`, tidak ditebak dari
   grup. Atributnya `type=tel`, `inputmode=tel`, `autocomplete=tel`, dan contoh format ada di teks
   bantu (tanpa placeholder). Validasi klien sama dengan `normalizePhone` backend. Galat 422
   PHONE_REQUIRED/INVALID_PHONE tampil di field: dialog ditutup lalu fokus pindah ke field.
   `customer_phone` hanya dikirim untuk kanal requires_phone.
5. **Galat** (`features/checkout/rules.ts` `checkoutErrorView`): setiap galat punya salinan dan
   langkah lanjut. Kunci Idempotency-Key dibuat ulang setelah SETIAP galat (BL-63). Dialog ditutup
   saat galat dan alert diberi role=alert.
   - PAYMENT_ATTEMPTS_EXCEEDED dan PAYMENT_WINDOW_ENDED menyembunyikan "Ganti metode" di kartu
     pembayaran dan menampilkan tombol "Kembali ke kode pembayaran aktif".
   - PAYMENT_WINDOW_TOO_SHORT menyarankan QRIS.
   - PAYMENT_UNDER_REVIEW memuat ulang registrasi.
   - PAYMENT_BUSY menampilkan "coba lagi dalam 30 detik".
   - Kode yang dipetakan di blok `2b:checkout` errors.ts hanya yang khusus checkout.
     RECEIPT_NOT_AVAILABLE dan RATE_LIMITED sengaja tidak dipetakan di sana supaya tidak bentrok
     kunci dengan jalur lain. RECEIPT_NOT_AVAILABLE ditangani lokal di Kuitansi.
6. **under_review.** `isUnderReview(reg.payment)` berarti under_review true dan status bukan PAID.
   Dalam keadaan itu kartu "Pembayaran sedang diperiksa panitia" menggantikan kartu status journey,
   karena journey masih bisa berkata "Pilih metode pembayaran". Pemilih kanal, kartu bayar, CTA, dan
   pembatalan disembunyikan, dan referensi pembayaran bisa disalin. Saran untuk jalur journey:
   journey.ts sebaiknya juga mengenali under_review.
7. **total_pending** (BL-65): kartu bayar menampilkan "Menghitung total…" dan teks bantu, bukan
   nominal.
8. **Biaya.** Biaya di pemilih dan kartu bayar memakai `fee_customer_idr` server, yang sudah
   dijepit min/maks. Hitung lokal hanya cadangan untuk respons lama. Catatan biaya layanan
   disembunyikan bila kanal terpilih berbiaya 0. Kartu bayar merinci harga tiket dan biaya layanan
   bila biaya lebih dari 0.
9. **Kartu kasus (BL-44, W6)** `features/checkout/RefundCards.tsx`: satu kartu per `refunds[]`
   (bisa juga pada registrasi confirmed dengan judul "Kami menerima dua pembayaran"). Isinya:
   - status ikon + label: pending "Sedang ditinjau panitia", completed "Dana dikembalikan", status
     lain "Tidak dikembalikan";
   - teks tanpa janji refund, nominal, dan "Total dibayar ..., termasuk biaya layanan" bila berbeda;
   - merchant_ref dengan tombol salin, tautan kuitansi, dan tautan Kebijakan Refund.
   RegistrationRefund belum membawa alasan keputusan panitia (catatan internal tidak dikirim).
   `refundDecisionNote` membaca toleran `decision_reason`/`decision_note`/`reason_note` bila field
   itu ditambahkan nanti. Alasan kasus yang tidak dikenal memakai label netral "Pengecualian kebijakan".
10. **Kuitansi** `/app/pembayaran/:paymentId/kuitansi` diambil dari GET /payments/{id}/receipt.
    - Status ikon + label memakai `status_label` server. Status yang tidak dikenal tampil netral.
    - Bila `valid_as_proof=false`, alert "Bukan bukti pembayaran sah" muncul bersama `notice`.
    - Tombol "Cetak atau simpan PDF" memanggil `window.print()`.
    - CSS cetak inline (`<style>` di halaman) menyembunyikan header, footer, nav, dan banner, lalu
      hanya mencetak `[data-receipt]`.
    - Galat 409 menampilkan "Kuitansi belum tersedia". 404 menampilkan pesan "tidak ditemukan".
    - Pendaftaran menampilkan kartu "Bukti pembayaran" dengan tautan bila `reg.payment` berstatus
      PAID/REFUND.
11. **Mock** `mocks/2b/checkout.ts`:
    - GET /payments/mode mengembalikan sandbox.
    - GET /payments/channels memakai group_key, requires_phone, dan payment_mode, ditambah OVO
      dengan requires_phone (data contoh).
    - POST payments memvalidasi terms_version dan HP lalu meneruskan ke handler dasar.
    - GET receipt mengembalikan `valid_as_proof=false` dengan notice data contoh.
12. **Tes lama yang diubah** karena perilakunya memang sengaja berubah:
    - `app.test.tsx`: tes alur gerai ritel sekarang mencentang S&K;
    - `components.test.tsx`: memakai SandboxNotice;
    - `pages.test.tsx`: banner dicari secara async.
13. **Di luar wilayah (tindak lanjut orkestrator).**
    - `e2e/flows.spec.ts` perlu mencentang checkbox S&K sebelum menekan "Lanjutkan".
    - Gerbang `certOfficial` di RootLayout perlu dihapus.
    - MICROCOPY.md belum memuat salinan baru.

## Perbaikan temuan review

14. **Status kasus tak dikenal.** `refundState()` kini punya keadaan keempat `unknown` untuk nilai
    selain pending/completed/declined. Kartu memakai lencana netral (ikon info, "Sedang diproses
    panitia") dan isi "Hubungi panitia untuk informasi terbaru tentang kasus ini." tanpa klaim
    keputusan soal dana. Salinan "Tidak dikembalikan" hanya untuk `status === "declined"`.
15. **Tinjauan tingkat pendaftaran (celah kontrak).** Backend memilih `reg.payment` lewat
    `LatestForRegistration` yang mengutamakan attempt UNPAID aktif. Bila attempt lama (superseded)
    dibayar terlambat lalu ditahan, `reg.payment` tetap attempt baru dengan `under_review=false`,
    dan halaman bisa mengajak membayar kode baru itu (bayar ganda). Web kini memakai
    `registrationUnderReview(reg)` = `isUnderReview(reg.payment) || reg.payment_under_review === true`,
    dengan field `payment_under_review` dibaca toleran (belum ada di kontrak). Saat flag berasal
    dari tingkat pendaftaran, kartu tinjauan tidak menampilkan referensi attempt UNPAID.
    **Tindak lanjut backend:** tambahkan `Registration.payment_under_review` (true bila ada
    pembayaran pendaftaran itu yang needs_review dengan alasan hold), atau buat
    `LatestForRegistration` mengutamakan attempt yang ditahan. Sampai itu ada, celah tetap terbuka.
16. **Batas kode bayar tanpa kode aktif.** Setelah PAYMENT_ATTEMPTS_EXCEEDED/PAYMENT_WINDOW_ENDED dan
    tanpa kode aktif, tombol "Lanjutkan" disembunyikan; alert tetap tampil dan tombol
    "Batalkan pendaftaran" di bawah menjadi langkah lanjut.
17. **Kuitansi REFUND.** Kartu "Bukti pembayaran" memakai `checkout.receipt.bodyRefund` untuk status
    REFUND, bukan "Pembayaran Anda sudah lunas."
18. Temuan e2e (`e2e/flows.spec.ts`, centang S&K) dan RootLayout (`certOfficial`) tetap milik
    orkestrator; tidak diubah di sini (lihat butir 13).
