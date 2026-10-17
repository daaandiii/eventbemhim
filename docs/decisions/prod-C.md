# Paket C (siap produksi): email dan notifikasi

Ditulis oleh agen jalur C. Sumber: `.agent/backlog/prod-readiness.json` (BL-03, BL-05, BL-16, BL-28), temuan asal
L6-01, L6-02, L6-03, L6-04, L4-04, L4-12, OPS-06, L1-02, L1-03, L3-01, serta keputusan user 17-10.
Wilayah: `backend/internal/mailer/**`, `backend/internal/notify/**`, `backend/internal/mq/**`,
`backend/internal/workerapp/**`, `backend/cmd/worker/**`, `backend/internal/ops/flows.go`, migrasi `00100`.
Rincian teknis mailer dan RabbitMQ ada di `a2-async.md` (sudah diselaraskan).

## Gelombang 1

### BL-03: mode SMTP terbuka eksplisit

- `MAIL_SMTP_RECIPIENT_ALLOWLIST=*` berarti semua penerima (`Config.AllowAll`). `*` boleh bercampur dengan entri lain
  dan tetap berarti semua. Allowlist kosong tetap gagal-tertutup: tidak ada email SMTP yang dikirim. Domain cadangan
  RFC 2606/6761 tetap suppressed di mode terbuka.
- `MAIL_SMTP_MAX_SENDS=0` berarti tanpa batas (dicek `MaxSends > 0`). Nilai negatif atau bukan angka adalah galat
  konfigurasi. Pemanggil gagal-tertutup: notify memakai mode log, mailtest berhenti, dan health menjadi degraded.
- Gerbang gagal-tertutup kini hanya allowlist. Default compose (`MAX_SENDS` 0, allowlist kosong) tetap tidak mengirim
  apa pun. Produksi yang sekarang memakai 1 alamat dan `MAX_SENDS=2` tidak berubah perilakunya sampai operator mengisi
  `*` dan `0`.
- Mode efektif diringkas `mailer.Config.Mode()` tanpa alamat dan tanpa rahasia. `mailer.LogMode` mencatatnya sebagai WARN
  saat worker start (sekali per proses) dan saat mailtest. Panel `/admin/system/health` menampilkan pemeriksaan baru
  `email` (Edit tambah di `ops.go`). Status degraded bila mode smtp tidak bisa mengirim ke siapa pun (allowlist kosong,
  SMTP_HOST/MAIL_FROM_ADDRESS kosong) atau konfigurasi tidak valid. Detail berupa kalimat, mis. "SMTP terbuka: semua
  penerima, tanpa batas total; kuota 200 email/jam (40 dicadangkan untuk OTP), ...". Health dibaca dari env api, jadi
  api perlu menerima `MAIL_SMTP_RECIPIENT_ALLOWLIST`, `MAIL_SMTP_MAX_SENDS`, `MAIL_GLOBAL_PER_HOUR`, dan
  `MAIL_PER_RECIPIENT_24H` (dilaporkan ke orkestrator untuk compose).
- Email uji ke alamat mana pun: `docker compose exec worker /app/worker mailtest -to alamat@gmail.com` (subcommand baru
  di worker, memakai env worker yang sebenarnya). `mailer.RunMailtestArgs(ctx, args, getenv, log)` menerima `-to`;
  `RunMailtest` lama tetap ada untuk `api mailtest` (cmd/api milik F2, tinggal mengoper `args[1:]`). Alamat divalidasi
  sebelum DB/SMTP disentuh dan tidak pernah muncul di pesan galat. Jalur kirim biasa tetap berlaku (allowlist, batas,
  kuota, throttle mailtest 3/24 jam per penerima).

### BL-05: kaki email mengikuti mode pembayaran

- Sumber mode: `platform.PaymentMode(TRIPAY_BASE_URL)` (sumber yang sama dengan banner dan health). Disimpan di
  `Config.PaymentMode`, lalu diteruskan ke templat sebagai `ModeProduksi`. TRIPAY_BASE_URL kosong berarti sandbox.
- Sandbox: kalimat lama dipertahankan persis ("prototipe tugas kuliah dengan pembayaran mode sandbox").
- Produksi: "Email ini dikirim otomatis oleh {AppName} atas nama {Penyelenggara}. Jangan membalas email ini." lalu
  kontak. Penyelenggara adalah nama organisasi event (tiket, pembayaran kedaluwarsa, sertifikat) atau
  `PDP_CONTROLLER_NAME` untuk email akun. Klausa "atas nama" dilewati bila kosong atau sama dengan AppName. Kontak
  panitia: narahubung event dengan cadangan org (`events/contact.Load`, BL-29 jalur D; email, atau "WhatsApp +62..."
  bila email kosong), lalu `PDP_CONTACT_EMAIL`. Bila kontak panitia sama dengan kontak data pribadi, keduanya digabung
  menjadi satu kalimat. Kegagalan membaca kontak (mis. kolom 00110 belum ada) tidak menggagalkan email; kontak bawaan
  yang dipakai. Kontak event hanya dibaca di mode produksi.
- Keputusan refund 17-10: kalimat templat `payment_expired` "atau dana dikembalikan bila kuota sudah penuh" menjanjikan
  refund yang belum tentu disetujui panitia. Kalimat itu diganti menjadi "Bila kuota sudah penuh, pembayaran itu dicatat
  sebagai pengecualian untuk ditinjau panitia, yang akan menghubungi Anda."
- Teks MICROCOPY §20 (kaki email dan §20.6) berada di luar wilayah jalur ini, jadi dicatat sebagai tindak lanjut
  orkestrator. Pemeriksa DoD (`verify-dod.sh`) membaca konstanta `Tpl*` dari templates.go. Gelombang 1 tidak menambah
  konstanta `Tpl`; kelas memakai awalan `Class`. Templat gelombang 2/3 berada di `templates_prod.go` (lihat BL-75).

### BL-16: kuota konfigurabel, kelebihan ditunda, OTP diprioritaskan

- Env baru (default aman): `MAIL_GLOBAL_PER_HOUR` (200; 0 = tanpa kuota) dan `MAIL_PER_RECIPIENT_24H` (10; 0 = tanpa
  batas harian; lihat BL-28). Nilai dipilih di bawah limit penyedia (BL-56, langkah user).
- Kuota global dihitung dari `sent_at` jendela 1 jam. Cadangan OTP 20% (`GlobalPerHour/5`): verify/reset boleh memakai
  seluruh kuota, email lain berhenti di 80%. Cadangan tidak dibuat env agar konfigurasi tetap sedikit.
- Kuota global dan `MAIL_SMTP_MAX_SENDS` dipesan atomik dalam satu `pg_advisory_xact_lock` (kunci lama
  `EBHMAILQ`) untuk semua mode yang benar-benar mengirim (sink dan smtp). Dengan dua consumer yang berjalan paralel,
  hitung-lalu-kirim tanpa kunci bisa melampaui kuota.
- Kelebihan kuota tidak dibuang. Baris email_log berstatus `deferred` (status baru, migrasi 00100 memperluas CHECK
  tanpa mengubah baris), alasan `global_quota` atau `max_sends`, dan `Send` mengembalikan `*mailer.DeferredError`.
  notify memetakannya ke `mq.Defer(err, wait)`. Runner menyalin pesan ke antrean TTL terpendek yang ≥ wait lalu Ack.
  Tidak ada sleep (x-consumer-timeout 5 menit aman) dan `eb-attempt` tidak naik, sehingga MaxAttempts tidak termakan.
- Jeda: kuota global = sisa waktu sampai kiriman ke-(n-kuota+1) tertua keluar dari jendela. Email massal dibatasi
  1 menit sampai 1 jam. OTP maksimal 1 menit karena kode berlaku 10 menit. `max_sends` dicoba tiap jam sampai operator
  membuka batas. Antrean TTL baru: `eventbem.retry.15m` dan `eventbem.retry.1h` (tier retry lama 10s/1m/10m ikut
  dipakai sebagai jalur tunda pendek). Antrean dan binding baru saja, argumen antrean lama tidak berubah.
- Batas penundaan 24 jam (`mq.MaxDeferAge`). Setelah itu pesan masuk DLQ (terlihat di panel dan monitor DLQ).
  Requeue manual dari DLQ menghapus header `eb-defer-*` sehingga jatahnya dimulai lagi.
- Pesan tunda yang kembali setelah datanya tidak berlaku (OTP kedaluwarsa atau diganti, tiket void, pembayaran tidak
  lagi expired, sertifikat dicabut) ditutup `suppressed`/`stale` lewat `Mailer.DropDeferred`, sehingga statistik
  tidak menampilkan "ditunda" selamanya. `code_enc` OTP dipertahankan selama email masih ditunda.
- Jalur OTP dipisah: antrean utama baru `notifications-auth` (binding `auth.*`) dengan consumer sendiri
  (`notify.AuthConsumer`, handler sama). Binding lama `auth.*` di `notifications` dilepas dengan `QueueUnbind` pada
  setiap deklarasi, setelah binding baru terpasang. Di RabbitMQ 4.3.6, melepas binding yang sudah tidak ada adalah
  no-op (diuji). Pesan auth lama yang masih ada di `notifications` tetap diproses. Risiko rollback dicatat di a2-async.md.
- Metrik: `email_suppressed_total{reason}`, `email_deferred_total{reason}`, `email_throttled_total{class}`. Semua seri
  sudah ada bernilai 0 sejak start agar alert bisa memakai `increase()`. Panel alur menambah invarian
  `email_deferred_1h` (email tertunda lebih dari 1 jam).
- Bukti: `TestQuotaDefersBulkAndAllCertificatesEventuallySent` (300 sertifikat, kuota 100: 80/80/80/60 per "jam",
  OTP lolos lewat cadangan saat massal tertahan) dan `TestQuotaDeferralThroughRabbitMQ` (E2E lewat RabbitMQ:
  300 terkirim tepat sekali, eb-attempt tetap 0, DLQ kosong). `TestDeferAndAuthQueueMigration` membuktikan
  pemindahan binding, deklarasi ulang yang idempoten, dan DLQ setelah MaxDeferAge.

### BL-28: throttle per penerima per kelas

- Ember sendiri per kelas, dihitung dari `sent_at`: `verify` dan `reset` masing-masing 3/jam (selaras
  `auth.CodeSendLimit`, dikunci tes) dan `MAIL_PER_RECIPIENT_24H`/24 jam (default 10). `account_exists` dan
  `google_linked` masing-masing 1/24 jam. `mailtest` 3/24 jam.
- Dedupe harian untuk `account_exists` dan `google_linked`: `<templat>:<user_id>:<YYYYMMDD WIB>`. Register berulang
  dengan email korban pada hari yang sama tidak menambah baris email_log; esok harinya throttle 24 jam yang menahan.
  Spam register tidak lagi mengunci email reset korban.
- Indeks parsial baru (migrasi 00100): `email_log (sent_at) WHERE status='sent'` untuk kuota dan
  `(to_hash, sent_at) WHERE status='sent'` untuk throttle.
- Petunjuk "cek spam" dan "Lanjutkan dengan Google" di halaman verifikasi dikerjakan Paket A.

## Gelombang 2/3

Sumber tambahan: BL-34, BL-41, BL-42, BL-75 dan temuan asal L6-05, L6-08, L6-09, L6-13, L1-09, L1-22. Wilayah tambahan:
migrasi `00101_email_log_registration.sql`, rute baru di `notify/http.go` (diwiring di `app/wire.go`), job worker
`payment_reminder`.

### Kebijakan refund 17-10 di semua email

- Tidak ada email yang menjanjikan dana kembali di luar tiga pengecualian (pembayaran ganda, PAID terlambat saat kuota
  penuh, event dibatalkan penyelenggara), dan pengecualian pun ditulis "dicatat untuk ditinjau panitia", bukan "akan
  dikembalikan". Tidak ada email yang meminta data rekening lewat aplikasi. Tidak ada kalimat "tiket tidak dapat
  dikembalikan" di email (klausula baku Pasal 18 UU Perlindungan Konsumen; kebijakan lengkapnya di halaman kebijakan
  refund milik Paket G).

### Cakupan D3a (`make dod`)

- `verify-dod.sh` D3a membaca konstanta templat dari `templates.go` dan mewajibkan semuanya tercatat di email_log lewat
  e2e M0. Pengingat bayar, refund, dan perubahan event belum punya skenario e2e, sehingga tujuh templat baru diletakkan
  di `mailer/templates_prod.go` (nama tetap `Tpl*`). `TestD3aTemplateScope` mengunci daftar D3a agar templat tanpa e2e
  tidak masuk tanpa sengaja. `payment_pending` dan `payment_received` sebenarnya sudah ikut terpicu e2e yang ada
  (pembayaran Tripay sandbox), jadi bisa dipindah lebih dulu begitu skenario lainnya tersedia (lihat ops_followups).

### BL-75: instruksi bayar, pengingat, pembayaran diterima

- `payment.pending` -> `payment_pending`: total bayar (total_amount Tripay, cadangan harga + biaya pelanggan), nama
  metode, kode bayar/VA (baris tebal) atau QRIS (gambar inline `cid:qr-pembayaran.png` dari `qr_string`), tautan
  checkout Tripay (hanya http/https), batas waktu WIB, tautan status `/app/pendaftaran/{id}`, dan kalimat anti-penipuan.
  Berbasis state: hanya dikirim bila attempt masih UNPAID, tidak diganti attempt baru, pendaftaran masih
  `pending_payment`, dan sisa waktu minimal 2 menit; selain itu baris tertunda ditutup `stale`.
- Pengingat: job worker `payment_reminder` tiap menit memilih attempt UNPAID (bukan simulasi demo) yang kedaluwarsa
  dalam `MAIL_PAYMENT_REMINDER_MINUTES` (default 30, 0 = mati, maks 180), sisa lebih dari 5 menit, dan dibuat minimal
  10 menit lalu (QRIS 45 menit diingatkan di menit ke-15; attempt yang sangat pendek tidak diingatkan). Penanda
  `processed_messages` (`notify:payment_reminder`) di tx yang sama dengan outbox `payment.reminder_due` menjamin sekali
  per attempt, juga bila worker lebih dari satu. Saat email diproses, attempt dibaca ulang (sudah dibayar = tidak dikirim).
- `payment.received` -> `payment_received`: hanya attempt PAID yang benar-benar mengonfirmasi pendaftaran
  (`confirmed_payment_id`), terpisah dari email tiket (tiket menyusul setelah sinkron gerbang). Memuat total, metode,
  nomor referensi (merchant_ref), waktu bayar WIB, dan keterangan "transaksi uji (sandbox)" bila simulasi atau Tripay
  sandbox. Disebut "catatan pembayaran", bukan bukti sah (halaman bukti bayar milik Paket B).
- Kemungkinan email ganda dari Tripay: Tripay menerima `customer_email` peserta, dan dari kode tidak bisa dipastikan
  apakah Tripay juga mengirim instruksi (memeriksanya butuh transaksi nyata ke kotak masuk sungguhan, di luar batas
  uji). Keputusan: email instruksi kita tetap dikirim (default `MAIL_PAYMENT_PENDING=on`) karena berbahasa Indonesia,
  memakai WIB, dan bertaut ke status pendaftaran. Bila Tripay ternyata juga mengirim, operator mematikan salah satunya:
  notifikasi pelanggan di dasbor Tripay, atau `MAIL_PAYMENT_PENDING=off` (pengingat tetap berjalan). Langkah cek ada
  di ops_followups.
- Email pembayaran ikut kuota massal (80% kuota). Instruksi yang tertunda kuota sampai lewat batas bayar ditutup
  `stale`, tidak dikirim terlambat. Saat pendaftaran ramai, naikkan `MAIL_GLOBAL_PER_HOUR` sesuai limit penyedia (BL-56).

### BL-34: email refund

- Binding `refund.*` (wildcard): handler membaca status refund dari DB, sehingga keputusan "tidak dikembalikan" (status
  `declined`, migrasi 00091 Paket B) tertangani apa pun nama event keputusan yang dipakai.
- `refund.created` -> `refund_pending`, hanya untuk tiga pengecualian; alasan `manual` (keputusan panitia) dan
  `provider_refund` (Tripay) tidak mendapat email ini. Isi: nominal (`refunds.amount`), jenis pengecualian, nomor
  referensi, panitia akan meninjau lalu menghubungi, tidak perlu mengirim data rekening lewat aplikasi, peringatan
  PIN/OTP/kata sandi, dan kontak panitia (narahubung event, cadangan org; tanpa kontak: "melalui alamat email akun ini").
  Refund yang sudah diputuskan sebelum email diproses tidak lagi mendapat email "akan ditinjau".
- Keputusan -> `refund_completed`: `completed` = dikembalikan (metode berlabel, tanggal WIB, catatan panitia); status
  akhir lain = tidak dikembalikan (alasan dari `note`). Dedupe `<refund_id>:refund_decision:<status>`, jadi keputusan
  yang berubah status mendapat email baru. Tanggal memakai `completed_at`, cadangan `updated_at` (tidak bergantung
  kolom `decided_at`).
- Catatan dan alasan panitia dikirim apa adanya ke peserta (web_followups untuk panel refund).
- Event batal dengan peserta lunas: peserta menerima `event_cancelled` (pembayaran dicatat otomatis sebagai pengecualian)
  dan `refund_pending` (nominal, referensi, kontak). Dua email dipilih karena refund untuk event batal juga bisa lahir
  belakangan (PAID terlambat), dan menekan salah satunya butuh heuristik waktu yang rapuh.

### BL-42: perubahan jadwal/lokasi dan pembatalan event

- Emisi milik Paket D (`event.rescheduled`/`event.venue_changed` {event_id, version}, `event.cancelled` {event_id}).
  Consumer fan-out menulis satu outbox `notify.event_changed`/`notify.event_cancelled` per pendaftaran dalam satu tx
  dengan penanda `processed_messages`, lalu tiap email lewat antrean `notifications` (kuota dan penundaan BL-16).
- Perubahan: penerima pendaftaran `pending_payment` dan `confirmed`. Satu email per versi (`<registration_id>:
  event_changed:v<versi>`); jadwal dan lokasi yang berubah dalam satu simpan menjadi satu email. Pesan perubahan ditunda
  sampai berumur 1 menit (waktu dari UUIDv7 id outbox, `mq.Defer` ke tier 1m). Versi yang sudah tergantikan perubahan
  lebih baru dilewati, dan versi yang dikabarkan menggabungkan jenis perubahan sejak versi terakhir yang dikabarkan
  (riwayat dari outbox 7 hari dan penanda `notify:event_changed_sent`). Isi: jadwal dan tempat terbaru, "tiket dan QR
  tetap berlaku" untuk peserta bertiket, ajakan menyelesaikan pembayaran untuk yang masih pending. Event yang sudah
  batal/ditutup tidak dikabari perubahan. Nilai lama tidak ditampilkan karena payload hanya membawa versi.
- Pembatalan: penerima pendaftaran yang aktif atau dibatalkan dengan `cancel_reason = 'event_cancelled'` (pembatalan
  BL-25 untuk peserta terkonfirmasi juga tercakup); pendaftar yang mundur sendiri tidak dikabari. Varian: pending =
  "jangan membayar; bila telanjur, dicatat sebagai pengecualian", terkonfirmasi = "tiket tidak berlaku", lunas =
  "pembayaran dicatat otomatis sebagai pengecualian pengembalian dana, panitia meninjau dan menghubungi". Ditambah
  kontak panitia. Tidak ada janji "dana dikembalikan otomatis" karena Tripay tidak punya API refund.

### BL-41: pelacakan email dan kirim ulang email tiket

- Migrasi 00101: `email_log.registration_id` (nullable, tanpa FK agar tidak mengunci `registrations`), indeks parsial
  per pendaftaran dan indeks parsial `status='deferred'`. Semua email notify yang terkait pendaftaran mengisinya. Baris
  lama dicocokkan lewat dedupe_key (tiket, sertifikat, pembayaran kedaluwarsa). `user.erased` mengosongkan kaitan ini.
- `GET /orgs/{orgId}/registrations/{registrationId}/emails` (OrgMember, org lain 404): ringkasan email tiket dan
  sertifikat (`state`, label, saran, level), maksimal 100 baris email terbaru (jenis, status, alasan, alamat dimasking,
  tanda kiriman ulang), dan ketersediaan kirim ulang. Akun yang sudah dihapus: `state=erased`, tanpa riwayat. Bacaan
  tidak diaudit (sama dengan daftar peserta); pembukaan view 360 sudah diaudit Paket E.
- `POST .../emails/ticket/resend` (OrgMember): hanya tiket `issued` pada pendaftaran `confirmed`, event `published`,
  dan pass sudah terdaftar di gerbang. Ditolak 409 bila email tiket masih antre/tertunda atau alamat tidak bisa
  menerima email (domain uji, alamat tidak valid); email yang tertahan konfigurasi (allowlist, mode log, SMTP) justru
  boleh dikirim ulang setelah konfigurasi dibenahi. Batas 3 kali per tiket per 24 jam dan jeda 2 menit (429 +
  Retry-After), dihitung dari audit (indeks entity) di bawah advisory lock per tiket. Outbox `notify.ticket_resend`
  dan audit `email.ticket_resend_requested` (detail: registration_id, resend_id, count_24h; tanpa PII) dalam satu tx.
  Prefiks `email.` sengaja agar tidak muncul di aktivitas peserta. Worker mengirim templat tiket dengan penanda
  "Kirim ulang" dan dedupe baru per permintaan.
- `GET /admin/integrations/flows` menambah `email_breakdown_24h`, `email_warnings`, dan invarian `email_blocked_24h`
  (allowlist, SMTP belum lengkap, menunggu max_sends; mode log hanya dihitung saat pembayaran produksi).
  `emails_24h` lama tetap ada.
- Health `email` degraded bila pembayaran sudah produksi tetapi email masih mode log/sink, allowlist terbatas, atau
  `MAIL_SMTP_MAX_SENDS` > 0 (worker juga mencatat ERROR saat start). Pemeriksaan TCP `smtp` tidak diubah (berkas
  bersama); keduanya tampil di panel.
- Monitor `email_problem` (milik F2, Edit tambah): ikut menghitung email `deferred` yang menunggu `max_sends` atau
  tertunda lebih dari 1 jam. Label stage F2 tidak diubah karena dikunci tes F2.

### Verifikasi gelombang 2/3

- Unit: `mailer/prod_templates_test.go` (semua templat di dua mode, varian bersyarat, QRIS, kebijakan refund, cakupan
  D3a, `DescribeStatus`, `Config.Health`), `notify/prod_test.go` (payloadKey, binding, env, label, jeda tenang,
  aturan kirim ulang, ringkasan status), `ops/email_check_test.go`, `mq/mq_test.go`.
- Integrasi (testcontainers lewat `heavy.sh`): `TestProductionNotifications` (pembayaran, pengingat, refund, perubahan
  event, pembatalan event, status dan kirim ulang lewat HTTP, hapus akun), `TestNotificationRoutingThroughRabbitMQ`,
  `TestEmailBreakdownSQL` (ops), `TestEmailProblemCountsDeferred` (monitor), dan migrasi naik/turun penuh.

## Gelombang 3/3

Sumber: BL-43, BL-59 (backend), BL-74 dan temuan asal L6-06, L6-07, L6-11, L6-12, L1-09, L1-18. Wilayah tambahan:
migrasi `00102_email_sending.sql` dan `00103_announcements.sql`, rute baru di `notify/announcement_http.go` dan
`notify/unsubscribe.go` (lewat `notify.Register` yang sudah diwiring), job worker `event_reminder` dan `email_recovery`.

### BL-74: retry dan header email yang benar

- Status `sending` terpisah dari `sent` (migrasi 00102: CHECK superset, indeks parsial kuota diganti
  `(sent_at) WHERE status IN ('sent','sending')`). Slot dipesan sebagai `sending` dan baru `sent` setelah server SMTP
  menerima pesan, sehingga worker yang mati di antara pemesanan dan kirim tidak lagi mencatat email "terkirim".
  Kuota global dan `MAIL_SMTP_MAX_SENDS` ikut menghitung `sending` agar dua consumer tidak melampaui kuota.
- Pemulihan bila macet: baris `sending` lebih tua dari 3 menit dianggap macet dan pesan yang kembali (redelivery
  setelah worker restart) dikirim ulang; yang lebih baru berarti proses lain sedang mengirim, jadi pesan ditunda
  (`DeferredError` alasan `in_flight`, bukan kuota). Klaim ulang lewat UPDATE bersyarat (hanya satu pengirim). Status
  `sent` ditulis dengan `context.WithoutCancel` agar SIGTERM sesudah SMTP menerima pesan tidak memicu kirim ganda.
  Job `email_recovery` (tiap 5 menit) menutup `sending` lebih dari 15 menit menjadi `failed`/`interrupted`
  (label panel "Terputus saat dikirim"); `DropDeferred` juga menutup `sending` yang macet. Email ganda lebih baik
  daripada hilang (sesuai rekomendasi audit).
- Klasifikasi 5xx (`mailer/sendclass.go`): `IsTemp()` saja tidak cukup karena go-mail juga memberi false untuk galat
  jaringan, jadi kode 5xx diperiksa eksplisit. Hanya 5xx yang jelas khusus penerima (kode status lanjutan RFC 3463
  5.1.1/5.1.2/5.1.3/5.1.4/5.1.6/5.1.10/5.2.1 pada RCPT atau DATA) yang menjadi `suppressed`/`rejected`: tidak diulang,
  tidak masuk DLQ (keluhan audit: DLQ terisi alamat tidak valid), dan kirim ulang dari view 360 ditolak
  `EMAIL_UNDELIVERABLE`. 5xx lain (relay ditolak, pengirim ditolak 5.1.8, kuota harian penyedia, spam) bisa menimpa
  SEMUA email, jadi tidak dibuang diam-diam: `failed`/`smtp_permanent` + `mq.Permanent` (tanpa retry, langsung DLQ,
  monitor langsung beralarm, operator mengirim ulang dari panel Antrean setelah penyebabnya dibereskan). 5xx tanpa kode
  status lanjutan dianggap penolakan umum (Exim/cPanel tanpa ENHANCEDSTATUSCODES tidak bisa membedakan "550 relay not
  permitted" dari "550 no such user"). Keputusan ini sengaja konservatif: lebih baik DLQ daripada kehilangan email
  tiket karena salah konfigurasi SMTP. Galat RSET/QUIT setelah server menerima pesan diabaikan (`Msg.IsDelivered`).
- Tier retry panjang: `notifications` mendapat 6 percobaan tambahan tiap jam lewat antrean tunda `eventbem.retry.1h`
  yang sudah ada (`Consumer.LongRetries`), jadi gangguan SMTP sampai sekitar 6 jam pulih sendiri tanpa requeue manual.
  Tanpa antrean atau argumen baru. `notifications-auth` tidak (OTP berlaku 10 menit). Alarm DLQ > 0 sudah ada di
  monitor F2 (stage `dlq`, langsung dikabarkan), jadi tidak ditambah.
- HELO/EHLO dan Message-ID memakai domain `MAIL_FROM_ADDRESS` (`<32 hex acak>@<domain>`), bukan hostname kontainer.
- Reply-To: `mailer.Email.ReplyTo` (alamat polos tervalidasi `CleanAddress`; nilai tidak valid diabaikan). Sumbernya
  email kontak panitia event dengan cadangan org (`contact_email` migrasi 00110 jalur D, lewat `events/contact`).
  Bila Reply-To terpasang, kaki email berganti dari "Jangan membalas email ini." menjadi "Balasan email ini diteruskan
  ke panitia." Nama pengirim per org: "<org> via <APP_NAME>" (alamat tetap `MAIL_FROM_ADDRESS`, DMARC tidak
  terpengaruh). Keduanya hanya di mode pembayaran produksi, selaras keputusan BL-05 (sandbox tetap kalimat prototipe).
  Kontak WhatsApp saja tidak menjadi Reply-To.
- Flow invarian baru `email_sending_stuck` di `/admin/integrations/flows`; kartu peringatan email melewatkan `sending`.

### BL-43: pengingat H-1/H-0 dan lampiran .ics

- Job `event_reminder` tiap 15 menit (`MAIL_EVENT_REMINDERS`, bawaan on). Sasaran: tiket `issued` ber-`code`,
  pendaftaran `confirmed`, akun tidak dihapus, event `published`, dan pass sudah terdaftar di gerbang. Pass dijadikan
  syarat agar pengingat (yang memuat QR) tidak mendahului email tiket.
- Jendela: H-1 dimulai 24 jam sebelum mulai dan tidak dimulai lagi bila event tinggal 6 jam (H-0 yang mengingatkan);
  H-0 dimulai 3 jam sebelum dan tidak dimulai lagi 30 menit sebelum mulai. Jendela tidak bertumpuk, jadi tidak ada dua
  pengingat sekaligus. Tiket yang pass-nya baru terdaftar setelah titik pengingat tidak diingatkan untuk jenis itu,
  karena baru saja menerima email tiket berisi informasi yang sama.
- Penanda `processed_messages` (`notify:event_reminder`, `<ticket_id>:<h1|h0>`) di tx yang sama dengan outbox
  `notify.event_reminder` menjamin sekali per tiket per jenis walau worker lebih dari satu. Dedupe email persis
  `<ticket_id>:reminder_h1|h0` (sesuai backlog). Saat email diproses semuanya dibaca ulang: H-1 basi bila event tinggal
  6 jam, H-0 basi saat event dimulai. Bila jadwal dimundurkan setelah pengingat dijadwalkan, penandanya dilepas agar job
  menjadwalkan ulang tepat waktu (baris email tertunda tidak ditandai basi agar tidak memblok kiriman ulang). Batasan:
  bila jadwal berubah SETELAH pengingat terkirim, pengingat jenis yang sama tidak dikirim lagi (dedupe); peserta sudah
  menerima email perubahan jadwal beserta .ics baru.
- Templat `event_reminder`: "dimulai besok/hari ini pukul ..." dihitung dari tanggal WIB saat email diproses, rentang
  waktu, tempat, kode tiket, QR inline, saran menyiapkan QR sebelum tiba, kontak panitia, dan tautan grup peserta.
  Jalur massal antrean `notifications` (80% kuota). Untuk event besar, naikkan `MAIL_GLOBAL_PER_HOUR` sesuai limit
  penyedia (BL-56) agar H-0 tidak tertahan sampai basi.
- Lampiran `jadwal-event.ics` (RFC 5545, METHOD:PUBLISH, VTIMEZONE Asia/Jakarta, baris CRLF dilipat 75 oktet tanpa
  memotong UTF-8, escape TEXT, VALARM 1 jam) di email tiket (termasuk kiriman ulang) dan email perubahan jadwal/lokasi
  untuk pemegang tiket. UID stabil per event (`event-<event_id>@<host PUBLIC_BASE_URL>`) dan SEQUENCE = versi event - 1,
  sehingga mengimpor berkas dari email perubahan memperbarui entri lama. Kode tiket sengaja tidak dimuat (kalender bisa
  dibagikan); hanya tautan ke halaman pendaftaran. Tombol "Tambah ke kalender" di halaman event (L1-18) di luar
  wilayah jalur ini.

### BL-59: pengumuman panitia dan promosi lintas event (backend)

- Rute (OrgMember, objek org lain 404): `POST /orgs/{orgId}/events/{eventId}/announcements/preview` (tanpa efek
  samping, tanpa audit: jumlah penerima, subjek dan teks email persis dengan nama contoh, `allowed`/`code`/`reason`),
  `POST .../announcements` (202), dan `GET .../announcements` (riwayat 50 terbaru beserta statistik kiriman dari
  `email_log.announcement_id`, migrasi 00103).
- Audiens: `confirmed` (peserta terkonfirmasi), `attended` (sudah hadir), `promotion`. Subjek 3 sampai 120 karakter satu
  baris; isi 10 sampai 3000 karakter teks polos (paragraf dipisah baris kosong). Karakter kontrol dan pengubah arah teks
  (bidi) ditolak; HTML di-escape. Subjek email "Pengumuman {event}: {subjek}" atau "Info event dari {org}: {subjek}".
- Status event: peserta = terbit atau selesai (ucapan terima kasih/survei untuk yang hadir); promosi = terbit, belum
  dimulai, pendaftaran masih dibuka. Event batal ditolak karena email pembatalan dan refund sudah menangani pesertanya.
- Batas: 3 pengumuman per event per 24 jam bergulir (semua audiens) dan promosi 1 per event per 24 jam, dihitung di
  bawah advisory lock per event; 429 `ANNOUNCEMENT_LIMIT` + Retry-After. Tanpa penerima 409 `NO_RECIPIENTS` (tidak
  memakan jatah).
- Audit `event.announcement_sent`: audiens, jumlah penerima, panjang subjek/isi. Subjek dan isi tidak masuk audit,
  outbox, maupun log (bisa memuat nomor narahubung); disimpan di tabel `announcements` bersama event.
- Pengiriman: outbox `notify.announcement` -> fan-out worker dalam satu tx dengan penanda `processed_messages`, snapshot
  penerima pada `created_at` (waktu DB, bukan jam aplikasi) -> `notify.announcement_email` per penerima lewat jalur
  massal, dedupe `<announcement_id>:announcement:<user_id>`. Saat email diproses semuanya dibaca ulang: peserta yang
  membatalkan, akun yang dihapus, event yang batal, dan consent yang ditarik tidak dikirimi. Pengumuman peserta
  terhubung ke `registration_id` (terlihat di view 360).
- Promosi lintas event hanya untuk akun terverifikasi yang consent promotion terbarunya masih granted DAN grant-nya
  mencakup penyelenggara ini: consent tingkat akun (daftar akun, teks "BEM dan HIMA UNIPI", `event_id` NULL) mencakup
  semua penyelenggara; consent saat mendaftar event mencakup penyelenggara event itu saja (teks
  `consent.promo` "dari {penyelenggara}"). Penarikan apa pun membatalkan semua grant sebelumnya. Peserta yang sudah
  terdaftar aktif di event itu tidak dipromosikan. Kelas throttle `event_promotion` 2 per penerima per 24 jam, dan
  promosi hanya memakai separuh kuota global agar blast promosi tidak menghabiskan slot email tiket dan pembayaran.
- Setiap email promosi memuat header List-Unsubscribe (https = one-click RFC 8058 + List-Unsubscribe-Post) ke
  `POST /api/v1/email/unsubscribe/{token}` (publik), serta tautan halaman `/berhenti-langganan/{token}` dan Profil di
  badan email. Token = base64url(versi, user_id, HMAC-SHA256 16 byte; kunci turunan AUTH_CODE_KEY), tanpa masa berlaku
  dan tanpa PII. POST menarik consent promotion (baris `consents` granted=false, append-only, audit `consent.withdrawn`
  via email_unsubscribe), idempoten; GET hanya status (aman dari pemindai tautan, tidak mengubah apa pun). Halaman web
  tidak bisa dirender dari API karena CSP `/api/` (`form-action 'none'`), jadi halaman konfirmasi adalah tindak lanjut
  web; selama belum ada, header one-click dan tautan Profil sudah berfungsi. Tanpa AUTH_CODE_KEY worker tidak
  mengirim promosi (tanpa tautan berhenti berlangganan) dan rute berhenti berlangganan menjawab 503.
- UI panel (formulir, pratinjau, riwayat) dan halaman berhenti berlangganan: web_followups.

### Verifikasi gelombang 3/3

- Unit: `mailer/ics_test.go` (format, lipatan 75 oktet, UTF-8, escape), `mailer/transport_test.go` (server SMTP palsu
  `mailer/smtptest`: HELO, Message-ID, Reply-To, nama pengirim, List-Unsubscribe, lampiran, dan 10 skenario
  klasifikasi 4xx/5xx dengan galat go-mail asli), `mailer/wave3_templates_test.go`, `notify/wave3_test.go`,
  `mq/mq_test.go` (`DecideFor`), `ops/email_check_test.go`.
- Integrasi (`heavy.sh`): `TestWave3Notifications` (pengingat H-1/H-0 beserta jendela, penanda, basi, jadwal mundur;
  lampiran .ics tiket dan perubahan; pengumuman peserta/promosi lewat HTTP, fan-out, consent, batas, statistik,
  berhenti berlangganan one-click, Reply-To produksi), `TestMailerSendingAndSMTPFailures` (status sending, in_flight,
  macet, pemulihan, kuota menghitung sending, 5xx rejected/permanen, 4xx), `TestRunnerLongRetries` (RabbitMQ 4.3.6:
  3 retry singkat + 2 lewat antrean 1h lalu DLQ, galat permanen langsung DLQ), `TestTicketEmailFooterFollowsPaymentMode`
  (Reply-To/nama pengirim produksi, sandbox tanpa), dan migrasi naik/turun penuh.

## Perbaikan temuan reviewer (gelombang 3/3)

### Baris email_log deferred yang tidak pernah ditutup (BL-16/BL-41)

- Temuan terverifikasi: satu-satunya penutup baris `deferred` adalah `DropDeferred`, sementara tahap monitor
  `email_problem` dan invarian `email_deferred_1h` menghitung baris deferred tanpa batas umur. Sumber baris yatim:
  mailtest (kunci unik per jalankan), kunci harian account_exists/google_linked yang dihitung dari waktu pemrosesan,
  jalur keluar awal tanpa `dropStale`, pengingat yang jadwalnya dimundurkan, dan pesan yang masuk DLQ setelah
  `mq.MaxDeferAge`.
- Perbaikan:
  1. account_exists/google_linked memakai tanggal WIB dari waktu UUIDv7 id pesan (`msgDay`, sama seperti
     `settleWait`), jadi pesan yang ditunda melewati tengah malam kembali dengan kunci yang sama. Id tanpa waktu
     UUIDv7 memakai waktu sekarang (perilaku lama).
  2. Jalur keluar awal (akun dihapus atau tidak ada, identitas Google hilang, sertifikat terbit tidak ditemukan)
     memanggil `dropStale`. Sertifikat terbit ulang yang hilang tidak bisa disusun kuncinya (versi tidak diketahui);
     barisnya ditutup jaring pengaman nomor 5.
  3. mailtest menutup baris deferred-nya (`DropDeferred`, suppressed/stale) sebelum melapor "ditunda".
  4. Pengingat yang jadwalnya dimundurkan MENGHAPUS baris deferred-nya (email belum pernah terkirim), tidak memakai
     `DropDeferred`: baris suppressed dianggap duplikat oleh `Send`, sehingga pengingat yang dijadwalkan ulang
     dengan kunci yang sama tidak akan terkirim.
  5. Jaring pengaman: job pemulihan email (`RunEmailRecovery`, tiap 5 menit) juga memanggil
     `mailer.ExpireDeferred` untuk baris deferred lebih tua dari `notify.DeferredExpireAfter` (= `mq.MaxDeferAge`
     + 1 jam = 25 jam), menjadi `failed/defer_expired` (label panel "Penundaan melewati batas", peringatan). Pesan
     yang dikirim ulang dari DLQ tetap terkirim karena `failed` bukan duplikat.
  6. Tahap monitor `email_problem` diberi batas atas 26 jam untuk klausa deferred agar baris yang tertinggal (bila
     job pemulihan gagal) tidak memicu alarm berulang tiap 30 menit sampai retensi 90 hari. Invarian ops
     `email_deferred_1h` sengaja tetap tanpa batas atas: baris di atas 25 jam berarti job pemulihan gagal.
- Tes regresi: `TestAccountExistsDeferredAcrossMidnightReusesKey`, `TestAccountExistsErasedClosesDeferred`,
  `TestExpireDeferred`, `TestMailtestDeferredClosesRow` (notify, integrasi), tambahan di `TestWave3Notifications`
  (jadwal mundur menghapus baris deferred), `TestEmailProblemCountsDeferred` (monitor, batas 26 jam),
  `TestMsgDayFromMessageTime` (unit).

### Tautan berhenti berlangganan di badan email promosi (BL-59)

- Temuan terverifikasi: web belum punya rute `/berhenti-langganan/<token>`, jadi tautan di badan email berujung
  halaman tidak ditemukan. Halaman tidak bisa dirender dari API (CSP `/api/` `form-action 'none'`, gateway milik
  orkestrator).
- Perbaikan: konstanta `notify.UnsubscribePageReady = false`. Selama false, `URLBerhenti` tidak diisi dan templat
  `event_promotion` menampilkan arahan ke halaman Profil ("Tarik persetujuan" pada email informasi event, sudah ada
  di web) alih-alih tautan 404. Header List-Unsubscribe one-click ke API tetap dikirim. Saat halaman web rilis,
  ubah konstanta ke true (tes integrasi mengikuti nilainya).

### Variabel env yang tidak diteruskan ke kontainer

- Temuan benar tetapi di luar wilayah jalur C (docker-compose.yml milik orkestrator/F2). Dilaporkan di `env_vars`:
  worker butuh MAIL_GLOBAL_PER_HOUR, MAIL_PER_RECIPIENT_24H, MAIL_PAYMENT_PENDING, MAIL_PAYMENT_REMINDER_MINUTES,
  MAIL_EVENT_REMINDERS; api butuh MAIL_SMTP_RECIPIENT_ALLOWLIST, MAIL_SMTP_MAX_SENDS, MAIL_GLOBAL_PER_HOUR,
  MAIL_PER_RECIPIENT_24H (cek kesehatan `email` membaca ConfigFromEnv dari env api); layanan mailtest butuh variabel
  kuota yang sama serta TRIPAY_BASE_URL dan PDP_*. Sampai itu ditambahkan, klaim "dapat diatur lewat env" belum
  berlaku di deploy compose.
