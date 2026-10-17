# prod-a: akun, pagar demo, data dasar (paket siap-produksi, jalur A)

Keputusan desain ringkas untuk item jalur A. Sumber: `.agent/backlog/prod-readiness.json`
(BL-01, BL-13) dan temuan L1-01, L4-01, L7-01, OPS-02, L3-11, L4-13, L7-02.

## BL-01: pemberitahuan privasi dibuat migrasi, bukan seed

- **Migrasi `00080_privacy_notice.sql`** meng-upsert baris versi `1.0` dengan
  `INSERT ... ON CONFLICT (version) DO NOTHING`. Nilainya sama persis dengan baris yang dulu
  ditulis seed: versi `1.0` (= `web/src/config.ts` `privacyNotice.version`), sha256 dari teks
  kanonik seed (`e52c572b…4c69`), dan `effective_at` = 17 Oktober 2026 00.00 WIB
  (`privacyNotice.date`). DB demo yang sudah di-seed tidak berubah (DO NOTHING), sehingga
  consent lama tetap merujuk versi dan hash yang sama. Produksi (`privacy_notices` = 0)
  langsung bisa menerima register email dan pendaftaran event tanpa seed.
- **Sumber tunggal di Go:** `auth.NoticeV1` (versi, teks kanonik, effective_at, `SHA256()`).
  Seed memakai nilai ini (dulu `now() - 1 hari`, kini tetap) dan tes memastikan migrasi,
  seed, dan `auth.NoticeV1` identik (`TestPrivacyNoticeMigrationMatchesNoticeV1`,
  `TestSeedNoticeMatchesMigration`, `TestNoticeV1`).
- **Hash 1.0 tetap hash teks penanda seed**, bukan isi halaman /privasi. Mengubahnya akan
  memutus bukti consent yang sudah ada. Teks final dan hash isi sebenarnya masuk lewat
  versi 1.1 (BL-12): migrasi BARU (INSERT), bukan UPDATE baris 1.0.
- **Imutabilitas:** role `eventbem_app` kehilangan UPDATE/DELETE/TRUNCATE pada
  `privacy_notices` (INSERT tetap boleh). Aplikasi tidak pernah mengubah baris notice;
  ini menjaga hash yang dirujuk consent. Down mengembalikan hak dan menghapus baris 1.0
  hanya bila tidak ada consent yang merujuknya.
- **Pengaman lintas jalur:** `TestWebPrivacyNoticeVersionHasMigration` membaca
  `privacyNotice { version, date }` di `web/src` dan gagal bila tidak ada migrasi yang
  membuat versi itu dengan tanggal `<date> 00:00:00+07`. Menaikkan versi di web tanpa
  migrasi notice baru langsung ketahuan di `go test`.
- **Health:** pemeriksaan `privacy_notice` di `/admin/system/health` (ops.go): `ok` dengan
  detail `versi X berlaku`, `down` bila tidak ada versi dengan `effective_at <= now()`
  (pendaftaran pasti ditolak) atau DB belum dikonfigurasi. Kueri sama dengan yang dipakai
  pendaftaran event. `ops_test.go` kini memeriksa jumlah check minimal 7 agar jalur lain
  bisa menambah pemeriksaan tanpa bentrok.
- **Tes integrasi DB kosong** (`migrations/privacy_notice_integration_test.go`): hanya
  migrasi, tanpa seed: baris notice = `auth.NoticeV1`, role app ditolak 42501 untuk
  UPDATE/DELETE/TRUNCATE, health ok lalu down saat notice dibuat belum berlaku, lalu alur
  HTTP nyata register 202 → verifikasi OTP → login → daftar event gratis 201 (2 consent
  versi 1.0).

## BL-13: pagar seed dan demo-reset, kill-switch akun demo

- **Syarat instans demo** (shell `demo_guard` di `scripts/demo/lib.sh` dan Go
  `demoGuard` di `cmd/seed/guard.go`): `DEMO_MODE` bernilai true (aturan
  `strconv.ParseBool`, sama dengan api) DAN host demo terverifikasi, yaitu host
  `PUBLIC_BASE_URL` = `localhost`/`127.0.0.1`/`::1`, atau berkas penanda `.demo-host` di
  root repo. Skrip membaca `.env`; setiap kemunculan kunci ganda harus lolos. URL kosong,
  host menyamar (`localhost.evil.test`, `127.0.0.1.nip.io`, userinfo) ditolak.
- **Isi `.demo-host` wajib nama host mesin** (`hostname > .demo-host`), bukan berkas
  kosong. Alasannya: folder repo bisa tersalin antar-mesin (rsync), dan penanda kosong
  ikut tersalin; nama host mengikat penanda ke satu mesin. Mac demo tidak perlu penanda
  karena `PUBLIC_BASE_URL` lokal.
- **Kontainer seed tidak bisa melihat `.demo-host`.** Skrip host meneruskan
  `-e DEMO_MODE`, `-e PUBLIC_BASE_URL` (dari `.env`) dan `-e DEMO_HOST_VERIFIED=1` (hanya
  setelah penanda terverifikasi); seed memeriksa ulang sebelum menyentuh DB. Menjalankan
  `docker compose --profile tools run --rm seed` langsung kini gagal-tertutup karena
  compose belum meneruskan `DEMO_MODE` ke service seed (usulan untuk F2 di bawah); jalur
  resmi: `make seed` (= `scripts/demo/seed.sh --seed-only`) atau `make demo-seed`.
- **demo-reset:** wajib `DEMO_MODE=true` di baris perintah, pagar `.env`, dan
  `CONFIRM=<nama host mesin ini>` (lengkap atau pendek, keluaran `hostname`); `CONFIRM=1`
  ditolak dengan petunjuk. Urutan pagar: DEMO_MODE CLI → `.env` → CONFIRM → project
  compose, sehingga di host produksi nama host tidak pernah ditampilkan sebagai petunjuk.
  `DRY_RUN=1` tetap melewati pagar yang sama.
- **Cadangan otomatis sebelum DROP:** langkah 1/8 menjalankan `pg_dump -Fc` untuk
  `eventbem` dan `absensi` ke `artifacts/backups/<db>-<UTC>.dump` (umask 077, berkas 600,
  divalidasi header `PGDMP`). Gagal cadangan = reset dibatalkan sebelum stop/purge/DROP.
  DB yang belum ada (reset sebelumnya berhenti setelah DROP) dilewati agar reset bisa
  diulang. Retensi: 10 cadangan terbaru per DB. Tidak dienkripsi: hanya berjalan di mesin
  demo yang lolos pagar dan berisi data sintetis.
- **seed.sh** tidak lagi menelan kegagalan seed (dulu `| grep -v ... || true`); kode keluar
  seed diteruskan. `post-seed.sh` (`make demo-check`) ikut memakai pagar.
- **Kill-switch akun demo:** `auth.Config.DemoMode` dari `DEMO_MODE`. Saat false: login
  sandi akun `is_demo` ditolak 401 `INVALID_CREDENTIALS` dengan pesan dan hash dummy yang
  sama dengan sandi salah (tidak menambah hitungan gagal login; audit
  `auth.login.failed` reason `demo_disabled`), refresh ditolak 401 dan cookie dihapus,
  login Google ditolak dengan kode yang sudah ada `account_unavailable` (audit
  `auth.google.rejected` reason `demo_disabled`), dan PrincipalLoader menolak access token
  akun demo yang masih beredar (`NewLoader(...).AllowDemo(DEMO_MODE)`; bawaan menolak).
  Data akun tidak diubah: menyalakan lagi DEMO_MODE=true memulihkan akses. Sandi demo bersama
  pada akun bukan `is_demo` (admin buatan seed): lihat bagian perbaikan temuan review.
- **Slug/nama org seed tidak diganti** (`bem-unipi`, `hima-ti`): dipakai skrip demo, e2e,
  dan tangkapan layar laporan. Pemisahan data demo/produksi lewat stack demo terpisah
  (BL-38, F2).
- **Tes:** Go `TestDemoGuard`, `TestRunRejectsNonDemoBeforeDB`,
  `TestDemoAccountKillSwitch` (integrasi), dan `scripts/demo/guard_test.sh` (22 kasus,
  compose tiruan, tanpa docker dan tanpa reset sungguhan; dijalankan `make demo-guard-test`
  dan oleh `TestShellDemoGuards` sehingga ikut `go test ./...` di CI).

## BL-40: batas per IP dan Turnstile untuk register, lupa sandi, kirim ulang

- **Batas per jaringan pengunjung di aplikasi** (melengkapi batas per menit gateway): register
  60/jam, lupa sandi 30/jam, kirim ulang 30/jam (`AUTH_RATE_*_PER_HOUR`, 0 = tanpa batas, nilai
  tidak valid = bawaan + WARN). Kunci = IP klien dari `reqctx` yang sudah dipotong (/24 IPv4,
  /48 IPv6), jadi satu NAT kampus/CGNAT berbagi kuota; bawaan sengaja longgar. Penghitung di
  memori proses api (httprate, jendela geser 1 jam; api satu replika). Ditolak = 429
  `RATE_LIMITED` + `Retry-After`. Batas per alamat lama (3 OTP/jam) tetap berlaku. Yang dihitung
  hanya permintaan yang lolos validasi isian dan Turnstile (revisi setelah review, lihat bagian
  akhir).
- **IP yang tidak dapat dipercaya tidak dibatasi.** Bila IP klien privat/loopback/CGNAT, berarti
  api belum menerima `EDGE_SUBNET` (semua request tampak dari gateway). Membatasi kunci itu sama
  dengan membatasi seluruh situs (fatal saat pendaftaran massal hari-H), jadi batas dilewati,
  dicatat WARN sekali per proses, dan dihitung di `auth_rate_limit_untrusted_ip_total`. Rentang
  IP Cloudflare TIDAK lagi termasuk di sini (revisi setelah review, lihat bagian akhir).
- **Turnstile** aktif hanya bila `TURNSTILE_SITE_KEY` dan `TURNSTILE_SECRET_KEY` sama-sama
  terisi (satu saja = nonaktif + WARN, agar widget dan verifikasi selalu sepasang). Wajib di
  register dan lupa sandi (field opsional `turnstile_token`); kirim ulang tidak memakai Turnstile
  (halaman verifikasi tidak punya widget; dibatasi per IP dan per alamat). Token diverifikasi
  setelah validasi isian lokal agar token sekali pakai tidak terbuang oleh isian yang salah.
  Kosong/salah/kedaluwarsa = 400 `TURNSTILE_FAILED` generik. Gagal-terbuka hanya saat Cloudflare
  tidak terjangkau (galat jaringan, timeout 5 dtk, 5xx/429, jawaban tidak terbaca): lolos + WARN +
  metrik. Secret ditolak Cloudflare (`invalid-input-secret`) = tolak + ERROR, karena itu salah
  konfigurasi, bukan galat jaringan. `remoteip` tidak dikirim ke Cloudflare (minimisasi data).
- **`GET /api/v1/auth/config`** (publik): `{turnstile_site_key, google_enabled}`; site key null
  bila server tidak memverifikasi, sehingga widget tampil tepat saat token diwajibkan.
- **Metrik** (`auth.Collectors()`): `auth_rate_limited_total{route}`,
  `auth_rate_limit_untrusted_ip_total{route}`, `auth_rate_limit_cloudflare_ip_total{route}`,
  `auth_turnstile_verifications_total{result}`, `auth_login_throttled_total{scope}`,
  `auth_password_busy_total{route}`. Registry `/metrics` api ada di `cmd/api/main.go` (milik F2):
  perlu satu baris `reg.MustRegister(auth.Collectors()...)` oleh orkestrator.
- **Urutan rilis:** web dengan widget dulu, baru isi kedua kunci Turnstile. Sebelum itu
  pastikan compose meneruskan `EDGE_SUBNET` ke api dan proxy depan meneruskan IP asli; tanpa itu
  batas per IP otomatis nonaktif (aman, tetapi tanpa efek).

## BL-79: throttle login per (akun, IP), sesi admin, ADMIN_REQUIRE_GOOGLE

- **Tabel `login_throttle`** (migrasi 00081): (user_id, ip_key) dengan `ip_key` = HMAC-SHA256
  (kunci turunan `AUTH_CODE_KEY`) atas prefix IP; IP tidak disimpan. 10 gagal/15 menit per
  pasangan (akun, jaringan) = 429 `LOGIN_THROTTLED` sebelum sandi diperiksa, untuk jaringan itu
  saja. `users.failed_login_*` tetap dihitung sebagai rem global 50 gagal/15 menit per akun (semua
  jaringan), sehingga penyerang butuh minimal 5 jaringan /24 berbeda untuk mengunci akun, dan
  tebakan terdistribusi tetap tertahan. Login berhasil hanya mereset baris jaringan itu (jaringan
  penyerang tetap tertahan) dan hitungan global. Reset sandi dan ambil alih Google menghapus
  semua baris akun. `Retry-After` = sisa jendela. IP tidak tepercaya berbagi satu kunci = perilaku
  lama per akun (tidak lebih buruk). Job `auth_cleanup` menghapus baris > 24 jam. Audit
  `auth.login.throttled` kini memuat `scope` (account_ip|account).
- **Jaringan dikenal** (migrasi 00083, temuan review): rem global 50 gagal dapat dicapai
  penyerang dengan 5 jaringan dan mengunci pemilik di semua jaringan. Login sandi berhasil kini
  menyimpan baris (akun, jaringan) dengan `failures = 0` dan `last_success_at`; jaringan yang
  berhasil masuk dalam 30 hari terakhir (`LoginKnownNetworkTTL`) dikecualikan dari rem global,
  tetapi tetap dibatasi 10 gagal/15 menit per pasangan. Penyerang tidak bisa menjadikan
  jaringannya dikenal tanpa sandi yang benar. Jaringan baru pemilik (mis. HP di luar kampus)
  tetap kena rem global saat serangan; jalan keluarnya login Google atau atur ulang sandi (reset
  menghapus semua baris, termasuk penanda jaringan dikenal). Untuk IP tidak tepercaya (satu kunci
  bersama) pengecualian ini tidak melemahkan apa pun karena batas per kunci 10 lebih ketat dari
  50. `auth_cleanup` mempertahankan baris dengan `last_success_at` yang masih berlaku.
- **Sesi admin**: akun ADMIN_EMAILS terverifikasi mendapat refresh token berumur
  `ADMIN_REFRESH_TTL` (bawaan 12 jam, 15m sampai 336h) yang dihitung sejak login dan tidak
  diperpanjang rotasi (kedaluwarsa token baru = min(sekarang + TTL, kedaluwarsa token lama)).
  Akun lain tetap 14 hari bergeser. Sesi admin lama (14 hari) terpotong menjadi 12 jam pada
  rotasi pertama setelah rilis.
- **ADMIN_REQUIRE_GOOGLE** (bawaan false): bila true, peran admin hanya efektif pada sesi hasil
  login Google (2FA akun Google). Metode masuk disimpan per family di
  `refresh_tokens.auth_method` (00081; NULL = family lama = bukan Google) dan dibawa access token
  sebagai klaim `am`; `authn.Authenticate` meneruskannya lewat context ke PrincipalLoader
  (antarmuka tidak berubah; `Issuer.Sign`/`Parse` lama tetap ada). Sesi sandi akun admin tetap
  bisa dipakai sebagai peserta; `Me.admin_requires_google` = true memberi tahu web. Nilai tidak
  valid dianggap true (gagal-tertutup) + WARN; true tanpa konfigurasi Google = WARN (tidak ada
  sesi admin efektif). Panitia tidak diwajibkan Google (keanggotaan org bukan peran global; bisa
  menyusul bersama RBAC BL-60).
- **TOTP: deferred** (butuh dependensi baru dan UI pendaftaran faktor).

## BL-80: permintaan hak subjek (DSR) dan consent login Google pertama

- **Tabel `dsr_requests`** (migrasi 00082): subjek (`user_id`, ON DELETE SET NULL), jenis
  (access, rectification, erasure, restriction, consent_withdrawal, objection, other), status
  (received -> in_progress -> completed|rejected; final tidak bisa diubah), `received_at` (boleh
  mundur maksimal 90 hari), `due_at` = received_at + 72 jam, `handled_by`, `created_by`, catatan
  (maks 1000, wajib untuk penolakan, tidak pernah masuk audit). Role app tidak punya DELETE/TRUNCATE
  (bukti penanganan tidak bisa dihapus aplikasi).
- **Endpoint admin** (`/api/v1/admin/dsr-requests`, policy Admin, semua akses diaudit
  `admin.dsr.*` tanpa isi catatan): daftar (+ ringkasan `open`/`overdue`), buat (subjek lewat
  email atau user_id; akun tidak ada = 404 `SUBJECT_NOT_FOUND`), detail, ubah status/catatan,
  ekspor, dan hapus. Ekspor dan hapus hanya untuk permintaan terbuka; hapus hanya untuk jenis
  erasure dan menyelesaikan permintaan dalam transaksi yang sama.
- **Tanpa duplikasi logika:** ekspor dan hapus memakai `registration.Subjects` (`Export`,
  `EraseTx`), hasil ekstraksi fungsi dari handler `/me/export` dan `/me/erase` di
  `registration/pdp.go` (SQL tidak berubah; handler mandiri memanggil fungsi yang sama dan
  perilakunya identik). Ini satu-satunya berkas di luar wilayah jalur A yang diubah, sebab satu
  sumber aturan penghapusan lebih aman daripada dua salinan yang bisa berbeda.
- **Audit atas nama subjek:** ekspor = `user.data_exported` dan hapus = `user.erased` dengan
  pelaku admin dan `dsr_id`/`on_behalf`, sehingga tampil di Aktivitas/ekspor subjek. Penghapusan
  oleh admin tidak memakai re-auth subjek (tidak mungkin), diganti konfirmasi `HAPUS`, keharusan
  permintaan erasure terbuka, dan audit. Pembayaran berjalan tetap menahan penghapusan (409).
- **Consent login Google pertama:** `GET /me` kini memuat `privacy_consent_required` (baris
  consent privacy_notice terbaru bukan persetujuan aktif untuk versi yang berlaku, aturan versi
  sama dengan pendaftaran event), `adult_confirmation_required` (`adult_confirmed_at` kosong), dan
  `active_privacy_notice_version`. `POST /api/v1/me/consents` mencatat privacy_notice (versi harus
  versi berlaku), `adult_confirmation` (purpose baru di consents + mengisi `adult_confirmed_at`)
  bila belum ada, dan promosi opsional; idempoten, diaudit `consent.granted` per purpose.
  Pendaftaran event tidak diubah: tetap mewajibkan `privacy_notice_version` dan mencatat consent
  per event (diuji). Ambil alih akun Google kini juga mengosongkan `adult_confirmed_at` pendaftar
  lama. Seed menambah consent tingkat akun untuk akun demo inti (idempoten) agar demo tidak
  terhenti oleh layar persetujuan.

## Perbaikan temuan review (17 Oktober)

### Slot argon2id di proses api (BL-39/BL-40/BL-79)

- Setiap hash/verifikasi argon2id memegang 64 MiB; api dibatasi `mem_limit` 256m tanpa swap.
  Gateway sudah membatasi 2 permintaan argon2 bersamaan (`gw_hash_conn`), tetapi slot gateway
  lepas begitu klien memutus koneksi sementara hash di api tetap berjalan sampai selesai. Karena
  itu `authn` kini memegang semafor proses `ArgonConcurrency = 2` (128 MiB, cocok dengan
  `GOMEMLIMIT` 200MiB) untuk semua jalur: `HashPassword`, `VerifyPassword`, `DummyVerify`, dan
  varian `...Context`. Parameter hash tidak diubah (hash lama tetap valid, tanpa rehash).
- Menunggu slot paling lama 10 detik atau sampai permintaan dibatalkan, lalu `authn.ErrBusy`.
  Handler login/daftar/atur ulang sandi menjawab 503 `AUTH_UNAVAILABLE` + `Retry-After: 5`
  (kode yang sudah dikenal web, salinan "Layanan akun sedang tidak tersedia. Coba lagi beberapa
  saat lagi."), metrik `auth_password_busy_total{route}`. Bukan 401: tidak menambah hitungan
  throttle, tidak diaudit, dan sama untuk akun ada maupun tidak ada (tanpa bocoran keberadaan).
- `DummyVerify` kini menjalankan argon2id dengan salt tetap (parameter sama) alih-alih hash
  dummy yang dibuat malas: tidak ada lagi jalur `panic` bila pembuatan hash dummy gagal.
- Sisa lintas jalur: hapus akun mandiri (`registration/pdp.go`, jalur E) memakai
  `VerifyPassword`; saat sibuk hasilnya 422 `INVALID_PASSWORD` (gagal-tertutup, bukan bocor).
  Usulan untuk E: `VerifyPasswordContext` + 503 saat `ErrBusy`.

### Sandi demo bersama untuk akun buatan seed yang bukan is_demo (BL-13)

- Seed memberi akun `ADMIN_EMAILS` sandi `DEMO_PASSWORD` dengan `is_demo=false`, jadi kill-switch
  lama (hanya `is_demo`) membiarkan admin global bersandi bersama tetap bisa masuk di instans
  non-demo. Kini api membaca `DEMO_PASSWORD` (compose sudah meneruskannya ke api sejak awal):
  saat `DEMO_MODE=false`, login sandi yang sama persis dengan `DEMO_PASSWORD` diperlakukan seperti
  sandi salah untuk akun mana pun (hitungan gagal, pesan, kode, dan waktu respons sama; audit
  `auth.login.failed` reason `demo_password`). Login Google tetap boleh, dan atur ulang sandi lewat
  OTP memberi sandi pribadi yang langsung bisa dipakai.
- Tidak memakai `created_via = 'seed'`: kolom itu permanen, sehingga admin yang sudah mengganti
  sandinya tetap terkunci dari login sandi. Tidak menambah kolom/migrasi: risiko migrasi
  out-of-order pada DB lokal yang sudah menerapkan 00090+ dan tidak perlu untuk menutup celah.
- Pendaftaran/atur ulang sandi tidak menolak `DEMO_PASSWORD` sebagai sandi baru: penolakan itu
  menjadi oracle tebakan sandi demo. Peluang pengguna memilih sandi acak itu dapat diabaikan.
- Sisa yang diterima: sesi yang dibuat saat `DEMO_MODE=true` tetap berlaku sampai kedaluwarsa
  (akun admin paling lama `ADMIN_REFRESH_TTL`, bawaan 12 jam sejak login). Untuk memutus segera:
  "Keluar dari semua perangkat" atau atur ulang sandi. `DEMO_PASSWORD` kosong di api = pemeriksaan
  ini nonaktif (instans yang tidak pernah di-seed tidak memerlukannya).
- Dampak operasional: bila akun admin produksi dibuat seed dan selama ini masuk memakai
  `DEMO_PASSWORD`, setelah rilis (DEMO_MODE=false) login sandi itu ditolak. Masuk dengan Google
  atau "Lupa sandi" untuk membuat sandi pribadi.

### Rentang IP Cloudflare dan urutan penghitungan kuota (BL-40)

- Cloudflare menyetel `CF-Connecting-IP` subrequest Worker lintas zona ke `2a06:98c0:3600::103`
  (terdokumentasi), yang ada di rentang Cloudflare. Melewati batas untuk rentang itu berarti siapa
  pun dengan Worker gratis lolos dari batas aplikasi. Kini rentang Cloudflare dibatasi per prefix
  seperti klien lain (egress Worker = satu sumber nyata), dihitung di
  `auth_rate_limit_cloudflare_ip_total{route}` dan dicatat INFO sekali per proses. Porsi yang
  mendekati seluruh permintaan berarti proxy depan tidak meneruskan `CF-Connecting-IP`; perbaiki
  proxy (atau naikkan `AUTH_RATE_*` sementara), jangan mematikan batas. Alamat
  privat/loopback/CGNAT tetap dilewati (api tidak melihat IP asli sama sekali).
- Kuota jaringan dihitung SETELAH validasi isian dan Turnstile (register: juga setelah cek versi
  pemberitahuan, tepat sebelum hash), sehingga permintaan sampah (422/400) dari satu host di
  Wi-Fi kampus tidak menghabiskan kuota tetangganya. Sebelum Turnstile, jaringan yang kuotanya
  sudah habis langsung 429 tanpa memverifikasi token (token sekali pakai tidak terbuang).
  Volume sampah tetap dibatasi gateway per IP (`gw_auth`, `gw_auth_light`). Dengan Turnstile aktif,
  hanya pemegang token sah yang bisa memakai kuota jaringan; tanpa Turnstile, permintaan sah dari
  host mana pun memang setara.

### Konfigurasi yang terlihat dan pemeriksaan stack demo (BL-13, BL-40, BL-79)

- `auth.New` mencatat INFO `auth: konfigurasi efektif` (DEMO_MODE, apakah DEMO_PASSWORD dikenal,
  batas per jam, Turnstile aktif, Google aktif, `ADMIN_REFRESH_TTL`, `ADMIN_REQUIRE_GOOGLE`, jumlah
  ADMIN_EMAILS) tanpa nilai rahasia, sehingga variabel `.env` yang tidak sampai ke kontainer
  terlihat sebagai nilai bawaan di log, bukan gagal diam-diam.
- `GET /api/v1/auth/config` menambah `demo_mode` (opsional di skema, aditif). `make seed`
  menolak (kode 2, data tidak disentuh) bila api di `BASE_URL` menjawab `demo_mode=false`: api
  dibuat sebelum `.env` diubah sehingga akun demo pasti ditolak masuk. Dilewati bila api tidak
  terjangkau atau versi lama. `post-seed.sh` memberi petunjuk yang sama saat login demo 401.
- Pesan tolak pagar untuk host lokal (PUBLIC_BASE_URL localhost) kini memuat langkah: ubah
  `DEMO_MODE=true` di `.env`, `docker compose up -d api worker`, ulangi. Host lain tidak pernah
  disarankan menyalakan DEMO_MODE.
- Di luar wilayah jalur A (diserahkan ke orkestrator): variabel `AUTH_RATE_*`, `TURNSTILE_*`,
  `ADMIN_REFRESH_TTL`, `ADMIN_REQUIRE_GOOGLE` di blok environment api `docker-compose.yml`;
  `reg.MustRegister(auth.Collectors()...)` di `cmd/api/main.go`; langkah `DEMO_MODE=true` di alur
  cepat README (atau bawaan `.env.example`); `CONFIRM=<nama host>` menggantikan `CONFIRM=1` di
  README, STORYBOARD, runbook, RETENSI; baris `DEMO_MODE` di `docs/ops/deploy.md`.
