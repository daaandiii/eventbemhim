# Keputusan web fase 2b: jalur panel-event

Tanggal: 2026-10-17. Kontrak: `eventbemhim-prod/backend/api/openapi.yaml` (branch prod-ready) dan
handler Go `backend/internal/events/**`, `backend/internal/certificate/**` (dibaca saja).

## Berkas

- Diubah: `web/src/features/panel/EventForm.tsx` (satu-satunya form event di features/panel),
  `web/src/pages/panel/{Events,EventOverview,EventCertificates,OrgSettings}.tsx`,
  `web/src/mocks/2b/panel-event.ts`, blok `2b:panel-event` di `web/src/copy/panel.ts`.
- Baru: `web/src/features/panel/event/{types,api,errors,contact,warnings,window}.ts(x)`,
  `PosterCard.tsx`, `close.tsx`, `cancel.tsx`, tes `web/src/pages/panel/panel-event-2b.test.tsx`.
- Tes lama yang diubah dengan sengaja: `panel.test.tsx` "batalkan event dinonaktifkan bila sudah
  ada peserta lunas". Aturan lama (`canCancelEvent`, PATCH status=cancelled) diganti dialog
  POST cancel beralasan sesuai W-D7, jadi tombol kini aktif untuk draf/terbit.
- `features/panel/api.ts` dan `features/panel/types.ts` tidak diubah (di luar wilayah). Hook baru
  ada di `features/panel/event/api.ts` dan memakai `panelRequest`/`pk` bersama. Tipe event
  diperluas lokal (`OrgEventX`, `EventInputX`, `CloseInfoX`) dengan field baru opsional.
- Blok `2b:panel-event` di `api/errors.ts` sengaja dibiarkan kosong. `problemCodeCopy` menang atas
  `detail`, padahal detail server untuk kode jalur ini lebih spesifik (rentang harga kanal aktif,
  dimensi poster, jumlah peserta hadir). Selain itu `copy/id.ts` tidak punya blok panel-event untuk
  kunci baru. Gantinya, `features/panel/event/errors.ts#problemText` memakai `detail` untuk 4xx
  berkode (kecuali 401/429), lalu jatuh ke `errorMessage`.

## Perilaku

1. **Form event**. Isian baru: kontak (`contact_name`, `contact_whatsapp`, `contact_email`,
   `group_link`) dan jendela pendaftaran (`registration_opens_at`/`closes_at`, datetime-local WIB
   dikirim `+07:00`). Isian kosong dikirim `null` (PATCH: null berarti dihapus). Kode 422/409
   dipetakan ke field (`eventFieldByCode`): INVALID_CONTACT_*, INVALID_GROUP_LINK, INVALID_PRICE,
   INVALID_SLUG/SLUG_TAKEN/SLUG_LOCKED, INVALID_REGISTRATION_WINDOW (ke "Pendaftaran ditutup"),
   CAPACITY_BELOW_TAKEN, dan lainnya. Teksnya `detail` server, field difokuskan, dan di atas form
   muncul "Periksa kembali isian yang ditandai.". Validasi klien mengikuti
   `events/contact` (WhatsApp seluler ID, https://, panjang nama).
2. **Pratinjau kontak**: dihitung di klien dengan aturan `contact.Resolve`. Narahubung diambil utuh
   dari event bila salah satu isiannya terisi, selain itu dari org. Tautan grup diambil dari event,
   lalu org. Kontak org dimuat (`GET /orgs/{id}/contact`) hanya saat form terbuka. Ringkasan event
   memakai `event.contact` dari server; bila field itu tidak ada (backend lama), dihitung dari
   isian event.
3. **Harga**: teks bantu "minimal Rp1.000". Catatan VA muncul bila 0 < harga < Rp10.000. Klien
   menolak 1 sampai 999 hanya bila harga diubah, karena backend tidak memvalidasi ulang harga lama
   yang tidak berubah. Rentang sebenarnya dari kanal aktif datang lewat `detail` INVALID_PRICE.
4. **warnings[]** dari POST/PATCH (termasuk terbitkan dan tutup pendaftaran) tampil sebagai panel
   "Tersimpan, dengan catatan" di Ringkasan dan bisa ditutup. Untuk event baru, warnings dibawa
   lewat `navigate(..., { state })` dari Events.tsx, dibaca sekali, lalu state dibersihkan. Kode
   tak dikenal dirender netral (ikon Info, judul "Catatan", pesan server).
5. **Slug**: hanya-baca bila `status !== "draft"`, dengan ikon gembok dan petunjuk. Bila ada
   SLUG_LOCKED dari server, galatnya tampil di field.
6. **Poster** (kartu di Ringkasan). Pratinjau memakai GET panel (blob, URL objek dicabut saat
   berganti/lepas), bukan `poster.url` publik. Unggah memakai PUT berkas mentah dengan
   Content-Type berkas. Cek klien: JPEG/PNG dan <= 2 MiB, pesannya sama dengan server. 413 tanpa
   JSON dari gateway memakai pesan "maksimal 2 MB". Galat dimensi/format/sibuk memakai `detail`
   server. Hapus memakai AlertDialog lalu DELETE. Untuk event ditutup/dibatalkan, unggah
   disembunyikan tetapi hapus tetap ada. Input file `sr-only` dengan label bergaya tombol dan
   cincin fokus `peer-focus-visible`.
7. **Tutup event**: `CloseEventDialog` membaca `can_close`/`early_close`/`messages[0]`. Bila tidak
   bisa ditutup, tombol konfirmasi nonaktif dan info "belum dimulai" tampil. Bila `early_close`,
   centang wajib dan body `{confirm_early:true}`. Galat 409 EVENT_NOT_STARTED /
   EARLY_CLOSE_CONFIRMATION_REQUIRED tampil di dialog, lalu info dimuat ulang. Backend lama tanpa
   field ini dianggap `can_close=true`, `early_close=false` (tes lama tetap lulus).
8. **Batalkan event**: tombol aktif untuk draf/terbit. Dialog memuat `GET cancel` (messages,
   dampak: terkonfirmasi, menunggu bayar, tiket aktif, tagihan berjalan, lunas + total, hadir),
   alasan 5 sampai 500 karakter dengan penghitung, dan centang hadir bila
   `attended_confirmation_required`. POST body: `{reason, version, confirm_attended}`; `version`
   diambil dari info cancel. Hasil ditampilkan di dialog: jumlah pendaftaran/tiket, lalu
   pengecualian `refunds_created` (Rp) dengan tautan ke halaman "Pengembalian dana"
   (`/panel/:org/refund`). Label tautan memakai `pt("nav.refunds")`, sehingga ikut bila jalur
   keuangan mengganti nama menjadi "Kasus refund". Salinan tidak menjanjikan refund: tiket berbayar
   tidak dapat di-refund, pengecualian diputuskan panitia (dikembalikan di luar sistem atau tidak,
   dengan alasan). Galat: INVALID_CANCEL_REASON tampil di field. VERSION_CONFLICT,
   ATTENDED_CONFIRMATION_REQUIRED, dan EVENT_ALREADY_* memuat ulang info dan event. CANCEL_BUSY
   mengganti label tombol menjadi "Coba lagi".
9. **BL-30**: field `registration_opens_at`/`registration_closes_at` ada di skema Event,
   EventCreate, dan EventUpdate, jadi tidak tercatat sebagai contract gap. Ringkasan menampilkan
   status jendela pendaftaran. Aturannya sama dengan `seats.Check`: draf, belum dibuka, dibuka
   sampai {waktu}, kuota penuh, ditutup {waktu}. "Tutup pendaftaran sekarang" hanya muncul saat
   jendela terbuka atau penuh, dengan konfirmasi, lalu PATCH `{version, registration_closes_at: now}`.
10. **Tab Sertifikat**: saringan pil "Semua (n)" / "Nama perlu dicek (n)" (`aria-pressed`, dalam
    fieldset). Jumlahnya diambil dari `total_count`/`needs_check_count`, yang dihitung backend tanpa
    filter. Pencarian memakai `q`, yang mencocokkan nama di sertifikat atau nama akun (bukan nomor
    seri), jadi labelnya "Cari nama di sertifikat atau nama akun". Daftar memakai cursor dengan
    tombol "Muat lebih banyak", dan PDF diunduh lewat `downloadWithAuth(pdf_url)`. "Perbaiki nama"
    membuka dialog berisi nama terisi lalu mengirim `{reason_code:"name_correction",
    recipient_name}` (spasi dirapatkan). "Terbitkan ulang" biasa memakai alasan data_correction,
    file_corrupt, atau other. INVALID_CERTIFICATE_NAME tampil di field, CERTIFICATE_UNAVAILABLE di
    form, dan status `unavailable` menonaktifkan aksi. Setelah sukses daftar di-invalidate.
11. **Pengaturan org** (`/panel/:org/pengaturan`): GET/PUT kontak. PUT mengirim keempat isian
    (kosong berarti null). Ada info "Terakhir diubah {waktu}" dan galat per field.

## Mock

`mocks/2b/panel-event.ts` punya store memori berisi data contoh dan mengikuti kode galat Go untuk
endpoint berikut: kontak org, GET/PATCH event (warnings harga, SLUG_LOCKED, EVENT_LOCKED,
VERSION_CONFLICT), close GET/POST, cancel GET/POST, poster GET/PUT/DELETE, sertifikat list dan
reissue. Tes memakai `server.use` sehingga tidak bergantung pada mock ini.

## Belum dikerjakan / catatan

- Cek visual di vite dev + MSW tidak dilakukan. `GET /me` di mock dasar (milik jalur akun) tidak
  punya `memberships`, sehingga panel tidak bisa dibuka di MSW tanpa mengubah berkas jalur lain.
  Tata letak 320px diperiksa lewat kode (grid satu kolom, `min-w-0`, `break-all` untuk tautan/serial,
  pil saringan dalam `overflow-x-auto`).
- Ringkasan galat bertaut ala MASTER (form > 3 field) belum ada di form event. Yang ada hanya
  FormError umum plus fokus ke field pertama yang galat dari server, sama dengan pola form
  sebelumnya.
- Kepala event (EventLayout, bukan wilayah jalur ini) belum menampilkan alasan pembatalan.
  Ringkasan sudah menampilkannya.
- MICROCOPY.md belum diperbarui dengan kunci baru (di luar wilayah).

## Perbaikan temuan review (2026-10-17)

- `event.cancel2.attempts` diganti: kode bayar aktif tetap berlaku di Tripay (Tripay tidak bisa membatalkan); bila tetap dibayar, dicatat sebagai pengecualian refund (sesuai events/cancel.go dan deskripsi `EventCancelInfo.attempts_active`). Baris dampak itu diberi `warn` bila `attempts_active > 0`.
- `cancelReasonLength` sekarang meniru `normalizeCancelReason` persis: CRLF jadi LF, trim tepi, hitung rune tanpa merapatkan spasi di tengah. Mock cancel di `mocks/2b/panel-event.ts` memakai aturan yang sama.
- `WarningsPanel` diberi `role="status"` agar catatan non-blokir diumumkan pembaca layar setelah dialog ditutup. Catatan: live region yang baru dipasang bersama isinya diumumkan oleh sebagian besar pembaca layar modern; bila nanti ada laporan tidak terbaca, opsi lanjutan adalah memindahkan fokus ke judul panel.
- `eventFieldByCode` ditambah `PRICE_LOCKED -> price` dan `INVALID_DESCRIPTION -> description`. Form event (`web/src/features/panel/EventForm.tsx`) kini memberi field Deskripsi `id="ev-description"` dan `error={errors.description}` sehingga galat tampil dan fokus sampai ke textarea.
- Biome merapikan format tiga entri di blok `2b:panel-event` pada `copy/panel.ts` (hanya pembungkusan baris, teks tidak berubah).
- Tes baru: `web/src/pages/panel/panel-event-review-2b.test.tsx`.
