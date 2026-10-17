# Paket F2 (siap produksi): observability, gateway, runtime

Ditulis oleh agen jalur F2. Sumber: `.agent/backlog/prod-readiness.json` (BL-15, BL-26, BL-27), temuan asal
OPS-03, L4-20, L6-09, OPS-08, OPS-09, serta keputusan user 17-10 (Cloudflare tetap SSL Flexible, backup cukup
lokal, rotasi kredensial oleh user).

## BL-15: `/api/readyz` publik dan alert aktif

### `/api/readyz`

- Rute `GET /api/readyz` di `backend/cmd/api/main.go`, dipasang langsung di chi seperti `/api/healthz`
  (registrar selalu memberi awalan `/api/v1`). Gateway sudah meneruskan `/api/` apa adanya, jadi tidak ada
  perubahan gateway. `/readyz` internal (hanya ping DB) tetap ada dan tetap tidak terjangkau dari publik.
- 200 `{"status":"ok"}` bila DB menjawab ping DAN putaran monitor worker terakhir berumur paling lama 2 menit;
  selain itu 503 `{"status":"degraded"}`. Badan hanya `status`, `checked_at`, dan
  `checks{database: ok|down, monitor: ok|stale}`. Tidak ada teks galat, angka, atau nama host.
- Cache 10 detik di proses api. Satu pemeriksaan berjalan pada satu waktu (mutex); kedua cek paralel dengan batas
  3 detik masing-masing. Konteks dilepas dari klien, jadi klien yang memutus koneksi tidak menyimpan "degraded"
  palsu ke cache. Perubahan status dicatat sekali (`readyz terdegradasi` / `readyz pulih`).
- Sumber umur snapshot: monitor berjalan di worker, bukan di api. Jalur F2 tidak punya rentang nomor migrasi dan
  `cmd/worker` milik jalur C, jadi tidak dipakai tabel baru maupun endpoint worker baru. Monitor menambah gauge
  `monitor_last_run_timestamp_seconds` ke `monitor.Collectors()`, yang sudah didaftarkan worker di `/metrics`
  internal `:8081`. api membacanya dari `MONITOR_METRICS_URL` (bawaan `http://worker:8081/metrics`, jaringan
  `core`; worker tidak ada di jaringan `edge`). Worker mati, monitor macet, atau URL salah berarti degraded
  (gagal-tertutup). Pengurai hanya mencari satu baris gauge (tanpa dependensi baru).
- Monitor kini menjalankan putaran pertama segera saat start (sebelumnya menunggu 30 detik), sehingga readyz cepat
  hijau setelah deploy. Tiap putaran dibatasi 25 detik agar kueri yang menggantung tidak menghentikan monitor.
- Readyz hanya mengukur kesiapan (DB dan worker hidup). Pelanggaran invarian (stage > 0) dikabarkan lewat alert,
  bukan lewat readyz, agar monitor uptime tidak naik-turun karena hal seperti UNPAID yang lewat batas waktu.
- 503 dari api diteruskan gateway apa adanya (`proxy_intercept_errors` tidak aktif). Bila api mati, gateway
  menjawab 502 JSON miliknya.

### Stage monitor baru

- `email_problem`: baris `email_log` 30 menit terakhir yang `failed` dan belum pulih minimal 5 menit (retry biasa
  tidak ikut terhitung), atau `suppressed` karena `not_allowlisted`, `max_sends`, `global_quota`, atau
  `not_configured`. `delivery_log` hanya dihitung bila `platform.PaymentMode` = production, karena mode log di
  demo dan sandbox memang disengaja. `reserved_domain`, `invalid_address`, dan `throttled` bukan masalah sistem.
  Bila jalur C menambah status baru (misalnya penundaan kuota), kueri `emailProblemSQL` perlu ikut disesuaikan.
- `audit_chain_invalid`: `audit.Verify` dengan kunci worker tiap `MONITOR_AUDIT_INTERVAL` (bawaan 10 menit,
  minimal 1 menit, `0`/`off` = mati). Nilai 0 utuh, 1 rusak, -1 gagal diperiksa; galat diulang dengan backoff
  (direvisi: snapshot, goroutine terpisah, konfirmasi hasil rusak; lihat "Perbaikan setelah tinjauan").
  Di antara verifikasi, hasil terakhir dipakai ulang. Catatan skala: `audit.Verify` memuat seluruh `audit_log`
  ke memori (paket audit). Ukuran sekarang aman untuk batas 256 MiB; bila mendekati ratusan ribu baris, naikkan
  interval atau jadikan verifikasi bertahap di paket audit.

### Aturan alert

- Histeresis: stage alur (`confirmed_no_ticket`, `ticket_unsynced`, `payment_creating`, `unpaid_overdue`,
  `certificate_missing`, `outbox_pending`) dan nilai -1 dari stage mana pun harus bermasalah 2 putaran berturut-turut.
  `dlq`, `webhook_failed`, `audit_chain_invalid`, dan `email_problem` adalah kondisi menetap, jadi langsung dikabarkan
  pada putaran pertama bernilai > 0. Stage dianggap pulih setelah sehat 2 putaran berturut-turut.
- Dedupe 30 menit per stage: setelah dikabarkan, stage yang sama hanya dikirim lagi sebagai pengingat ("masih
  bermasalah") tiap 30 menit. Kambuh setelah pulih adalah episode baru dan langsung dikabarkan.
- Satu pesan gabungan per putaran: masalah baru, masih bermasalah, pulih. Isi hanya label stage, angka, waktu WIB,
  host `PUBLIC_BASE_URL`, dan tautan `/admin/integrasi`. Tanpa PII.
- Pengiriman berjalan di goroutine terpisah (satu pada satu waktu), sehingga kanal yang lambat tidak menahan putaran
  monitor maupun umur snapshot readyz. Bila semua kanal gagal, pesan tidak dianggap terkirim dan dicoba lagi setelah
  jeda 1 menit yang berlipat sampai 10 menit. Batas pengaman 20 pesan per jam; kelebihannya ditunda, bukan dibuang.
  Tanpa kanal sama sekali, pesan cukup dicatat di log worker dan dianggap tersampaikan.
- Status alert hanya di memori worker. Restart worker paling banyak mengulang satu alert untuk masalah yang masih ada.

### Kanal

- Webhook `ALERT_WEBHOOK_URL` (rahasia; tidak pernah dicatat, dan galat HTTP yang memuat URL tidak diteruskan).
  `ALERT_WEBHOOK_FORMAT=auto` (bawaan): host yang memuat "ntfy" memakai `text` (badan teks polos plus header
  `Title`, `Priority`, `Tags`), selain itu `json` generik `{text, content, title, status, source, checked_at,
  alerts[]}`. Slack, Mattermost, dan Google Chat membaca `text`; Discord membaca `content` (dipotong 1900
  karakter). Telegram kemungkinan bisa dengan `chat_id` di query URL bot, tetapi belum diuji. Hanya 2xx yang
  dianggap sukses; redirect dianggap gagal, karena POST yang dialihkan bisa berubah menjadi GET dan tampak sukses.
  Batas waktu 15 detik.
- Email admin di luar kuota: dikirim langsung lewat transport mailer (mode `MAIL_DELIVERY` yang sama), di luar
  `email_log`, kuota global per jam, dan throttle per penerima. Dengan begitu alert tidak tertahan oleh kuota yang
  justru sedang bermasalah dan tidak memakan kuota peserta. Penerima `ALERT_EMAILS` (kosong = `ADMIN_EMAILS`,
  `off` = mati). Pagar: mode `log` = hanya log; domain cadangan dilewati; mode `smtp` hanya bila
  `MAIL_SMTP_MAX_SENDS=0` (batas kiriman uji tidak aktif, selaras arti "0 = tanpa batas" di BL-03) dan penerima lolos
  `MAIL_SMTP_RECIPIENT_ALLOWLIST` (`*` = semua). Pagar ini menjaga aturan uji maksimal 2 email nyata. Satu email per
  penerima, teks polos, header `Auto-Submitted: auto-generated`; galat tidak memuat alamat.

### Variabel env baru

- Worker: `ALERT_WEBHOOK_URL`, `ALERT_WEBHOOK_FORMAT` (auto), `ALERT_EMAILS`, `MONITOR_AUDIT_INTERVAL` (10m),
  diteruskan di `docker-compose.yml` dan dicontohkan di `.env.example` (bagian [F]).
- api: `MONITOR_METRICS_URL`, ditulis literal di `docker-compose.yml` seperti `ABSENSI_BASE_URL`.

## BL-26: worker nginx kontainer web

- `web/nginx.conf`: `worker_processes 2;` (sama dengan gateway). `auto` membuat satu worker per core host (56 di
  server bersama). Berlaku setelah image web dibangun ulang. Target pemakaian idle di bawah 15 MiB dicek di server
  dengan `docker stats`.

## BL-27: log kontainer bertahan lewat journald

- `docker-compose.yml` dasar tetap memakai json-file, karena Docker Desktop di Mac tidak punya driver journald dan
  alur demo lokal harus tetap jalan.
- Berkas baru `docker-compose.prod.yml` mengganti logging ke-15 service ke `journald` dengan `tag: "{{.Name}}"`.
  Karena driver-nya berbeda, compose mengganti seluruh blok logging (aturan khusus `override.mergeLogging` di
  compose-go, yang ada di plugin compose terpasang), sehingga opsi `max-size`/`max-file` tidak ikut terbawa.
  `make config-check` lulus dengan dan tanpa `COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml`.
- Server memakainya lewat `COMPOSE_FILE` di `.env` proyek. Langkah aktivasi ada di laporan jalur (ops_followups).
- Usulan retensi journal host: persisten (`Storage=persistent`), `SystemMaxUse=2G`, `MaxRetentionSec=30day`.
  Angka ini cukup untuk bukti insiden 3x24 jam dan sengketa pembayaran. Baris "Log kontainer" di
  `docs/pdp/RETENSI.md` dan ROPA perlu diperbarui jalur pemiliknya (BL-12/BL-19) setelah aktivasi.

## BL-72: penyetelan runtime (gelombang 2, temuan OPS-13, OPS-12)

- Semua di `docker-compose.prod.yml`, sehingga demo lokal di Mac tidak berubah.
- `cpus: 2` untuk api, worker, absensi. Go 1.27 menyetel GOMAXPROCS dari kuota CPU cgroup, jadi variabel
  `GOMAXPROCS` tidak diisi (mengisinya justru mematikan penyesuaian otomatis bila `cpus` diubah).
- `GOMEMLIMIT` sekitar 80% `mem_limit`: api dan worker `200MiB` (256m), absensi `100MiB` (128m). Batas lunak:
  GC bekerja lebih sering mendekati batas, bukan menolak alokasi.
- `memswap_limit` = `mem_limit` untuk delapan service ber-`mem_limit` (gateway, web, api, worker, absensi,
  postgres, absensi-db, rabbitmq), sehingga kontainer tidak memakai swap host yang sudah terisi tetangga.
  Konsekuensi: melewati `mem_limit` berarti OOM-kill, bukan melambat. Batasnya tidak berubah dari sebelumnya.
  Nilai diulang dari berkas dasar karena YAML anchor tidak lintas berkas; bila `mem_limit` dinaikkan,
  `memswap_limit` wajib ikut (Docker menolak memswap < mem).
- `mem_reservation` (batas lunak saat host kekurangan memori): postgres 256m, absensi-db 128m, api 128m,
  worker 128m, absensi 64m. absensi ditambahkan (usulan OPS-12) karena gerbang check-in kritis di hari-H.
- RabbitMQ: `RABBITMQ_SERVER_ADDITIONAL_ERL_ARGS="+S 2:2 +sbwt none +sbwtdcpu none +sbwtdio none"`. Dicek di image
  4.3.6 (OTP 27): skrip `rabbitmq-server` menambahkan variabel ini setelah argumen bawaan; hasilnya 2 scheduler,
  2 online, 2 dirty CPU. Busy-wait sebenarnya sudah `none` di image ini; flag ditulis eksplisit agar tidak
  bergantung pada bawaan image. RabbitMQ tidak diberi `cpus` (tidak diminta; scheduler sudah dibatasi).
- Verifikasi beban lewat uji beban BL-39 setelah overlay aktif.

## BL-77: jaringan ingress dan proxy tepercaya (gelombang 2, temuan L4-15)

### Topologi

- Jaringan `edge` yang sudah ada dijadikan jaringan ingress: hanya gateway (plus proxy depan di host yang
  di-attach manual). web, api, dan absensi pindah ke jaringan baru `upstream` (`internal: true`).
- Kenapa tidak membuat jaringan baru bernama `ingress`: compose (v2.2x ke atas, termasuk v5 terpasang) menyimpan
  hash konfigurasi jaringan. Bila definisi `edge` berubah, compose menghentikan semua service di jaringan itu,
  memutusnya, lalu menghapus jaringan. Penghapusan gagal karena nginx-proxy masih terhubung, sementara service
  sudah terhenti (outage). Jaringan baru bernama `ingress` dengan subnet yang sama juga bentrok dengan `edge`
  yang masih ada. Karena itu definisi `edge` tidak disentuh sama sekali (diverifikasi: hasil
  `docker compose config` untuk `networks.edge` identik dengan HEAD), dan perubahan hanya pada keanggotaan
  service. Proxy depan tidak perlu dipindah atau dikonfigurasi ulang.
- `upstream`: subnet `${UPSTREAM_NET}.0/24` (bawaan `172.30.18`), `ip_range` `.128/25` untuk alamat dinamis,
  gateway statis di `.2` (di luar `ip_range`, jadi tidak pernah direbut kontainer lain saat recreate paralel).
  Dicek di Docker 29.8.2 dengan jaringan uji sementara: IP statis di luar `ip_range` diterima, alamat dinamis
  dimulai dari `.129`. Satu variabel `UPSTREAM_NET` (tiga oktet) supaya subnet, rentang, IP gateway, dan
  `EDGE_SUBNET` api/absensi selalu konsisten.
- Risiko deploy: bila `172.30.18.0/24` sudah dipakai jaringan Docker lain di server, `docker compose up` gagal
  saat membuat jaringan, sebelum kontainer mana pun disentuh (deploy.sh lalu rollback). Cek sebelum deploy ada di
  ops_followups. Hal yang sama berlaku untuk proyek uji `ebh-test` (sudah bentrok di `edge` sejak awal).
- absensi kehilangan akses internet (sebelumnya lewat `edge`); kode absensi tidak memanggil host eksternal
  (webhook ke `http://api:8080` lewat `partner`/`upstream`). web juga tidak butuh internet.
- Smoke test `scripts/ops/deploy.sh` (`exec gateway wget http://api:8080/readyz` dan absensi) tetap jalan
  lewat `upstream`.

### Proxy tepercaya

- Temuan nyata saat audit kode: service api di compose tidak pernah menerima `EDGE_SUBNET`, sehingga daftar
  proxy tepercaya api kosong. Akibatnya IP klien di audit selalu alamat gateway (`172.30.17.0/24`), rate limit
  `/verify` (30/menit) berlaku global untuk semua pengunjung, dan `TRIPAY_CALLBACK_IP_ALLOWLIST` (bila diisi)
  akan menolak semua callback. Kini api dan absensi menerima `EDGE_SUBNET=${UPSTREAM_NET}.2/32`: hanya IP
  gateway yang dipercaya untuk X-Forwarded-For/X-Real-IP. Nama variabel dipertahankan karena dibaca
  `platform.Config.EdgeSubnets` (dipakai juga allowlist callback Tripay) dan konfigurasi absensi.
- api mencatat daftar proxy tepercaya saat start (`proxy tepercaya X-Forwarded-For`), memberi peringatan bila
  kosong atau lebih luas dari satu alamat (`reqctx.BroadPrefixes`). Tidak menolak start: header memang hanya
  dipercaya dari daftar itu (gagal-tertutup), dan menolak start berarti outage karena salah konfigurasi.
- Gateway: `GW_TRUSTED_PROXY` tetap satu IP atau CIDR (template `geo`/`set_real_ip_from`). Di
  `docker-compose.prod.yml` kini wajib eksplisit (`${GW_TRUSTED_PROXY:?...}`); demo lokal tetap memakai bawaan
  `172.30.17.1`. Nilai produksi yang disarankan `172.30.17.1` (perilaku sekarang). Bila suatu saat log gateway
  menunjukkan semua klien dari satu alamat `172.30.17.x` (perilaku NAT Docker berubah), isi dengan IP proxy depan
  di `edge` atau `172.30.17.0/24`; aman karena `edge` kini hanya berisi gateway dan proxy depan.
- Keputusan user 17-10 diikuti: tidak ada redirect http->https dan tidak ada logika baru yang bergantung pada
  `X-Forwarded-Proto=https` (map `$fwd_proto` tidak diubah).

### /metrics

- api melayani `/metrics` (dan `/healthz`) di listener internal `HEALTH_ADDR` (bawaan `:8081`, sama dengan
  worker). Di port 8080 `/metrics` kini 404. Gateway tetap memblokir `/metrics` (lapis kedua, cek D2 `make dod`
  tetap lulus). Kegagalan listener internal hanya dicatat, API tetap melayani; port sama dengan `HTTP_ADDR`
  ditolak saat start.
- Tidak ada Prometheus yang mengikis api saat ini, jadi tidak ada konsumen yang perlu dipindah.

### Verifikasi tiap deploy

- `deploy/verify-ingress.sh` (hanya membaca): anggota `edge` dan `upstream`, `EDGE_SUBNET` api/absensi = IP gateway
  /32, `GW_TRUSTED_PROXY` terisi, `/metrics` 404 lewat gateway dan terbaca di `api:8081`, log gateway terpotong,
  serta IP pengunjung asli sampai (minimal satu klien publik non-Cloudflare; IP Cloudflare berarti proxy depan
  tidak memakai CF-Connecting-IP). Env kontainer dipilih per kunci di template docker, jadi rahasia tidak keluar.
  Diuji dengan docker/compose/curl tiruan: `bash deploy/tests/verify-ingress.test.sh` (bash 3.2 dan 5).

## BL-78: minimisasi log dan job retensi (gelombang 2, temuan L4-16)

### Log gateway dan web

- Field `remote_addr` di log JSON gateway diganti `client`: IP dipotong `/24` (IPv4, termasuk IPv4-mapped) atau
  `/48` (IPv6) lewat `map` regex, sama dengan `reqctx.TruncateIP`. Rate limit tetap memakai alamat penuh di memori.
  Diuji di nginx 1.30.6 sekali pakai (`nginx -t` dan permintaan dengan X-Real-IP IPv4, IPv6 penuh/terkompresi,
  `::1`, IPv4-mapped, link-local, nilai rusak).
- `limit_req_log_level`/`limit_conn_log_level` diturunkan ke `info` (tidak tertulis pada `error_log notice`), karena
  baris error log rate limit memuat IP penuh dan request line lengkap dengan query string (`?ticket=` SSE,
  `?state=` OAuth). Penolakan tetap terlihat sebagai status 429 di access log. Sisa yang disadari: error log level
  `error` (mis. upstream gagal) masih memuat IP penuh dan request line; jarang, dan dibutuhkan untuk diagnosis.
- `web/nginx.conf`: log akses web kini hanya waktu, metode, path asli tanpa query (`$request_uri` dipotong di
  `?`, karena `$uri` menjadi `/index.html` setelah `try_files`), status, ukuran, dan X-Request-ID. Referer dan
  user agent tidak dicatat; `$remote_addr` di web selalu gateway.
- Log nginx-proxy di host (query string, UA) tetap langkah user (langkah_user 4).

### Job retensi (`backend/internal/retention`)

- Jadwal: `email_log` 90 hari (`created_at`), `processed_messages` 30 hari (`processed_at`), `inbound_webhooks`
  30 hari (`received_at`). Semua status `email_log` ikut dihapus setelah 90 hari, termasuk `deferred`/`queued`
  yang macet; pesan tunda yang kembali setelahnya cukup membuat baris baru lewat `reserve` (tidak ada yang rusak).
  Catatan: batas uji `MAIL_SMTP_MAX_SENDS` menghitung baris `sent` seumur tabel, jadi kini efektif per 90 hari;
  produksi memakai 0 (tanpa batas).
- Mekanisme: `DELETE ... WHERE key IN (SELECT ... WHERE ts < $1 LIMIT $2 FOR UPDATE SKIP LOCKED)`, 500 baris per
  transaksi, jeda 100 ms antar batch, maksimal 200 batch per tabel per putaran (sisanya dilanjutkan 15 menit
  kemudian). Baris yang sedang dikunci proses lain dilewati, bukan ditunggu. Batas waktu 30 detik per batch.
  `processed_messages` dan `inbound_webhooks` tidak punya indeks waktu; pada skala sekarang subkueri murah. Bila
  tabel tumbuh ke jutaan baris, tambahkan indeks lewat jalur pemilik migrasi (jalur F2 tidak punya rentang nomor).
- Advisory lock `0x4542485245544E31` ("EBHRETN1"): satu worker saja yang membersihkan. Putaran pertama 5 menit setelah
  worker start, lalu tiap 6 jam; galat dicoba lagi setelah 15 menit. Galat tidak pernah menghentikan worker
  (job worker yang mengembalikan galat membatalkan semua job lain).
- Audit: tiap batch yang menghapus baris menulis `retention.purged` (aktor `system`/`retention`, sumber
  `worker:retention`, entity `table`/<nama>, details `rows`, `max_age_days`, `cutoff`) di transaksi yang sama.
  Tanpa kunci audit, batch batal (gagal-tertutup). Di kondisi tunak sekitar satu entri per tabel per putaran.
- Metrik (di `/metrics` internal worker): `retention_deleted_rows_total{table}`, `retention_errors_total{table}`,
  `retention_last_success_timestamp_seconds{table}`. Didaftarkan lewat `monitor.Collectors()` karena `cmd/worker`
  milik jalur C; jangan didaftarkan dua kali (MustRegister panik, tertangkap tes `cmd/worker`).
- Tes: unit (batch, batas batch, isolasi galat per tabel, pembatalan, bawaan) dan integrasi testcontainers dengan
  role app (umur per tabel, batch kecil, SKIP LOCKED pada baris terkunci, audit per batch dan rantai utuh,
  advisory lock, gagal-tertutup tanpa kunci audit).
- Scans dan webhook_deliveries mitra (90 hari pasca-event) dikerjakan Paket E. Teks `/privasi` (BL-12) dan baris
  `docs/pdp/RETENSI.md` (email_log, penanda idempotensi, log gateway) perlu diselaraskan jalur pemiliknya.

## BL-38: stack demo terpisah (gelombang 3, temuan OPS-10)

- Bentuk: checkout kedua (mis. `/home/dandi/eventbemhim-demo`) dengan `.env` dan `.demo-host` sendiri, project
  `eventbemhim-demo`, overlay `deploy/demo/compose.demo.yml`, dan satu pintu `deploy/demo/stack.sh`. Bukan
  `--env-file` di checkout produksi: `.env` dan `.demo-host` dibaca per folder oleh pagar jalur A, jadi mencampur
  keduanya di satu folder membuat seed lolos di folder produksi.
- `docker-compose.yml`: port host `${GATEWAY_PORT:-3017}`, dan image `${COMPOSE_PROJECT_NAME:-eventbemhim}/<service>:local`.
  Compose v5 (compose-go) menyuntik nama project efektif ke interpolasi; diuji dengan berkas tiruan: tanpa env
  `eventbemhim/*`, `.env` demo `eventbemhim-demo/*`, `-p` dan `name:` overlay ikut. Nilai render produksi identik
  (tag `:prev` di `deploy.sh` tetap `eventbemhim/`), jadi tidak ada kontainer produksi yang dibuat ulang karena ini.
  Tanpa perubahan ini, `build` di checkout demo menimpa `eventbemhim/api:local` dan `up` produksi berikutnya memakai
  image demo. Efek samping yang disengaja: stack uji `ebh-test` kini membangun image `ebh-test/*` sendiri.
- Overlay demo: `name: eventbemhim-demo` (cadangan bila `COMPOSE_PROJECT_NAME` terlupa) dan `TRIPAY_BASE_URL`
  sandbox dipaksa untuk api, worker, tripaysim, sehingga `.env` produksi yang tersalin tetap tidak menyentuh uang.
  Batas memori tidak diturunkan: demo juga dipakai uji beban BL-39 dan harus mewakili produksi.
- `GW_TRUSTED_PROXY` demo = subnet edge demo (/24): jaringan itu hanya berisi gateway demo dan proxy depan, dan nilai
  ini benar untuk kedua cara proxy depan menjangkau gateway (port host `.1` atau di-attach ke jaringan).
- Pagar `deploy/demo/pagar.sh` (dipakai `stack.sh` dan `scripts/loadtest/run.sh`), dijalankan sebelum perintah compose
  apa pun termasuk `stop`/`ps`: pagar jalur A (`demo_guard`), `COMPOSE_PROJECT_NAME=eventbemhim-demo` di `.env` dan
  tidak ditimpa shell, project hasil render compose (`config --format json`, hanya `.name` yang dibaca), image tidak
  ber-prefix `eventbemhim/`, dan folder ini bukan `working_dir` kontainer project `eventbemhim`. Untuk `up`/`reset`
  ditambah cek isolasi: port bukan 3017 dan tidak dipakai project lain, subnet edge/upstream tidak beririsan dengan
  produksi atau jaringan Docker lain (perhitungan CIDR, bukan perbandingan teks), `GW_TRUSTED_PROXY` di dalam subnet
  edge, `COMPOSE_FILE` memuat overlay, host `PUBLIC_BASE_URL` bukan host produksi (hanya baris itu dibaca dari `.env`
  produksi lewat label `working_dir`). Tripay bukan sandbox dan `MAIL_DELIVERY=smtp` hanya peringatan.
- Kenapa pagar setebal ini: checkout demo yang lupa `COMPOSE_PROJECT_NAME` adalah project `eventbemhim` bagi compose.
  `up` di sana membuat ulang kontainer produksi dengan `.env` demo dan memasang volume produksi, dan pagar jalur A
  (`check_project` mengharuskan project `eventbemhim`) justru meloloskan `make seed`/`make demo-reset` di sana.
- Seed demo: `stack.sh seed` memakai `demo_guard`, `seed_env_args`, dan cek `api_demo_mode` dari `scripts/demo/lib.sh`
  (tidak diduplikasi), menjalankan service `seed` di project demo, lalu `post-seed.sh` dengan `BASE_URL` port demo.
  `make seed`/`demo-seed`/`demo-reset` ditolak di checkout demo oleh `check_project` jalur A; usulan perubahan untuk
  jalur A ada di catatan hasil (project `eventbemhim-demo` wajib pada jalur penanda, `BASE_URL` dari `GATEWAY_PORT`).
- Reset demo: hapus kontainer (`rm --stop --force`), hapus tiga volume data yang labelnya `eventbemhim-demo` (dicek satu
  per satu), `up -d`, tunggu sehat, seed, self-check ketat. Bukan `DROP DATABASE` seperti `demo-reset` dan tanpa
  cadangan (data sintetis). Jaringan dipertahankan agar proxy depan yang di-attach tidak terputus. Wajib
  `CONFIRM=eventbemhim-demo`, diperiksa sebelum docker dipanggil sama sekali.
- `deploy/verify-ingress.sh` membaca `COMPOSE_PROJECT_NAME` dan `GATEWAY_PORT` dari lingkungan atau `.env` (hanya dua
  kunci itu), jadi berlaku dari checkout demo. Klien `198.18.0.0/15` (uji beban) dilaporkan terpisah, bukan pengunjung.
- Tes: `deploy/tests/demo-stack.test.sh` (45 kasus termasuk fungsi CIDR, docker/compose/curl tiruan, bash 3.2 dan
  5.3) dan kasus demo di
  `deploy/tests/verify-ingress.test.sh`. Render compose diuji di folder sementara dengan `.env` tiruan (tanpa rahasia).
- Risiko tersisa: jaringan internal demo (core, partner, absensi_db, egress) memakai pool alamat Docker bawaan; bila
  pool habis, `up` gagal sebelum kontainer dibuat (aman, perlu `default-address-pools` di daemon, langkah user).

## BL-39: uji beban dan penyetelan gateway (gelombang 3, temuan OPS-11, L1-16, L4-06)

### Skenario dan runner

- `scripts/loadtest/`: `auth.js` (daftar lalu login, satu IP atau banyak IP), `gerbang.js` (2-8 perangkat lewat jalur
  sungguhan: buat gerbang, pasang kode, `POST /absensi/api/v1/scans`; kode QR sintetis sehingga tidak ada kehadiran
  tercatat; gerbang dicabut di teardown), `sse.js` (koneksi ditahan sampai batas waktu k6 plus probe API 2 r/s).
  Fungsi murni di `lib/murni.mjs` (diuji `node --test`), helper k6 di `lib/k6util.js`.
- Banyak IP lewat `X-Real-IP` dari `198.18.0.0/15` (RFC 2544): dipercaya gateway karena k6 menembak `127.0.0.1:<port>`
  dari host (masuk sebagai `.1` edge), dan dianggap publik oleh api sehingga batas per `/24` ikut teruji.
- `run.sh`: pagar instans demo jalur A; bila lewat penanda (host bersama) pagar stack demo `pagar.sh`; target harus
  port gateway project ini (`docker compose port gateway 8080`) atau host publik `.env` yang sama; `banyak-ip` hanya
  lewat loopback. `siapkan` memberi sandi demo ke akun seed `peserta001..120` (hanya baris `created_via='seed'` dan
  `is_demo`), `bersihkan` mengembalikannya dan mencabut sesi. Image `grafana/k6:1.6.1` dipin digest indeks
  (`--read-only`, `--cap-drop ALL`, uid operator); laporan pemakaian k6 dimatikan (panggilan eksternal).
  `DEMO_PASSWORD` hanya lewat lingkungan proses (tidak di argv); `setup_data` (token, kunci perangkat) dibuang dari
  JSON hasil. Kondisi kontainer (restart, OOMKilled) dibandingkan sebelum dan sesudah uji.
- Uji beban tidak dijalankan (instruksi paket). Validasi: `k6 inspect` ketiga skrip, uji kering image k6 tanpa jaringan
  (menulis ringkasan, `setup_data` hilang), `scripts/loadtest/tests/run.test.sh` (19 kasus), `murni.test.mjs` (10).

### Temuan dari analisis konfigurasi

- argon2id di api memakai m=64 MiB per hash tanpa batas konkurensi (`authn/password.go`), dengan `mem_limit` api 256m.
  Empat hash bersamaan pasti OOM-kill. Tanpa `GOMEMLIMIT` (overlay produksi belum aktif), dua hash yang hidup saat GC
  menandai sudah menaikkan target heap ke sekitar 2 x (128 + basis) MiB, di atas 256m. Pemicunya login, register,
  reset sandi, login dengan email tak dikenal (hash palsu), dan hapus akun (`/me/erase`). Batas per IP gateway (burst 30
  nodelay) tidak menahan lonjakan dari banyak IP, dan satu IP pun bisa mengirim 30 sekaligus.
- Web mengosongkan sesi bila `POST /auth/refresh` gagal (`web/src/auth/store.ts`), jadi 429 refresh = pengguna keluar
  lalu login ulang (mahal). Batas refresh lama (120/menit burst 30) terlampaui saat ratusan peserta di satu Wi-Fi
  membuka aplikasi bersamaan.
- Kapasitas koneksi gateway lama sekitar 1000 permintaan ter-proxy bersamaan (2 x 1024, tiap SSE 2 koneksi), dan
  batas berkas terbuka kontainer bisa 1024 di Docker 25+.

### Diterapkan (jelas aman)

- `worker_connections` 4096, `worker_rlimit_nofile` 8192, `ulimits nofile` 8192 gateway: kapasitas saja; memori slot
  koneksi sekitar 2 MB per worker, aman di 64m. `nginx -t` lulus di image gateway terpin.
- SSE `limit_conn` per IP 100 menjadi 500 (tiket sekali pakai dari akun yang masuk, maks. 3 per akun).
- Refresh 600/menit burst 200 (endpoint murah: SHA-256 + transaksi kecil).
- Zona `gw_auth_light` (180/menit burst 60) untuk verify-email, resend-verification, forgot-password, google, dan
  pemasangan gerbang. Gabungan pola regex sama persis dengan pola lama. Batas aplikasi (per kode OTP, per `/24`, per
  alamat, kegagalan pemasangan) tetap lapis utama.
- Batas global endpoint argon2id (`gw_hash` 6 r/s, antre 30 = maks. 5 detik, `gw_hash_conn` maks. 2 bersamaan
  (direvisi menjadi 16, lihat bagian "Perbaikan setelah tinjauan" di bawah),
  kunci tunggal lewat `map`), juga untuk `/api/v1/me/erase`. Batas per IP endpoint ini tidak diubah. Diuji di nginx
  1.30.6 sekali pakai: permintaan yang antre di `limit_req` belum dihitung `limit_conn` (penolakan baru terjadi
  setelah jeda), sesuai urutan fase preaccess nginx, dan urutan direktif di blok tidak berpengaruh. Akibat yang
  disadari: lebih dari 6 hash/detik di seluruh situs (mis. serangan dari beberapa IP) membuat login antre lalu 429,
  tetapi tiket, gerbang, dan SSE tetap jalan; sebelumnya api tumbang untuk semua.
- `GOMEMLIMIT=200MiB` api pindah ke compose dasar (dari overlay), agar berlaku sebelum overlay produksi aktif.
- Metrik `auth_*` (BL-40) didaftarkan di `/metrics` internal api (`cmd/api/main.go`, sekali; tes memeriksa
  keberadaannya). Orkestrator tidak perlu menambahkannya lagi.

### Diusulkan, tidak diterapkan

- (Ralat: semafor argon2id sudah ada di `authn/password.go`, `ArgonConcurrency` = 2, antre maks. 10 detik lalu
  503 + Retry-After.) Usulan awal: semaphore argon2id di `authn` (jalur pemilik): maks. 2 hash bersamaan per
  proses, menunggu dengan batas waktu konteks lalu 503/429; opsional parameter OWASP m=19 MiB, t=2, p=1 untuk hash baru dengan rehash saat login. Setelah
  itu `gw_auth` bisa dinaikkan (mis. 120/menit burst 60) dan batas global gateway dilonggarkan.
- `AUTH_RATE_REGISTER_PER_HOUR` dinaikkan pada hari pendaftaran massal di satu Wi-Fi (bawaan 60/jam per `/24`).
- Proxy depan: `limit_conn addr 10` dihapus atau minimal 600, `/api/v1/stream` dan `/absensi/api/v1/scans` dikecualikan
  dari `limit_req general` (L4-06, langkah user).
- Web: 429/5xx pada refresh diperlakukan seperti galat jaringan (sesi tidak dikosongkan, coba lagi dengan jeda).
- `gw_api` 50 r/s per IP cukup untuk sekitar 250 peserta yang polling halaman pembayaran (5 detik) di satu Wi-Fi;
  naikkan ke 100 r/s bila uji dengan peserta lebih banyak menunjukkan 429 di API umum.
- Kapasitas teruji dicatat di `docs/ops/runbook.md` setelah uji dijalankan di stack demo (templat tabel di
  `scripts/loadtest/README.md`).

## Perbaikan setelah tinjauan (BL-15, BL-39)

### Verifikasi rantai audit di monitor

- Temuan nyata: `audit.Verify` membaca `audit_head`, seluruh `audit_log`, lalu checkpoint terakhir dalam tiga
  pernyataan autocommit tanpa snapshot bersama. Entri yang ter-COMMIT di antara pembacaan head dan baris, atau
  checkpoint yang ditulis setelah baris terbaca, membuat rantai utuh tampak rusak, dan `audit_chain_invalid`
  langsung dikabarkan (stage menetap). Perbaikan: monitor memanggil `audit.Verify` di dalam transaksi
  `REPEATABLE READ READ ONLY` (`verifySnapshot`), jadi ketiganya dibaca dari satu snapshot. Paket audit tidak
  diubah (`Verify` sudah menerima `Querier`, dan `pgx.Tx` memenuhinya). Endpoint admin `/admin/audit/verify` di api
  masih memanggil `Verify` langsung di pool; itu wilayah pemilik paket audit/admin (dicatat sebagai tindak lanjut).
- Pertahanan berlapis: hasil rusak pertama tidak dilaporkan; verifikasi diulang `auditRetry` (1 menit) kemudian
  dan baru dilaporkan 1 bila tetap rusak. Kerusakan yang menetap tetap terdeteksi dalam sekitar 1 menit tambahan.
- Verifikasi tidak lagi berjalan di dalam putaran monitor. `auditLoop` berjalan di goroutine sendiri dengan tenggat
  `auditTimeout` (2 menit) per verifikasi, terpisah dari `roundTimeout` (25 detik); putaran hanya membaca hasil
  terakhir. Verifikasi yang lambat tidak lagi membuat `dlq` dan `webhook_failed` bernilai -1.
- Galat verifikasi diulang dengan backoff berlipat (1, 2, 4, 8 menit, maks. `MONITOR_AUDIT_INTERVAL`), bukan tiap
  menit, sehingga tabel yang terlalu besar untuk diverifikasi dalam tenggat tidak dipindai penuh tiap menit.
- Belum dikerjakan (wilayah paket audit): verifikasi bertahap dari checkpoint terakhir dengan membaca baris secara
  streaming. `loadRows` masih memuat seluruh `audit_log` ke memori; batas 256 MiB worker tetap menjadi batas skala.
  Bila `audit_log` mendekati ratusan ribu baris sebelum itu dikerjakan, naikkan `MONITOR_AUDIT_INTERVAL` atau
  matikan (`off`) dan verifikasi lewat endpoint admin.

### `gw_hash_conn`

- Temuan nyata: `limit_conn gw_hash_conn 2` berkunci tunggal untuk seluruh situs, tidak mengantre, dan slotnya
  dipegang sepanjang permintaan (termasuk siteverify Turnstile saat register). Dua permintaan lambat cukup untuk
  membuat semua login lain langsung 429, padahal api sudah punya semafor argon2id sendiri yang mengantre sampai
  10 detik. Perbaikan: plafon dinaikkan menjadi 16 sebagai pengaman kasar (16 permintaan menunggu di api hanya
  memakai memori kecil; hash tetap maks. 2 bersamaan oleh semafor api). `gw_hash` 6 r/s dan batas per IP tidak
  diubah.

