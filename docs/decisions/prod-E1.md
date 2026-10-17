# Jalur E1 (siap produksi): peserta dan kehadiran, backend

Ditulis oleh agen jalur E1. Sumber: `.agent/backlog/prod-readiness.json` (BL-17, BL-18, BL-44), temuan asal L1-06,
L5-02, L1-07, L7-04, OPS-04, L3-07, serta keputusan user 17-10 (kebijakan refund).

Berkas: `backend/internal/registration/{panel.go, export.go, registration.go, timeline.go}`,
`backend/internal/registration/regview/regview.go`, `backend/internal/registration/journey/journey.go`,
migrasi `backend/migrations/00120_refunds_registration_idx.sql` dan `00121_registration_npm_required.sql`, serta
`backend/api/openapi.yaml` (tambahan saja).

## BL-17: filter kehadiran dan pencarian di server

- `GET /orgs/{orgID}/events/{eventId}/participants` menerima `attendance=none|present`. Filter dijalankan di SQL
  sebelum paginasi keyset, jadi hasilnya tidak terbatas pada 50 pendaftar terbaru. Definisi hadir sama dengan journey
  `checked_in`: ada baris `attendances` atau tiket berstatus `used`. Nilai lain dijawab 400 `INVALID_QUERY`, dan
  `regview.Load` menolak nilai tak dikenal (fail-closed: tidak pernah diam-diam mengembalikan daftar tanpa filter).
- `q` tetap mencari nama/email sebagian (ILIKE, wildcard di-escape) dan kini juga kode tiket 8 karakter. Kode
  dinormalkan seperti mitra absensi (huruf besar, buang spasi/tanda hubung, O jadi 0, I/L jadi 1) lalu dicocokkan
  utuh. Kode sebagian sengaja tidak dicocokkan agar kotak cari tidak bisa dipakai menebak kode tiket.
- `ParticipantRow` tetap tanpa `short_code`: kode tiket hanya keluar di `TicketQR` (pemilik) dan ekspor yang diaudit.
- Check-in manual tetap lewat `POST .../attendances/manual`. Peserta confirmed yang tiketnya belum terbit ikut muncul
  di `attendance=none`, tetapi check-in akan dijawab 409 `NOT_ELIGIBLE`. UI perlu menonaktifkan tombolnya (lihat tindak
  lanjut web).
- Tes integrasi memakai 60 peserta bertiket ditambah 1 kedaluwarsa: paginasi 50+11 tanpa duplikat, filter none/present
  lintas halaman dengan limit kecil, pencarian peserta paling awal (di luar 50 terbaru) lewat nama, email, dan kode
  tiket berformat bebas, serta org lain yang mendapat 404.

## BL-18: ekspor daftar peserta dan kehadiran

- `GET /orgs/{orgID}/events/{eventId}/participants/export?status=&attended=true|false&format=csv|json`, policy
  OrgMember. Event milik org lain menghasilkan 404. Pembatasan per peran (sekretaris/ketua) menyusul BL-60.
- Kolom CSV: No, Nama di sertifikat (fallback nama akun), NPM (hanya bila wajib), Status, Kode tiket, Metode bayar,
  Waktu daftar (WIB), Hadir, Waktu hadir (WIB), Metode masuk, Nomor sertifikat. Baris diurutkan menurut nama agar
  daftar kertas di gerbang mudah dicari. Kolom "Hadir" (Ya/Tidak) ditambahkan supaya mudah difilter di spreadsheet.
- Kebijakan NPM: kolom NPM hanya ada bila event saat ekspor `requires_npm`, dan per baris NPM lengkap hanya terisi
  untuk pendaftaran yang dibuat saat event mewajibkan NPM (`registrations.npm_required`, lihat bagian perbaikan di
  bawah), karena NPM dikumpulkan untuk tujuan event itu. Untuk event lain kolom NPM tidak dibuat sama sekali (bukan
  kolom kosong), dan `users.npm` yang diisi untuk event atau org lain tidak dipakai. Data minimal: tanpa email; kode
  tiket hanya untuk tiket `issued`/`used` (tiket void tidak dicetak).
  Peserta yang akunnya sudah dihapus (UU PDP) tetap dihitung sebagai baris "Pengguna terhapus" untuk rekap LPJ,
  tetapi tanpa NPM dan tanpa kode tiket.
- Format: CSV diawali BOM UTF-8 dengan baris CRLF, `Content-Disposition: attachment`, `no-store`, dan `nosniff`.
  Semua sel teks dinetralkan dengan `ledger.NeutralizeCSV`. Pemisah tetap koma (RFC 4180, sama dengan ekspor kas).
  Catatan: Excel dengan regional Indonesia memakai titik koma sebagai pemisah daftar, jadi pengguna perlu membuka
  lewat Data > Dari Teks/CSV (Google Sheets langsung terbaca).
- `format=json` mengembalikan baris yang sama (`ParticipantExport`) sebagai sumber tampilan cetak daftar hadir di web,
  dengan audit yang sama.
- Fail-closed: baris dibaca lebih dulu, lalu audit `participants.exported` ditulis di transaksi tersendiri, dan baru
  setelah itu respons dikirim. Bila audit gagal, respons 500 tanpa isi. Details audit hanya berisi rows, format, status,
  attended, npm_included, dan npm_rows (tanpa PII). Diuji dengan router yang DB-nya tanpa rantai audit.
- Batas 50.000 baris (422 `EXPORT_TOO_LARGE`, minta filter) untuk menjaga memori API. Kapasitas event maksimal
  100.000, tetapi event BEM/HIM jauh di bawah batas ini.
- Nama parameter mengikuti backlog: daftar memakai `attendance=none|present`, ekspor memakai `attended=true|false`.
- Ekspor ini menambah tujuan pemrosesan "administrasi dan LPJ kegiatan". Dokumen PDP (ROPA/DPIA/halaman privasi)
  milik jalur G perlu diperbarui (lihat catatan).

## BL-18 (perbaikan temuan reviewer): NPM saat requires_npm dinyalakan belakangan

- Masalah (terverifikasi dari kode): `requires_npm` bisa dinyalakan lewat PATCH event kapan saja tanpa cek pendaftar,
  sedangkan ekspor membaca `users.npm` (data profil lintas event) hanya berdasarkan nilai `requires_npm` saat ekspor.
  Peserta yang mendaftar ketika NPM belum wajib, tetapi punya NPM di profil dari keperluan lain, ikut terekspor
  dengan NPM lengkap. Sebelumnya panitia hanya melihat NPM tersamar di view 360.
- Perbaikan: kolom baru `registrations.npm_required boolean NOT NULL DEFAULT false` (migrasi 00121). Kolom ini diisi
  saat `POST /events/{eventId}/registrations` dari baris event yang sudah dikunci, yaitu nilai yang sama dengan yang
  dipakai cek `NPM_REQUIRED`, dan dicatat juga di details audit `registration.created`. Ekspor memilih NPM di SQL
  dengan `includeNPM AND r.npm_required AND u.erased_at IS NULL`, jadi NPM baris lain tidak pernah keluar dari DB.
  Kolom NPM tetap mengikuti `requires_npm` saat ekspor: bila dimatikan kolomnya hilang, dan bila dinyalakan lagi hanya
  pendaftar bertanda yang terisi. Pendaftar yang lebih dulu ada tetap kosong. Audit `participants.exported` kini juga
  mencatat `npm_rows` (jumlah baris yang membawa NPM, tanpa nilainya).
- Dipilih penanda per pendaftaran, bukan salinan NPM per pendaftaran. Penanda tidak menambah salinan PII (hapus akun
  menurut UU PDP cukup mengosongkan `users.npm`), dan koreksi NPM oleh peserta di profil tetap terbaca. Alternatif
  menolak perubahan `requires_npm` dari false ke true saat sudah ada pendaftar tidak dipilih. Alternatif itu ada di
  paket events (jalur lain), tidak membereskan data lama, dan menghalangi panitia yang memang perlu NPM dari pendaftar
  berikutnya.
- Backfill pendaftaran lama di migrasi dibuat konservatif dan hanya memakai bukti audit. Nilai true hanya bila event
  kini `requires_npm` DAN tidak ada audit event yang `details.fields`-nya memuat `requires_npm` dengan seq setelah
  audit `registration.created` pendaftaran itu. Alasannya: pendaftaran dan PATCH event sama-sama mengunci baris event
  (`seats.Lock` / `loadOrgEvent ... FOR UPDATE`), lalu audit ditulis tepat sebelum COMMIT sambil memegang kunci itu,
  jadi urutan seq audit sama dengan urutan keduanya. Format audit ini (`fields`) sudah ada sejak commit backend
  pertama. Pendaftaran tanpa audit `registration.created` (seed atau impor) dan kasus nyala-mati-nyala setelah
  mendaftar tetap false. Akibatnya NPM-nya tidak terekspor, dan panitia masih bisa melihat NPM tersamar di view 360.
- Celah saat deploy: pendaftaran yang dibuat API lama di antara selesainya migrasi dan start API baru (beberapa
  detik) bernilai false. Ini gagal-tertutup karena NPM tidak terekspor, tidak bocor.
- Tes: subtes integrasi "NPM hanya dari pendaftaran saat event mewajibkan NPM" mereproduksi skenario reviewer lewat
  API asli (daftar, PATCH nyala, daftar lagi dengan NPM form dan NPM profil, PATCH mati, PATCH nyala lagi; CSV dan
  JSON). `TestNPMRequiredBackfillIntegration` membuat data lewat API asli, menjalankan Down lalu Up migrasi 00121
  dengan goose (`ApplyVersion`), lalu memeriksa hasil backfill dan ekspornya.
- Temuan lanjutan (terverifikasi, ditunda ke pemilik `walkin.go`): INSERT walk-in
  (`backend/internal/registration/walkin.go`, sekitar baris 415) belum mengisi `npm_required`, padahal walk-in
  mengecek `NPM_REQUIRED` dari baris event yang sama. Walk-in setelah deploy jadi selalu false, dan NPM-nya tidak
  terekspor (gagal-tertutup, tidak bocor). Walk-in sebelum deploy justru true lewat backfill. Berkas itu milik jalur B,
  jadi perbaikannya tidak dikerjakan di sini. Perbaikan yang diminta: tambahkan kolom `npm_required` dengan nilai
  `ev.RequiresNPM` ke INSERT walk-in, tambahkan `"npm_required": ev.RequiresNPM` ke details audit
  `registration.created` walk-in, dan tambahkan tes integrasi (walk-in pada event requires_npm, lalu ekspor membawa
  NPM). Trigger DB di migrasi jalur ini sengaja tidak dipakai. Trigger menyembunyikan perilaku dari kode Go dan
  mengubah hasil INSERT langsung di tes yang sudah ada.

## BL-44: status refund di regview dan journey

- `Registration.refunds` (array, selalu ada, urut `created_at`) memuat setiap kasus di tabel `refunds` untuk
  registrasi itu: id, payment_id, merchant_ref, status, reason, amount_idr (nominal kasus), payment_total_idr (total
  yang dibayar termasuk biaya layanan), created_at, dan completed_at. Catatan internal panitia (`note`, `method`,
  `reason_note`) tidak dikirim ke peserta. Field ini ikut di `/me/registrations`, view 360, `/me/export`, dan respons
  create/cancel. Di OpenAPI field ini opsional agar tipe web lama tetap kompatibel.
- Journey (fungsi murni) menerima ringkasan `Reg.Refund` (`journey.SummarizeRefunds`). Pending menang. Status akhir
  selain completed dianggap "tidak dikembalikan" (`declined`), sehingga status keputusan baru dari panel refund jalur B
  (BL-45) langsung terpetakan tanpa perubahan di sini.
- Registrasi `expired`, atau `cancelled` yang bukan karena event batal, dan punya kasus refund mendapat reason
  `refund_pending` / `refund_completed` / `refund_declined`. Untuk pending dan declined, next_action `none`: tidak ada
  ajakan "Daftar lagi" agar peserta yang uangnya sudah masuk tidak membayar dua kali. Untuk completed berlaku aturan
  daftar ulang biasa (dana sudah kembali).
- Registrasi yang dibatalkan karena event batal tetap ber-reason `event_cancelled`. Web live menampilkan salinan
  "event dibatalkan" dari reason ini, jadi mengubahnya akan memundurkan tampilan. Status refund-nya dibaca dari
  `refunds`.
- Registrasi confirmed tetap ber-journey normal. Pembayaran ganda terlihat sebagai entri `duplicate_payment` di
  `refunds` (kartu info di web).
- Kompatibilitas web live: `refund_pending` sudah dikenali web (varian `expired_refund` tanpa CTA "Daftar lagi").
  `refund_completed` dan `refund_declined` jatuh ke tampilan expired biasa sampai web diperbarui. Salinan web sekarang
  ("Panitia akan mengembalikan dana Anda") masih menjanjikan refund dan perlu diganti (tindak lanjut web).
- Aktivitas peserta (`/me/activity`) kini memuat aksi `refund.*` dengan judul "Kasus pengembalian dana dicatat" dan
  "Dana sudah dikembalikan". Ekspor panitia (`participants.exported`) tidak masuk aktivitas peserta.
- Migrasi 00120 menambah indeks `refunds (registration_id, created_at)` untuk subquery LATERAL read model. Tabel
  refunds kecil, jadi kuncinya sesaat. Up memakai `IF NOT EXISTS` dan Down memakai `IF EXISTS`.
- Perluasan tes PaidAfterExpired ditaruh di paket registration (`participants_integration_test.go`), bukan di
  `payment_integration_test.go` milik jalur B. Tes ini memakai mesin status payment yang asli
  (`payment.Service.ApplyProviderStatus`) untuk empat skenario: PAID terlambat saat kuota penuh (journey
  `refund_pending` lalu `refund_completed`, viewer di detail event), pembayaran ganda pada registrasi confirmed (info
  di regview, 360, dan aktivitas), batal sendiri lalu bayar terlambat, serta event dibatalkan (tetap `event_cancelled`).
