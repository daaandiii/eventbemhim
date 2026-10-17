# Paket D (siap produksi): siklus event dan sertifikat

Ditulis oleh agen jalur D. Sumber: `.agent/backlog/prod-readiness.json` (BL-29, BL-31, BL-50, validasi harga BL-66
bagian events), temuan asal L1-10, L6-12, L1-19, L7-03, L1-11, L3-14, serta keputusan user 17-10.
Wilayah: `backend/internal/events/**`, `backend/internal/certificate/**`, migrasi `00110_event_contact.sql`.

## Gelombang 1

### BL-29: kontak panitia per event dengan cadangan org

- Migrasi `00110_event_contact.sql`: kolom nullable `contact_name`, `contact_whatsapp`, `contact_email`, `group_link`
  di `events` dan `organizations` (tanpa default, tanpa rewrite tabel; CHECK sebagai jaring kedua).
- Paket daun baru `events/contact` (tanpa dependensi internal) berisi normalisasi dan aturan gabung, agar regview
  (data tiket, jalur E) dan mailer (Reply-To, jalur C) bisa memakainya tanpa siklus impor.
- Normalisasi: nama 2 sampai 80 karakter tanpa karakter kontrol/format; WhatsApp hanya seluler Indonesia
  (`08…`, `628…`, `+628…`, spasi/titik/tanda hubung/kurung boleh) disimpan E.164 `+628…`; email polos tanpa nama
  tampilan (net/mail, domain bertitik, maks 254); tautan grup wajib `https://` dengan host bertitik, tanpa
  kredensial, maks 300. String kosong atau null berarti dikosongkan; field absen di PATCH berarti tidak diubah.
- Aturan gabung (`contact.Resolve`): narahubung (nama, WhatsApp, email) diambil UTUH dari event bila salah satunya
  terisi, selain itu dari org. Tidak dicampur per kolom supaya nama dan nomor selalu milik orang yang sama. Tautan
  grup memakai milik event lalu milik org. `contact` bernilai null bila semuanya kosong; `whatsapp_url` =
  `https://wa.me/<nomor tanpa +>`.
- Respons `Event` (detail publik, panel, daftar panel) memuat kolom mentah milik event (untuk form panel) dan
  `contact` hasil gabung (untuk peserta). `EventSummary` (daftar publik) tidak berubah.
- Kontak org diatur lewat `GET/PUT /orgs/{orgID}/contact` (policy OrgMember, diaudit `org.contact_updated` dengan
  nama field saja). Rute ini sengaja diletakkan di paket events karena paket org/admin milik jalur lain; jalur H
  (RBAC) bisa membatasinya ke ketua.
- Audit `event.updated` mencatat nama field kontak yang berubah, tanpa nilai (PII).
- Data tiket: `regview` milik jalur E, jadi belum diubah. Tersedia `contact.Columns("e","o")` + `contact.Dest` +
  `contact.Resolve` (untuk SELECT regview) dan `contact.Load(ctx, q, eventID)` (untuk email/Reply-To).

### BL-31: pagar perubahan event setelah terbit

- Slug terkunci setelah event pernah terbit (`published_at` terisi) dan kolom slug terisi: slug berbeda ditolak
  409 `SLUG_LOCKED`. Mengirim slug yang sama tetap boleh (form panel selalu mengirim slug). Event lama tanpa slug
  (URL memakai id) boleh diberi slug karena tautan id tetap jalan.
- Tutup manual (`certificate.CloseManual`): baris event dikunci `FOR UPDATE` (satu-satunya kunci di tx itu),
  lalu `CheckManualClose`: sebelum `starts_at` selalu 409 `EVENT_NOT_STARTED`; sebelum `ends_at` klien baru wajib
  mengirim `{"confirm_early": true}`; `confirm_early: false` eksplisit 409 `EARLY_CLOSE_CONFIRMATION_REQUIRED` (detail
  memuat jadwal selesai WIB dan dampaknya). Klien yang tidak mengirim field `confirm_early` sama sekali (web live,
  `vertical-slice.sh`, alur demo) dianggap klien lama: selama masa kompatibilitas tetap boleh menutup lebih awal
  seperti sebelumnya dan audit `event.closed` mencatat `confirm: "legacy"` (selain `explicit`). Env
  `CERT_EARLY_CLOSE_STRICT=true` (default kosong/false) mengakhiri masa kompatibilitas: klien lama ikut 409.
  Alasan: aturan kompatibilitas mundur (web live tetap jalan, field baru tidak boleh wajib) dan `make dod` tidak boleh
  merah; menjadikan field wajib langsung akan memutus tombol tutup panel live dan langkah 13 e2e. Setelah `ends_at`
  body boleh kosong. Tutup otomatis tidak berubah.
- Body POST close dibaca longgar: kosong, `{}`, atau field lama (`acknowledged`, `note`) diterima dan diabaikan;
  JSON rusak atau `confirm_early` bukan boolean ditolak 400 supaya konfirmasi tidak salah baca.
- `GET .../close` (CloseInfo) bertambah `starts_at`, `can_close`, `early_close`, dan pesan pertama menjelaskan
  "belum dimulai" atau dampak penutupan lebih awal. Audit `event.closed` mencatat `early`.
- Perubahan pada event terbit (status published sebelum dan sesudah) menulis outbox di tx yang sama:
  `event.rescheduled {event_id, version}` bila `starts_at`/`ends_at` berubah pada tingkat menit (form panel
  presisi menit; selisih detik tidak dikabarkan ke peserta), `event.venue_changed {event_id, version}` bila lokasi
  berubah. `version` = versi event hasil UPDATE (RETURNING), jadi consumer bisa dedupe per versi. Simpan ulang
  form tanpa perubahan tidak mengemisi apa pun. Pembatalan (published ke cancelled, hanya bila 0 confirmed)
  mengemisi `event.cancelled {event_id}`.
- Versi tiket dinaikkan bila jendela pass bergeser: `starts_at`, `ends_at`, atau `close_grace` (sebelumnya hanya
  jadwal). Alur yang diverifikasi: `tickets.absensi_synced_version < version` diambil sweeper absensi-sync (50
  tiket per 45 dtk) -> `SyncTicket` membaca `e.starts_at - 3 jam` dan `e.ends_at + close_grace` terkini -> PUT
  pass berversi; mitra memperbarui `valid_from/valid_until` hanya bila versi masuk lebih besar (passes.go). Tes
  integrasi events menjalankan `absensisync.SweepOnce` dengan klien mitra palsu dan memeriksa versi serta jendela
  pass yang dikirim. Kunci tiket diambil sebelum event (urutan baku registrations -> payments -> tickets -> events).
- Perangkat gerbang tidak ikut bergeser (jendela ditetapkan saat dibuat; mitra menolak perangkat setelah
  `valid_until`). Setelah commit, bila akhir jendela berubah pada event terbit, handler memanggil
  `ListDevices` mitra (timeout 3 dtk, best effort) dan memberi peringatan `GATE_DEVICES_EXPIRE_EARLY` berisi jumlah
  perangkat aktif/menunggu pasang yang kedaluwarsa sebelum jadwal baru selesai. Mitra gagal dihubungi:
  `GATE_DEVICES_UNCHECKED`. Mitra belum dikonfigurasi: tanpa peringatan (gerbang tidak mungkin dibuat).

### BL-50: koreksi nama sertifikat dan terbit ulang

- `POST /orgs/{orgID}/certificates/{id}/reissue` menerima `recipient_name` opsional, divalidasi
  `registration.NormalizeCertificateName` (NFC, spasi dirapikan, 3 sampai 80 karakter, tanpa karakter kontrol);
  tidak valid = 422 `INVALID_CERTIFICATE_NAME`. Dalam satu tx: `registrations.certificate_name`,
  `certificates.recipient_name`, file PDF versi baru, audit `certificate.reissued` (detail `name_changed`, tanpa
  nilai nama), outbox `certificate.reissued`. Nomor seri dan verify_code tetap.
- Urutan kunci reissue diubah menjadi registrations -> certificates (sama dengan `Issue`) agar tidak ada siklus
  dengan penerbitan paralel.
- Respons reissue tetap memuat `certificate_id` dan `version` (dipakai `scripts/e2e/email-flows.sh`) ditambah
  `certificate` (baris panel). Field `note` di skema lama dihapus dari kontrak karena server memang tidak pernah
  menerimanya (DisallowUnknownFields).
- Endpoint baru `GET /orgs/{orgID}/events/{eventId}/certificates?needs_check&q&cursor&limit`: urut waktu terbit,
  cursor offset, `needs_check=true` memakai predikat yang sama dengan dialog tutup (`NameNeedsCheckSQL`: kosong,
  huruf kecil semua, kapital semua, satu kata, di luar 3 sampai 80). Baris memuat `recipient_name`, `account_name`
  (pembanding), status `valid|revoked|unavailable`, `name_needs_check`, `pdf_url`; tanpa verify_code dan email.
  `total_count` dan `needs_check_count` dihitung tanpa filter. Event org lain = 404. Baca daftar tidak diaudit
  (sama dengan daftar peserta).

### Validasi harga event

- Memakai fungsi jalur B (`payment.Service.CheckPrice`, BL-66): harga baru harus 0 atau di dalam rentang minimal
  satu kanal aktif; bila kanal tidak bisa dimuat (Tripay belum dikonfigurasi/gangguan), batas bawah
  `payment.FallbackMinPriceIDR` (Rp1.000). Pemanggilan dibatasi 3 dtk dan dilakukan di LUAR tx DB (PATCH:
  divalidasi sebelum tx, dipakai hanya bila harga memang berubah). Event lama dengan harga di bawah minimum tetap
  bisa disunting selama harganya tidak diubah.
- Peringatan non-blocking di respons POST/PATCH (`warnings`): `PRICE_NO_VIRTUAL_ACCOUNT` untuk harga di bawah
  Rp10.000 (`VAMinPriceIDR`), `PRICE_BELOW_MINIMUM` untuk event lama di bawah Rp1.000, serta
  `TICKET_WINDOWS_RESYNC`, `GATE_DEVICES_EXPIRE_EARLY`, `GATE_DEVICES_UNCHECKED` dari BL-31. `warnings` tidak
  muncul di respons GET.

### Kompatibilitas dan tindak lanjut

- Web live: form event tidak berubah perilakunya (slug sama diterima, field baru opsional). Tombol tutup event
  di panel live tidak mengirim body, jadi tetap jalan selama masa kompatibilitas (diaudit `legacy`). Setelah web
  mengirim `confirm_early` dari dialog konfirmasi (W-D), orkestrator boleh menyalakan `CERT_EARLY_CLOSE_STRICT=true`.
- `scripts/e2e/vertical-slice.sh` langkah 13 menutup event e2e yang berakhir +8 jam dengan body `{}`: tetap lulus di
  masa kompatibilitas. Bila mode ketat dinyalakan, langkah itu harus diubah ke `{"confirm_early":true}` (milik
  orkestrator). Alur demo (STORYBOARD langkah 6) juga tetap jalan tanpa perubahan web.
- Saran untuk absensi-sync (bukan wilayah D): binding `event.rescheduled` ke antrean absensi-sync lalu
  `ResyncEvent` akan mempercepat sinkron ulang pass dibanding menunggu sweeper.
- `certificate` kini mengimpor `registration` (NormalizeCertificateName) dan `events` mengimpor `payment`
  (CheckPrice). Keduanya bebas siklus saat ini; `registration` dan `payment` jangan mengimpor `certificate`/`events`.

## Gelombang 2/3

### BL-25: pembatalan event yang sudah punya pendaftar

Sumber: BL-25, temuan L1-05 dan L3-10, kebijakan refund user 17-10 (tiket tidak dapat di-refund atas permintaan
peserta; event yang dibatalkan penyelenggara adalah salah satu pengecualian yang DICATAT untuk diputuskan panitia).

- Endpoint baru, mengikuti pola tutup event: `GET /orgs/{orgID}/events/{eventId}/cancel` (isi dialog, tanpa kunci)
  dan `POST .../cancel` body `{reason, version?, confirm_attended?}`. Endpoint terpisah dipilih karena pembatalan
  massal tidak dapat diurungkan dan butuh field wajib; menjadikan alasan wajib di PATCH akan mematahkan tombol batal
  web yang sedang live.
- Transisi yang diizinkan: draft atau published menjadi cancelled. Draft sebelumnya ditolak INVALID_TRANSITION padahal
  web live sudah menampilkan tombol batal untuk draft.
- Alasan wajib 5 sampai 500 karakter (dirapikan: CRLF menjadi LF, spasi tepi dibuang, karakter kontrol/format
  ditolak), disimpan di kolom baru `events.cancel_reason` (migrasi 00111, nullable tanpa default, CHECK sama). Alasan
  tampil ke peserta (`Event.cancel_reason` di detail publik dan panel, bahan email jalur C), jadi dialog harus
  memberitahu panitia. Teks bebas itu TIDAK masuk audit, outbox, maupun log (sama dengan catatan refund jalur B);
  audit mencatat jumlah saja. `Event.cancelled_at` juga kini dikirim.
- Satu tx, urutan kunci baku: (1) registrasi event yang aktif ATAU punya PAID tanpa refund, `ORDER BY id`;
  (2) attempt CREATING/UNPAID belum superseded dan PAID (> 0) tanpa refund milik registrasi itu, `ORDER BY id`;
  (3) semua tiket event yang belum void, `ORDER BY id`; (4) baris event `FOR UPDATE`. Semua kunci (1) sampai (3)
  memakai `FOR NO KEY UPDATE`: tetap saling eksklusif dengan semua penulis (FOR UPDATE/UPDATE) tetapi tidak dengan
  cek FK (FOR KEY SHARE). Pencatatan kehadiran (webhook mitra, check-in manual) memegang kunci tiket lalu menyisipkan
  `attendances` yang mengecek FK ke registrasi; dengan FOR UPDATE di registrasi keduanya bisa saling menunggu.
- Celah antara kunci registrasi dan kunci event: pendaftaran baru dan PAID terlambat selalu mengunci event sebelum
  mengaktifkan registrasi, jadi setelah event terkunci cakupan tidak bisa bertambah lagi. Yang mungkin hanya aktivasi
  yang selesai SEBELUM event kita kunci; `verify` mendeteksinya (registrasi relevan atau tiket non-void di luar
  cakupan) lalu tx diulang dari awal (maks 3 kali, juga untuk deadlock 40P01). Habis: 409 `CANCEL_BUSY`. Tidak ada
  kunci yang diambil di luar urutan baku, jadi tidak pernah mengunci registrasi setelah event.
- Efek: attempt aktif ditandai `superseded_at` (tidak lagi dihitung aktif; sweeper tetap merekonsiliasi sehingga PAID
  yang tetap masuk menjadi refund `event_cancelled` lewat `ApplyProviderStatus`, sudah ada di jalur B, diverifikasi
  tes). Setiap PAID tanpa refund: `payment.CreatePendingRefund(event_cancelled)` dengan `PanelActor`; dipanggil
  setelah kunci event karena registrasi dan payment-nya sudah kita pegang (tidak ada kunci baru di luar urutan). PAID
  yang sudah punya refund (mis. bayar ganda) tidak disentuh. Registrasi pending/confirmed menjadi cancelled
  (`cancel_reason = event_cancelled`, `hold_until` NULL), termasuk peserta yang sudah hadir: event batal tidak pernah
  ditutup sehingga sertifikat tidak terbit, dan journey "hadir, menunggu sertifikat" akan menyesatkan. Catatan
  kehadiran tetap disimpan. Tiket non-void (issued maupun used) menjadi void (`void_reason = event_cancelled`), versi
  naik, outbox `ticket.revoked` per tiket (absensi-sync mencabut pass; sweeper juga mengambilnya). Event: status,
  `cancelled_at`, `cancel_reason`, versi naik, outbox `event.cancelled {event_id}`.
- Peserta yang sudah hadir: POST wajib `confirm_attended: true` (409 `ATTENDED_CONFIRMATION_REQUIRED`), pola yang sama
  dengan `confirm_early` tutup event, karena salah pilih "Batalkan" padahal maksudnya "Tutup" menghapus sertifikat
  peserta yang hadir. Refund pengecualian mereka diberi catatan "Peserta sudah tercatat hadir sebelum event dibatalkan."
  sebagai bahan keputusan panitia (tanpa data pribadi).
- Event yang sudah lewat jadwal tetap boleh dibatalkan (kasus nyata: event batal tetapi sistem baru diperbarui
  belakangan); dialog memberi peringatan agar panitia memakai Tutup event bila event tetap terlaksana.
- PATCH `status=cancelled` dipertahankan untuk web lama, tanpa alasan, dan tetap 409 `EVENT_HAS_CONFIRMED` bila ada
  peserta terkonfirmasi (perilaku dan kode lama). Efeknya kini sama dengan POST (memakai cakupan dan `applyCancel`
  yang sama), jadi attempt aktif pendaftar menunggu bayar ikut superseded. Event org lain ditolak 404 sebelum
  mengunci baris apa pun (POST dan PATCH).
- Audit: `event.cancelled` (jumlah: registrasi, terkonfirmasi, menunggu bayar, hadir, tiket, attempt, refund, total
  rupiah, status dan versi asal), `registration.cancelled` per registrasi (subject peserta, `from_status`,
  `reason = event_cancelled`, `ticket_id`, `refund_id`, `attended`) agar muncul di feed aktivitas dan view 360, serta
  `refund.created` dari jalur B. Ukuran: satu baris audit per registrasi; untuk skala event kampus (puluhan sampai
  ribuan peserta) flush audit dalam satu tx masih wajar.
- Detail publik menyembunyikan event yang dibatalkan sebelum pernah terbit (`published_at` NULL), karena status
  cancelled sebelumnya otomatis lolos filter `status <> 'draft'`.
- Kontrak untuk jalur C (email `event.cancelled`): penerima = registrasi event dengan `status = 'cancelled'` dan
  `cancel_reason = 'event_cancelled'`; alasan di `events.cancel_reason` (boleh NULL); status pengecualian refund per
  registrasi di tabel `refunds` (reason `event_cancelled`). Teks email tidak boleh menjanjikan refund; cukup
  "pembayaran Anda dicatat sebagai pengecualian dan panitia akan menghubungi Anda".
- Tidak dikerjakan di jalur D: endpoint refund manual per peserta (jalur B), email (jalur C), dialog panel (web),
  pencabutan perangkat gerbang saat batal (pass sudah dicabut; perangkat hanya akan menerima pass revoked).
- Tes: unit (`cancel_test.go`: normalisasi alasan, pagar status, ulang tx, pesan dialog tanpa janji refund, bentuk
  JSON) dan integrasi `TestBatalEventDenganPendaftar` (event berbayar dengan peserta lunas + bayar ganda lama,
  menunggu bayar, sudah hadir, dan kedaluwarsa; event gratis; draft lewat PATCH lama; PATCH lama pending saja; PAID
  setelah batal lewat `ApplyProviderStatus`; pass dicabut lewat sweeper absensi-sync; cakupan berubah memicu ulang;
  balapan batal vs callback PAID tanpa deadlock dengan hasil akhir sama; audit utuh tanpa teks alasan).

## Gelombang 3/3

### BL-51: unggah poster dan pratinjau tautan per event

Sumber: BL-51, temuan L1-13, L5-10, L1-18. Tombol Bagikan, form poster, dan tag OG statis index.html adalah bagian
web (W-D9 sampai W-D12); rute crawler di gateway milik orkestrator (snippet di ops_followups).

- Penyimpanan: tabel baru `event_posters` (migrasi 00112) berisi bytea hasil enkode ulang, satu baris per event
  (`UNIQUE event_id`), FK `(event_id, org_id)` ke events. Dipilih DB, bukan volume berkas atau object storage: server
  tunggal, backup DB yang sudah ada otomatis ikut, ukuran kecil (rendisi penuh biasanya 0,1 sampai 1 MB plus
  pratinjau maks 300 KB). Setiap unggah menghapus baris lama dan menulis baris dengan id baru, jadi isi URL
  `/api/v1/posters/{id}` tidak pernah berubah. Kolom lama `events.poster` (00020) dibiarkan tidak dipakai.
- Validasi di paket daun baru `events/poster` (tanpa dependensi baru): jenis dari magic bytes, hanya JPEG dan PNG.
  WebP dan HEIC/AVIF ditolak dengan pesan khusus karena dekodernya tidak ada di pustaka standar (golang.org/x/image
  tidak ada di go.mod); GIF, SVG (bisa berisi skrip), PDF, dan lainnya ditolak generik. Batas: 2 MB (2.097.152 byte),
  setiap sisi minimal 300 px, maksimal 8.000 px, sisi terpanjang paling banyak 4 kali sisi terpendek
  (`POSTER_ASPECT_RATIO`; menjamin rendisi pratinjau 1200 px tetap selebar minimal 300 px, syarat pratinjau besar
  WhatsApp).
- Pagar bom dekompresi: dimensi dan perkiraan memori dekode dihitung dari header SEBELUM piksel didekode. JPEG:
  faktor sampling dari SOF (bidang dibulatkan ke MCU), ditambah koefisien DCT 256 byte per blok untuk JPEG progresif
  (dekoder Go menyimpan seluruh koefisien), ditambah konversi CMYK. PNG: byte per piksel hasil dekoder Go menurut
  kedalaman bit dan jenis warna, dikali dua untuk Adam7. Anggaran 64 MB; dicek silang dengan `DecodeConfig`. Dekode
  hanya satu poster per proses (semaphore, tunggu maks 20 detik lalu 503 `POSTER_BUSY`), lalu `debug.FreeOSMemory`
  karena kontainer api dibatasi 256 MB. Terukur: puncak heap 33 MB untuk JPEG 12 MP dan 52 MB untuk PNG A4 300 dpi,
  sekitar 0,2 sampai 0,35 detik. Unggahan juga dibatasi 20 per 10 menit per pengguna (httprate).
- Enkode ulang: semua metadata terbuang (EXIF termasuk GPS, XMP, komentar, chunk teks PNG, profil ICC). Konsekuensi
  ICC: foto Display P3 bisa tampak sedikit kurang jenuh; poster desain (Canva, sRGB) tidak terpengaruh. Orientasi
  EXIF JPEG diterapkan ke piksel sebelum dibuang (foto poster dari ponsel tidak miring); eXIf PNG diabaikan karena
  peramban tidak konsisten menerapkannya. JPEG tetap JPEG (kualitas 88), PNG tetap PNG (alfa terjaga; PNG berpalet
  tanpa perubahan ukuran tetap berpalet). Sisi terpanjang dikecilkan ke 2048 px dengan box filter rata-rata luas atas
  RGBA premultiplied, dibaca baris demi baris (golang.org/x/image/draw tidak tersedia).
- Rendisi pratinjau tautan (og:image): JPEG di atas latar putih, maks 1200 px, kualitas 82/72/62 sampai maks 300 KB
  (batas WhatsApp), bila masih lebih besar diperkecil ke 800 px. Tidak di-crop ke 1,91:1 karena poster umumnya
  potret dan crop akan memotong isi.
- Penyajian: `GET /api/v1/posters/{id}` dan `/og` publik HANYA bila event terlihat publik (predikat yang sama dengan
  detail publik, kini konstanta `publicVisibleSQL`); `Cache-Control: public, max-age=31536000, immutable`, ETag dari
  SHA-256, `X-Content-Type-Options: nosniff`, Range/304 lewat `http.ServeContent`. Poster event draft tidak publik
  (misalnya poster yang memuat bintang tamu yang belum diumumkan), jadi panel memakai
  `GET /orgs/{orgId}/events/{eventId}/poster` (Bearer, `private, no-store`) dan menampilkannya lewat blob:, sama
  dengan pratinjau PDF sertifikat. URL sengaja tanpa ekstensi berkas: Cloudflare tidak meng-cache-nya di edge secara
  bawaan, sehingga DELETE langsung efektif di origin; cache edge bisa diaktifkan lewat Cache Rule (ops_followups).
- API panel: `PUT .../poster` menerima body mentah (image/jpeg, image/png, application/octet-stream) atau multipart
  (`file`/`poster`). Event dicek lebih dulu (404 org lain, 409 `EVENT_LOCKED` untuk closed/cancelled) sebelum gambar
  diproses, lalu dicek ulang di tx dengan `FOR NO KEY UPDATE` pada baris event (tidak menghalangi cek FK pendaftaran;
  tidak ada kunci lain sebelum/sesudahnya, jadi tidak menambah siklus kunci). Unggah TIDAK menaikkan versi event agar
  form edit yang sedang terbuka tidak terkena VERSION_CONFLICT. `DELETE .../poster` idempoten dan boleh untuk status
  apa pun (menurunkan poster keliru). Audit `event.poster_updated` (id poster, jenis, dimensi, ukuran, replaced) dan
  `event.poster_removed` (id poster, status event), tanpa isi berkas.
- Respons event: field baru `poster` (`EventPoster` atau null) di `EventSummary` dan `Event` (daftar dan detail
  publik, panel, respons buat/ubah). Hanya penambahan; web live mengabaikannya.
- Halaman OG: `GET /api/v1/events/{slug}/og` (slug atau UUID) merender HTML lewat html/template: og:title (judul;
  diawali "Dibatalkan: " untuk event batal), og:description (tanggal dan jam WIB lewat idfmt, tempat, harga atau
  Gratis, penyelenggara, ringkasan; event selesai/batal tanpa harga; maks 300 karakter), og:url dan canonical ke
  `/events/{slug}` (selalu slug), og:image absolut dari PUBLIC_BASE_URL beserta dimensi, twitter:card. Tanpa poster:
  logo `/brand/unipi.png` (aset statis web, 825 × 825, di bawah 300 KB; bila redesain web memindahkannya, ubah
  konstanta `ogFallbackImage`). 404 berupa HTML untuk slug tidak ada, draft, dan batal-sebelum-terbit.
  `Cache-Control: private, max-age=300` dan `Vary: User-Agent` karena di gateway URL yang sama melayani SPA untuk
  manusia; `private` mencegah cache bersama (Cloudflare) menyajikan halaman crawler ke pengunjung. CSP
  `default-src 'none'` (halaman hanya teks dan tautan). Tidak ada logika yang bergantung pada X-Forwarded-Proto
  (Cloudflare SSL Flexible tetap aman); semua URL absolut dari PUBLIC_BASE_URL.
- Daftar UA crawler (snippet gateway) hanya bot pratinjau tautan. Peramban dalam aplikasi sengaja tidak dicocokkan
  (LINE memuat "Line/", KakaoTalk "KAKAOTALK", Instagram/Facebook "Instagram"/"FBAN") agar manusia tetap mendapat SPA;
  LINE dan iMessage mengambil pratinjau dengan UA facebookexternalhit. Googlebot tidak dicocokkan (merender JS,
  menghindari cloaking).
- Urutan migrasi: 00112 bernomor di bawah 00120/00121 (jalur E) yang sudah ada di working tree. Produksi (masih di
  00070) menerapkan semuanya berurutan dalam satu deploy. DB lokal yang SUDAH menerapkan 00120/00121 akan ditolak goose
  ("missing migrations") sampai di-reset atau dijalankan dengan allow-missing (ops_followups).
- Tes: unit `events/poster` (format, batas ukuran/dimensi, bom PNG RGBA/16 bit/interlace, JPEG progresif 4:4:4,
  berkas rusak, orientasi EXIF LE/BE 2/3/6/8, metadata terbuang, alfa PNG, PNG berpalet, pengecilan, tangga pratinjau,
  box filter, semua jenis gambar dekoder, slot sibuk), unit `events` (halaman OG: deskripsi, batal, selesai, gratis,
  lintas hari, potong, escape; pembaca body mentah/multipart; pemetaan galat), dan integrasi
  `TestPosterDanHalamanOG` (unggah JPEG ber-EXIF, draft tidak publik, pratinjau panel, terbit lalu cache/nosniff/304,
  og ≤ 300 KB, poster di detail dan daftar publik, OG per slug dan UUID dengan escape, 404, ganti lewat multipart dan
  URL lama 404, penolakan berkas, isolasi org, draft batal, event batal terkunci tetapi tetap tampil dan boleh dihapus,
  OG cadangan, audit tanpa isi berkas, rantai audit utuh).

### Tindak lanjut review (lock_timeout 00110, kompatibilitas tutup lebih awal)

- 00110 kini memakai `SET LOCAL lock_timeout = '5s'` di Up dan Down seperti 00111/00112: ALTER pada events dan
  organizations gagal cepat (deploy bisa diulang) alih-alih mengantrekan semua kueri di belakang ACCESS EXCLUSIVE
  saat ada transaksi panjang (pg_dump, ekspor). 00110 belum pernah dirilis ke produksi, jadi berkasnya boleh diubah.
- Pagar tutup lebih awal diberi masa kompatibilitas (lihat BL-31 di atas) agar backend bisa dirilis sebelum web.
