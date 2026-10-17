# Keputusan jalur web 2b: panel-peserta

Sumber kontrak: `eventbemhim-prod/backend/api/openapi.yaml` (exportEventParticipants,
getRegistrationEmails, resendTicketEmail, confirmManualPayment, createWalkinRegistration) dan
handler Go (`registration/walkin.go`, `payment/manual.go`, `notify/http.go`).

## Struktur

- Kode baru di `web/src/features/panel/participants/`: `api.ts` (klien + hook), `format.ts`
  (pesan galat, label metode, badge email), `ManualPaymentDialog.tsx`, `EmailStatus.tsx`,
  `WalkinDialog.tsx`, `PrintAttendance.tsx`, tes `participants-2b.test.tsx`.
- `features/panel/api.ts` bukan wilayah jalur ini, jadi tidak diubah. Klien jalur ini memakai
  `authFetch` sendiri (pola sama dengan `panelRequest`) karena perlu membaca header
  `Retry-After` (429), status 200 vs 201 (walk-in), dan `Content-Disposition` (ekspor).
- Kunci query daftar peserta memakai awalan `pk.participantsAll` agar invalidasi lama
  (check-in manual) ikut menyegarkan daftar baru.
- Salinan ada di blok `2b:panel-peserta` di `copy/panel.ts` dengan awalan `pp.`.
- Blok `2b:panel-peserta` di `api/errors.ts` sengaja dibiarkan kosong: nilainya harus `CopyKey`
  dari `copy/id.ts`, dan jalur ini tidak punya blok di sana. Lagi pula beberapa kode
  (`EVENT_NOT_OPEN`, `FREE_EVENT`, `REGISTRATION_NOT_PENDING`, `INVALID_METHOD`) sudah dipetakan
  ke salinan peserta. Pemetaan untuk panitia dibuat lokal di `pesertaErrorMessage`: urutannya
  salinan `pp.err.<KODE>`, lalu detail server (untuk 429), lalu `errorMessage` bersama. Untuk 429
  ditambahkan "Coba lagi dalam n detik/menit" dari `Retry-After`.

## Daftar peserta

- Filter kehadiran dikirim sebagai `attendance=none|present`. Filter ini diproses server sebelum
  paginasi, jadi tidak ada penyaringan di klien.
- Petunjuk pencarian dipasang sebagai `aria-describedby` pada kolom cari dan menyebut
  pencocokan sebagian untuk nama/email serta kode tiket 8 karakter utuh.
- Ekspor CSV dan JSON memakai filter yang tampil di layar (`status`, dan kehadiran dipetakan ke
  `attended=true|false`), lewat fetch ber-Bearer lalu Blob. Nama berkas diambil dari
  `Content-Disposition`; bila tidak ada, dipakai `peserta-<slug>-<yyyymmdd-hhmm>.<ext>`.
  Galat 422 `EXPORT_TOO_LARGE` menampilkan detail server. Galat 5xx selain 503 menampilkan
  "Ekspor gagal dicatat. Silakan coba lagi." karena backend menolak fail-closed bila audit gagal.
- Cetak daftar hadir memakai `format=json&status=confirmed` ditambah filter kehadiran yang
  dipilih. Daftar tanda tangan hanya relevan untuk peserta lunas, jadi filter status di layar
  sengaja diabaikan di sini dan teks pratinjau menyebutnya. Kolomnya No, Nama, NPM (hanya bila
  `npm_included`), dan Tanda tangan yang dibiarkan kosong. Kode tiket sengaja tidak dicetak:
  lembar tanda tangan berpindah tangan antarpeserta, sedangkan kode tiket adalah kredensial
  masuk gerbang. Kode penuh hanya ada di unduhan CSV/JSON untuk panitia. Salinan cetak dipasang
  lewat portal ke `body`. CSS `@media print` menyembunyikan semua anak `body` lain, memakai
  ukuran A4, dan mengulang header tabel di setiap halaman. Kueri JSON ini diaudit setiap kali
  dimuat, jadi `refetchOnWindowFocus`/`refetchOnReconnect` dimatikan. Setiap buka pratinjau
  dianggap aksi eksplisit (`staleTime: 0`, `gcTime: 0`), sehingga peserta walk-in atau
  pembayaran manual yang baru dicatat langsung ikut tercetak dan "Dibuat {waktu}" akurat.
- Tombol "Catat pembayaran manual" muncul di baris dengan status `pending_payment`, hanya untuk
  event berbayar.

## View 360

- Status email dimuat untuk setiap kartu pendaftaran (GET `.../emails`) dengan
  `refetchOnWindowFocus: false`. Pertimbangannya: jumlah pendaftaran per peserta di satu org
  kecil, jadi pemuatan malas per kartu tidak sepadan dengan langkah tambahan bagi panitia.
- Nilai `state`/`status`/`level` yang tidak dikenal dirender sebagai badge netral dengan label
  dari server.
- Tombol kirim ulang aktif hanya bila `ticket_resend.allowed`. Bila nonaktif, yang tampil adalah
  `reason` dan `next_allowed_at`. Pemakaian kuota ditulis "used dari limit kali dalam 24 jam".
  Setelah 202 muncul toast serta teks `aria-live` berisi terpakai/sisa, lalu data dimuat ulang
  4 detik kemudian supaya status antrean terbaru terlihat.
- "Lihat kuitansi" tampil untuk pembayaran yang pernah lunas (`paid_at` terisi, atau status
  PAID), termasuk yang kemudian berganti status seperti REFUNDED, menuju
  `/panel/:org/pembayaran/:paymentId/kuitansi`.
- Metode `MANUAL_CASH`/`MANUAL_TRANSFER` ditampilkan "Tunai"/"Transfer (manual)".

## Pembayaran manual

- Validasi lokal meniru `ManualPayment.Normalize`: bukti 3 sampai 100 karakter setelah spasi
  dirapikan, catatan 1 sampai 500 karakter. Bila `superseded_attempts > 0` atau ada `warning`,
  muncul peringatan kuning yang meminta peserta tidak membayar kode Tripay lama.

## Walk-in

- Kartu dan dialog hanya tampil untuk event `published`. Event yang sudah selesai ditolak server
  dengan `EVENT_ENDED` dan pesannya ditampilkan.
- `privacy_notice_version` diisi dari `Me.active_privacy_notice_version` (cadangan
  `config.privacyNotice.version`), sama seperti RegisterDialog, dan versi yang sama tampil di
  label kotak centang. Dengan begitu pembaruan pemberitahuan di server tidak membuat semua
  walk-in gagal `NOTICE_OUTDATED` sampai web dideploy ulang. Nilai baru dikirim setelah
  panitia mencentang bahwa pemberitahuan sudah ditunjukkan. Ada tautan `/privasi` yang dibuka di
  tab baru. `terms_version` (TERMS_VERSION) bersifat opsional lewat kotak centang.
  `adult_confirmed` hanya ditampilkan bila event tidak mengizinkan peserta di bawah umur, tetapi
  tidak diblokir di klien: jalur 200 (konfirmasi pendaftaran online) tidak memerlukannya dan
  server menjawab `ADULT_CONFIRMATION_REQUIRED` bila perlu. NPM kosong pada event `requires_npm`
  juga tidak diblokir di klien (server hanya menolak `NPM_REQUIRED` bila akun belum punya NPM);
  wajib NPM tampil sebagai teks bantuan.
- Mock MSW mengikuti kontrak: email akun peserta yang sudah ada tanpa pembayaran menjawab
  409 `ACCOUNT_SELF_SERVICE`; dengan pembayaran menjawab 200 `account: existing`.
- Blok pembayaran (metode, bukti, catatan) hanya tampil untuk event berbayar. Event gratis tidak
  pernah mengirim `payment`.
- Respons 200 (pendaftaran online yang menunggu pembayaran dikonfirmasi lewat pembayaran manual)
  diberi pesan sendiri, berbeda dari 201.
- Hasil menampilkan pesan per jenis akun (guest_created memakai teks dari backlog), nama, email
  tersamar, status, ringkasan pembayaran, peringatan, langkah berikutnya, dan tautan ke 360.

## Mock

- `mocks/2b/panel-peserta.ts` mengikuti kontrak: ekspor CSV ber-BOM dengan Content-Disposition
  dan JSON, status email, kirim ulang (429 RESEND_LIMIT + Retry-After setelah 3 kali), pembayaran
  manual (422 INVALID_METHOD/PROOF_REQUIRED/NOTE_REQUIRED), dan walk-in (FULL_NAME_REQUIRED
  untuk email baru tanpa nama). Nama contoh diberi label "(contoh)".
- Endpoint panel dasar (`/orgs/...`, daftar peserta, 360) tidak punya mock MSW untuk mode dev.
  Karena itu pemeriksaan visual panel lewat vite dev tidak bisa dilakukan tanpa menulis mock di
  luar wilayah jalur ini. Perilaku diverifikasi lewat tes vitest.

## Tidak dikerjakan

- `Gates.tsx` tidak diubah karena tidak ada tugas untuknya.
