# Paket B (siap produksi): pembayaran dan keuangan

Ditulis oleh agen jalur B. Sumber: `.agent/backlog/prod-readiness.json` (BL-02, BL-04, BL-11, BL-62 sampai BL-66),
temuan asal L1-02, L3-01, L3-02, L3-06, L3-13 sampai L3-16, L4-05, L5-01, serta keputusan user 17-10 (kebijakan refund).

## API untuk jalur lain (D, E, C)

### `payment.CreatePendingRefund` (berkas `backend/internal/payment/refund_api.go`)

```go
func CreatePendingRefund(ctx context.Context, tx *db.Tx, paymentID, reason, note string, a payment.Actor) (refundID string, err error)
```

- Dipanggil di dalam `db.InTx` milik pemanggil (`*db.Tx` yang sama dengan perubahan registrasi/tiket).
- `reason`: `payment.RefundReasonEventCancelled` (`event_cancelled`), `RefundReasonLatePaymentFull`,
  `RefundReasonDuplicatePayment`, atau `RefundReasonManual` (`manual`). `provider_refund` ditolak (khusus mesin status).
- `note`: opsional, maksimal 500 karakter, WAJIB untuk `manual`. Disimpan di kolom baru `refunds.reason_note`
  (migrasi 00090), tidak pernah masuk audit maupun outbox. `refunds.note` tetap catatan saat refund ditandai selesai.
- Idempoten per payment: bila refund untuk payment itu sudah ada, id lama dikembalikan tanpa audit/outbox baru
  (alasan pertama yang menang).
- Hanya untuk payment `PAID` dengan nominal > 0; selain itu `payment.ErrRefundNotPaid`.
- Galat lain: `ErrRefundPaymentNotFound` (id bukan UUID atau tidak ada), `ErrRefundReason`, `ErrRefundNote`.
- Efek: baris `refunds` (status `pending`), `payments.refund_state = 'pending'`, audit `refund.created`
  (detail: payment_id, reason, amount), outbox `refund.created {refund_id}`.
- Urutan kunci: fungsi ini mengunci registrasi lalu payment (`FOR UPDATE`). Pemanggil yang juga mengunci tiket
  atau event harus melakukannya SETELAH memanggil fungsi ini (registrations -> payments -> tickets -> events).
  Contoh pembatalan event (jalur D): kunci registrasi peserta (`ORDER BY id ... FOR UPDATE`), panggil
  `CreatePendingRefund` untuk tiap payment PAID, void tiket, baru terakhir `events ... FOR UPDATE` dan ubah status.
  Mengunci event lebih dulu lalu memanggil fungsi ini bisa deadlock dengan callback Tripay yang berjalan bersamaan.
- Fungsi ini TIDAK mengubah status registrasi/tiket dan TIDAK memeriksa org: pemanggil memastikan payment milik
  org pada URL (org lain = 404).
- Aktor: `payment.PanelActor(userID, isAdmin)` untuk aksi panel (tipe `admin` bila admin efektif, selain itu
  `user`; sumber `panel`), `payment.SystemActor("nama-job")` untuk job latar, `payment.UserActor(id)` untuk peserta.

### Event outbox yang diemisi jalur B (payload hanya ID)

| Event | Kapan | Payload |
|---|---|---|
| `payment.pending` | attempt berpindah CREATING -> UNPAID (instruksi bayar tersedia), hanya bila attempt tidak superseded dan registrasi masih `pending_payment`; lewat create maupun rekonsiliasi sweeper | `{payment_id}` |
| `payment.received` | PAID yang mengonfirmasi registrasi (normal dan `payment.late_accepted`). PAID yang berujung refund TIDAK mengemisi ini | `{payment_id}` |
| `refund.created` | refund pending baru: pembayaran ganda, PAID terlambat saat kuota penuh, PAID untuk event batal, dan `CreatePendingRefund` | `{refund_id}` |
| `refund.completed` | panitia menandai refund selesai (`mark-completed`) atau Tripay melaporkan REFUND | `{refund_id}` |

Consumer sebaiknya berbasis state (baca ulang payment/refund saat memproses); replay outbox tidak menggandakan efek
karena setiap emisi terikat pada transisi status sekali jalan.

### Validasi harga event (BL-66, untuk jalur D)

- `payment.PriceAllowed(price int64, chs []payment.Channel) bool`: fungsi murni. Benar bila harga 0 (gratis) atau
  berada di rentang minimum/maksimum minimal satu kanal. Kanal tanpa minimum memakai `payment.FallbackMinPriceIDR`
  (Rp1.000); daftar kanal kosong hanya memeriksa batas bawah itu.
- `payment.PriceBounds(chs) (lo, hi int64)`: untuk pesan galat (hi 0 = tanpa batas atas).
- `(*payment.Service).CheckPrice(ctx, price) (ok bool, lo, hi int64)`: memakai kanal yang sedang ditawarkan
  (`Channels(ctx, 0)`: allowlist atau "*", aktif). Bila Tripay belum dikonfigurasi atau gangguan, hanya batas bawah
  Rp1.000 yang diperiksa agar penyimpanan event tidak macet. Service bisa dibuat sekali saat Register paket events
  dengan `payment.NewService(d)` (cache kanal 5 menit per instans).

### Mode pembayaran (BL-11)

- `platform.PaymentMode(TRIPAY_BASE_URL)` tetap satu-satunya sumber; di paket payment lewat `Config.Mode()`.
- `payment.ModeHealth(getenv) (ok bool, detail string)` dipakai cek `payment_mode` di `ops.Health`.

## BL-04: penjaga konfigurasi Tripay saat start

- `TRIPAY_CALLBACK_VERIFY` hanya `off` atau `detail` (huruf besar/spasi dinormalkan). Nilai lain (mis. `on`,
  `details`) tidak lagi diam-diam menjadi `off`: `Config.Validate` menolaknya dan, sampai api berhenti, nilai itu
  diperlakukan sebagai `detail` (gagal tertutup).
- Kosong = `detail` bila PUBLIC_BASE_URL https publik, selain itu `off` (demo lokal dengan tripaysim tetap jalan).
- Server publik = PUBLIC_BASE_URL berskema https dan host bukan loopback (`localhost`, `*.localhost`, 127.0.0.0/8, ::1).
  Bila kredensial Tripay terisi dan verify bukan `detail`, `payment.Register` mencatat ERROR lalu panic saat
  merangkai rute: api menolak start (pola yang sama dengan rute tanpa policy). Worker tidak divalidasi karena tidak
  menerima callback dan tidak mendapat variabel ini.
- WARN saat start: mode sandbox di domain publik; mode produksi di PUBLIC_BASE_URL lokal/http (callback tidak akan
  sampai); nilai env baru yang tidak valid; allowlist IP terisi tetapi EDGE_SUBNET kosong. INFO: mode, verify, dan
  status allowlist (tanpa nilai rahasia).
- Konsekuensi deploy: `.env` server yang masih `TRIPAY_CALLBACK_VERIFY=off` akan membuat api gagal start. Ubah ke
  `detail` (atau hapus barisnya; compose memberi bawaan `detail`) SEBELUM deploy paket ini.

## BL-11: payment_mode

- GET /payments/channels berbentuk objek `{items, ...}`, jadi cukup ditambah field `payment_mode` (sandbox | production).
- Ditambah GET /api/v1/payments/mode (publik, tanpa memanggil Tripay): banner global (BL-06) butuh mode di semua
  halaman, sedangkan /payments/channels memanggil Tripay (cache 5 menit) dan menjawab 503 saat Tripay belum
  dikonfigurasi atau gangguan.
- Cek kesehatan `payment_mode`: ok berisi "mode sandbox"/"mode produksi"; degraded bila konfigurasi callback tidak
  aman atau mode sandbox dipakai di domain publik (pengingat sampai kredensial produksi dipasang).

## BL-02: nomor HP

- `customer_phone` diterima opsional di POST /registrations/{id}/payments (tidak lagi 400 INVALID_JSON).
- Kanal tanpa kewajiban HP: field diabaikan sepenuhnya (isi apa pun tidak divalidasi, tidak diteruskan).
- Kanal wajib HP (tabel `phoneRequired`, saat ini OVO): kosong = 422 PHONE_REQUIRED; format salah = 422
  INVALID_PHONE. Format diterima: 08xx, 628xx, atau +628xx dengan spasi/titik/tanda hubung, 9 sampai 13 digit dalam
  bentuk nasional; diteruskan ke Tripay dalam bentuk 08xx. Tidak disimpan di DB, log, audit, maupun outbox; pesan
  galat Tripay untuk attempt ber-HP disamarkan dari deret angka panjang sebelum masuk review_reason/log.
- Mode allowlist "*" tetap menyembunyikan kanal wajib HP sampai web menampilkan isian HP (lihat web_followups).

## BL-62: allowlist IP callback

- TRIPAY_CALLBACK_IP_ALLOWLIST kosong = semua diterima (seperti sebelumnya). Terisi = callback dari alamat di luar
  daftar dijawab 403 `success:false`, dicatat di payment_callbacks (outcome rejected, error ip_not_allowed), audit
  `payment.callback_rejected` disampel per menit.
- Pencocokan alamat penuh (IP tunggal atau CIDR), bukan potongan /24. Alamat dibaca seperti reqctx (RemoteAddr, atau
  X-Forwarded-For paling kanan yang tidak tepercaya bila RemoteAddr di EDGE_SUBNET), tetapi tanpa pemotongan.
  Logika diduplikasi di paket payment karena reqctx (milik F2) hanya menyimpan IP terpotong.
- Callback bertanda tangan valid yang ditolak karena IP dicatat ERROR dengan alamat penuh (IP server Tripay atau
  pemegang kunci); callback valid yang diproses dicatat INFO dengan alamat penuh agar operator bisa memastikan IP
  resmi Tripay sebelum mengisi allowlist. Salah konfigurasi tidak menghilangkan pembayaran: sweeper tetap
  merekonsiliasi lewat transaction/detail.
- Prasyarat aktivasi: api perlu EDGE_SUBNET (saat ini compose tidak meneruskannya ke api, sehingga alamat terbaca
  sebagai gateway) dan rantai Cloudflare -> nginx-proxy -> gateway harus meneruskan IP asli.

## BL-63: galat Tripay dan idempotency key

- Klien Tripay: 401/403 = `IsAuthError` (permanen); 429 = sementara (`IsRateLimited`, `RetryAfter` dari header).
- Create: 401/403 -> attempt CREATE_FAILED (`provider_auth_failed`), log ERROR, peserta 503 PAYMENT_UNAVAILABLE.
  429 -> dicoba ulang 2 kali (jeda 1 dtk dan 2 dtk, atau Retry-After bila lebih lama, dalam batas 15 dtk); masih 429
  -> CREATE_FAILED (`provider_rate_limited`; Tripay menolak sebelum memproses, jadi tidak ada transaksi) dan 503
  PAYMENT_BUSY + Retry-After: 30. Dipilih CREATE_FAILED, bukan CREATING, agar peserta tidak terkunci
  PAYMENT_IN_PROGRESS sampai 10 menit; bila ternyata transaksi tercipta, callback PAID untuk attempt CREATE_FAILED
  tetap diproses mesin status. 4xx lain tetap 502 PAYMENT_CREATE_FAILED ("pilih metode lain").
- Kanal/sweeper yang mendapat 401/403 juga dicatat ERROR (alert lewat log).
- Idempotency-Key yang sudah dipakai: metode berbeda atau attempt lama CREATE_FAILED -> 409 IDEMPOTENCY_KEY_REUSED;
  metode sama dan attempt sah -> 200 attempt lama (perilaku lama).

## BL-64: batas attempt, tahan kursi, rate limit

- PAYMENT_MAX_ATTEMPTS (bawaan 3, 1-20): dihitung semua attempt registrasi kecuali CREATE_FAILED. Dicek di tx1
  setelah registrasi dikunci, sebelum attempt aktif di-supersede. Metode sama dengan attempt aktif tetap dijawab 200.
  Lewat batas: 409 PAYMENT_ATTEMPTS_EXCEEDED.
- PAYMENT_MAX_HOLD_MINUTES (bawaan 180, 30-4320): attempt baru kedaluwarsa paling lambat
  created_at + MaxHold - 15 mnt; sisa waktu di bawah minimum kanal (+1 mnt toleransi jam) = 409
  PAYMENT_WINDOW_TOO_SHORT, di bawah minimum kanal terpendek (QRIS 10 mnt) = 409 PAYMENT_WINDOW_ENDED.
  extendHold juga dipotong ke created_at + MaxHold dan tidak pernah memperpendek hold yang ada. Batas keras sweeper
  (expires_at + 60 mnt saat Tripay tidak bisa dihubungi) tetap berlaku.
- Rate limit POST /registrations/{id}/payments: 10 permintaan per menit per pengguna (httprate in-memory, satu
  instans api), 429 RATE_LIMITED + Retry-After.
- Nilai env tidak valid memakai bawaan dan dilaporkan WARN saat start.

## BL-66: grup kanal, urutan, kedaluwarsa kanal tak dikenal

- `group_key` (qris | va | ewallet | retail | other) ikut di setiap kanal; kode QRIS* selalu qris, ALFAMART/ALFAMIDI/
  INDOMARET dan grup "Convenience Store" = retail.
- Mode "*": kanal ritel tetap tampil (keputusan user: gerai ritel termasuk) dan diurutkan paling akhir, setelah kanal
  lain yang tidak dikenal.
- Kanal yang tidak ada di tabel rentang kedaluwarsa memakai 60 mnt (satu-satunya nilai di dalam semua rentang resmi),
  bukan 120 mnt yang bisa ditolak Tripay.

## Tes

- Unit: `payment/prod_test.go` (guard config, warning, limit env, Register panic, ModeHealth, payment_mode kedua
  mode, group_key/urutan, PriceAllowed, normalizePhone, replay, attemptExpiry, rate limit per pengguna,
  callbackSource/allowlist), `payment/tripay/errors_test.go` (klasifikasi 401/403/429, fake 429 dan HP).
- Integrasi (`TestPaymentIntegration`): CreatePendingRefundAPI, OutboxPaymentEvents, CustomerPhone,
  ProviderErrorsAndKeyReuse, AttemptLimits, CallbackIPAllowlist, plus asersi payment.pending/received di skenario lama.

## Kebijakan refund (keputusan user 17-10)

Tiket tidak dapat di-refund atas permintaan peserta. Sistem tetap mencatat tiga pengecualian sebagai refund pending
untuk ditangani manual oleh panitia (Tripay tidak punya API refund): pembayaran ganda, pembayaran terlambat saat kuota
penuh, dan event yang dibatalkan penyelenggara. Alasan `manual` tetap tersedia untuk keputusan panitia (catatan wajib),
bukan untuk permintaan peserta. Keputusan "tidak dikembalikan" (status baru, alasan wajib, diaudit) direncanakan di
gelombang BL-45 bersama panel refund; gelombang ini belum mengubah CHECK status refunds.

# Gelombang 2/3 (BL-45 sampai BL-49)

Migrasi baru (rentang jalur B): `00091_refund_decision`, `00092_manual_payments`, `00093_ledger_payout`,
`00094_terms_consent`. Semuanya aditif untuk DB produksi berisi data: CHECK baru superset nilai lama, kolom baru
nullable tanpa default (hanya katalog), satu tabel baru, `SET LOCAL lock_timeout = '5s'` agar migrasi gagal cepat (aman
diulang) daripada mengantre di belakang transaksi panjang. Down tersedia; untuk ledger append-only, CHECK lama dipasang
`NOT VALID` agar entri payout yang sudah ada tidak menggagalkan rollback. Role app tetap tanpa UPDATE/DELETE/TRUNCATE
pada `ledger_entries` dan `audit_log`; `manual_payments` dicabut DELETE/TRUNCATE (UPDATE tetap untuk penyamaran PDP).

## BL-45: panel pengecualian refund dan persetujuan S&K

- Kebijakan 17-10 dipegang: tidak ada endpoint pembatalan/refund atas permintaan peserta dan tidak ada data rekening
  peserta. Panel hanya mengelola pengecualian yang dicatat sistem (pembayaran ganda, bayar terlambat saat kuota penuh,
  event batal, `manual`, refund dari Tripay).
- `GET /orgs/{orgID}/refunds`: tambah `reason_label`, `status_label`, `participant_email_masked` (regview.MaskEmail,
  email penuh tidak pernah dikirim), `registration_status`, `provider_ref` (referensi Tripay), `payment_provider`,
  `payment_status`, `paid_at`, `payment_total_idr` (harga + biaya layanan), `fee_customer_idr`, `fee_merchant_idr`,
  `decided_at`. Filter `status` menerima `declined`. Paginasi cursor (created_at, id) dengan bawaan 50 per halaman
  (limit 1-200, sesuai kontrak lama yang belum diimplementasikan; sebelumnya LIMIT 500 tanpa cursor) dan
  `pagination.total`. Web live yang hanya membaca `items` tetap jalan.
- `POST /orgs/{orgID}/refunds/{refundID}/decide` `{decision, method?, note}`:
  - `refunded`: sama dengan mark-completed (metode maks 50, bawaan `manual_transfer`; catatan wajib; entri ledger
    pembalik; `payments.refund_state = completed`).
  - `not_refunded`: status baru `declined` (00091), alasan wajib di `note`, tanpa entri ledger, `refund_state = declined`,
    `decided_at` diisi (CHECK 00091 mewajibkan alasan dan waktu). Nama `declined` sengaja sama dengan
    `journey.RefundDeclined` milik jalur E (tidak perlu perubahan di regview).
  - Keduanya mengemisi outbox `refund.completed {refund_id}` (consumer jalur C membaca status dari DB untuk memilih
    templat) dan diaudit (`refund.completed` / `refund.declined`, details: payment_id, registration_id, amount, decision,
    from, ledger_entry_id). Catatan, alasan, dan metode adalah teks bebas sehingga tidak masuk audit (metode yang dulu
    ikut di details audit refund.completed kini dihapus).
  - "Tidak dikembalikan" boleh diubah menjadi "dikembalikan" (banding peserta); "dikembalikan" final (409
    ALREADY_COMPLETED); declined dua kali 409 ALREADY_DECIDED.
  - Urutan kunci diubah menjadi registrasi -> payment -> refund (sama dengan mesin status Tripay dan
    CreatePendingRefund). Versi lama mengunci refund lebih dulu, berisiko deadlock dengan callback REFUND Tripay.
- `mark-completed` tetap ada sebagai bentuk lama (respons sama) dan memakai implementasi yang sama.
- OpenAPI `RefundComplete.method` maxLength 60 -> 50 (menyamakan dokumen dengan validasi server yang sudah 50).
- Persetujuan S&K: `terms_version` opsional di `POST /registrations/{id}/payments` (format `^[0-9A-Za-z.-]{1,32}$`,
  salah = 422 INVALID_TERMS_VERSION). Dicatat di `consents` purpose `terms` dengan kolom baru `document_version` dan
  `registration_id` (00094). `notice_version` (wajib, FK ke privacy_notices) diisi versi pemberitahuan privasi yang
  berlaku. Sekali per registrasi dan versi, dijaga kunci baris registrasi di tx1 (tanpa indeks unik baru). Dicatat
  setelah registrasi dikunci dan dicek pending, sehingga ikut rollback bila attempt ditolak. Audit
  `consent.terms_accepted` (bukan `consent.granted`, yang berlabel "Persetujuan privasi diberikan" di aktivitas
  peserta). `/me` (FoldConsents) mengabaikan purpose `terms`; penarikan purpose `terms` tetap 404.

## BL-46: bukti pembayaran

- `GET /payments/{id}/receipt` (pemilik registrasi; lainnya 404) dan `GET /orgs/{orgID}/payments/{paymentID}/receipt`
  (panitia org; org lain 404; diaudit `payment_receipt.viewed` fail-closed. Awalan sengaja bukan `payment.` agar tidak
  muncul di aktivitas pembayaran peserta).
- Isi: nomor bukti (= merchant_ref), org, event, nama, harga, biaya layanan, total, metode + label, sumber, merchant_ref,
  referensi Tripay, paid_at, status (`paid`, `refund_pending`, `refunded`, `refund_declined`) dan rincian pengecualian.
  Hanya PAID/REFUND; lainnya 409 RECEIPT_NOT_AVAILABLE.
- Mode per pembayaran: kolom baru `payments.sandbox` diisi saat attempt dibuat (`Cfg.Mode() == sandbox`). NULL (baris
  sebelum 00092) dibaca sandbox karena semua pembayaran sebelum paket ini memang sandbox. Bukti dari sandbox, seed, atau
  simulated selalu `valid_as_proof=false` dengan notice "bukan bukti pembayaran yang sah", sehingga pembayaran uji di
  situs live tidak menjadi bukti palsu setelah beralih ke produksi. Aturan klasifikasi satu sumber: `ledger.PayClass`
  (Go) dan `payClassSQL` (SQL), diuji unit.
- Email "Pembayaran diterima" tetap tugas jalur C (outbox `payment.received` sudah diemisi gelombang 1 dan kini juga
  untuk pembayaran manual).

## BL-47: pembayaran manual dan pendaftaran di tempat

- `POST /orgs/{orgID}/registrations/{registrationId}/manual-payment` `{method: cash|transfer, proof, note}`. Bukti
  (nomor kuitansi atau referensi transfer, 3-100) dan catatan (maks 500) wajib. Tidak ada unggah berkas (belum ada
  penyimpanan berkas di sistem), jadi bukti berupa nomor referensi.
- `payment.ConfirmManual(ctx, tx, orgID, regID, ManualPayment, Actor, now)` (diekspor untuk walk-in): kunci registrasi,
  wajib pending_payment dan berbayar, insert payments provider `manual` (method `MANUAL_CASH`/`MANUAL_TRANSFER`, PAID,
  biaya 0, sandbox=false) + `manual_payments`, ledger `ticket_income` (keterangan "Pemasukan tunai/transfer manual"),
  event dicek terakhir (`FOR SHARE`, harus published), lalu `confirmRegistration`, fungsi yang kini dipakai bersama
  oleh PAID Tripay (dipisah dari `Service.confirm` tanpa mengubah perilaku). Efeknya: tiket diminta, outbox
  `payment.received`, attempt Tripay yang masih aktif superseded (`superseded_attempts` + warning; bila tetap dibayar,
  mesin status mencatat pengecualian pembayaran ganda).
- Audit memakai aksi `payment.paid` (aktivitas peserta "Pembayaran diterima"), pembeda di aktor panitia, sumber `panel`,
  dan `details.provider = manual`. Bukti dan catatan tidak masuk audit, outbox, maupun log.
- Klik ganda aman: permintaan kedua 409 REGISTRATION_NOT_PENDING tanpa pembayaran baru. Registrasi yang sudah
  kedaluwarsa tidak dikonfirmasi lewat jalur ini (kursinya sudah lepas); panitia memakai walk-in yang mengambil kursi
  baru.
- `POST /orgs/{orgID}/events/{eventId}/walkins` di `registration/walkin.go`, dirangkai lewat
  `registration.RegisterWalkins` (satu baris di `app/wire.go`) karena `registration.go` milik jalur lain:
  - Akun: email (dinormalkan seperti auth) atau NPM bila email kosong. Dipakai bila terverifikasi atau akun tamu
    sebelumnya (`created_via = walkin`). Email terdaftar yang belum diverifikasi ditolak 409 ACCOUNT_UNVERIFIED: akun
    itu belum terbukti milik siapa, dan pembersih akun belum terverifikasi (DELETE users ... created_via = 'password')
    akan gagal satu batch penuh karena FK registrasi bila akun itu diberi registrasi. NPM ganda 409 NPM_AMBIGUOUS, NPM
    tanpa akun 422 ACCOUNT_NOT_FOUND.
  - Email baru dibuatkan akun tamu: `created_via = 'walkin'` (nilai baru di CHECK, 00092), tanpa sandi, belum
    terverifikasi, `full_name` wajib, audit `auth.register` (aktor panitia). Klaim: "Lupa kata sandi" dengan email yang
    sama. OTP reset membuktikan kepemilikan email dan sekaligus memverifikasi (perilaku auth yang sudah ada). Login
    Google ke Gmail yang sama mengambil alih akun (ActTakeover: NPM dikosongkan, consent ditarik), sesuai kebijakan auth.
  - Urutan kunci users -> registrasi aktif (`FOR UPDATE`) -> event (seats.Lock), sejalan dengan pendaftaran mandiri dan
    callback. Pendaftaran online yang masih pending dikonfirmasi lewat ConfirmManual tanpa mengunci event lebih dulu
    (200). Registrasi baru: jendela daftar online diabaikan (meja registrasi), tetapi event harus published, belum
    selesai (`EVENT_ENDED`), kuota tersisa, serta syarat NPM dan usia berlaku. Event berbayar wajib `payment`, event gratis
    menolak `payment`.
  - Versi pemberitahuan privasi dicek paling awal (`NOTICE_OUTDATED` sebelum akun tamu dibuat). Consent privasi dicatat
    atas nama peserta dengan audit `consent.granted` details `via: walkin` (panitia menyatakan peserta sudah membaca).
  - Profil hanya dilengkapi: NPM kosong diisi, `adult_confirmed_at` dicatat; nama dan NPM yang sudah ada tidak ditimpa.
  - Batas 60 permintaan per menit per panitia (httprate, sudah ada di go.mod) untuk meredam penelusuran akun.
- Pembatasan per peran (bendahara/petugas meja) menunggu BL-60. Saat ini semua endpoint baru memakai policy OrgMember
  dan tercatat di OpenAPI ("Pembatasan per peran menyusul (BL-60)").

## BL-48: ringkasan LPJ dan laporan pembayaran

- `GET /orgs/{orgID}/events/{eventId}/finance-summary`: satu potret data (REPEATABLE READ, read-only). Peserta (status,
  lunas per kelas online/sandbox/manual, gratis, hadir per metode masuk untuk registrasi confirmed, sertifikat
  terbit/dicabut), keuangan dari ledger event (pemasukan tiket dipisah online/manual/sandbox, biaya layanan peserta
  sebagai informasi, biaya Tripay, sponsor, pengeluaran, refund, pengecualian pending/declined, payout), lampiran
  entri sponsor/pengeluaran/payout (pembalikan ditandai `reversed`), `notes` (mis. pemasukan sandbox bukan uang
  sungguhan), `audit_seq` (audit_head.seq) dan `generated_at` sebagai jejak. Entri tingkat org tanpa event tidak ikut.
  `net_idr` = tiket - biaya - refund + sponsor - pengeluaran (neto kegiatan); `balance_idr` = net - payout.
- `GET /orgs/{orgID}/events/{eventId}/payments/export?format=csv|json`: semua pembayaran PAID/REFUND event. Data
  minimal (nama, sumber, metode, merchant_ref, referensi Tripay, harga, biaya layanan, total, biaya Tripay, diterima,
  waktu bayar WIB, status, jenis pengecualian; tanpa email/NPM). CSV ber-BOM + CRLF + NeutralizeCSV; JSON berisi baris
  yang sama ditambah jumlah (per kolom dan per kelas). Audit `payments.exported` fail-closed (audit gagal = 500 tanpa
  isi), maksimal 50.000 baris (422). Tidak ada baris TOTAL di CSV agar penjumlahan di spreadsheet tidak dobel.
- Ekspor ledger lama dibuat fail-closed juga (sebelumnya galat audit diabaikan); format CSV-nya tidak diubah.

## BL-49: setor ke bendahara dan rekonsiliasi

- Kind ledger `payout` (00093), arah keluar, plus kolom `funds_source` (`merchant` = saldo Tripay, `manual` = uang
  tunai/transfer panitia); CHECK mewajibkan sumber dana untuk payout. `POST /orgs/{orgID}/ledger/payout` (bawaan
  merchant), audit `ledger.payout_recorded`. Reversal (`/ledger/{id}/reverse`) kini juga untuk payout dan menyalin
  sumber dana.
- Semantik: ledger = kas yang tercatat di sistem dan belum diserahkan ke bendahara. Payout bukan biaya kegiatan; LPJ
  menghitung neto sebelum payout. Ringkasan `/ledger` (total_out, net) kini ikut berkurang oleh payout.
- `GET /orgs/{orgID}/ledger/reconciliation`: pembayaran lunas dipisah online produksi/sandbox/manual, refund
  dikembalikan per kelas, payout per sumber dana, total ledger, dan `held`: merchant = diterima merchant (harga - biaya
  Tripay) - refund pembayaran online yang dikembalikan - payout dari merchant; manual = pembayaran manual - refund
  pembayaran manual - payout manual. Asumsi tertulis: refund atas pembayaran online dibayar dari dana merchant, refund
  atas pembayaran manual dari dana manual. `checks`: pembayaran lunas tanpa ticket_income, selisih pemasukan tiket,
  biaya Tripay, refund terhadap buku kas, dan pembayaran `needs_review`. Hanya agregat.
- Tidak ditambah job worker rekonsiliasi: setiap PAID ditulis ke ledger di tx yang sama, jadi pemeriksaan sesuai
  permintaan lewat endpoint sudah cukup. Bila nanti dibutuhkan alert, `ledger.loadReconciliation` bisa dipanggil dari
  job monitor.

## Tes gelombang 2

- Unit: `ledger/ledger_test.go` (payout + sumber dana, validasi keputusan, cursor/limit, label, PayClass,
  formatRupiah, CSV laporan), `payment/finance_test.go` (normalisasi pembayaran manual, versi S&K, label metode),
  `registration/walkin_test.go` (normalisasi isian walk-in).
- Integrasi `TestPaymentIntegration`: RefundPanelDecisions, TermsConsent, ManualPaymentAndReceipts,
  FinanceReportsAndPayout. `TestWalkinIntegration` (paket registration, harness sendiri berawalan `wk`): akun tamu,
  pembersih akun tidak menghapus tamu, event berbayar/gratis, NPM, akun belum terverifikasi, pending online, kuota,
  isolasi org, event selesai, rantai audit. `TestSchemaIntegration` (up-down-up) lulus dengan migrasi 00091-00094.

# Gelombang 3/3 (BL-58, BL-65)

Migrasi baru: `00095_payment_review` (aditif). Kolom `payments.review_flagged_at`, `review_checks` (default konstan 0),
`review_resolution`, `review_resolved_at`, `review_resolved_by`, `review_note`; CHECK baru dipasang `NOT VALID` (baris lama
seluruhnya NULL, tanpa pemindaian tabel); dua indeks parsial kecil (`WHERE needs_review`, `WHERE review_resolved_at IS NOT
NULL`); backfill hanya baris `needs_review`; tabel baru `payment_reconciliations` (tanpa data pribadi, disimpan 180 hari).
`SET LOCAL lock_timeout = '5s'` seperti migrasi jalur B lainnya.

## BL-58: antrean pembayaran perlu ditinjau

Alasan tinjauan (`payments.review_reason` saat `needs_review`) dan peringkatnya (tanda terbuka tidak diganti alasan yang
lebih ringan; setara = terbaru menang): `create_amount_mismatch` 1; `provider_unreachable`, `unpaid_after_hard_limit` 2;
`reconcile_amount_diff`, `reconcile_status_diff` 3; `amount_mismatch`, `refund_without_paid`, `refund_after_attendance` 4.
Semua penulisan tanda lewat satu fungsi `flagReview` (registrasi dan payment sudah dikunci): mengembalikan "berubah" sehingga
audit hanya ditulis saat tanda atau alasannya berubah.

- **Nominal tidak cocok (`amount_mismatch`)**: ditandai sekali; audit `payment.amount_mismatch` dan outbox
  `payment.needs_review` hanya saat pertama (callback ulang, cek status peserta, dan sweeper tidak menulis lagi). Attempt
  CREATING/UNPAID dengan alasan `amount_mismatch` atau `refund_without_paid` (heldReasons) **dikecualikan dari klaim
  sweeper** (polling berhenti). Statusnya tetap UNPAID, jadi pendaftaran tetap menahan kursi sampai panitia memutuskan
  (uang peserta sudah masuk; melepas kursi dan mengirim email "kedaluwarsa" justru salah). Selama ada attempt yang ditahan,
  `POST /registrations/{id}/payments` menolak kode bayar baru dengan 409 `PAYMENT_UNDER_REVIEW` agar peserta tidak
  membayar dua kali. Peserta melihat `under_review: true` di respons pembayaran.
- **Cek ulang EXPIRED tanpa kepastian (`provider_unreachable`, `unpaid_after_hard_limit`)**: `expireHard` kini
  menjadwalkan cek ulang (next_check_at +5 mnt). `RecheckExpired` (bagian dari putaran sweeper, maks 20 per putaran,
  klaim `FOR UPDATE SKIP LOCKED` + sewa 10 mnt) menanyakan Tripay (detail, atau merchant/transactions bila reference
  kosong): PAID/REFUND diterapkan lewat `ApplyProviderStatus` (konfirmasi, diterima terlambat, atau pengecualian refund) dan
  tanda ditutup otomatis (`provider_paid`); EXPIRED/FAILED/tidak ada transaksi = tanda ditutup (`provider_expired`); UNPAID
  atau Tripay tidak bisa dihubungi = dijadwalkan lagi dengan jeda sepertiga umur sejak kedaluwarsa (5 mnt sampai 6 jam).
  Setelah 72 jam sejak `expires_at` cek ulang berhenti (`next_check_at` NULL), audit `payment_review.recheck_exhausted` dan
  outbox `payment.needs_review` sekali, lalu menunggu keputusan panitia. Konfirmasi EXPIRED dari callback atau cek status
  peserta juga menutup tanda ini.
- **Penutupan otomatis lain**: `create_amount_mismatch` selesai saat attempt kedaluwarsa (tidak pernah dibayar) atau PAID
  dengan nominal cocok; `amount_mismatch` selesai bila Tripay kemudian melaporkan PAID dengan nominal cocok. Audit
  `payment_review.resolved` (aktor sistem/peserta/panitia sesuai pemicu).
- **Daftar**: `GET /orgs/{orgID}/payments/review?state=open|resolved&event_id&limit&cursor` (panitia) dan
  `GET /admin/payments/review?org_id&...` (admin, semua org). Bentuk sama dengan panel refund (nama peserta, email
  dimasking, `pagination.next_cursor/total`), plus alasan berlabel, nominal menurut Tripay, jadwal cek ulang, keputusan, dan
  `allowed_actions`. Tidak diaudit (setara daftar refund).
- **Aksi** `POST /orgs/{orgID}/payments/{paymentID}/review {action, note}`, status Tripay selalu dibaca di luar transaksi:
  - `recheck`: throttle 30 dtk per pembayaran (kolom `last_checked_at` yang sama dengan "Cek status" peserta), diterapkan
    lewat mesin status, audit `payment_review.rechecked` (status Tripay).
  - `accept`: hanya bila Tripay melaporkan PAID saat itu (selain itu 409 `PROVIDER_NOT_PAID`, gagal tertutup). Dicatat lewat
    `recordPaid` (status PAID dengan nominal dari Tripay, ledger pemasukan = harga tiket, biaya Tripay, audit
    `payment.paid`), lalu `decidePaid` (aturan PAID biasa: konfirmasi, terlambat, atau pengecualian refund). Ledger sengaja
    tetap memakai harga tiket agar rekonsiliasi buku kas dan pembalik refund konsisten; nominal sebenarnya tersimpan di
    `payments.total_amount/amount_received` dan catatan keputusan.
  - `refund`: syarat sama dengan accept; uang dicatat lunas tanpa mengonfirmasi pendaftaran, lalu pengecualian refund
    `manual` dengan `reason_note` = catatan keputusan, diputuskan di panel refund (sesuai kebijakan 17-10: ini anomali
    sistem, bukan permintaan peserta).
  - `dismiss`: tanpa efek uang; untuk pembayaran yang belum lunas di sistem Tripay dicek dulu dan PAID = 409
    `PROVIDER_PAID` (harus accept atau refund). Tripay tidak bisa dihubungi = 503 `PROVIDER_UNAVAILABLE`.
  - Pembayaran lunas/REFUND yang ditandai hanya recheck/dismiss (409 `REVIEW_ALREADY_PAID`); non-Tripay (manual, seed,
    simulasi) 409 `REVIEW_NO_PROVIDER` untuk aksi Tripay; tidak sedang ditinjau 409 `REVIEW_NOT_OPEN`; org lain 404.
  - Catatan wajib untuk accept/refund/dismiss (maks 500, `payments.review_note`), tidak pernah masuk audit/outbox/log.
  - Audit aksi memakai awalan `payment_review.` (bukan `payment.`) agar tidak muncul sebagai aktivitas peserta, mengikuti
    preseden `payment_receipt.viewed`; perubahan uangnya sendiri tetap diaudit dengan aksi baku (`payment.paid`,
    `registration.confirmed`, `refund.created`).
- Pembatasan per peran (bendahara) menunggu BL-60; saat ini policy OrgMember seperti aksi keuangan lain.

### Email ke admin lewat outbox

- `payment.needs_review {payment_id}`: hanya saat tanda butuh keputusan manusia (`amount_mismatch`,
  `refund_without_paid`, `refund_after_attendance`, dan cek ulang 72 jam habis). Tanda yang selesai sendiri tidak
  diumumkan agar gangguan Tripay tidak membanjiri email.
- `payment.reconcile_differences {reconciliation_id}`: laporan rekonsiliasi dengan selisih.
- Routing key keduanya ditambahkan ke `mq.NotificationBindings` (hanya menambah binding, argumen antrean tidak berubah).
  Consumer notify saat ini melewatkan event tanpa handler (ack, tanpa DLQ); jalur C tinggal menambah handler + templat
  email admin (penerima ADMIN_EMAILS; baca ulang status dari DB, ringkas per jam bila perlu).

## BL-58: rekonsiliasi harian

- Job worker `payment_reconciler` (`payment.RunReconciler`, satu baris di `workerapp/wire.go`): dicek tiap 10 mnt, berjalan
  sekali sehari mulai `PAYMENT_RECONCILE_HOUR` WIB (bawaan 5; `off` = mati), diulang tiap jam bila putaran terjadwal
  terakhir gagal; advisory lock `ReconcileLockKey` (satu putaran aktif). Galat hanya dicatat, job tidak pernah menghentikan
  worker. Nonaktif bila Tripay belum dikonfigurasi.
- Putaran: `merchant/transactions?status=PAID&sort=desc` per 50 sampai melewati jendela `PAYMENT_RECONCILE_DAYS` (bawaan 3)
  dikurangi margin kedaluwarsa terpanjang 72 jam, halaman terakhir (blok pagination), atau 40 halaman (truncated). Jeda
  250 ms antarpanggilan; maks 100 transaction/detail per putaran (sisanya `unverified`, dicek putaran berikutnya). Baris
  daftar yang gagal diurai dilewati (`undecodable`) agar satu baris aneh tidak menggagalkan putaran; 404 = halaman kosong.
- Pencocokan (merchant_ref berpola `EBH-` + 32 hex; selain itu `foreign`):
  - Tripay PAID, sistem belum lunas: dipastikan lewat detail lalu `ApplyProviderStatus` (aktor `payment-reconciler`) =
    `missed_paid/applied` (atau `flagged` bila nominal tidak cocok; `held` bila sudah ditahan).
  - Keduanya lunas tetapi harga/total/biaya merchant berbeda: tanda `reconcile_amount_diff`.
  - Sistem lunas, Tripay tidak (dicek satu per satu lewat detail): tanda `reconcile_status_diff`; Tripay REFUND =
    `missed_refund/applied`. Pengecualian demo lokal: lunas dari callback simulasi tripaysim (`note` SIMULATED) dan worker
    tanpa verifikasi detail (`CallbackVerify` off, yaitu PUBLIC_BASE_URL bukan https publik) hanya `simulated_callback`
    (info), sehingga alur demo lokal tidak menghasilkan antrean palsu. Di server publik selalu ditandai.
  - merchant_ref aplikasi yang tidak ada di DB: selisih di mode produksi, info di mode sandbox (merchant sandbox dipakai
    bersama demo lokal).
  - Pembayaran yang dicocokkan di sisi lokal hanya `provider = Provider.Name()` dan tidak simulated (seed/manual tidak ikut).
- Laporan: status `ok | differences | partial | failed`, ringkasan angka, maks 500 item (tanpa data pribadi: id, org/event
  id, merchant_ref, reference, status, nominal), galat disamarkan dari deret angka. Disimpan di `payment_reconciliations`
  (180 hari), audit `payment_reconciliation.completed`, outbox `payment.reconcile_differences` bila ada selisih.
- Admin: `GET /admin/payments/reconciliations?limit` dan `POST /admin/payments/reconciliations?days` (jalankan sekarang, mis.
  sebelum event): 202 setelah kunci didapat (putaran di latar karena bisa lebih dari satu menit, di atas batas waktu proxy),
  409 `RECONCILE_RUNNING`, 503 bila Tripay belum dikonfigurasi; permintaan diaudit gagal-tertutup
  `payment_reconciliation.requested` sebelum putaran berjalan. Putaran manual tidak menggeser jadwal harian.
- Health: cek baru `payment_review` di `ops.Health` (panel Integrasi): degraded bila ada pembayaran perlu ditinjau, atau
  rekonsiliasi aktif tetapi belum pernah berjalan, lebih dari 30 jam lalu, gagal, belum lengkap, atau menemukan selisih.
- Klien Tripay: `ListTransactions` (bagian `call` dipisah dari `do` agar blok pagination terbaca), `IsNotFound`,
  `LenientTime` untuk `created_at`. Provider netral mendapat kemampuan opsional `TxnLister` (tidak mengubah interface
  Provider).

### SOP rekonsiliasi (untuk docs/ops/runbook.md)

1. Harian (otomatis 05.00 WIB): buka panel Integrasi, cek `payment_review`. Bila degraded, buka laporan terbaru
   (`GET /admin/payments/reconciliations`) dan antrean (`GET /admin/payments/review`).
2. H-1 dan pagi hari event: jalankan `POST /admin/payments/reconciliations?days=7`, tunggu laporan baru, pastikan status
   `ok` atau semua selisih sudah ditangani.
3. Per item antrean: `recheck` dulu. Nominal tidak cocok: cocokkan dengan dasbor Tripay (Transaksi > detail); bila uang
   diterima dan peserta berhak, `accept` dengan catatan; bila tidak, `refund` (masuk panel refund untuk diputuskan
   dikembalikan atau tidak). `reconcile_status_diff` (lunas di sistem, tidak di Tripay): cek dasbor; bila memang tidak ada
   dana, eskalasi ke ketua panitia sebelum peserta masuk gerbang (tiket sudah terbit), lalu `dismiss` dengan catatan
   tindakan. `provider_paid_unknown` di mode produksi: cari merchant_ref di dasbor Tripay, catat temuan di LPJ.
4. Akhir event: rekonsiliasi `days=14`, pastikan antrean kosong, lalu cocokkan `GET /orgs/{orgID}/ledger/reconciliation`
   dengan setoran merchant (SOP BL-22/BL-49) sebelum LPJ.

## BL-65: estimasi biaya dan total

- `minimum_fee`/`maximum_fee` Tripay dipetakan ke `Channel.MinFee/MaxFee`, plus penanda `MerchantFee` (fee_merchant tidak
  nol). `EstimateFee`: flat + ceil(persen) (toleransi 1e-6 agar galat float tidak menambah Rp1), minimum hanya bila
  peserta menanggung seluruh biaya kanal (fee_customer tidak nol dan fee_merchant nol), maksimum selalu batas atas.
  Fee-calculator Tripay sengaja tidak dipakai: menambah panggilan jaringan per nominal di jalur publik, sedangkan data kanal
  sudah di-cache 5 menit.
- `PaymentChannel` mendapat `fee_minimum_idr`/`fee_maximum_idr` (null = tanpa batas); `fee_customer_idr` memakai estimasi baru.
- `Payment` (respons peserta) mendapat `total_pending` (CREATING tanpa nominal dari Tripay: total belum final) dan
  `under_review`. Catatan biaya layanan, gambar QRIS, dan tombol simpan adalah pekerjaan web (web_followups).

## Perbaikan kecil

- `createWithBackoff` tidak lagi memulai percobaan ulang 429 dengan context yang sudah habis (timer dan tenggat bisa siap
  bersamaan; select memilih acak). Tes `ProviderErrorsAndKeyReuse` memberi batas create 5 dtk (Retry-After fake 2 x 1 dtk)
  agar tidak bergantung pada balapan itu.

## Tes gelombang 3

- Unit: `payment/review_test.go` (EstimateFee min/max, pemetaan kanal Tripay, total_pending/under_review, backoff, jadwal
  jatuh tempo, env jadwal, validasi aksi, allowed_actions, label, cursor/query, amountsDiffer), `tripay/list_test.go`
  (daftar terhadap fake: urutan, filter status, pagination, created_at; toleransi baris rusak, 404, 500).
- Integrasi `TestPaymentIntegration`: ReviewAmountMismatchHeld, ReviewRefundDismissGuards, RecheckExpiredBackoff,
  ReconcileDaily (fake Tripay: daftar berhalaman, `SetTotalDelta`, `Inject`). Rekonsiliasi di tes memakai nama provider
  tersendiri agar tidak menyentuh pembayaran subtes lain di Postgres bersama.
- `TestSchemaIntegration` (up-down-up) lulus dengan 00095; `TestWalkinIntegration` tetap lulus.

## Temuan reviewer gelombang 4

### Rekonsiliasi saat beralih mode Tripay (BL-58)

- `checkLocal` dan `matchProvider` kini membaca `COALESCE(payments.sandbox, true)` (NULL = baris lama = sandbox, sesuai
  00092) dan hanya memeriksa pembayaran yang dibuat di mode aktif (`ReconReport.payment_mode`). API Tripay produksi tidak
  mengenal merchant_ref sandbox, jadi tanpa saringan ini semua pembayaran sandbox lunas di jendela menjadi selisih palsu
  `status_diff`, menandai antrean tinjauan, mengirim email admin, membuat health `payment_review` degraded, dan
  menghabiskan kuota 100 cek detail per putaran.
- Baris dari mode lain yang tidak ada di daftar Tripay dilewati sebelum cek detail dan hanya dihitung di ringkasan
  baru `summary.other_mode` (tanpa item, agar laporan tidak penuh baris demo). Baris mode lain yang kebetulan muncul di
  daftar PAID Tripay dicatat sebagai item info `other_mode` tanpa tindakan (tidak diterapkan, tidak ditandai).
- OpenAPI: `PaymentReconciliationSummary.other_mode` (opsional) dan nilai enum `other_mode` pada
  `PaymentReconciliationItem.kind`. Web tidak memakai `kind` secara langsung (memakai `kind_label`).
- Tes: subtes `ReconcileDaily` menambah putaran ketiga (pembayaran sandbox NULL/true, mode produksi): tidak ada cek
  detail, tidak ada tanda, `other_mode = 5`. Putaran kedua kini menandai baris uji `sandbox = false` agar tetap menguji
  jalur produksi.

### Pendaftaran di tempat untuk akun terverifikasi (BL-47)

- Temuan benar: panitia org mana pun bisa mendaftarkan akun terverifikasi hanya dengan mengetik NPM/email, menuliskan
  consent privasi atas nama pemiliknya, dan menerima nama lengkapnya; NPM berurutan menjadi alat penelusuran.
- Keputusan (tanpa OTP email karena templat dan pengiriman email milik jalur C, dan peserta tanpa kuota data juga tidak
  bisa membaca email): akun terverifikasi hanya dipakai untuk pendaftaran aktif milik peserta sendiri di event ini
  (mencatat pembayaran tunai/transfer atas pendaftaran online, atau 409 ALREADY_REGISTERED/REGISTRATION_PENDING yang
  memang sudah terlihat di daftar peserta panitia). Tanpa pendaftaran aktif: 409 `ACCOUNT_SELF_SERVICE` tanpa nama atau
  user_id; peserta diminta mendaftar sendiri (consent diberikan pemiliknya). Akun tamu (`created_via = walkin`) tetap
  bisa dipakai lagi lewat email karena memang dibuat panitia.
- Pencarian NPM hanya menemukan akun dengan pendaftaran aktif di event ini. NPM tak dikenal dan NPM tanpa pendaftaran
  aktif menghasilkan galat yang identik (422 `ACCOUNT_NOT_FOUND`, detail sama), sehingga tidak ada oracle keberadaan NPM.
  Pemeriksaan diulang setelah kunci registrasi (balapan pembatalan) dengan galat yang sama.
- `participant_name`/`user_id` diisi hanya setelah akun lolos aturan di atas.
- Sisa risiko yang diterima: email terverifikasi menghasilkan 409 `ACCOUNT_SELF_SERVICE`, sedangkan email baru membuat
  akun tamu; ini membedakan keberadaan email (tanpa nama dan tanpa efek samping), dibatasi 60/menit per panitia, dan sama
  dengan perilaku 409 ACCOUNT_UNVERIFIED yang sudah ada. Endpoint ini belum dipakai web live, jadi perubahan perilaku
  tidak memutus klien yang berjalan.
