# Plan: Eventbemhim — Prototipe Integrasi Sistem "Event BEM/HIM" (Kelompok 3)

> Status: **v2 FINAL**, Sabtu 17-10-2026 ±02:20 WIB. Hasil workflow verifikasi `wf_faff668d-843` sudah diterapkan: 107 agen, riset 12 topik, review adversarial 6 lensa, 2 skeptis per temuan; 43 temuan serius terkonfirmasi, 1 ditolak, 68 minor. Jawaban user pukul 02:05 juga sudah masuk: H 09:00 WIB, sistem tidak disentuh, tanpa pernyataan AI, Google/SMTP lengkap. Tidak ada rahasia di file ini; kredensial hanya ada di `.env` lokal.

## 0. Ringkasan perubahan v1 → v2 (baca ini dulu)

1. **Gerbang pra-tidur M0a.** Dikerjakan inline ±20 menit sebelum loop, selagi user masih bangun: cek izin bypass, deny-list, `.env`, smoke test Tripay/SMTP/Docker/GitHub, pasang alat, dan memunculkan dialog izin macOS sekarang (draw.io, Word) agar tidak muncul tengah malam. Setelah lulus, user mengetik `/goal`.
2. **Mitra absensi benar-benar terpisah.** Modul Go sendiri dan kontainer `absensi-db` sendiri; komunikasi dengan core hanya lewat REST dan webhook. Ini memenuhi syarat dosen "bukan sekadar seed di DB yang sama".
3. **Multi-organisasi** (BEM UNIPI, HIMA TI). Panitia adalah anggota org, dan semua endpoint panel di-scope per org.
4. **Pembayaran.**
   - Interface netral `payment.Provider` + ADR "Tripay vs anjuran dosen Midtrans/Xendit".
   - State machine lengkap: kursi, kedaluwarsa, bayar telat, bayar ganda, refund manual.
   - Rekonsiliasi lewat `transaction/detail`.
5. **Tiket → pass** disinkronkan berbasis versi (PUT idempoten, tombstone). Ada **kode pendek 8 karakter** untuk input manual di gerbang.
6. **Webhook mitra → core** mengikuti Standard Webhooks: tanda tangan dibuat per percobaan, retry sampai 24 jam.
7. **Audit trail tamper-evident.** Rantai HMAC dihitung di Go dengan kunci di luar DB; role DB aplikasi tidak punya hak UPDATE/DELETE/TRUNCATE.
8. **Auth.**
   - OTP 6 digit untuk verifikasi email dan reset sandi.
   - Cookie `__Host-`.
   - Penautan akun Google yang aman.
   - Google login dan SMTP **lengkap malam ini** (keputusan user).
9. **UI.** Warna resmi UNIPI `#0A6370`; font Bricolage Grotesque + Atkinson Hyperlegible (self-host); tanpa dark mode; scanner memakai tema gelap tersendiri.
10. **Gateway bind `127.0.0.1:3017`.** Domain ternyata di belakang Cloudflare dan origin-nya belum dikonfigurasi, jadi ada langkah manual baru (§14).
11. **Dokumen.**
    - Anggaran halaman per bab.
    - Gerbang otomatis `check-report`, `check-claims`, `check-refs`.
    - Render final lewat Word.
    - Tanpa humanizer atau pass anti-deteksi; tanpa pernyataan AI (keputusan user).
12. **Loop.**
    - Bypass permissions + deny-list.
    - `/goal` berbasis output `make dod`.
    - Gate waktu absolut dengan H = 09:00 WIB.
    - ≤8 agen aktif.
    - uji-zetset dan setelan sistem tidak disentuh.

## 1. Context

Ini tugas kelompok MK **Arsitektur dan Integrasi Sistem** di UNIPI (dosen Nana Supiana, S.Kom., M.Kom.; TI5, 2026/2027). Kelompok 3 mengerjakan **Event BEM/HIM: Pendaftaran, Tiket, dan Absensi QR**.

**Masalah**
- Pendaftaran lewat Google Form, pembayaran transfer manual, absensi lewat grup WhatsApp.
- Panitia sulit merekap peserta, tiket, dan dana sponsor.
- Sertifikat dibuat manual satu per satu.

**Sumber kebenaran ketentuan: `docs/KETENTUAN_DOSEN.md`**
- Isinya kutipan verbatim PDF tugas (hasil `pdftotext -layout`): panduan umum, Wajib 1–3, teknologi, format laporan, kriteria beserta deskripsinya, jadwal, ketentuan presentasi, catatan penting, dan blok K3.
- Dibaca orkestrator setiap kali bangun, dan oleh semua agen dokumen.

**Kewajiban**
- **Wajib 1:**
  - 1 layanan utama (API + DB);
  - 1–2 sistem mitra mock yang "**bukan sekadar data seed di DB yang sama**";
  - 1 dashboard web;
  - repo Git dengan link di laporan.
- **Wajib 2:**
  - REST API berautentikasi;
  - event/webhook antarlayanan lewat queue;
  - audit trail lintas sistem (siapa, kapan, apa, dari sistem mana).
- **Wajib 3:** laporan ≤20 halaman, slide ≤15, demo ≤5 menit.
- **K3:**
  - payment gateway sandbox + absensi QR lewat event/webhook;
  - alur bayar → tiket → scan QR → hadir → sertifikat;
  - **360-degree view peserta**;
  - **audit trail pendanaan**.

  Pola kuncinya: event/webhook chain, 360 view, dan otomatisasi sertifikat.

**Penilaian**

| Kriteria | Bobot | Yang dinilai |
|---|---|---|
| Analisis | 15 | Kedalaman current state |
| Arsitektur | 20 | Pemilihan pola (API/event/SSO/CQRS/MDM) beserta justifikasinya |
| Aplikasi & demo | 25 | Prototipe berjalan, ≥2 sistem terintegrasi, audit trail berfungsi |
| Security | 10 | Autentikasi, proteksi data, prinsip UU PDP |
| Presentasi | 15 | Kejelasan, pembagian topik, kualitas jawaban |
| Dokumentasi | 15 | Kerapian, link repositori |
| Nilai tambah | +3 / +2 | Test suite / inovasi |

**Presentasi dan pengumpulan**
- Presentasi 15 menit **sudah termasuk** demo ≤5 menit, ditambah 5 menit tanya jawab. Semua anggota tampil dengan topik dibagi merata.
- Laporan dikumpulkan Minggu ke-9 lewat email, berupa PDF + PPTX bernama `Tugas_Kelompok3_[NamaKelompok]`.
- Kelompok 3 presentasi Minggu ke-11–12.

**Bila teks dosen berbeda dengan keputusan user**, yang dipakai keputusan user, dan perbedaannya dijelaskan di laporan atau ADR:
- NPM (dosen menulis NIM);
- Tripay (dosen menganjurkan Midtrans/Xendit untuk K1 & K3);
- 7 anggota (dosen menulis 4–5 orang; dikonfirmasi manual ke dosen).

**Hasil akhir**
- Repo privat `daaandiii/eventbemhim`; pukul 02:00 sudah dicek: repo ada, privat, dan masih kosong.
- `docker compose up` langsung jalan dengan **hanya port 3017** terbuka, siap dipasang di belakang nginx existing untuk `bemhim.dandi.biz.id`.
- Draf laporan, slide, diagram, dan test suite.
- Semua dikerjakan otomatis semalaman.

## 2. Keputusan

### Dari user (final)
| Hal | Keputusan |
|---|---|
| Stack | Go + React (Vite) + TypeScript + PostgreSQL |
| Container | `docker compose` + Dockerfile multi-stage; hanya port **3017** (gateway nginx internal), bind default `127.0.0.1` |
| Domain | `bemhim.dandi.biz.id`: Cloudflare (proxied) → nginx existing (server user) → 3017. Per 02:10 origin belum dikonfigurasi (302 ke situs lain) |
| Payment | Tripay **sandbox** (merchant `T38300`, callback JSON body); user menguji mode produksi sendiri |
| Broker | RabbitMQ |
| Auth | JWT sendiri + Google OIDC, **lengkap malam ini**; admin dari `ADMIN_EMAILS` (lebih dari satu; yang pertama `ADMIN_EMAILS (lihat .env)`) |
| Email | Notifikasi in-app + unduh PDF + SMTP `mail.dandi.biz.id` (`noreply@dandi.biz.id`, mode auto 465 SSL → 587 STARTTLS), **lengkap malam ini**; IMAP tidak dipakai |
| UI | Modern light, editorial |
| Cakupan | Aplikasi + laporan Bab 1–5 + slide ≤15 + diagram draw.io + test suite |
| Git | Commit ke `main` per milestone, repo privat, atas nama user, **tanpa** Co-Authored-By atau trailer apa pun |
| Identitas | UNIPI, Fakultas Ilmu Komputer, Prodi Teknologi Informasi, TI5 2026/2027; istilah **NPM** |
| Branding | BEM UNIPI + HIMA Teknologi Informasi; logo `~/Downloads/unipi.png` (825×825, alpha) di header/footer aplikasi, sertifikat, cover, dan slide |
| Anggota | Muhamad Dandi Aulia (NPM [NPM ketua]), Rayhan, Haykal, Eka, Sobirin, Tomi, Ihza. NPM anggota lain = `[NPM]`; nama kelompok placeholder "Gate3 Integrators" (user mengisi `identitas.local.json`) |
| Batas pagi (H) | **09:00 WIB**, Sabtu 17-10-2026. Setelah H loop lanjut memoles selama `main` selalu bisa didemokan |
| Sistem Mac | **Jangan sentuh apa pun**: stack uji-zetset tetap jalan, snapshot Time Machine dan auto-update tidak diubah, tanpa prune global |
| Pernyataan AI di laporan | Tidak dicantumkan |

### Keputusan saya (dicatat di `docs/DECISIONS.md`; yang struktural dibuatkan ADR)

**Arsitektur**
- **Monolith-first modular** untuk sistem inti (ADR-0001):
  - `api` + `worker`, dengan bounded context berupa paket Go;
  - mitra absensi terpisah (modul Go `absensi/` + kontainer `absensi-db`);
  - Tripay sebagai sistem eksternal.
- **Payment netral vendor** (ADR-0002): interface `payment.Provider` (Channels, Create, Status, ParseCallback) dengan satu adapter, `tripay`. Jalur ganti vendor = Branch by Abstraction. Adapter Midtrans tidak dibangun.
- **Multi-org**: tabel `organizations` + `org_members`.
  - Peran global hanya `participant` dan `admin`; panitia = anggota org.
  - Admin efektif = email ada di `ADMIN_EMAILS` **dan** sudah terverifikasi. Dicek per request dan tidak bisa diberikan dari panel.
- **Absensi path-mode** `/absensi/`: cookie core dibuang di gateway, CSP dan Trusted Types khusus. Host-mode (`bemhim-absensi.dandi.biz.id`) = COULD karena butuh DNS user.

**Data dan format**
- **Kode tiket**: 20 byte acak → 32 karakter Crockford base32 (isi QR), ditambah `short_code` 8 karakter unik global untuk input manual.
- **Waktu** (ADR-0003):
  - semua kolom `timestamptz` UTC, `TZ=UTC` di kontainer;
  - `events.timezone` default `Asia/Jakarta`;
  - tampilan WIB berbahasa Indonesia.
- **Audit** (ADR-0004): rantai HMAC di Go, kunci `AUDIT_HMAC_KEY` di env, serialisasi lewat `audit_head`.

**Email dan notifikasi**
- **Email**: `MAIL_DELIVERY=log|sink|smtp`. Malam ini:
  - `smtp` dengan `MAIL_SMTP_RECIPIENT_ALLOWLIST=<ADMIN_EMAILS>` dan `MAIL_SMTP_MAX_SENDS=2`;
  - penerima lain → `suppressed` (tercatat di `email_log`);
  - domain RFC 2606 (`example.com` dan sejenisnya) selalu disuppress;
  - pagi hari user mengosongkan allowlist dan batasnya.
- **Verifikasi email dan reset sandi** memakai OTP 6 digit, bukan tautan.
- **Notifikasi in-app** = kartu status + toast saat status berubah + feed "Aktivitas" peserta (diturunkan dari audit). Pusat notifikasi dengan status sudah-dibaca berada di luar cakupan.

**Sertifikat, simulasi, bahasa**
- **Sertifikat**: PDF disimpan sebagai `bytea`. Selama `CERT_OFFICIAL=false`, ada watermark "SPESIMEN, PROTOTIPE TUGAS KULIAH AIS" dan banner aplikasi "Prototipe tugas kuliah, pembayaran mode sandbox".
- Tidak ada endpoint simulasi pembayaran di biner produksi. Simulasi lewat `cmd/tripaysim` (menandatangani body dengan private key) dan simulator di dashboard Tripay.
- UI berbahasa Indonesia dengan sapaan "Anda"; wordmark `APP_NAME=EventBEMHIM`.

## 3. Arsitektur

```
Pengunjung ─► Cloudflare (proxied) ─► nginx existing (server user, TLS) ─► 127.0.0.1:3017
                                                                              │
                                          gateway (nginx-unprivileged, satu-satunya port)
                                       ┌──────────────────┼───────────────────┐
                                       /                /api/             /absensi/
                                      web               api ◄────webhook──── absensi  ← SISTEM MITRA
                                     (SPA)              (Go)                 (Go + UI scanner,
                                                     outbox │ ▲ SSE           modul & DB sendiri)
                                                            ▼ │                  ▲
                                                       RabbitMQ ──► worker ───────┘ PUT /passes (REST + API key)
                                                                    (Go: relay, ticketing, absensi-sync,
                                                                     certificates, notifications, sweeper)
  postgres (DB eventbem, core) ◄── api, worker              absensi-db (DB absensi, mitra) ◄── absensi
  Eksternal: Tripay sandbox (create/detail + callback JSON HMAC) · Google OIDC · SMTP mail.dandi.biz.id
```

**Layering:**
1. Presentation (SPA React, UI scanner mitra)
2. API Gateway (nginx)
3. Business Logic (Go, per bounded context)
4. Data Access (pgx)
5. Data Storage (dua Postgres + RabbitMQ)

**Bounded context** diturunkan dari Functional Decomposition 5 langkah (P3), dicatat di `docs/architecture/decomposition.md`:

| Bounded context | Paket Go |
|---|---|
| Identity & Access | `auth`, `org` |
| Event Catalog | `events` |
| Registration & Ticketing | `registration`, `ticket` |
| Payment (+ ACL Tripay) | `payment`, `payment/tripay` |
| Attendance (+ ACL Absensi) | `attendance`, `absensiclient` |
| Certification | `certificate` |
| Funding Ledger | `ledger` |
| Audit | `audit` |
| Notification | `mailer`, `notify` |

**Matriks level integrasi (P5).** Kriteria per titik: konsistensi data, isolasi, UX, proses lintas, volume, latency.

| Titik | Level | Mekanisme |
|---|---|---|
| core → Tripay | L2 | REST create/detail + callback webhook HMAC (async) |
| worker → absensi | L2 | REST `PUT /passes/{ticket_ref}`, idempoten per versi |
| absensi → core | L2 | Webhook Standard Webhooks, async + retry |
| api ↔ worker | L1 + L2 | Shared DB **hanya di dalam sistem inti** + outbox → RabbitMQ; antarsistem tidak pernah berbagi DB |
| core ↔ Google | L2 | OIDC code + PKCE |
| Panel | L3 | Widget "Pemindaian terbaru (sumber: Absensi)" lewat proxy core + provisioning perangkat dari panel. UI scanner milik mitra, tidak diklaim L3 |
| Alur bayar → sertifikat | L4 | BPMN to-be; choreography + state projection |

**Orkestrasi vs koreografi.** Disajikan sebagai tabel P5 di Bab 3.4.
- Event internal dikoreografikan. Terhadap Tripay dan absensi, core bertindak sebagai koordinator lewat ACL.
- Kelemahan koreografi ("sulit dilacak") ditutup dengan:
  - `VIEW v_registration_lifecycle`;
  - deteksi alur macet per transisi;
  - `correlation_id = registration_id`;
  - audit berantai.
- Tidak memakai engine orkestrasi seperti Temporal/Camunda (berat dan menjadi SPOF).
- ESB ditolak karena SPOF, beban governance, dan biaya (P4).
- Untuk pertanyaan "RabbitMQ juga terpusat?": broker hanya merutekan, dan dengan outbox + quorum queue, broker mati hanya menunda proses.

### 3.1 Compose & jaringan

**Service**
- `name: eventbemhim`.
- Long-running: `gateway`, `web`, `api`, `worker`, `absensi`, `postgres`, `absensi-db`, `rabbitmq`.
- One-shot (tanpa profile, `restart: "no"`):
  - `db-init`: bootstrap role idempoten dengan `psql -v ON_ERROR_STOP=1`, password hex dari env;
  - `rabbitmq-init`: membuat user `eventbem_app` dan `eventbem_monitor`;
  - `migrate`: biner core subcommand `migrate` dengan DSN owner; ErrNoMigrations dianggap sukses.

**`depends_on`**
- migrate ← db-init (completed) ← postgres (healthy).
- api ← postgres + migrate; **tidak** bergantung rabbitmq.
- worker ← postgres + rabbitmq + migrate.
- absensi ← absensi-db (healthy).
- gateway tanpa depends_on healthy (memakai upstream `resolve`).

**Jaringan**

| Jaringan | Anggota | Catatan |
|---|---|---|
| `edge` | gateway, web, api, absensi | subnet `EDGE_SUBNET`, default `172.30.17.0/24` |
| `core` | api, worker, postgres, rabbitmq, one-shot | internal |
| `partner` | api, worker, absensi | internal |
| `absensi_db` | absensi, absensi-db | internal |
| `egress` | api, worker | akses keluar ke Tripay/SMTP/Google |

**Port dan resource**
- Satu-satunya port yang dipublish: `${GATEWAY_BIND:-127.0.0.1}:3017:8080`. Postgres dan RabbitMQ (5672/15672/15692) tidak dipublish, jadi tidak bentrok dengan Postgres Homebrew lokal di 5432.
- Semua service long-running:
  - `restart: unless-stopped`;
  - log json-file `max-size 10m`, `max-file 3`;
  - **`mem_limit` per service**: api 256M, worker 256M, absensi 128M, web 64M, gateway 64M, postgres 512M, absensi-db 256M, rabbitmq 768M.
- Image buatan sendiri:
  - `cap_drop: [ALL]`, `no-new-privileges`, `pids_limit: 256`;
  - `read_only` + tmpfs `/tmp` (untuk nginx juga `/var/cache/nginx` dan `/etc/nginx/conf.d`).

**Postgres 18.6**
- Volume `pgdata:/var/lib/postgresql`, **bukan** `/data` (di PG 18 mount ke `/data` membuat entrypoint exit 1).
- Healthcheck `pg_isready -h 127.0.0.1`.

**RabbitMQ**
- `hostname: rabbitmq` (data disimpan per node name).
- `vm_memory_high_watermark.absolute=384MiB`, `quorum_queue.wal_max_size_bytes=64000000`.
- User dari env (bukan guest).
- Healthcheck `rabbitmq-diagnostics -q check_port_connectivity`.

**Profil dan compose tes**
- Profil opsional: `observability` (Prometheus/Grafana) dan `tools` (seed, tripaysim).
- `docker-compose.test.yml`: `name: ebh-test`, tanpa publish port, ditambah Mailpit (mode sink).

**DoD** memeriksa `docker compose ps -a`: `db-init`, `rabbitmq-init`, dan `migrate` harus Exited(0).

### 3.2 Gateway nginx

**Image dan template**
- `nginxinc/nginx-unprivileged:1.30.6-alpine3.24`, dipin dengan digest.
- Template di `/etc/nginx/templates/default.conf.template`; `default.conf` bawaan dihapus; `NGINX_ENVSUBST_FILTER=^GW_`.
- Healthcheck memanggil `/gw-healthz`, yang hanya ada di config hasil render. Dengan begitu envsubst yang gagal ikut terdeteksi.

**Resolver dan proxy**
- `resolver 127.0.0.11 valid=10s ipv6=off`.
- Upstream api/web/absensi memakai `zone` + `server x:8080 resolve`.
- `proxy_http_version 1.1` ditulis eksplisit.

**Real IP dan header permintaan**
- `set_real_ip_from ${GW_TRUSTED_PROXY}` + `real_ip_header X-Real-IP`.
- `X-Forwarded-Proto` hanya dipercaya dari proxy tepercaya.
- `X-Request-ID` diteruskan bila ada, dibuat bila belum.
- Semua `proxy_set_header` ditulis di level server.

**Rate limit per IP** (dibuat longgar untuk Wi-Fi kampus/CGNAT)

| Rute | Batas |
|---|---|
| api | 50r/s, burst 100 |
| grup auth (login, register, forgot, reset, verify, google) | 60r/m, burst 30 |
| refresh | 120r/m |
| callback Tripay dari IP whitelist | dikecualikan |
| scans | tidak dibatasi di gateway (dibatasi per perangkat di aplikasi) |
| koneksi SSE | `limit_conn` 100/IP |

Status penolakan: `limit_req_status 429` dengan body JSON.

**SSE `/api/v1/stream`:** `proxy_buffering off`, `proxy_cache off`, `gzip off`, timeout 1 jam, `proxy_pass_header X-Accel-Buffering`.

**Header keamanan**
- Ditulis sekali di level server dengan `always`.
- `Permissions-Policy` lewat `map $uri`: `camera=(self)` hanya untuk `/absensi/`.
- CSP berjalan Report-Only dulu dan **wajib enforce paling lambat M9**. CSP `/absensi/` menambahkan `'wasm-unsafe-eval'` dan `require-trusted-types-for 'script'`.
- `gzip_types` ditambah `application/wasm`; `absolute_redirect off`.
- Log JSON memakai `$uri`, jadi query string tidak ikut tercatat.

**Diblokir dari publik (404)**
- `/metrics`
- `/api/v1/webhooks/absensi`
- `/absensi/api/v1/passes`
- `/absensi/api/v1/devices` (kecuali `/devices/enroll`)
- `/absensi/api/v1/webhook-deliveries`
- `/absensi/api/v1/status`

Panggilan internal memakai `http://api:8080` dan `http://absensi:8080`.

**Lain-lain**
- `location /absensi/`: `proxy_set_header Cookie ""` dan `proxy_hide_header Set-Cookie`.
- `client_max_body_size 10m`; khusus callback 64k.

### 3.3 Dockerfile & image

Setiap image dipin `name:tag@sha256` (daftar di §16), lalu diperbarui di M0 dengan `docker buildx imagetools inspect`.

- **Build context dan `.dockerignore`:** satu build context per layanan (`backend/`, `absensi/`, `web/`, `gateway/`). Masing-masing punya `.dockerignore` deny-by-default yang mengecualikan `.env*`, `node_modules`, `.git`, `*.db`, `*.rvf*`, `.claude*`, `.swarm`, `graphify-out`, `.agent`, `coverage`, `docs`.
- **Build Go:**
  - builder `golang:1.27.2-alpine3.24` dengan `GOTOOLCHAIN=local`;
  - `CGO_ENABLED=0`, `-trimpath`, `-ldflags='-s -w'`;
  - cache mount `/go/pkg/mod` dan `/root/.cache/go-build`;
  - runtime `gcr.io/distroless/static-debian13:nonroot`;
  - `go.mod` memakai `go 1.27.0` (tidak boleh di atas 1.27.2);
  - tes integrasi diberi build tag `integration`.
- **Healthcheck:**
  - setiap biner punya subcommand `healthcheck`, dipanggil lewat exec form `["CMD","/app/<svc>","healthcheck"]` karena distroless tidak punya shell;
  - worker membuka listener internal `:8081` untuk `/healthz` dan `/metrics`.
- **Web dan label:**
  - build web memakai `node:24.22.0-bookworm-slim`, lalu disajikan dengan nginx-unprivileged;
  - semua image buatan sendiri diberi `LABEL org.opencontainers.image.vendor=eventbemhim`.

### 3.4 Platform Go (`internal/platform`)

**URL dan cookie**
- `PUBLIC_BASE_URL` wajib diisi (lokal `http://localhost:3017`).
- Semua URL absolut dibuat lewat helper `Abs()`: redirect_uri Google, callback/return Tripay, isi email, dan QR `/verify`.
- Flag `Secure` cookie ditentukan dari skema `PUBLIC_BASE_URL`, tidak pernah dari `r.TLS`, Host, atau `X-Forwarded-*`. Di http lokal, nama cookie tanpa prefix `__Host-`.

**IP klien dan rate limit**
- `X-Real-IP` hanya dipercaya bila `RemoteAddr` berada di `EDGE_SUBNET`. Pakai helper chi v5.5 bila tersedia; `middleware.RealIP` tidak dipakai (deprecated).
- Rate limit di aplikasi per akun, email, atau perangkat (httprate).

**Server, waktu, format**
- `http.Server{ReadHeaderTimeout: 5s, IdleTimeout: 120s}`.
- `Clock` disuntikkan (untuk sweeper, auto-close, seed); pgx scan dalam UTC; password DSN berformat hex.
- Paket `idfmt`: Rupiah `Rp25.000`, tanggal "Sabtu, 24 Oktober 2026, 09.00 WIB".
- Tipe `Secret` dengan `LogValue` = `[REDACTED]`; log slog JSON berisi `request_id` dan `correlation_id`.

**ID, migrasi, klien HTTP**
- UUID: paket stdlib `uuid` Go 1.27 (`NewV7`) bila tersedia (cek `go doc uuid`), selain itu `github.com/google/uuid`. Wajib ada tes round-trip dengan pgx.
- Migrasi: goose v3.29 (embed FS, `WithSessionLocker`), hanya dijalankan service `migrate`. Absensi menjalankan migrasinya sendiri saat start.
- Klien HTTP keluar: timeout 10–15 dtk, User-Agent eksplisit, body JSON dibaca pada semua status.

## 4. Alur & spesifikasi integrasi

### 4.0 Alur utama (sequence untuk laporan & demo)
1. **Daftar.** Peserta dengan email terverifikasi mendaftar + consent → `registrations(pending_payment)`; kursi ditahan lewat `seats.Acquire` (`FOR UPDATE`).
2. **Buat transaksi.** Pilih kanal → `payments(CREATING)` → Tripay `transaction/create` → `UNPAID` → instruksi VA/QRIS (polling + SSE).
3. **Callback.** Tripay → `POST /api/v1/payments/callback/tripay` (JSON, HMAC atas raw body). Dalam satu transaksi: PAID, registrasi `confirmed`, ledger, audit, outbox `ticket.requested`. Balas `{"success":true}`.
4. **Tiket.** Worker: outbox relay → RabbitMQ → consumer *ticketing* menerbitkan tiket → `ticket.issued`.
5. **Sinkron ke mitra.** Consumer *absensi-sync* → `PUT /absensi/api/v1/passes/{ticket_ref}` → `pass.registered` → email "tiket siap" (QR inline) + status di aplikasi.
6. **Scan.** Petugas gerbang memakai perangkat yang terdaftar per event, scan kamera atau input kode pendek → absensi memvalidasi → webhook Standard Webhooks ke core.
7. **Hadir.** Core mencatat `attendances`, tiket `used`, audit, `attendance.recorded` → penghitung hadir live.
8. **Sertifikat.** Event ditutup (manual atau otomatis `ends_at + close_grace`) → `event.closed` → sertifikat PDF (nomor seri, QR `/verify/{kode}`) → email + unduh.
9. **Kegagalan.** Retry bertingkat (10 dtk → 1 mnt → 10 mnt) → DLQ; monitor alur macet; panel Integrasi (admin).

### 4a. Adapter Tripay (`internal/payment/tripay`)

**Env**

| Variabel | Isi |
|---|---|
| `TRIPAY_BASE_URL` | default `https://tripay.co.id/api-sandbox`; produksi `https://tripay.co.id/api`; jangan `payment.tripay.co.id` (302) |
| `TRIPAY_MERCHANT_CODE`, `TRIPAY_API_KEY`, `TRIPAY_PRIVATE_KEY` | kredensial merchant |
| `TRIPAY_CALLBACK_URL` | `${PUBLIC_BASE_URL}/api/v1/payments/callback/tripay` |
| `TRIPAY_CALLBACK_IP_ALLOWLIST` | kosong = log-only |
| `TRIPAY_CALLBACK_VERIFY` | `off` \| `detail` |
| `PAYMENT_CHANNELS_ALLOWLIST` | daftar kanal yang ditampilkan |

**Signature.** `Sign(merchantCode, merchantRef, amount int64) = hex(HMAC-SHA256(privateKey, merchantCode + merchantRef + strconv.FormatInt(amount,10)))`. Unit test wajib memakai vektor resmi (§16). Verifikasi callback dibuat sebagai fungsi terpisah.

**Body `transaction/create` (JSON)**
- `method`, `merchant_ref` (ASCII), `amount` = Σ price × qty (satu item tiket, qty 1, sku = slug event).
- `customer_name`, `customer_email`; `customer_phone` hanya bila kanal mewajibkan.
- `order_items`, `callback_url`, `return_url`, `expired_time` absolut, `signature`.

Dari respons disimpan: `raw_create` yang sudah diredaksi, plus reference, checkout_url, pay_code, pay_url, qr_string, qr_url, expired_time, dan fee_*.

**Kanal, status, rekonsiliasi**
- `GET merchant/payment-channel` di-cache 5 mnt, lalu difilter: active, rentang minimum/maximum, dan allowlist. Harga tiket seed ≥ Rp10.000 agar kanal VA ikut muncul.
- Status selalu lewat `transaction/detail`; `check-status` tidak dipakai.
- Create yang timeout direkonsiliasi lewat `merchant/transactions?merchant_ref=`.
- Rentang `expired_time` per kanal disimpan sebagai tabel statis (§16), karena API kanal tidak mengembalikannya.

**Decoder toleran tipe**
- `paid_at`: int | string | null
- `pay_code`: string | number
- `percent`: number | string
- min/max: boleh null
- `merchant_ref`, `note`: nullable
- `is_closed_payment`: int

**Handler callback**
- Hanya menerima POST; body dibatasi `MaxBytesReader` 64 KiB lalu dibaca utuh dengan `io.ReadAll`.
- `X-Callback-Signature` di-trim, di-lowercase, di-hex-decode, lalu dibandingkan dengan HMAC byte mentah memakai `hmac.Equal`.
- `X-Callback-Event` harus `payment_status`.
- JSON di-unmarshal dari byte yang sama. Tidak boleh ada middleware yang membaca body lebih dulu.
- `payment_callbacks` menyimpan raw body (bytea), header, IP, signature_valid, sha256 body, dan UNIQUE(reference, status).

**Alat uji**
- **Fake Tripay** (untuk tes) meniru quirk tipe dan galat HTTP 400 berformat JSON.
- **`cmd/tripaysim`**:
  - mengirim POST JSON dengan header `X-Callback-Event: payment_status` dan `X-Callback-Signature`;
  - body mengikuti struktur resmi, dengan `note=SIMULATED-tripaysim`;
  - skenario PAID, EXPIRED, FAILED, REFUND, nominal salah, dan replay 3×.

### 4b. Mesin status pendaftaran, pembayaran & kursi

**Registrasi**
- `registrations.status`: `pending_payment → confirmed | expired | cancelled`; `confirmed → refunded`.
- Kolom tambahan: `hold_until`, `confirmed_payment_id`, `amount_idr` (snapshot), `certificate_name`.
- Kursi terpakai = pending_payment ∪ confirmed.
- Unik parsial (event_id, user_id) untuk status aktif; POST ulang mengembalikan registrasi aktif yang sudah ada.

**`seats.Acquire(tx, eventID)`:** `events FOR UPDATE` → cek status published dan jendela daftar → COUNT < capacity. Dipakai untuk:
- daftar baru;
- daftar ulang (mengaktifkan kembali baris expired/cancelled milik user yang sama);
- event gratis (langsung confirmed + outbox, tanpa payment maupun ledger);
- PAID yang datang terlambat.

**Pembayaran**
- `payments.status`: `CREATING → UNPAID → PAID | EXPIRED | FAILED`; `CREATING → CREATE_FAILED`; `PAID → REFUND`.
- Kolom: `superseded_at`, `refund_state`, `simulated`, `expires_at`, `paid_at`, `provider_ref` (UNIQUE, nullable).
- Unik parsial (registration_id) WHERE status IN ('CREATING','UNPAID') AND superseded_at IS NULL.

**Membuat transaksi tanpa memegang lock selama HTTP**
1. **tx1:** kunci registrasi, validasi, INSERT CREATING (`merchant_ref = 'EBH-' + 32 hex UUIDv7`), perpanjang hold, audit.
2. **HTTP create** dengan timeout 15 dtk:
   - `expired_time` 45 mnt untuk QRIS/QRIS_SHOPEEPAY/DANA/SHOPEEPAY, 120 mnt untuk kanal lain;
   - `return_url` = `${PUBLIC_BASE_URL}/app/pendaftaran/{id}`.
3. **tx2:** `UPDATE … SET status = CASE WHEN status='CREATING' THEN 'UNPAID' ELSE status END`.

Penanganan kegagalan:
- 4xx atau `success:false` → CREATE_FAILED.
- Timeout, 5xx, atau galat parse → status tetap CREATING, lalu direkonsiliasi. Bila tidak ditemukan dalam 10 mnt → CREATE_FAILED.
- Header `Idempotency-Key` wajib; double-click mengembalikan attempt yang aktif.

**Hold kursi:** now() + 15 mnt saat mendaftar. Setelah attempt dibuat: max(expires_at attempt yang masih bisa dibayar) + 15 mnt.

**Satu fungsi `ApplyProviderStatus`** dipakai bersama oleh callback, sweeper, dan tombol "Cek status" (hanya pemilik, throttle 30 dtk).
- Urutan kunci baku: registrations → payments → tickets → events.
- Lock tidak pernah dipegang selama I/O jaringan.

**Callback PAID**
| Kondisi | Tindakan |
|---|---|
| Event sudah batal | refunds(event_cancelled) |
| Registrasi masih pending | confirmed + ledger (ticket_income = amount, fee = fee_merchant) + outbox |
| Registrasi expired/cancelled, kursi masih ada | `seats.Acquire` berhasil → confirmed + audit `payment.late_accepted` |
| Registrasi expired/cancelled, kursi penuh | refunds(late_payment_full) |
| Sudah confirmed lewat payment lain | refunds(duplicate_payment) |

Setiap PAID yang terverifikasi selalu tercatat di ledger.

**Status lain**
- EXPIRED/FAILED hanya mengubah payment yang bersangkutan.
- REFUND: payment → REFUND, refunds completed, reversal ledger. Bila payment itu adalah confirmed_payment_id dan tiket belum dipakai → registrasi refunded + tiket void + outbox `ticket.revoked`.

**Cek nominal:** `total_amount − fee_customer == amount` dan `amount_received == total_amount − total_fee`.

**Balasan callback**
- 200 `success:true`: diproses, duplikat, transisi usang, atau merchant_ref tidak dikenal (disimpan sebagai orphan).
- 401 `success:false`: signature salah.
- 5xx: galat transien.

**Sweeper worker** (tiap 1 mnt, dengan `pg_try_advisory_lock`)
- tx pendek `SKIP LOCKED LIMIT 50`; `transaction/detail` dipanggil di luar tx.
- Masih UNPAID → perpanjang 5 mnt, dengan batas keras expires_at + 60 mnt → EXPIRED + needs_review.
- Registrasi baru di-expire bila tidak ada attempt CREATING/UNPAID.
- Provider seed dan payment simulated dilewati.

**Fitur**
- MUST:
  - aksi panel "Tandai sudah dikembalikan" (catatan wajib → reversal ledger + audit);
  - pembatalan oleh peserta (pending tanpa attempt aktif, atau event gratis sebelum mulai);
  - pembatalan event oleh panitia (hanya bila 0 confirmed).
- SHOULD: "Ganti metode" (superseded_at + peringatan bahwa kode lama masih aktif).

**Tes wajib**
- PAID setelah expired, saat kursi masih ada dan saat penuh.
- Dua PAID untuk registrasi yang sama.
- Create timeout lalu PAID.
- tx2 yang terlambat tidak menurunkan status.
- REFUND sebelum dan sesudah hadir.
- Replay 3× = 1 efek.
- Sweeper saat Tripay down.
- Proses paralel tanpa deadlock.

### 4c. Tiket → pass mitra

**Kolom `tickets`**
- `registration_id` UNIQUE.
- `code`: isi QR, tidak pernah di-log.
- `short_code char(8)` UNIQUE.
- `status`: issued | used | void.
- `version`: naik saat terbit, void, erase, atau jadwal event berubah.
- `absensi_synced_version`.

"Siap dipindai" diturunkan dari synced_version ≥ version.

**Kontrak mitra:** `PUT /absensi/api/v1/passes/{ticket_ref}` dengan body {event_ref, pass_code, short_code, valid_from, valid_until, status active|revoked|erased, version}.
- Upsert hanya bila version lebih besar. Versi ≤ yang tersimpan → 200 berisi versi tersimpan.
- revoked/erased disimpan sebagai tombstone; erased mengosongkan kode.
- PUT tidak pernah mereset `used_at`. Tidak ada DELETE.
- `GET passes?event_ref=&after=` dipakai untuk mendeteksi drift.
- Mitra hanya menyimpan sha256(pass_code) dan short_code.

**Consumer absensi-sync** (bind ticket.issued, ticket.revoked, registration.cancelled, user.erased) → `syncTicket(id)`:
- membaca state terkini, lalu PUT;
- bila sukses, satu tx: `absensi_synced_version = GREATEST(...)`;
- pada sinkron pertama, outbox `pass.registered` dikirim sekali.

**Pemulihan:**
- sweeper tiap 30–60 dtk untuk tiket yang tertinggal;
- tombol "Sinkronkan ulang gerbang" di panel (diaudit);
- re-PUT otomatis saat gerbang dibuat.

**Email dan korelasi**
- Email "tiket siap" diikat ke `pass.registered` (dedupe `<ticket_id>:ticket_ready`). Sebelum itu UI menampilkan "Tiket terbit, sedang didaftarkan ke gerbang".
- Korelasi lintas sistem memakai `ticket_ref`.

**Tes**
- revoke lalu create basi tidak menghidupkan pass;
- absensi mati lalu sweeper memulihkan;
- versi lebih tinggi tidak mereset used_at;
- erase menghasilkan tombstone tanpa PII.

### 4d. Gerbang & pemindaian (mitra)

**Perangkat terikat ke satu event**
1. Panel → core → `POST /absensi/api/v1/devices` {event_ref, label, valid_from, valid_until} → {device_id, enroll_token}. Token sekali pakai, TTL 15 mnt.
2. Panel menampilkan QR, tautan `/absensi/pasang#t=<token>`, dan kode 8 karakter.
3. HP menukarnya lewat `POST /devices/enroll` dan menerima token perangkat 32 byte. Server menyimpan hash-nya; di HP disimpan di `sessionStorage`.
4. Perangkat bisa dicabut seketika lewat DELETE, dan otomatis dicabut saat `event.closed`.

**`POST /absensi/api/v1/scans`** {client_scan_id (UUID), code | short_code, scanned_at}. Server sendiri yang menentukan `entry_method`. Urutan dalam satu tx:
1. Cek (device_id, client_scan_id). Bila sudah ada, kembalikan hasil tersimpan dengan `replayed:true`.
2. Bila baru: `UPDATE passes SET status='used' … WHERE code_hash=$h AND event_ref=<event perangkat> AND status='active' AND now() dalam jendela RETURNING`.
3. 0 baris → klasifikasikan penyebabnya.

Constraint: unik parsial scans(pass_id) WHERE result='valid'.

**Hasil pemindaian**: semua dibalas HTTP 200 dengan field `result`. 4xx hanya untuk request rusak atau kunci tidak sah.

| result | Arti / tampilan |
|---|---|
| VALID | lolos |
| ALREADY_RECORDED | perangkat sama, ≤30 dtk; tampilan netral |
| DUPLIKAT | "Sudah dipakai pukul 09.12 WIB di {label}" |
| SALAH_EVENT | tiket untuk event lain |
| DICABUT | pass dicabut |
| BELUM_DIBUKA / KEDALUWARSA | di luar jendela; pakai scanned_at bila selisih ≤6 jam dan maju ≤2 mnt |
| TIDAK_DIKENAL | "arahkan ke meja panitia" |
| INVALID_FORMAT | format kode salah |

**Normalisasi kode dan rate limit**
- Normalisasi Crockford: huruf besar, buang spasi/strip, O → 0, I/L → 1, tolak U.
- Input manual gagal dibatasi 10/mnt/perangkat (lalu 429); semua permintaan dibatasi 3 r/s per perangkat.

**UI scanner** (vanilla JS lewat `go:embed`)
- State machine:
  - deteksi dijeda selama submit;
  - kode yang sama dalam ≤10 dtk → toast netral.
- Jaringan lambat:
  - timeout 5–6 dtk → antrean localStorage, dikirim ulang dengan id yang sama (backoff + jitter);
  - label "MENUNGGU SINYAL, belum terverifikasi" berwarna netral.
- Umpan balik:
  - VALID kembali ke kamera setelah 1,5 dtk;
  - galat harus diketuk untuk ditutup;
  - `aria-live="assertive"`.
- Kamera:
  - Wake Lock diminta ulang saat halaman terlihat;
  - `getUserMedia` diulang bila track berakhir;
  - `<video playsinline muted autoplay>`, facingMode environment.
- Decoder QR:
  - BarcodeDetector native hanya bila `getSupportedFormats()` memuat `qr_code`;
  - selain itu ponyfill `barcode-detector@3.2.2` (IIFE) + `zxing-wasm@3.1.3` reader.wasm yang di-host sendiri, tanpa CDN.
- Keamanan dan fallback:
  - DOM hanya lewat textContent/createElement;
  - izin kamera ditolak → instruksi + input kode pendek;
  - hasil offline tidak pernah ditampilkan sebagai VALID.

**Tes**
- replay id = 1 efek;
- dua scan paralel → satu VALID;
- input kode pendek;
- normalisasi Crockford;
- gagal ke-11 = 429;
- antrean yang tersinkron setelah ends_at tetap VALID.

### 4e. Webhook absensi → core

**Format Standard Webhooks**
- `webhook-id`: sama di setiap retry.
- `webhook-timestamp`: diperbarui tiap percobaan.
- `webhook-signature`: `v1,<base64 HMAC-SHA256(secret, id.timestamp.body)>`.
- Rotasi secret = kirim dua tanda tangan dipisah spasi.

Di sisi core: toleransi ±5 mnt, `hmac.Equal`, dedupe lewat `inbound_webhooks(source, webhook_id)` sebagai PK.

**Event:** `scan.accepted` dan `scan.rejected`. Body: ticket_ref, scan_id, client_scan_id, event_ref, scanned_at, received_at, device_label, entry_method, result, reason.

**Pemrosesan di core** (sinkron, dalam satu tx)
- Validasi invarian: tiket milik event itu, status issued, waktu di dalam jendela.
- Lolos → attendances (UNIQUE ticket_id, UNIQUE external_scan_id) + tiket used + audit + outbox `attendance.recorded`.
- Melanggar invarian → `attendance_rejections` + audit, tetap dibalas 2xx.
- `scan.rejected` hanya dicatat ke timeline/audit.

**Retry di sisi absensi:** 10 dtk, 30 dtk, 2 mnt, 10 mnt, 30 mnt, 1 jam, lalu per jam sampai 24 jam → failed.

**API mitra (internal, untuk panel Integrasi):**
- `GET webhook-deliveries?status=`
- `POST webhook-deliveries/{id}/retry`
- `GET status`

**Tes**
- core mati (TTL dipadatkan), kehadiran masuk setelah core pulih;
- replay = 1 efek;
- tiket event lain ditolak.

### 4f. Penutupan event & sertifikat

**Status dan penutupan event**
- `events.status`: draft | published | closed | cancelled.
- Tutup manual lewat dialog informatif yang tidak memblokir:
  - N hadir akan menerima sertifikat;
  - M tidak hadir;
  - K nama perlu dicek;
  - tiket belum tersinkron;
  - tombol pratinjau.
- Tutup otomatis saat `ends_at + close_grace`: worker menjalankan `UPDATE … WHERE status='published' … RETURNING` + outbox dalam tx yang sama.

Kedua cara tetap menerbitkan sertifikat otomatis (syarat dosen).

**Consumer certificates**
- Bereaksi pada `event.closed` (fan-out `certificate.requested` per peserta hadir), **dan** pada `attendance.recorded` bila event sudah closed.
- Idempoten lewat `certificates UNIQUE(registration_id)`; hanya untuk registrasi confirmed.

**Nama di sertifikat**
- Diambil dari `registrations.certificate_name`, yang diisi dari profil atau klaim Google.
- Validasi NFC, 3–80 karakter. Peringatan lunak untuk huruf kecil semua, kapital semua, atau hanya satu kata.
- Bisa diubah sampai event closed. Setelah itu dibalas 409, dan tersedia tombol "Ajukan perbaikan nama" (Pasal 30 UU PDP, tenggat 72 jam di panel).

**Pengaturan per event**
- judul (default "Sertifikat Peserta");
- kode org;
- maksimal 2 penandatangan berupa teks.

Pratinjau lewat `POST /orgs/{org}/events/{id}/certificate/preview`: watermark PRATINJAU, tanpa baris DB, tanpa menaikkan counter, `no-store`.

**Nomor seri dan kode verifikasi**
- Format `{seq:03}/SERT/{ORG}/{bulan_romawi}/{tahun}`; seq per (org, tahun) lewat `INSERT … ON CONFLICT DO UPDATE … RETURNING`, dihitung dalam zona Asia/Jakarta.
- `verify_code` acak 128-bit (26 karakter base32), terpisah dari nomor seri.
- SHOULD, terbit ulang:
  - reason_code wajib;
  - nomor seri dan verify_code tetap;
  - `certificate_files` berversi;
  - `certificate.reissued` → email.

**PDF**
- Pustaka gopdf v0.38.2, A4 landscape 842×595 pt, font TTF statis (§7).
- Nama diperkecil otomatis dengan MeasureTextWidth, maksimal 2 baris; `OnGlyphNotFoundSubstitute '?'`.
- QR boombuler dengan quiet zone 4 modul, berisi `/verify/{kode}` dari `PUBLIC_BASE_URL`.
- Memuat logo UNIPI dan watermark spesimen selama `CERT_OFFICIAL` belum true.

**Halaman `/verify/{code}`:** hanya menampilkan nama, event, tanggal, dan status; `X-Robots-Tag: noindex`; rate limit 30/mnt/IP.

**Tes**
- webhook yang masuk 10 mnt setelah close tetap menghasilkan sertifikat;
- nama 80 karakter tetap muat;
- replay tidak memakan nomor;
- dua event dari org yang sama di bulan yang sama mendapat nomor berbeda;
- event yang ditutup 1 Nov 00.30 WIB tercatat bulan XI.

### 4g. Status perjalanan, view 360 & SSE

**Fungsi murni `DeriveJourney(reg, payment, ticket, attendance, cert, event, now)`** menghasilkan:
- `journey.code`:
  - awaiting_payment
  - ticket_pending (+ flag delayed bila >120 dtk)
  - ticket_issued (+ flag ready_to_scan)
  - checked_in
  - certificate_issued
  - absent
  - expired
  - cancelled (+ reason)
  - refunded
- `next_action {kind, deadline_at}`.

Dipakai oleh `/me/registrations`, panel, dan view 360. Funnel dihitung kumulatif per milestone. Wajib ada tes tabel.

**Label dan tampilan**
- Label UI dua baris (judul + teks bantu), tanpa pemisah "·".
- Contoh varian delayed: "Penerbitan tiket tertunda. Pembayaran Anda sudah tercatat aman, tidak perlu membayar lagi."
- QR hanya dirender saat ticket_issued.

**CTA halaman event menurut keadaan**
- Masuk untuk mendaftar
- Daftar / Daftar gratis
- Lanjutkan pembayaran (+ tenggat)
- Lihat status tiket / Lihat tiket
- Unduh sertifikat
- Daftar lagi
- Kuota penuh / Pendaftaran ditutup

**Polling = jalur utama**, hanya membaca DB lokal:
- `refetchInterval` berupa fungsi: 5 dtk saat awaiting, 2 dtk saat ticket_pending, turun ke 15 dtk setelah ±3 mnt;
- `staleTime 0`, `refetchOnWindowFocus 'always'`.

**SSE = akselerator**
- Koneksi: api membuka satu koneksi AMQP consume-only, memakai queue classic server-named exclusive (TTL 60 dtk, max-length 1000) yang terikat ke whitelist event.
- Payload dan routing: payload hanya sinyal invalidasi {type, id, v}; hub merutekan per owner/org, buffer 16.
- Keep-alive: heartbeat `: ping` tiap 20 dtk; header `Cache-Control: no-cache, no-transform` dan `X-Accel-Buffering: no`.
- Autentikasi: lewat tiket SSE sekali pakai 60 dtk (`POST /api/v1/stream/ticket`); maksimal 3 stream per user.
- Penghitung hadir: me-refetch attendance-summary, bukan increment di klien.

**View 360** = read model di DB core.
- Kartu status diambil dari tabel sumber.
- Timeline diambil dari `audit_log` (difilter subject/org/event), dengan badge `source_system` serta request_id/correlation_id.
- Tidak ada panggilan ke mitra saat halaman dibuka.
- SHOULD: tombol "Cek sinkron mitra".

**Feed "Aktivitas" peserta** (notifikasi in-app) = timeline audit milik user, difilter ke aksi yang relevan.

### 4h. RabbitMQ, outbox & ketahanan

**Topologi (vhost `eventbem`)**

| Exchange | Tipe | Routing key / catatan |
|---|---|---|
| `eventbem.events` | topic | alternate-exchange `eventbem.unroutable` (fanout) |
| `eventbem.retry` | topic | `<tier>.<q>` |
| `eventbem.requeue` | topic | `*.<q>` |
| `eventbem.dlx` | direct | `<q>` |

**Quorum queue**

| Queue | Event yang di-bind |
|---|---|
| ticketing | ticket.requested |
| absensi-sync | ticket.issued, ticket.revoked, registration.cancelled, user.erased |
| certificates | event.closed, certificate.requested, attendance.recorded |
| notifications | pass.registered, certificate.issued, certificate.reissued, payment.expired, auth.* (email OTP lewat worker) |

**Argumen queue dan retry**
- Argumen queue:
  - `x-delivery-limit=5`;
  - DLX → `eventbem.dlx` dengan rk `<q>`, `x-dead-letter-strategy=at-least-once`;
  - `x-overflow=reject-publish`, `x-max-length=100000`;
  - consumer timeout 300000 (certificates 600000).
- Tier retry `eventbem.retry.10s|1m|10m`:
  - `x-message-ttl` per queue (bisa diubah lewat env untuk tes);
  - DLX ke `eventbem.requeue`.
- Nama DLQ: `eventbem.<q>.dlq`.

**Consumer**
- Ack setelah commit.
- Galat transien dan `eb-attempt < 3` → publish salinan ke tier retry (header `eb-attempt`, `eb-origin-queue`, `eb-last-error` tanpa PII) dengan confirm, lalu Ack.
- Galat permanen → publish ke dlx, lalu Ack.
- **Jangan** Nack(requeue) untuk kegagalan: di 4.3 itu tidak menaikkan delivery-count, jadi bisa loop tanpa batas. Nack(requeue) hanya saat shutdown.
- `processed_messages(consumer, message_id)` sebagai PK di dalam tx bisnis; consumer berbasis state.

**Outbox**
- Leader relay tunggal lewat `pg_try_advisory_lock` pada koneksi dedicated (konstanta tidak bentrok dengan goose `4097083626`).
- Ticker 1 dtk; `FOR UPDATE SKIP LOCKED LIMIT 100`.
- Publish mandatory + persistent, `message_id = event_id`, `correlation_id = registration_id`; menunggu confirm 5 dtk.
- Tidak publish saat broker mengirim NotifyBlocked; baris >7 hari dibersihkan; payload hanya berisi ID.

**Koneksi**
- worker: 2 koneksi (publish, consume); api: 1 koneksi (consume untuk SSE).
- Satu channel per goroutine; `Qos(n, 0, false)`; supervisor reconnect ditulis manual.
- Prefetch: ticketing 10, absensi-sync 5, certificates 1, notifications 5.

**Operasi dan pemantauan**
- **Panel DLQ (admin):**
  - intip lewat `ch.Get` + masking + Nack(requeue);
  - requeue = kirim salinan ke `eventbem.requeue` dengan rk `manual.<q>`, lalu Ack + audit.
- **Circuit breaker per dependensi di worker:** 5 gagal beruntun → consumer terkait di-cancel, probe tiap 30 dtk.
- **SHOULD, check-in manual di panel:** alasan wajib, `source='panel'`, diaudit; disinkronkan ke mitra lewat `POST passes/{ref}/checkin`.
- **Monitor invarian** (metrik `registrations_stuck{stage}` + panel):
  - confirmed tanpa tiket >2 mnt;
  - tiket belum tersinkron >5 mnt;
  - CREATING >5 mnt;
  - UNPAID melewati expires_at + grace;
  - event closed, peserta hadir tapi tanpa sertifikat >10 mnt;
  - outbox pending >1 mnt;
  - DLQ >0;
  - webhook failed >0.

## 5. Model data

### DB `eventbem` (core)

**Identitas & organisasi**
- `organizations`(id, slug citext, name, short_code, logo)
- `org_members`(org_id, user_id PK, added_by, added_at)
- `users`(email citext, full_name, npm?, role participant|admin, email_verified_at, password_hash?, token_version, created_via, erased_at, adult_confirmed_at, is_demo)
- `identities` UNIQUE(provider, subject)
- `refresh_tokens`(family, hash, replaced_by, rotated_at, revoked)
- `auth_codes`(user_id, purpose verify|reset, code_mac, expires_at, attempts, used_at)

**Event, pendaftaran, pembayaran**
- `events`(org_id NOT NULL, UNIQUE(id, org_id), status, starts_at, ends_at, timezone, capacity, price_idr bigint, close_grace, cert_title, cert_signatories jsonb, requires_npm, allow_minors default false, version, poster?)
- `registrations`, `payments` (§4b)
- `payment_callbacks`
- `refunds`(payment_id unique, amount, reason, status, method, note, decided_by, completed_at)

**Tiket, kehadiran, sertifikat**
- `tickets` (§4c)
- `attendances`(ticket_id UNIQUE, external_scan_id UNIQUE, source, entry_method, scanned_at, received_at)
- `attendance_rejections`
- `certificates`(registration_id UNIQUE, serial UNIQUE, verify_code UNIQUE, recipient_name, current_version, revoked_at)
- `certificate_files`(certificate_id, version, pdf bytea, sha256, reason_code)
- `certificate_counters`(org_id, year, last_seq)

**Keuangan, consent, audit**
- `ledger_entries`(org_id NOT NULL, event_id, amount bigint CHECK > 0, direction, kind ticket_income|fee|sponsor|expense|refund, UNIQUE(kind, source_type, source_id), reverses_entry_id UNIQUE NULL); append-only
- `consents` (append-only), `privacy_notices`(versi, sha256)
- `audit_log`, `audit_head`, `audit_checkpoints` (§8.2)

**Integrasi**
- `outbox`, `processed_messages`
- `inbound_webhooks`(source, webhook_id PK)
- `email_log`(dedupe_key unique, status sent|failed|suppressed, suppress_reason; tanpa body maupun token)
- `VIEW v_registration_lifecycle`

**Aturan umum:** uang selalu BIGINT rupiah; waktu selalu `timestamptz`; FK ke ledger/audit memakai RESTRICT.

### DB `absensi` (kontainer sendiri)
- `clients`(api_key_hash, webhook_url, webhook_secret)
- `devices`(event_ref, label, key_hash, valid_from, valid_until, revoked_at, last_seen_at)
- `enroll_tokens`
- `passes`(ticket_ref PK, event_ref, code_hash UNIQUE, short_code UNIQUE, status, version, valid_from, valid_until, used_at, used_by_device)
- `scans`(UNIQUE(device_id, client_scan_id), pass_id, result, reason, entry_method, scanned_at, received_at; unik parsial (pass_id) WHERE result='valid')
- `webhook_deliveries`

## 6. Kontrak API

Kontrak dibekukan di M0 sebelum track paralel dimulai. Sumbernya `backend/api/openapi.yaml` dan `absensi/api/openapi.yaml`.

### Core `/api/v1`

| Grup | Endpoint |
|---|---|
| Auth | register (selalu 202), login, refresh, logout, logout-all, verify-email {email, code}, resend-verification, forgot-password, reset-password {email, code, new_password}, google/login, google/callback, (SHOULD) google/unlink |
| Me | GET/PATCH me; me/registrations[/{id}] (journey + next_action); PATCH me/registrations/{id} (certificate_name); me/tickets; me/certificates; me/activity; me/export; me/erase; me/consents/{purpose}/withdraw |
| Publik | events, events/{slug}, verify/{code}, payments/channels |
| Peserta | POST events/{id}/registrations (idempoten); POST registrations/{id}/payments (Idempotency-Key); POST payments/{id}/check; POST registrations/{id}/cancel; GET tickets/{id}/qr; GET certificates/{id}/pdf |
| Panitia `/orgs/{orgId}/…` | dashboard; events[/{id}]; events/{id}/{participants, gates, gates/scans, close, certificate/preview, attendance-summary, attendances/manual}; participants/{uid}/360; certificates/{id}/reissue; ledger; ledger/export; refunds; audit |
| Admin `/admin/…` | users, orgs, orgs/{id}/members, system/health, queues, queues/{q}/dlq, queues/{q}/requeue, audit, audit/verify, integrations/flows |
| Webhook & SSE | payments/callback/tripay (publik); webhooks/absensi (internal); stream; stream/ticket |

### Absensi `/absensi/api/v1`

| Endpoint | Catatan |
|---|---|
| PUT/GET passes | |
| POST passes/{ref}/checkin | SHOULD |
| POST/GET/DELETE devices | |
| POST devices/enroll | |
| POST scans, GET scans/recent | |
| GET webhook-deliveries, POST webhook-deliveries/{id}/retry | |
| GET status | |

Autentikasi: API key klien core; perangkat memakai header `X-Device-Key`.

### Aturan kontrak
- Setiap operasi wajib punya `security` dan `x-authz`, berisi salah satu: public, participant, org-member, admin, hmac-tripay, hmac-absensi, core-api-key, device-key.
- Operasi yang ditampilkan di laporan diberi `x-report: true`.
- Rute didaftarkan lewat `reg.Handle(method, pattern, policy, h)`. Tes `chi.Walk` gagal bila ada rute tanpa policy.
- Matriks peran diuji untuk anon, participant, panitia-BEM, panitia-HIMA, dan admin (hasil yang diharapkan: 401/403/404/2xx).

## 7. Frontend & desain

### Stack (dipin eksplisit)
Aturan pemasangan: npm satu-satunya package manager, selalu dengan versi eksplisit, tanpa `@latest`.

| Kategori | Paket |
|---|---|
| Inti | react & react-dom 19.3.1, vite 8.3.4, @vitejs/plugin-react 6.1.2, typescript ~6.0.3 (bukan 7.x) |
| Routing & data | react-router 8.4.0 (react-router-dom dilarang), @tanstack/react-query 5.104.3, openapi-fetch 0.17.0 |
| Styling | tailwindcss + @tailwindcss/vite 4.3.3 |
| Form | react-hook-form 7.90.0, @hookform/resolvers 5.9.1, zod 4.6.7 |
| Chart & QR | recharts 3.10.1 + react-is 19.3.1, qrcode.react 4.2.0 |
| Tes | vitest 5.0.5, jsdom 30.1.3, @testing-library/react 16.3.3 (+ dom 10.4.2, jest-dom 7.0.1), msw 3.0.3 (impor dari `msw/http`), @playwright/test 1.64.1 (project chrome + chromium cadangan) |
| Lint/format | @biomejs/biome 2.5.15 (`css.parser.tailwindDirectives: true`) |

Setup:
- shadcn: `npx shadcn@4.22.0 init -t vite --base radix`; ikon Phosphor.
- tsconfig tanpa baseUrl; paths `@/*`.
- Codegen tipe dijalankan terisolasi (hasilnya di-commit): `npx -y -p typescript@5.9.3 -p openapi-typescript@7.13.0 openapi-typescript …`.
- `.nvmrc` 24; engines `^24.15.0 || >=26`.

### Token desain (ditulis ke `docs/design/MASTER.md` di M1)

| Token | Nilai |
|---|---|
| primary | `#0A6370` (warna resmi UNIPI) |
| ring | `#058A9E` |
| background / card | `#F4F6F6` / `#FCFDFD` |
| foreground | `#0E1B1D` |
| muted / muted-foreground | `#E9EEEE` / `#4B5B5E` |
| border / input | `#DCE3E4` / `#7A8B8F` |
| destructive | `#B42318` |
| success | `#3A7A0C` di atas `#EDF5E4` |
| warning | `#8A5300` di atas `#FDF0D5` |
| radius | `.625rem` |
| chart ramp | `#6FB9C3`, `#3C9DAA`, `#13808F`, `#0A6370`, `#07464F` |

Scanner memakai palet sendiri:
- chrome `#0B1416`;
- VALID `#2F6B0A`;
- SUDAH DIPAKAI `#FFC21A` dengan teks `#141100`;
- DITOLAK `#A8201A`;
- MENUNGGU SINYAL biru-abu netral.

### Font
Semua di-self-host lewat Fontsource:
- Bricolage Grotesque untuk display (700/800).
- Atkinson Hyperlegible Next untuk body (400/700); hanya 400 yang di-preload.
- Atkinson Hyperlegible Mono hanya di halaman tiket/VA.
- Sertifikat memakai TTF statis dari keluarga yang sama + OFL.txt.
- Slide memakai Calibri/Arial.

### Aturan antislop
- Satu aksen warna.
- Tanpa em-dash, pemisah "A · B", atau eyebrow kapital.
- Status selalu ikon + label.
- Data seed diberi label "Data contoh".
- Tanpa dark mode, kecuali chrome scanner.

### Mikrocopy
- `docs/design/MICROCOPY.md` menjadi sumber tunggal, diturunkan ke `web/src/copy/id.ts` dan idfmt.
- Istilah baku: Masuk, Buat akun, Daftar event, Daftar gratis, Peserta, Panitia, Penyelenggara, NPM.
- Sapaan "Anda"; format Rupiah `Rp25.000`.
- Input datetime-local ditafsirkan sebagai Asia/Jakarta dan dikirim sebagai ISO `+07:00`.

### Halaman

| Area | Halaman |
|---|---|
| Publik | `/`, `/events`, `/events/:slug`, `/verify/:code`, `/login`, `/register`, `/lupa-password`, `/reset-password`, `/verifikasi-email`, `/privasi` |
| Peserta | `/app`: pendaftaran & status; `/app/pendaftaran/:id` (return_url Tripay); tiket + QR besar; sertifikat; aktivitas; profil + hak data PDP + akun Google tertaut |
| Panitia | `/panel/:org/…`: KPI + funnel + penghitung live; CRUD event; peserta + view 360; gerbang & perangkat; dana & sponsor + audit pendanaan; audit explorer; refund. Ada pemilih org |
| Admin | `/admin/…`: users, orgs, Integrasi/health/queue/DLQ, verifikasi audit |

### Checkout
- **Kanal** = `PAYMENT_CHANNELS_ALLOWLIST` (default QRIS, BRIVA, BNIVA, MANDIRIVA, BCAVA, DANA, SHOPEEPAY) ∩ kanal aktif ∩ rentang min/max.
- **Tampilan pilihan:** urutan grup QRIS → VA → e-wallet; kanal retail disembunyikan (ada biaya Rp3.000 di kasir).
- **Konfirmasi:** tampilkan "Total bayar Rp…"; dialog konfirmasi "berlaku sampai {jam} WIB"; banner sandbox tetap tampil.
- **Instruksi:** langkah dari Tripay dirender sebagai teks (`allow_html=0`); pindah ke Tripay lewat `window.location.assign`; ikon kanal di-cache lokal.

### Login dan tiket
- `/login` mendeteksi in-app browser (Instagram, FBAN/FBAV, Line, TikTok, WhatsApp). Bila terdeteksi, tombol Google dinonaktifkan, muncul "Buka di Chrome/Safari", dan tersedia tombol salin tautan. Tombol Google memakai logo G resmi.
- Tiket: QRCodeSVG level M, marginSize 4, ≥240 px, kode pendek mono di bawahnya.
- Unduhan PDF dan CSV memakai fetch → blob dengan header Bearer.

### Aksesibilitas & performa
- Aksesibilitas:
  - saat ganti rute, fokus pindah ke h1 dan `document.title` diperbarui;
  - `@axe-core/playwright` dijalankan di 6 layar kunci;
  - target sentuh ≥24 px; kontras WCAG 2.2 (teks 4,5:1, non-teks 3:1).
- Performa:
  - `React.lazy` untuk `/panel/*` dan `/admin/*`;
  - JS awal rute publik ≤250 KiB gzip (dicek di CI).
- Lain-lain: tag OG statis; poster default berupa sampul tipografis CSS.

### Skill desain di M1
Sebelum kode UI ditulis, jalankan:
- ui-ux-pro-max (design-system, persist MASTER.md);
- taste-skill, frontend-design;
- antislop-ui, antislop-layoutmobile, antislop-copywriting;
- design:design-system, design:ux-copy, design:accessibility-review, design:design-critique.

## 8. Keamanan, UU PDP, observability

### 8.1 AuthN & AuthZ

**OTP (verifikasi email dan reset sandi)**
- 6 digit, diisi di tab yang sama (`autocomplete=one-time-code`, `inputmode=numeric`).
- TTL 10 mnt, maksimal 5 percobaan.
- Disimpan sebagai `HMAC(AUTH_CODE_KEY, user|purpose|code)`.
- Kirim ulang dibatasi 3/jam/alamat.
- Tidak ada GET yang berefek; verify dan reset tidak membuat sesi.

**Register dan login**
- Register selalu dibalas 202. Email yang sudah terdaftar mendapat email "akun sudah ada" dan akunnya tidak diubah.
- Login gagal memakai pesan generik + hash argon2 dummy.
- Throttle per akun: 10 gagal/15 mnt.
- Akun yang belum terverifikasi tidak bisa login dan dihapus sweeper setelah 7 hari.
- Hash sandi: argon2id (x/crypto) format PHC, m=64MiB, t=1, p=2, dibandingkan dengan ConstantTimeCompare.

**JWT**
- HS256 dengan `kid`. `JWT_SIGNING_KEYS` berisi kunci ≥32 byte; kunci pertama yang menandatangani.
- Parser: WithValidMethods, WithIssuer, WithAudience, WithExpirationRequired, leeway 30 dtk.
- Klaim hanya `sub` + `tv`. Middleware memuat user per request untuk tv, status, admin efektif, dan keanggotaan org.
- Access token berlaku 15 mnt dan hanya disimpan di memori SPA.

**Refresh token**
- Cookie `__Host-ebh_rt` (HttpOnly, Secure, SameSite=Lax, Path=/).
- Rotasi + deteksi reuse dengan jendela 20 dtk.
- Logout-all dan reset sandi → semua family dicabut dan tv dinaikkan.
- SPA melakukan single-flight refresh lewat `navigator.locks` + BroadcastChannel.

**Google OIDC** (go-oidc v3.21.0, x/oauth2 v0.37.0)
- Scope `openid email profile`, tanpa offline access.
- state + nonce + PKCE S256 disimpan di cookie `__Host-ebh_oauth` terenkripsi AES-GCM (`OAUTH_COOKIE_KEY`), Max-Age 600, SameSite=Lax.
- `prompt=select_account`; nonce dicek manual (go-oidc tidak mengeceknya).
- Provider di-lazy-init; `GOOGLE_ISSUER` bisa di-override untuk tes.
- redirect_uri diambil dari `PUBLIC_BASE_URL`; client_secret tetap dipakai.

**Kebijakan penautan akun Google**

| Kondisi | Tindakan |
|---|---|
| `sub` sudah tertaut | login |
| email belum ada dan email_verified | buat user baru |
| akun berpassword tanpa identitas Google | wajib login dengan password (atau reset OTP) dulu, baru ditautkan |
| akun belum terverifikasi dengan email sama | diambil alih: password dihapus, sesi dicabut, audit |
| email_verified = false | ditolak |

Aturan tambahan:
- Google dianggap authoritative hanya untuk @gmail.com, atau bila email_verified dan `hd` terisi.
- Setiap penautan mengirim email notifikasi + audit `auth.google.linked`.
- Klaim picture tidak disimpan.
- `return_to` hanya boleh diawali `/app`, `/panel`, atau `/events`; tolak `//`, backslash, karakter kontrol, dan panjang >512.

**AuthZ org**
- `RequireOrgMember` dicek ke DB; setiap fungsi repository panel wajib menerima orgID.
- Objek milik org lain → 404. Akses admin lintas org diaudit.
- View 360 untuk panitia hanya mencakup peserta event org itu, dengan email dimasking; setiap pembukaan diaudit.
- `http.CrossOriginProtection` + `AddTrustedOrigin(PUBLIC_BASE_URL)`.

**Tes**
- IDOR/BOLA, akses lintas org, BFLA.
- Register dengan email yang sudah ada.
- Refresh paralel; reuse lewat 20 dtk.
- Admin yang dicabut dari ADMIN_EMAILS.
- Semua cabang penautan Google (dengan fake OIDC).

### 8.2 Audit trail (rantai MAC, tamper-evident)

**Kolom `audit_log`** (tanpa FK)
- `seq` bigint PK tanpa celah, `ts`, `kid`
- `actor_type`, `actor_id`, `source_system` (core | tripay | absensi | google-oidc | smtp | panel | seed | worker:<nama>)
- `action`, `entity_type`, `entity_id`, `subject_user_id`, `org_id`, `event_id`, `request_id`, `correlation_id`
- `ip_trunc` (/24 untuk IPv4, /48 untuk IPv6)
- `details_text` (JSON kanonis, hanya ID/nama field) + `details` jsonb GENERATED
- `prev_mac` UNIQUE, `mac`

**Serialisasi** lewat tabel `audit_head(id=1, seq, last_mac)`. Helper `db.InTx` mem-flush buffer audit sebagai pernyataan TERAKHIR sebelum COMMIT:
1. `UPDATE audit_head SET seq = seq + $n RETURNING seq, last_mac`
2. hitung MAC berurutan di Go
3. INSERT baris audit
4. `UPDATE audit_head SET last_mac`

Isolasi READ COMMITTED. Event keamanan yang gagal (mis. login gagal, signature salah) ditulis di tx terpisah.

**Rumus MAC:** `mac = HMAC-SHA256(AUDIT_HMAC_KEY[kid], json.Marshal([seq, ts.UnixMicro(), actor_type, actor_id, source_system, action, entity_type, entity_id, subject_user_id, org_id, event_id, request_id, ip_trunc, details_text, hex(prev_mac)]))`
- `ts` = waktu UTC dipotong ke µs.
- Satu fungsi `canonicalPayload` dipakai saat append maupun verify.
- Proses menolak start bila kunci kosong.

**Proteksi dan jangkar**
- Trigger BEFORE UPDATE/DELETE (row) dan BEFORE TRUNCATE (statement) melempar RAISE. Role app hanya punya INSERT dan SELECT.
- Jangkar: log stdout per append + `audit_checkpoints` tiap 1 mnt atau 50 entri.
- `/admin/audit/verify` mengembalikan valid_until_seq, first_broken_seq, head, dan status checkpoint; gauge `audit_chain_valid`.
- Aktor diturunkan dari kredensial yang terautentikasi, tidak pernah dari body.
- Di laporan disebut "tamper-evident", bukan "tamper-proof".

**Tes**
- konkurensi 2 pool × 50 goroutine;
- role app mendapat galat 42501 saat UPDATE;
- superuser DISABLE TRIGGER lalu UPDATE → terdeteksi;
- ekor yang dipotong terdeteksi lewat checkpoint;
- round-trip di `TZ=Asia/Jakarta`;
- rollback tidak meninggalkan celah.

### 8.3 DB least privilege & rahasia

**Role dan hak akses**
- `db-init`:
  - membuat role `eventbem_owner` (NOSUPERUSER, pemilik DB) dan `eventbem_app` (LOGIN);
  - menjalankan `REVOKE ALL ON DATABASE … FROM PUBLIC`;
  - memberi CONNECT ke app.
- Migrasi 00001 (dijalankan sebagai owner):
  - ALTER DEFAULT PRIVILEGES ke app;
  - `CREATE EXTENSION citext`;
  - REVOKE UPDATE, DELETE, TRUNCATE pada `audit_log` dan `ledger_entries` dari app.
- Superuser hanya dipakai service postgres dan db-init. api/worker mengecek `NOT rolsuper` saat start.
- `pool_max_conns`: api 10, worker 6.

**Rahasia per service** ditulis eksplisit di `environment` (tanpa env_file bersama)

| Service | Rahasia |
|---|---|
| api | TRIPAY_*, GOOGLE_*, JWT_SIGNING_KEYS, AUDIT_HMAC_KEY, AUTH_CODE_KEY, OAUTH_COOKIE_KEY, ABSENSI_API_KEY, DSN app |
| worker | SMTP_*, DSN app, AMQP, ABSENSI_API_KEY, kunci Tripay (untuk detail), AUDIT_HMAC_KEY |
| absensi | DSN absensi, webhook secret, hash API key klien |
| web, gateway | tidak ada |

**Larangan dan validasi**
- Kode tiket, device key, dan token tidak pernah di-log atau ditaruh di query URL.
- Validasi config hanya lewat `docker compose config -q` dan `/app/api config check` (mencetak nama variabel yang hilang saja).

### 8.4 UU PDP (UU 27/2022)

**Dasar hukum**
- UU 27/2022 berlaku penuh sejak 17-10-2024.
- PP 33/2026 berlaku 16-01-2027 dan belum ada di JDIH resmi, jadi laporan merujuk pasal UU.
- Lembaga PDP belum terbentuk.

**Consent**
- Checkbox wajib, tidak tercentang, terpisah dari S&K, berbahasa Indonesia.
- Menyebut data yang dikumpulkan (nama, email, NPM bila diminta, nomor HP hanya bila kanal mewajibkan), tujuan, serta versi dan tanggal pemberitahuan.
- Consent promosi opsional dan terpisah; checkbox usia ≥18 atau sudah menikah.
- Disimpan di `consents` (append-only) + `privacy_notices` (versi + sha256).

**Halaman `/privasi`** ditautkan dari beranda dan `/login`, dan memuat:
- pengendali (`PDP_CONTROLLER_NAME`, `PDP_CONTACT_EMAIL`), penyelenggara contoh, operator prototipe;
- data, tujuan, dasar pemrosesan, retensi, hak subjek;
- daftar prosesor: Tripay, Google, SMTP mail.dandi.biz.id, **Cloudflare** (transfer lintas negara, Pasal 56), dan mitra absensi.

**Hak subjek (MUST)**
- `me/export`: JSON + riwayat pemrosesan dari audit.
- `me/erase`, berurutan:
  1. wajib login ulang;
  2. mitra diperintah lebih dulu lewat PUT pass erased;
  3. users/registrations dianonimkan dan certificate_files dihapus;
  4. ledger/audit tetap utuh tanpa PII;
  5. `/verify` menampilkan "tidak tersedia";
  6. email notifikasi dikirim.
- PATCH me; withdraw consent.
- SHOULD: me/restrict, `dsr_requests` (tenggat +72 jam), `pdp_incidents`.

**Minimisasi dan retensi**
- Yang wajib hanya nama dan email; tidak mengumpulkan agama, kesehatan, foto, atau tanggal lahir.
- Ke Tripay hanya nama + email (+ HP bila wajib); `raw_create` diredaksi.
- Ke mitra hanya ticket_ref, kode, dan event_ref.
- PII dimasking di log; scanner tidak menyimpan gambar; `allow_minors` default false.
- Retensi: akun belum terverifikasi 7 hari (MUST); sisanya didokumentasikan di `docs/pdp/RETENSI.md`.

**Dokumen**
- MUST: `docs/ops/pdp-incident.md` (templat notifikasi 3×24 jam, Pasal 46).
- SHOULD: `docs/pdp/` berisi ROPA, RETENSI, DPIA (pemicu: penggabungan data di view 360, Pasal 34), PROSESOR, COMPLIANCE_MATRIX.
- Data demo selalu sintetis.

### 8.5 Keamanan aplikasi lain & CI

**Injeksi dan validasi input**
- Ekspor CSV menetralkan sel yang diawali `=`, `+`, `-`, `@`, tab, atau CR.
- Sort/filter memakai allowlist kolom; semua nilai dikirim sebagai parameter pgx.
- HTML server dan email memakai `html/template`; deskripsi event berupa teks atau markdown tanpa HTML.
- DTO per endpoint dengan `DisallowUnknownFields` (mencegah mass assignment role/org_id/harga).
- Nama dinormalisasi NFC; karakter Cc/Cf dibuang.

**Unggahan logo/poster**
- Hanya PNG/JPEG ≤2 MB; dimensi ≤4096×4096 dan ≤16 MP.
- Di-encode ulang sehingga EXIF terbuang; disimpan sebagai bytea + sha256.
- Disajikan dengan `nosniff` dan CSP `default-src 'none'; sandbox`; setiap unggahan diaudit.

**Anti-penyalahgunaan**
- Maksimal 2 pending_payment per user; mendaftar wajib email terverifikasi.
- Maksimal 5 attempt bayar per registrasi, 3 request/mnt/user.
- Email maksimal 3 per penerima per 24 jam; kuota global worker 200/jam.
- Callback dengan signature tidak valid hanya dicatat sebagai counter + sampel 2 KB.

**CI (`.github/workflows/ci.yml`)**
- Langkah:
  - govulncheck (x/vuln v1.9.0);
  - `npm audit --audit-level=high --omit=dev`;
  - gitleaks seluruh riwayat;
  - `go mod verify`, `npm ci`;
  - tes unit + integrasi.
- Setelan workflow:
  - `permissions: contents: read`;
  - action dipin ke SHA;
  - paths-ignore docs;
  - timeout 15 mnt;
  - concurrency cancel-in-progress.
- e2e compose hanya lewat `workflow_dispatch`.
- Dependensi di luar daftar pin wajib dicatat di DECISIONS.md.

### 8.6 Observability & panel Integrasi
- **Korelasi:** `request_id` diteruskan per hop (gateway → api → outbox → header AMQP → worker → webhook mitra), ditambah `correlation_id` di log, audit, dan AMQP.
- **Metrik Prometheus** di port internal yang tidak dirutekan gateway:
  - HTTP;
  - outbox_pending, outbox_lag_seconds;
  - queue depth;
  - webhook_failures;
  - payments per status;
  - registrations_stuck{stage};
  - email_throttled_total;
  - audit_chain_valid.
- **Health:** `readyz` api hanya bergantung DB. Broker, absensi, SMTP, Tripay, dan Google ditampilkan sebagai "degraded" di `admin/system/health`.
- **Panel Integrasi (admin):**
  - queue/DLQ lewat management API (user monitor), intip dan requeue;
  - status webhook mitra dan alur macet;
  - health per sistem;
  - mode MAIL_DELIVERY, flag TRIPAY_CALLBACK_VERIFY, dan status least-privilege DB.
- **Bab 3.6** disusun per tiga pilar: logs, metrics, tracing-lite.

## 9. Struktur repo

```
eventbemhim/
  docker-compose.yml  docker-compose.test.yml  .env.example  .gitignore  Makefile  README.md  THIRD_PARTY_NOTICES.md  .nvmrc
  backend/   go.mod  Dockerfile  .dockerignore  api/openapi.yaml  migrations/
             cmd/{api,worker,seed,tripaysim,mailtest}      (subcommand: migrate, healthcheck, config check)
             internal/{platform,idfmt,auth,org,events,registration,payment,payment/tripay,ticket,attendance,
                       absensiclient,certificate,ledger,audit,outbox,mq,mailer,notify,journey,pdp,admin}
  absensi/   go.mod  Dockerfile  .dockerignore  api/openapi.yaml  cmd/absensi  internal/  migrations/
             web/static/ (scanner + vendor: ponyfill, wasm, LICENSE)   README.md "Sistem Absensi QR (mitra)"
  web/       Dockerfile  .dockerignore  package.json  src/  e2e/
  gateway/   Dockerfile  templates/default.conf.template
  docs/      KETENTUAN_DOSEN.md  PLAN.md  PROGRESS.md  DECISIONS.md  MORNING_REPORT.md  RESUME.md  GOAL.txt  GOAL-HEADLESS.txt  TEAM.md
             spec/ (ekstrak hasil verifikasi)  architecture/{decomposition,glossary,data-governance,integration-patterns}.md  adr/
             design/{MASTER,MICROCOPY}.md  diagrams/(*.drawio + png/)  pdp/  demo/{STORYBOARD,naskah}.md
             laporan/{identitas.example.json, referensi.json, klaim.yaml, metrics.json, constants.json, RUBRIK.md, PEDOMAN_GAYA.md, img/}
             slides/{outline.json, timing.md, QA.md, paket-anggota/}
             ops/{deploy, cloudflare, manual-steps, runbook, watchdog, pdp-incident, pengumpulan}.md  ops/nginx-existing.conf.example
             tools/{package.json, build-laporan.mjs, build-slides.mjs, word2pdf.applescript, check-report.mjs, check-format.mjs, check-claims.mjs, check-refs.mjs}
  scripts/   agent/{env-check,env-set,disk-guard,mem-guard,heavy,status,resume-if-stalled}.sh  agent/com.eventbemhim.resume.plist.tmpl
             agent/git-hooks/{commit-msg,pre-push}  demo/chaos.sh  verify-dod.sh
  .github/workflows/ci.yml
```

**`.gitignore`**
- Rahasia: `.env*` (kecuali `.env.example`), `docs/laporan/identitas.local.json`.
- Artefak plugin/agen: `agentdb.rvf*`, `*.rvf`, `ruvector.db`, `.claude-flow/`, `.swarm/`, `graphify-out/`, `.agent/`, `CLAUDE.local.md`, `.claude/*.local.*`, `.claude/worktrees/`, `.superpowers/`.
- Hasil build/render: `docs/laporan/final/`, `artifacts/`, `*.mp4`, `*.webm`, `node_modules/`, `dist/`, `coverage/`.

**Tidak di-commit:** materi dosen (PDF) dan berkas final yang memuat NPM.

**`docs/PLAN.md`** adalah salinan plan ini dengan NPM dan email asli diganti (`[NPM ketua]`, "ADMIN_EMAILS (lihat .env)").

**Hooks.** Dipasang lewat `git config core.hooksPath scripts/agent/git-hooks` (config lokal repo, bukan global).
- `commit-msg` menolak trailer Co-Authored-By/Claude/Generated.
- `pre-push` menjalankan:
  - gitleaks;
  - grep pola PII (`.agent/pii-patterns.txt`) atas **isi diff** (`git log --all -p --format=`), bukan header author;
  - gerbang atribusi.

## 10. Milestone, prioritas & gate waktu

### 10.1 Milestone
| M | Isi | Selesai bila |
|---|---|---|
| **M0a** Gerbang pra-tidur | §11.1, dikerjakan inline selagi user bangun | tercetak `GERBANG PRA-TIDUR: LULUS`; user mengetik `/goal` |
| **M0** Fondasi | ekstrak hasil verifikasi ke `docs/spec/`; `KETENTUAN_DOSEN.md`; scaffold 3 modul; compose lengkap (db-init, rabbitmq-init, migrate); gateway; Dockerfile; OpenAPI v0 lengkap + x-authz (dibekukan); ADR 0001–0004; semua dependensi dipin (go.mod via `tools.go` ber-build-tag, package.json); CI skeleton; git hooks | `docker compose up --build -d` hijau; `curl 127.0.0.1:3017/api/healthz` 200; one-shot Exited(0); push |
| **M1** Desain | MASTER.md + MICROCOPY.md, token, shell layout, komponen dasar, halaman statis | lolos cek kontras (antislop-contrast) dan kritik desain |
| **M2** Core | migrasi; auth lengkap (password + OTP + Google OIDC + penautan); org/RBAC/admin; events CRUD; registrasi + consent + kursi; audit MAC; request-id | tes §8.1 dan §8.2 hijau |
| **M3** Payment | adapter Tripay, state machine §4b, callback, sweeper, rekonsiliasi, ledger, refund manual, tripaysim | ≥1 create sandbox nyata; replay 3× = 1 efek; nominal salah ditolak; tes §4b hijau |
| **M4** Async | outbox, topologi RabbitMQ, ticketing, notifications + mailer lengkap (semua templat, auto 465/587, allowlist/batas), SSE + polling | callback → tiket → email (Mailpit) lulus integrasi; DLQ/requeue bekerja |
| **M5** Mitra | modul absensi (DB, passes, devices + enroll, scans, webhook keluar + retry, UI scanner); absensiclient + sync + sweeper | tes §4c–§4e hijau |
| **M6** Hadir → sertifikat | attendance, penutupan event, sertifikat PDF + verify, 360 + activity, ledger/sponsor/ekspor CSV, API health/queues | alur ujung-ke-ujung via API hijau |
| **M7** Frontend | semua halaman §7 terhubung API; empty/loading/error state; polling + SSE | e2e Playwright alur peserta & panitia hijau; axe di 6 layar |
| **M8** Pengujian | unit + integrasi (testcontainers), kontrak (fake Tripay/SMTP/OIDC), e2e compose, CI | `make test` & `make e2e` hijau (output JSON) |
| **M9** Hardening | security review (OWASP API Top 10), CSP enforce, secrets scan, a11y, cek PDP | 0 temuan critical/high |
| **M10a/b** Dokumen | (a) draf paralel sejak M0; (b) final dari tag freeze: diagram, laporan, slide, naskah/video, README, ops | `check-report/claims/refs` 0 ERROR |
| **M11a/b** Final | (a) clone bersih → compose → test/e2e → tag freeze; (b) gitleaks + PII + atribusi → push → MORNING_REPORT | DoD §13 |

### 10.2 Paralelisasi

**Track**
- **A** backend core: M2 → M3 → M4 → M6.
- **B** absensi: M5.
- **C** frontend: M1 → M7.
- **D** dokumen: M10a, bertahap.

Kontrak bersama = OpenAPI yang dibekukan di M0.

**Kapasitas**
- **Maksimal 8 agen aktif total.** Alokasi awal A=3, B=2, C=2, D=1, dialokasikan ulang saat track selesai.
- Diatur lewat batching `parallel()` di skrip workflow.
- Jangan set `CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS=16`, karena RAM/swap yang jadi pembatas.

**Kepemilikan berkas**
- Satu penulis per modul/direktori pada satu waktu; reviewer read-only boleh paralel.
- Berkas bersama hanya diubah orkestrator:
  - compose*, Makefile, ci.yml, openapi.yaml, go.mod/go.sum, gateway/**;
  - .gitignore, .dockerignore, CLAUDE.local.md, .claude/**;
  - PROGRESS.md, DECISIONS.md. Track menulis keputusannya ke `docs/decisions/<track>.md`.

**Pengujian dan sumber daya**
- Agen hanya menguji paket miliknya. `docker compose`, e2e, dan port 3017 hanya dipakai orkestrator.
- Suite berat dijalankan lewat `scripts/agent/heavy.sh` (lockf `~/.eventbemhim/locks/heavy.lock`).
- Agen selalu memulai dengan `git status --short`.

**Git**
- Agen tidak commit dan tidak push. Orkestrator commit per track dengan path eksplisit, setelah tes track hijau.
- `graphify update .` dijalankan sekali per commit milestone (instruksi CLAUDE.md), bukan per agen.
- Worktree hanya cadangan bila terjadi bentrok.

**Sebelum meluncurkan run**, cek:
- `scripts/agent/mem-guard.sh`: memory free ≥20%; di bawah 10% → tunda dan kurangi paralel;
- disk-guard: ≥8 GiB untuk build berat.

### 10.3 Prioritas & gate waktu (H = 09:00 WIB)

T0 = output `date` saat plan disetujui (±02:30). Semua gate ditulis sebagai jam absolut di PROGRESS.md dan **tidak digeser**; yang dipotong adalah item berprioritas terendah.

| Gate | Jam | Target |
|---|---|---|
| **G1** | T0+0:45 (±03:15) | M0 hijau + push |
| **G2** | 06:30 | Irisan vertikal hijau via API+CLI: daftar + consent → Tripay create → tripaysim → outbox → tiket → PUT pass → scan → webhook → hadir → tutup → sertifikat → /verify, lengkap dengan audit dan ledger |
| **G3** | 07:30 | FEATURE FREEZE: UI peserta/panitia + 360/audit/ledger + tes inti |
| **G4** | 08:30 | M10b: dokumen final dari kondisi nyata |
| **G5** | 08:50 | M11b + tag `demo-ready` |

Setelah G5 loop tetap lanjut (SHOULD/COULD), asalkan `main` selalu bisa didemokan. Setiap peningkatan mengulang M11b.

**Penegakan**
- CronCreate one-shot per gate (menit tidak bulat).
- Agen menerima softDeadline/hardDeadline lewat `args` dan mengecek `date` sendiri.
- Run yang melewati gate dihentikan dengan TaskStop; sisanya ditandai DEFERRED.
- Setiap workflow berdurasi 45–60 mnt.

**MUST**
- **Platform:**
  - compose dengan 1 port;
  - events CRUD.
- **Auth dan akses:**
  - password + OTP;
  - Google OIDC **lengkap** (semua cabang penautan + tes fake OIDC);
  - JWT, RBAC, org, admin.
- **Pendaftaran dan pembayaran:**
  - registrasi + consent;
  - Tripay + callback + sweeper + ledger + refund manual.
- **Alur async dan mitra:**
  - outbox → RabbitMQ → tiket;
  - mitra absensi terpisah + UI scanner + kode pendek.
- **Hasil akhir alur:**
  - hadir → sertifikat + /verify;
  - 360 + feed aktivitas;
  - audit + verify.
- **PDP dan email:**
  - PDP dasar: consent, /privasi, masking, export/erase;
  - mailer SMTP **lengkap**: semua templat, auto 465/587, e2e Mailpit, mailtest ≤2 email nyata.
- **Kualitas:**
  - tes inti, seed, e2e API, gitleaks.
- **Dokumen:**
  - laporan, slide, diagram;
  - MORNING_REPORT yang terus diperbarui.

**SHOULD**
- **UI dan pengujian:**
  - UI Integrasi/DLQ;
  - Playwright penuh;
  - CI hijau.
- **Fitur pembayaran dan gerbang:**
  - ganti metode bayar;
  - check-in manual;
  - refund UI lengkap;
  - SSE.
- **Sertifikat dan akun:**
  - reissue/pratinjau sertifikat;
  - unlink Google.
- **Dokumen dan data:**
  - video demo;
  - `docs/pdp` lengkap;
  - impor CSV Google Form.

**COULD**
- **Kualitas dan operasional:**
  - Lighthouse;
  - profil observability;
  - auth_request;
  - chaos.sh.
- **Arsitektur dan fitur tambahan:**
  - host-mode absensi;
  - OG `/e/{slug}`;
  - ringkasan LPJ;
  - QR berputar;
  - DSR/insiden.
- **Desain:**
  - kritik desain berulang.

### 10.4 Kerangka laporan & anggaran halaman

Batas 20 halaman berlaku untuk seluruh PDF; targetnya ≤19.

**Aturan umum**
- Setiap BAB, Daftar Pustaka, dan Lampiran mulai di halaman baru.
- Judul bab dan subbab persis seperti format dosen.
- Tanpa Kata Pengantar, Abstrak, maupun Daftar Gambar/Tabel/Singkatan.
- TOC hanya level 1–2.

**Anggaran per bagian**

| Bagian | Hlm | Isi |
|---|---|---|
| Cover | 1 | nama kelompok, anggota + NPM, studi kasus, tanggal, logo |
| Daftar Isi | 1 | |
| BAB I | 1 | 1.1 Latar Belakang (memuat kalimat bahwa BEM UNIPI dan HIMA TI dipakai sebagai contoh penyelenggara dan sistem belum diujicobakan pada kegiatan nyata); 1.2 Tujuan T1–T5; opsional metodologi ≤⅓ hlm (peta TOGAF ADM ke bab) |
| BAB II | 3 | 2.1 Current State: tabel 4 domain EA baseline/target/gap, BPMN as-is, stakeholder (P1), RACI ringkas. 2.2 Pain Points: pain → dampak → akar → ID kebutuhan; FR/NFR terukur |
| BAB III | 6 | 3.1 blueprint 4 domain + layer + L1–L4; 3.2 dekomposisi → BC, context map + ACL, ERD ringkas, coupling/cohesion, governance; 3.3 tabel stack + alternatif (termasuk anjuran dosen) + justifikasi Tripay; 3.4 posisi evolusi, ≤8 pola diawali 3 pola kunci K3, matriks level, tabel orkestrasi vs koreografi, BPMN to-be; 3.5 NIST CSF 2.0 (6 fungsi) + tabel pasal UU PDP → fitur; 3.6 tiga pilar observability |
| BAB IV | 4 | 4.1 Roadmap: 5 fase P3 + TOGAF Fase F + Strangler Fig/Parallel Run (tanpa M0–M11). 4.2 Bukti: ≤6 screenshot, tabel endpoint x-report, tabel uji & uji keamanan dari metrics.json. 4.3 Risk Assessment: NIST SP 800-30 kualitatif, 6–8 risiko, mitigasi berlabel Terimplementasi/Rencana |
| BAB V | 1 | Kesimpulan K1–K5 yang menjawab T1–T5; Rekomendasi |
| Daftar Pustaka | 1 | IEEE, ≤12 entri |
| Lampiran | 1 | URL repo, video, 1 diagram detail, daftar .drawio, tabel peran bila diisi |

**Kapasitas dan diagram**
- Kapasitas teks ±280–310 kata per halaman penuh.
- Diagram draw.io bernomor G2.1, G3.1–G3.4, G4.1, ditambah 1 di lampiran.
- Ukuran font di kanvas × (397 / lebar kanvas px) harus ≥ 8 pt.

**Gerbang `check-report`**
- Gagal bila:
  - jumlah halaman >20 (atau >19 bila tidak dirender Word);
  - struktur atau judul tidak lengkap/berurutan;
  - ada bagian terlarang;
  - cover kurang dari 4 unsur;
  - URL repo tidak ada.
- Selisih anggaran per bab hanya memicu peringatan.

### 10.5 Bukti, klaim, referensi & integritas

**Metrik**
- `make report-metrics` menghasilkan `metrics.json` dari artefak mesin:
  - go test -json + coverprofile;
  - vitest json, Playwright json;
  - status TestSecurity_*;
  - jumlah operasi OpenAPI;
  - source_commit, measured_at.
- Angka di laporan hanya boleh berasal dari `{{m.*}}`, `{{c.*}}` (constants.json dari config/ADR), atau `[@id]`. Placeholder untuk user ditulis `[[ISI: …]]`.

**Klaim (`klaim.yaml`)**
- Memetakan setiap klaim → status (implemented, partial, simulated, pending_manual, not_implemented) → bukti berupa tes yang lulus pada FREEZE_SHA.
- Label wajib:
  - Google: "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi";
  - Tripay: "transaksi sandbox nyata + callback ditandatangani tripaysim".

**Referensi (`referensi.json` + `check-refs`)**
- Naskah memakai `[@id]`, generator memberi nomor sesuai urutan IEEE.
- Cek online:
  - 2xx = OK;
  - 404/410/DNS = ERROR;
  - 401/403/429/5xx = WARNING.
- Aturan kutipan:
  - kutipan pendukung harus benar-benar ada di sumber;
  - tumpang-tindih ≥10 kata di luar tanda kutip = ERROR;
  - kutipan verbatim maksimal 1 kalimat dan selalu bertanda kutip.
- Aturan sumber:
  - peraturan hanya dari JDIH resmi;
  - TOGAF disebut 10th Edition;
  - materi kuliah P1–P5 ikut dirujuk.

**Rubrik dan screenshot**
- `RUBRIK.md` memetakan deskriptor kriteria dosen ke bukti yang bisa dicek mesin. Baris yang bergantung pada manusia ditandai "celah: tim/user".
- `report-shots`: project Playwright terpisah, deviceScaleFactor 2, locale id-ID, akun sintetis, maksimal 6 gambar.

**Integritas**
- Humanizer, stop-slop, dan pass anti-deteksi AI **tidak dipakai** untuk laporan, slide, maupun naskah.
- Gaya bahasa mengikuti `PEDOMAN_GAYA.md`:
  - EYD V;
  - istilah asing dicetak miring kecuali merek;
  - imbuhan + kata asing memakai tanda hubung;
  - tanpa "saya/kami".
- Laporan tidak mengklaim siapa menulis kode atau teks. TEAM.md dan paket-anggota berstatus USULAN pembagian presentasi.
- Jejak otomasi di repo tidak dihapus maupun disamarkan.
- Pernyataan AI tidak dicantumkan (keputusan user).

### 10.6 Slide, tanya jawab & video

**Pembagian 15 slide (usulan)**

| Slide | Isi | Pembicara |
|---|---|---|
| 1–2 | Cover; latar & tujuan | Dandi |
| 3–4 | Current state & pain points | Rayhan |
| 5–6 | Bab 3.1/3.2 | Haykal |
| 7–8 | Bab 3.3/3.4 + Tripay vs Midtrans/Xendit | Eka |
| 9–10 | Bab 3.5/3.6 | Sobirin |
| 11–12 | Demo ≤4:00 + bukti | Tomi |
| 13–14 | Roadmap & risiko | Ihza |
| 15 | Kesimpulan + URL | Dandi |

Total 13:50, dengan cadangan 1:10.

**`build-slides.mjs` (pptxgenjs 4.0.1)**
- 16:9, font Calibri/Arial, aksen `0A6370`, ≤30 kata per slide.
- PNG yang sama dengan laporan.
- Notes berisi nama pembicara + naskah; nomor slide; tanpa slide hidden.

**`docs/slides/QA.md`:** 20–25 pertanyaan beserta pemilik jawabannya.

**Storyboard demo** (≤4:30)
1. Tiga sistem.
2. Daftar + consent → pilih kanal → instruksi sandbox.
3. Bayar: lokal memakai tripaysim dengan caption "callback disimulasikan (CLI bertanda tangan HMAC)"; di domain memakai simulator Tripay.
4. Tiket terbit.
5. Scan VALID → scan ulang SUDAH DIPAKAI → penghitung naik.
6. Tutup event → sertifikat → /verify.
7. View 360 + request_id.
8. Ledger/audit + verifikasi rantai + DLQ.
9. URL.

**SHOULD, video**
- Rekaman:
  - `record-demo.mjs` dijalankan setelah freeze (channel chrome, 1280×720, 25 fps);
  - kamera palsu dari file Y4M berisi QR tiket;
  - caption memakai overlay DOM.
- Encode dan keluaran:
  - libx264 crf 20 yuv420p +faststart;
  - ffprobe ≤270 dtk;
  - MP4 disimpan terpisah dari PPTX;
  - butuh `npx playwright install ffmpeg`.

### 10.7 Seed & data demo

**`cmd/seed --demo`** (profil tools, wajib `DEMO_MODE=true`) berjalan lewat domain service dengan port tersuntik:
- Clock relatif terhadap now;
- PaymentGateway provider `seed` (merchant_ref `SEED-…`, tidak pernah menghubungi Tripay);
- Mailer suppressed;
- worker memproses outbox sampai kosong;
- kehadiran Event A masuk lewat API scan dengan device seed;
- audit mencatat `source_system=seed`.

**Isi data**
- Org BEM UNIPI dan HIMA TI.
- Event A:
  - Rp25.000, sedang berlangsung (ends = now + `DEMO_EVENT_HOURS=8`), kapasitas 150;
  - ±120 registrasi: 95 lunas, 87 hadir, 10 menunggu, 15 kedaluwarsa;
  - ledger berisi 2 sponsor, 3 pengeluaran, 1 reversal.
- Event B: gratis.
- Event C: berbayar, sisa 2 kursi.
- Event D: sudah lewat, sertifikat sudah terbit.
- Kondisi khusus untuk demo: 1 device, 1 tiket belum tersinkron, 1 pesan di DLQ.

**Akun**
- Admin dari ADMIN_EMAILS; panitia demo BEM dan HIMA; peserta demo terverifikasi.
- Semua alamat `@example.com`; sandi dari `DEMO_PASSWORD` (`make demo-accounts`).

**`make demo-reset`** (wajib `DEMO_MODE=true` + `CONFIRM=1`):
1. stop service;
2. purge semua queue `eventbem.*`;
3. `DROP DATABASE … WITH (FORCE)` untuk kedua DB;
4. recreate → migrate → seed → self-check.

**Catatan M3:** uji apakah sandbox menerima `customer_email` berdomain `@example.com`. Bila ditolak, pakai `TRIPAY_SANDBOX_CUSTOMER_EMAIL`.

### 10.8 Tooling dokumen

**Pasang:** di `docs/tools` jalankan `npm i -E docx@9.11.0 pptxgenjs@4.0.1`.

**`build-laporan.mjs`**
- Halaman dan teks:
  - A4 = 11906×16838 twip;
  - margin kiri 2268, kanan/atas/bawah 1701;
  - TNR size 24, line 360.
- Heading:
  - heading1–6 di-override menjadi TNR 12 bold hitam + keepNext/keepLines;
  - H1 rata tengah + pageBreakBefore.
- Caption dan tabel:
  - caption gambar di bawah, caption tabel di atas;
  - baris tabel cantSplit;
  - isi sel tabel spasi 1,0.
- Isi: body justify dengan indentasi 1,25 cm.
- TOC dan gerbang:
  - TOC lewat `estimatePageNumbersWith({guess:true})`;
  - gerbang cepat `layoutDocument` (pages ≤19).

**Render final lewat Word 16.114**
- Prosedur:
  - `word2pdf.applescript` dipanggil via execFile, timeout 180 dtk;
  - lock lewat mkdir; staging di container Word;
  - urutan: update field → TOC → statistik → save → PDF → close.
- Bila gagal:
  - kill PID Word yang baru dibuka;
  - set `WORD_RENDER=unavailable`; PDF berupa estimasi dan dirender ulang pagi hari.
- Tidak pernah dijalankan dari sesi launchd. LibreOffice hanya cadangan.

**Pengecekan PDF**
- `pdfinfo` (A4), `pdffonts` (TimesNewRoman*).
- `check-format` pada DOCX; TOC berakhir dengan angka.
- `pdftoppm` untuk QA visual.

**Diagram:** `drawio -x -f png -s 2 -b 16 -e`, XML tidak dikompresi, divalidasi `xmllint` terhadap mxfile.xsd.

**Identitas dan keluaran**
- `identitas.example.json` di-commit; `identitas.local.json` gitignored dan diisi dari §2.
- `make laporan slides` menghasilkan `Tugas_Kelompok3_<Nama>.pdf/.pptx` (PDF ≤5 MB, PPTX ≤15 MB).

## 11. Protokol eksekusi semalaman

### 11.1 M0a: gerbang pra-tidur
Dikerjakan inline oleh orkestrator. User tetap di depan layar ±20 menit.

1. **Izin.**
   - Saat menyetujui plan, user memilih opsi pertama: **"Yes, and switch to BYPASS PERMISSIONS (no further prompts) for this session"**. Sesi ini diluncurkan dengan `--dangerously-skip-permissions`.
   - Opsi "Yes, manually approve edits" akan membuat loop macet.
   - Probe: satu Write, satu Edit, dan satu Bash non-read-only harus berjalan tanpa prompt.
2. **`.claude/settings.local.json`.**
   - Isi:
     - deny-list §11.3;
     - `attribution: {"commit": "", "pr": "", "sessionUrl": false}`;
     - env `GOFLAGS=-mod=readonly`, `HOMEBREW_NO_AUTO_UPDATE=1`, `HOMEBREW_NO_INSTALL_UPGRADE=1`, `HOMEBREW_NO_INSTALL_CLEANUP=1`, `HOMEBREW_NO_AUTOREMOVE=1`.
   - Probe: `docker volume prune --help` harus ditolak.
   - Tidak ada ask rule, karena ask rule tetap memunculkan prompt di mode bypass.
   - Pastikan `.claude/ralph-loop.local.md` tidak ada.
3. **Rahasia.**
   - `umask 077`; tulis `.gitignore` lebih dulu.
   - Lalu tulis `.env` + `~/.eventbemhim/env.backup` (chmod 600) lewat skrip yang membaca **jawaban user asli di transkrip** (`~/.claude/projects/-Users-dandi-dev-eventbemhim/c950121b-f365-445f-bcea-04f787588723.jsonl`) dan menulis langsung tanpa mencetak. Jangan merekonstruksi dari ringkasan. Bila ragu, user mengisi sendiri lewat `open -e .env`.
   - Bangkitkan acak (hex): DEMO_PASSWORD, JWT_SIGNING_KEYS, AUDIT_HMAC_KEY, AUTH_CODE_KEY, OAUTH_COOKIE_KEY, ABSENSI_API_KEY, ABSENSI_WEBHOOK_SECRET, serta password role DB dan RabbitMQ.
   - `scripts/agent/env-check.sh` hanya mencetak nama kunci + panjang nilai. Kebenaran nilai dibuktikan lewat smoke test.
4. **Materi.**
   - Salin 6 PDF dosen dari salinan permanen WhatsApp (md5 cocok, dicek 02:00) ke `~/.eventbemhim/dosen/` (chmod 700), lengkap dengan `SHA256SUMS` dan `tugas.txt` (`pdftotext -layout`).
   - Salin `~/Downloads/unipi.png` ke aset web, sertifikat, dan `docs/laporan/img/`.
5. **Baseline sistem** (hanya dicatat, tidak diubah): df, swap, memory_pressure, jumlah snapshot TM, status uji-zetset → PROGRESS.md.
6. **Smoke test** (output disanitasi, tanpa `curl -v`):
   - **Tripay (BLOCKING):** `GET merchant/payment-channel` → kunci valid dan ≥1 kanal aktif. Bila 0 kanal, user mengaktifkannya sekarang di dashboard.tripay.co.id → Simulator → Merchant → Channel Pembayaran. FALLBACK: satu `transaction/create` Rp10.000 di kanal VA aktif.
   - **SMTP (BLOCKING, karena SMTP lengkap = MUST):** AUTH tanpa mengirim email, 465 SSL lalu 587 STARTTLS. Bila gagal, galat ditampilkan ke user. Bila tidak bisa diperbaiki malam ini → lanjut dengan Mailpit/sink, dicatat BLOCKED-EXTERNAL.
   - **Google (non-blocking):** ambil discovery document; validasi format client_id; tampilkan redirect URI yang harus didaftarkan (§14).
   - **Docker (BLOCKING):** `docker info`.
   - **Git (BLOCKING):**
     1. `git init -b main` + remote `https://github.com/daaandiii/eventbemhim.git`.
     2. `gh auth status`: scope repo + workflow sudah dicek pukul 02:00.
     3. `gh repo view --json isPrivate,isEmpty` → **BERHENTI bila isPrivate=false**.
     4. Credential helper gh khusus repo ini.
     5. Pasang hooks.
     6. Commit pertama → gitleaks → gerbang atribusi → push.
   - **Alat:**
     - `brew install gitleaks` dan `brew install --cask drawio`, lalu `drawio --version` (dialog Gatekeeper dijawab user sekarang);
     - `cd backend && go version` untuk memicu unduhan toolchain 1.27.2;
     - `npx playwright install ffmpeg`.
   - **Office (FALLBACK):** konversi uji DOCX→PDF dan PPTX→PDF di `~/Library/Containers/com.microsoft.Word/Data/Documents/ebh/`. Tujuannya memunculkan dialog Automation/Grant File Access/first-run sekarang, lalu user klik Allow.
   - **Overhead hook:** ukur durasi Bash `true`. Bila >5 dtk, nonaktifkan plugin hook berat lewat `enabledPlugins` di settings.local.json. Jangan pakai `disableAllHooks` karena itu ikut mematikan /goal.
7. **Dead-man switch** (§11.7): tulis plist + skrip → `launchctl bootstrap gui/$(id -u)` → dry-run `launchctl kickstart` → pastikan skrip keluar karena sesi interaktif masih hidup.
8. **Penjadwalan dan berkas status.**
   - `CronList` → `CronCreate` watchdog (§11.4) + one-shot per gate (§10.3).
   - Tulis `docs/PROGRESS.md` (T0, H, jam tiap gate), `docs/RESUME.md`, `CLAUDE.local.md`, `.agent/session-id`, dan `.agent/orchestrator.pid`.
   - Simpan memori feedback "commit tanpa Co-Authored-By".
9. **Penutup.**
   - Tabel PASS/FAIL/FALLBACK ditulis ke `docs/DECISIONS.md`.
   - Luncurkan workflow M0 di background.
   - Cetak **`GERBANG PRA-TIDUR: LULUS`** + teks `/goal` untuk diketik user. Setelah itu user boleh tidur.

### 11.2 Driver loop

**Rantai Workflow berbasis event.** Setiap fase dijalankan sebagai Workflow di background. Saat notifikasi selesai membangunkan orkestrator:
1. verifikasi, dan tampilkan output tes/curl di transkrip;
2. commit + push;
3. `graphify update .`;
4. update PROGRESS.md;
5. luncurkan fase berikutnya.

Track yang independen berjalan sebagai workflow terpisah secara bersamaan (total ≤8 agen aktif).

**Preamble setiap prompt agen** (juga ditulis di `CLAUDE.local.md`):
- Larangan:
  - bertanya, masuk plan mode, atau mengakhiri giliran dengan pertanyaan;
  - mencetak `.env`, config, atau rahasia;
  - commit/push (khusus orkestrator);
  - memakai skill `finishing-a-development-branch`.
- Aksi berisiko hanya oleh orkestrator.
- Baca `docs/PLAN.md`, `docs/spec/*`, dan `docs/KETENTUAN_DOSEN.md` sesuai tugas.
- Ringkasan hasil ≤2 KB; log lengkap di `.agent/runs/<runId>/`.

**`/goal`.** Diketik user sekali setelah M0a; salinannya di `docs/GOAL.txt`:

```
/goal Selesai bila output TERBARU "make dod" (setelah commit terakhir) yang tampil di transkrip menunjukkan setiap butir DoD-MUST di docs/PLAN.md §13 PASS atau BLOCKED-EXTERNAL yang sah (hanya Tripay sandbox, SMTP, GitHub push/Actions, Google Console; dengan galat asli, minimal 2 percobaan berbeda, dan pengganti lokal PASS), semua item SHOULD di §10.3 berstatus DONE atau DEFERRED beralasan di docs/PROGRESS.md, dan docs/MORNING_REPORT.md mutakhir serta sudah di-push. Blocker eksternal bukan alasan vonis impossible. Tampilkan output date setiap giliran. Atau berhenti setelah 300 giliran.
```

**Kenapa bukan ralph-loop:** stop-hook-nya menyuapkan ulang prompt di setiap akhir giliran, sehingga memutar giliran kosong selagi orkestrator menunggu workflow background.

### 11.3 Deny-list

Ditulis di `.claude/settings.local.json`. Docs resmi: deny tetap berlaku di mode bypass.

| Kelompok | Aturan |
|---|---|
| Interaksi | `AskUserQuestion`, `EnterPlanMode` (orkestrator menghapus keduanya saat DONE) |
| Rahasia | `Read(./.env)`, `Read(~/.eventbemhim/env.backup)`, `Read(~/.ssh/**)`, `Bash(printenv*)`, `Bash(env)`, `Bash(docker compose config)`, `Bash(docker compose * config)` |
| Git | `Bash(git push --force*)`, `Bash(git push -f*)`, `Bash(git push * --force*)`, `Bash(git push * -f*)`, `Bash(git push *+*)`, `Bash(git config --global*)`, serta tool tulis MCP GitHub (`mcp__plugin_github_github__{push_files, create_or_update_file, delete_file, create_pull_request, merge_pull_request, delete_repository, create_repository, fork_repository}`) |
| Sistem & proyek lain (user: "jangan sentuh apa pun") | `Bash(sudo *)`, `Bash(*uji-zetset*)`, `Bash(docker stop *)`, `Bash(docker kill *)`, `Bash(docker rm *)`, `Bash(docker restart *)`, `Bash(docker system prune*)`, `Bash(docker volume prune*)`, `Bash(docker volume rm*)`, `Bash(docker image prune*)`, `Bash(docker container prune*)`, `Bash(docker network prune*)`, `Bash(docker builder prune*)`, `Bash(docker buildx prune*)`, `Bash(tmutil delete*)`, `Bash(tmutil thin*)`, `Bash(tmutil disable*)`, `Bash(softwareupdate -i*)`, `Bash(softwareupdate --install*)`, `Bash(brew cleanup*)`, `Bash(brew autoremove*)`, `Bash(brew uninstall*)`, `Bash(brew upgrade*)`, `Bash(rm -rf ~/.npm*)`, `Bash(go clean -cache*)`, `Bash(go clean -modcache*)`, `Bash(npm cache clean*)`, `Bash(pkill *)`, `Bash(killall *)`, `Bash(cloudflared *)`, `Bash(ssh *)`, `Bash(scp *)`, `Edit(~/.zshrc)`, `Edit(~/.claude/settings.json)` |

Proyek ini hanya memakai subperintah `docker compose`, jadi deny di atas tidak menghalangi pekerjaan sendiri. Deny tidak menjangkau program yang dipanggil lewat path lain atau di dalam `sh -c`, karena itu guardrail §11.5 tetap wajib.

### 11.4 Watchdog (CronCreate)

**Pemasangan.** `CronList` dulu, lalu `CronCreate` dengan jadwal `7,27,47 * * * *` (menit tidak bulat) dan prompt teks biasa: "Watchdog eventbemhim: ikuti docs/ops/watchdog.md; jangan coba menjalankan /goal".

**Fakta terverifikasi tentang cron**
- Hanya hidup di sesi ini, dan hanya menyala saat REPL idle.
- Bisa terlambat sampai 50% periode; kedaluwarsa setelah 7 hari.
- Dipulihkan saat `--continue` / `--resume`.
- Slash command tidak dijalankan dari jadwal.

**Isi `docs/ops/watchdog.md`**
1. Baca PROGRESS.md.
2. Jangan luncurkan ulang run yang belum ada notifikasinya.
3. Run macet >40 mnt (journal tidak bergerak) → TaskStop, lalu `resumeFromRunId`.
4. Luncurkan milestone berikutnya.
5. Cek gate; yang lewat dihentikan, sisanya DEFERRED.
6. Jalankan disk-guard dan mem-guard.
7. `docker info` dengan alarm 20 dtk (perl). Gagal 2× → BLOCKED-DOCKER, lanjut pekerjaan non-Docker. Docker Desktop **tidak** di-restart, karena sistem tidak boleh disentuh dan uji-zetset ikut terdampak.
8. Goal terhapus → catat GOAL-CLEARED, lanjutkan lewat cron.
9. DoD terpenuhi → MORNING_REPORT final, `docs/DONE`, PushNotification, hapus deny AskUserQuestion/EnterPlanMode, CronDelete semua.

### 11.5 Guardrail

**Larangan umum**
- Tanpa `git push --force`.
- `.env` tidak pernah ter-commit; dicek dengan `git ls-files` + gitleaks sebelum push.
- Tidak ada perintah destruktif di luar folder proyek.
- Tidak menyentuh:
  - uji-zetset;
  - snapshot TM dan auto-update;
  - cache bersama (Go, npm, Docker build cache global);
  - cloudflared dan LaunchAgent lain.

**Panggilan eksternal yang diizinkan**
- Tripay **sandbox**: payment-channel, fee-calculator, create, detail, merchant/transactions, payment/instruction.
- SMTP hanya lewat `api mailtest` atau allowlist ADMIN_EMAILS, total ≤2 email malam ini.
- GitHub: push repo ini dan Actions.
- Unduhan dependensi: Docker Hub, proxy.golang.org, npm, Fontsource, Homebrew.
- GET referensi/JDIH, ≤40 per run.

Semua perintah `brew` dijalankan dengan env `HOMEBREW_NO_*`.

**Disk (`disk-guard.sh check|clean`)**

| Ruang bebas | Status | Tindakan |
|---|---|---|
| <12 GiB | WARN | dicatat |
| <9 GiB | LOW | `clean` milik proyek + kurangi paralel |
| <6 GiB | STOP | build berat ditunda, lanjut pekerjaan ringan/dokumen sampai ≥8 GiB |

`clean` hanya menyentuh milik proyek: image berlabel `vendor=eventbemhim` yang tidak dipakai, kontainer/volume proyek `ebh-test`, dan artefak lokal. Volume dan cache global tidak pernah di-prune.

**RAM (`mem-guard.sh`)**
- Meluncurkan run hanya bila memory free ≥20%.
- Di bawah 10% → tunda, dan kurangi paralel menjadi 4.

**Saat ada masalah**
- Tidak ada pertanyaan ke user selama loop: ambil default yang masuk akal dan catat di DECISIONS.md.
- Gagal 3× dengan pendekatan berbeda → tandai BLOCKED + diagnosis (systematic-debugging), lanjut task independen, kembali nanti.

### 11.6 Ketahanan
| Gangguan | Penanganan |
|---|---|
| Usage limit | Native: `autoContinueAtUsageLimit=true` membuat sesi menunggu lalu lanjut. Workflow yang berjalan di-pause lalu lanjut (maks 2× tunggu per run, reset ≤24 jam). `/goal` "paused" lalu lanjut. Limit mingguan yang baru reset >24 jam → agen gagal → BLOCKED-QUOTA + MORNING_REPORT diperbarui. Gate tidak digeser |
| API rate limit, 3× retry gagal, atau hook mengakhiri giliran | `/goal` paused sampai ada pesan berikutnya; tick watchdog berikutnya memulai giliran baru |
| Goal terhapus (vonis impossible, auth gagal, kredit habis, overflow konteks, model tidak tersedia) | Watchdog tetap berjalan dan melanjutkan dari PROGRESS.md; dicatat GOAL-CLEARED |
| Kompaksi konteks | Sumber kebenaran ada di file: `docs/PLAN.md`, `docs/spec/`, `docs/PROGRESS.md` (bagian "Sedang berjalan": run ID, waktu mulai, langkah berikutnya), `docs/DECISIONS.md`, `.env`. Setiap kali bangun, file ini dibaca lebih dulu |
| Workflow terputus | Run ID dicatat di PROGRESS.md. Di sesi yang sama: `Workflow({scriptPath, resumeFromRunId})`. Di sesi baru: milestone diluncurkan ulang (idempoten lewat checklist + git) |
| Proses Claude mati | Dead-man switch (§11.7) |
| Docker hang | BLOCKED-DOCKER, lanjut pekerjaan non-Docker |
| Disk/RAM mepet | disk-guard dan mem-guard (§11.5) |

### 11.7 Dead-man switch (hanya untuk proses yang mati)

**LaunchAgent** `~/Library/LaunchAgents/com.eventbemhim.resume.plist`:
- berjalan tiap 30 mnt;
- `EnvironmentVariables PATH=/Users/dandi/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin`;
- `ProcessType Interactive`;
- menjalankan `scripts/agent/resume-if-stalled.sh`.

**Logika skrip**
1. **Kapan berhenti sendiri.** Bila salah satu terpenuhi, skrip menghapus plist dan menjalankan `launchctl bootout` atas dirinya:
   - `docs/DONE` atau `docs/STOP` ada;
   - waktu sudah lewat `.agent/deadman.expires` (12:00 WIB);
   - sudah 6 run.
2. **Sesi masih hidup → keluar.** Sesi dianggap hidup bila PID di `.agent/orchestrator.pid` (dengan lstart cocok) masih jalan, atau ada `pgrep -x claude` dengan cwd = repo. Proses daemon, attach, bg-pty-host, bg-spare, dan chrome-native-host diabaikan.
3. **Heartbeat baru → keluar.** `.agent/heartbeat` berumur <60 mnt.
4. **Selain itu**, ambil `lockf` lalu jalankan di foreground (log ke `.agent/logs/`):

   ```
   DISABLE_AUTOUPDATER=1 CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=3600000 CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS=3 EBH_NO_OFFICE=1 \
     /Users/dandi/.local/bin/claude -p "$(cat docs/GOAL-HEADLESS.txt)" --effort ultracode \
     --dangerously-skip-permissions --settings .agent/headless-settings.json --output-format stream-json --verbose
   ```

   `headless-settings.json` = deny §11.3 + deny Edit LaunchAgents/launchctl + attribution kosong. Di mode `-p`, agen workflow yang kena limit langsung gagal (tidak menunggu), jadi run berakhir dan launchd mencoba lagi 30 mnt kemudian.

**Pagi hari**
- `docs/RESUME.md`: bootout + hapus plist; hentikan run headless (PID ada di lock); lanjutkan dengan `claude --resume <session-id>` atau `--continue`.
- `scripts/agent/status.sh` (read-only) untuk ringkasan.
- MORNING_REPORT diperbarui tiap milestone, lengkap dengan checklist beres-beres pagi.

## 12. Skill → fase

| Fase | Skill |
|---|---|
| Rencana/arsitektur | brainstorming (selesai), writing-plans, engineering:architecture/system-design, ruflo-adr, ruflo-ddd, ruflo-sparc, ruflo-goals:goal-plan |
| UI/UX | ui-ux-pro-max (design-system, ui-styling, brand, slides), taste-skill, frontend-design, antislop-ui/-layoutmobile/-copywriting/-human (aksesibilitas), design:design-system/ux-copy/accessibility-review/design-critique, apple-design, dataviz, vercel:shadcn, vercel:react-best-practices |
| Implementasi | test-driven-development, subagent-driven-development (tanpa commit/push), dispatching-parallel-agents, feature-dev (architect/explorer/reviewer), ruflo-testgen, ruflo-migrations, ruflo-browser/playwright |
| Keamanan | security-audit, security-review, owasp-top-10-testing, api-security-testing, find-security-vulnerabilities-in-code, ruflo-security-audit, ruflo-aidefence (PII), application-security-testing (statis) |
| Verifikasi | verification-before-completion, systematic-debugging, run, chrome-devtools-mcp (lighthouse, a11y), claude-in-chrome (GIF demo), code-review, simplify, code-simplifier, engineering:testing-strategy/deploy-checklist |
| Dokumen | document-skills docx/pptx/pdf, engineering:documentation, ruflo-docs, graphify; pemeriksaan bahasa memakai PEDOMAN_GAYA.md + review manusia |
| Operasional loop | workflow-authoring + Workflow, CronCreate/CronList/CronDelete, Monitor, PushNotification, ruflo-cost-tracker |

Catatan pemakaian:
- Skill yang memanggil AskUserQuestion (mis. ui-ux-pro-max:design, banner-design) hanya dijalankan di agen workflow, yang otomatis memakai default.

Sengaja tidak dipakai:
- Demi integritas akademik: humanizer (semua salinan), anthropic-skills:stop-slop, dan pass anti-deteksi AI.
- Tidak cocok dengan cara kerja loop:
  - finishing-a-development-branch;
  - ralph-loop sebagai driver.
- Di luar cakupan:
  - claude-seo:* (JSON-LD tidak dibuat);
  - vercel deploy/AI SDK/storage, dak:*;
  - marketing-skills:* selain copywriting;
  - pixel-plugin, higgsfield, n8n, rea;
  - ruflo-iot/market/neural-trader;
  - figma (diagram wajib draw.io).

## 13. Definition of Done

Dicek oleh `make dod` (`scripts/verify-dod.sh`), yang mencetak tabel PASS/FAIL/BLOCKED-EXTERNAL.

- **D1. Clone bersih.** Salin `.env` → `docker compose up --build -d` → semua service long-running healthy; `db-init`, `rabbitmq-init`, `migrate` Exited(0); port 3017 hanya terbuka di 127.0.0.1 (`docker compose ps`, `lsof`).
- **D2. Endpoint dasar.** `/api/healthz` 200; SPA, `/absensi/`, dan `/gw-healthz` terbuka; `/metrics` dan endpoint internal 404 dari luar.
- **D3a. E2E lokal.**
  - Alur: daftar → create → tripaysim → tiket → pass tersinkron → scan → hadir → tutup → sertifikat → /verify.
  - Panel 360/audit/ledger tampil.
  - Semua templat email tercatat di `email_log` dan diterima Mailpit (compose tes).
- **D3b. Butir eksternal** (boleh BLOCKED-EXTERNAL dengan bukti):
  - ≥1 create sandbox nyata;
  - `api mailtest` mengirim ≤2 email nyata ke admin;
  - discovery Google OK.
- **D4. Tes.**
  - `make test` dan `make e2e` hijau, dengan output JSON.
  - CI hijau, ATAU terblokir kuota dengan bukti + `make ci` lokal hijau.
  - `metrics.json` segar.
- **D5. Keamanan.**
  - gitleaks seluruh riwayat = 0; grep PII kosong.
  - Tes lulus: IDOR, lintas org, BFLA, HMAC, replay, 42501, konkurensi audit, penautan Google.
  - 0 temuan critical/high.
- **D6. Dokumen.**
  - `check-report` + `check-claims` + `check-refs` 0 ERROR.
  - PPTX ≤15 slide tanpa slide hidden, total durasi ≤840 dtk; nama berkas benar.
  - Diagram ter-render.
  - README dan `docs/ops/{deploy.md, manual-steps.md, nginx-existing.conf.example}` ada; RUBRIK lengkap.
  - Video ≤270 dtk = SHOULD.
- **D7. Atribusi dan laporan pagi.**
  - Semua commit atas nama user tanpa trailer (Co-Authored-By/Claude-Session/Generated); `main` terdorong.
  - MORNING_REPORT berisi status, cara menjalankan, langkah manual, keputusan user, placeholder tersisa, dan daftar BLOCKED/DEFERRED.

Item yang butuh tindakan manusia (akses dosen, review anggota, login Google live, konsultasi) **tidak** masuk §13. Tempatnya di §14.

## 14. Langkah manual user

Setelah bangun; disalin juga ke `docs/ops/manual-steps.md`.

**Deploy & jaringan**

1. **Server produksi.**
   - Server tempat nginx existing belum dicek: OS, Docker, versi nginx, port 3017, dan lokasi VPS (relevan untuk PDP).
   - Ikuti `docs/ops/deploy.md`: clone repo privat, isi `.env`, `docker compose up -d`, `GATEWAY_BIND=127.0.0.1`.
   - Alternatif demo dari Mac ini: Cloudflare Tunnel (cloudflared sudah terpasang) `bemhim.dandi.biz.id → http://localhost:3017` (`docs/ops/cloudflare.md`).
2. **Cloudflare.**
   - SSL Full (strict).
   - Sertifikat origin: certbot dengan pengecualian acme-challenge, DNS-01, atau Origin CA.
   - IP Access rule Allow untuk IP callback Tripay (95.111.200.230, 2a04:3543:1000:2310:ac92:4cff:fe87:63f9), atau matikan Bot Fight Mode.
   - Rocket Loader, Email Obfuscation, dan RUM dimatikan untuk host ini.
   - Cache Rule bypass `/api/*`.
   - HSTS di satu tempat saja, dinaikkan bertahap.
3. **nginx existing** (contoh di `docs/ops/nginx-existing.conf.example`).
   - Header dan IP:
     - `set_real_ip_from` rentang Cloudflare + `real_ip_header CF-Connecting-IP`;
     - `proxy_http_version 1.1`;
     - header Host, X-Real-IP, X-Forwarded-*, X-Request-ID.
   - Upstream dan location:
     - `map $connection_upgrade` (cek dulu belum ada);
     - upstream `127.0.0.1:3017` dengan keepalive;
     - location SSE (buffering off, timeout 1h);
     - `client_max_body_size 10m`.
   - TLS:
     - tanpa `ssl_stapling`;
     - `certbot renew --dry-run`.

**Integrasi pihak ketiga**

4. **Tripay.**
   - Aktivasi kanal sudah dilakukan di M0a.
   - Callback URL di dashboard opsional, karena callback_url dikirim per transaksi.
   - Demo pembayaran: Simulator → Transaksi → Ubah Status → Dibayar, Kirim Callback: Ya.
   - Produksi: `TRIPAY_CALLBACK_VERIFY=detail` + kredensial produksi.
5. **Google Cloud Console.**
   - User type External.
   - Daftarkan Authorized domain `dandi.biz.id` lebih dulu (biz.id ada di Public Suffix List).
   - Isi homepage dan `/privasi`.
   - Redirect URI persis:
     - `https://bemhim.dandi.biz.id/api/v1/auth/google/callback`
     - `http://localhost:3017/api/v1/auth/google/callback`
   - **Publish** (scope dasar tidak butuh verifikasi), tunggu 5 mnt sampai beberapa jam, lalu uji login Google live.
6. **Email.**
   - SPF `v=spf1 mx -all` dan DKIM 2048-bit.
   - Setelah review, kosongkan `MAIL_SMTP_RECIPIENT_ALLOWLIST` dan `MAIL_SMTP_MAX_SENDS` di `.env` agar semua peserta menerima email.

**Dokumen & pengumpulan**

7. Isi `docs/laporan/identitas.local.json` (nama kelompok, nama + NPM anggota, tanggal), lalu jalankan `make laporan slides`.
8. **Sebelum pengumpulan Minggu ke-9.**
   - Beri akses repo ke dosen. Kolaborator repo personal selalu mendapat akses tulis; akses read-only butuh organisasi; repo publik sebaiknya hanya dari snapshot bersih.
   - Konsultasi ke dosen: Tripay vs Midtrans/Xendit, kebijakan AI, cara hitung 20 halaman, kelompok 7 orang.
   - Buat tag `v1.0-pengumpulan`.
   - Unggah PDF/PPTX/video sebagai aset Release + kirim email (lampiran Gmail ≤25 MB; panduan di `docs/ops/pengumpulan.md`).

**Keamanan & tim**

9. **Rotasi kredensial** (Tripay, Google secret, SMTP) sebelum URL dibagikan ke peserta nyata. Kredensial itu tersimpan di transkrip chat.
10. **Tim.**
    - Review lewat akun masing-masing.
    - Gladi dan konfirmasi pembicara.
    - Uji di 2 HP dari tautan WhatsApp. Login Google diblokir di in-app browser, jadi buka di Chrome/Safari.

**Beres-beres pagi**

11. Bila belum dilakukan orkestrator:
    - bootout dead-man switch (`launchctl bootout gui/$(id -u)/com.eventbemhim.resume` + hapus plist);
    - hapus deny `AskUserQuestion`/`EnterPlanMode` dari `.claude/settings.local.json`;
    - `/goal clear` bila goal masih aktif.

## 15. Risiko eksekusi & mitigasi (bukan isi Bab 4.3)
| Risiko | Mitigasi |
|---|---|
| Waktu efektif ±6,5 jam untuk daftar MUST yang besar (Google & SMTP lengkap) | Gate absolut, irisan vertikal dulu, MORNING_REPORT bergulir, loop lanjut setelah H |
| Kuota mingguan / limit | Native pause lalu lanjut; BLOCKED-QUOTA tercatat; dead-man switch |
| RAM/swap (swap 89%, uji-zetset tetap jalan) → OOM atau Docker hang | ≤8 agen, mem_limit per service, mem-guard, suite berat serial lewat heavy.sh, BLOCKED-DOCKER tanpa menyentuh Docker Desktop |
| Disk 18 GiB (96%) | disk-guard; yang dibersihkan hanya artefak proyek |
| Prompt izin atau dialog sistem menahan loop | Bypass + deny-list; dialog Gatekeeper/Automation dimunculkan di M0a |
| Kompaksi menghapus kredensial | `.env` ditulis di M0a dari transkrip asli; semua langkah membaca `.env` |
| Tripay sandbox: kanal nonaktif, perilaku tidak terdokumentasi | Smoke test M0a; fake Tripay di tes; rekonsiliasi lewat detail |
| Callback asli tidak bisa diuji (origin belum ada; Bot Fight Mode) | tripaysim bertanda tangan; langkah manual Cloudflare |
| Otomasi Word gagal (TCC/lisensi) | PDF estimasi docx/layout; render ulang pagi |
| Path-mode `/absensi/` berbagi origin dengan SPA | Cookie dibuang, CSP + Trusted Types; host-mode = COULD |
| Klaim tamper-evident bergantung pada kerahasiaan AUDIT_HMAC_KEY | Dijelaskan jujur di laporan |
| Recovery amqp091 masih eksperimental | Supervisor reconnect manual + tes |
| Google diblokir di in-app browser | Deteksi + arahan buka di browser; tetap ada login email + sandi |
| Dosen belum konfirmasi Tripay / kebijakan AI / 7 anggota / hitungan 20 hlm | ADR + konsultasi (§14) |
| Integritas akademik & peer evaluation | Tanpa anti-deteksi; anggota wajib menguasai bagiannya; QA.md |
| Trailer atribusi terlanjur terdorong | attribution kosong + hook commit-msg + gerbang pra-push; tanpa force push. Bila tetap lolos, dicatat untuk diputuskan user |
| Email massal ke alamat sintetis | Domain RFC 2606 disuppress; allowlist + batas 2 |
| Digest image bergeser | Refresh di M0; dicatat |
| `make demo-reset` di lingkungan yang salah | DEMO_MODE + CONFIRM + cek nama project compose |

## 16. Hasil verifikasi pra-eksekusi

Detail lengkap diekstrak ke `docs/spec/` di M0, dari `result.synth` workflow. Sumbernya `/private/tmp/claude-501/-Users-dandi-dev-eventbemhim/c950121b-f365-445f-bcea-04f787588723/tasks/wx75fxr9q.output`, dengan cadangan `~/.claude/projects/-Users-dandi-dev-eventbemhim/c950121b-f365-445f-bcea-04f787588723/subagents/workflows/wf_faff668d-843/journal.jsonl`.

### Ringkasan workflow
- Workflow `wf_faff668d-843` selesai 2026-10-17 pukul 01:57: 107 agen, 0 galat.
- Isinya riset 12 topik + review 6 lensa: rubrik-dosen, arsitektur-integrasi, keamanan-pdp, devops-otonomi, ux-produk-demo, dokumen-akademik.
- 43 temuan serius terkonfirmasi (diterapkan di §0–§15), 1 ditolak (UX-06), 68 minor (dikerjakan bila relevan).

### Dicek ulang langsung (02:00–02:15)
- **Claude Code:**
  - sesi diluncurkan dengan `--dangerously-skip-permissions`;
  - docs: deny berlaku di bypass; ask rule dan AskUserQuestion tetap memunculkan prompt; opsi persetujuan plan berbunyi "Yes, and switch to BYPASS PERMISSIONS"; `attribution.commit/pr` bisa mengosongkan trailer.
- **GitHub:** repo privat dan masih kosong; gh punya scope repo + workflow.
- **Berkas:** 6 PDF dosen dengan md5 cocok; logo 825×825.
- **Sistem dan domain:**
  - tidak ada pembaruan macOS yang tertunda;
  - domain di belakang Cloudflare, 302 ke situs lain.

### Fakta wajib per topik

**Tripay**
- Base URL dan autentikasi:
  - sandbox `https://tripay.co.id/api-sandbox/`, produksi `https://tripay.co.id/api/`, dengan kredensial terpisah;
  - header `Authorization: Bearer {api_key}`;
  - galat tetap berformat JSON walau HTTP non-2xx.
- Signature create:
  - rumus: hex HMAC-SHA256(private_key, merchant_code + merchant_ref + amount), amount ditulis sebagai integer desimal;
  - vektor uji: key `ytf6ooi2gmlNPfpchd94jDOk8hRWOu` dengan `T0001` + `INV55567` + `1500000` → `9f167eba844d1fcb369404e2bda53702e2f78f7aa12e91da6715414e65b8c86a`.
- Callback:
  - POST JSON;
  - `X-Callback-Signature` = hex HMAC-SHA256(raw body, private_key);
  - `X-Callback-Event: payment_status`;
  - tanpa timestamp.
- Balasan dan retry callback:
  - harus `{"success":true}`; bila tidak, diulang tiap 2 mnt, maksimal 3×;
  - IP pengirim 95.111.200.230 dan 2a04:3543:1000:2310:ac92:4cff:fe87:63f9.
- Tidak ada API cancel maupun refund. Status: UNPAID, PAID, FAILED, EXPIRED, REFUND.
- `expired_time` = unix detik absolut (default 24 jam). Rentang per kanal (menit):

  | Kanal | Rentang |
  |---|---|
  | QRIS, QRIS_SHOPEEPAY | 10–60 |
  | DANA, SHOPEEPAY | 15–60 |
  | QRISC, QRIS2 | 10–1.440 |
  | BRIVA, MANDIRIVA, PERMATAVA | 60–4.320 |
  | BNIVA, OTHERBANKVA | 15–1.440 |
  | BCAVA, CIMBVA, OCBCVA, DANAMONVA | 15–4.320 |
  | MUAMALATVA, BSIVA | 60–180 |
  | ALFAMART, ALFAMIDI | 60–1.440 |
  | INDOMARET, OVO | 15–4.320 |

- Nominal VA Rp10.000–Rp10 juta. Biaya: VA Rp4.250 (BCAVA Rp5.500), QRIS Rp750 + 0,7%, e-wallet 3%.

**Image Docker** (refresh di M0)

| Image | Digest |
|---|---|
| `golang:1.27.2-alpine3.24` | `sha256:f92b6ef800e499660581efdabdf25d9d817a9d124eaf900924f0504e7e27e12d` |
| `node:24.22.0-bookworm-slim` | `sha256:a5f4366e834695d5f363b920c104953a535d3a9864d1bdf74566a0ebe01daee5` |
| `nginxinc/nginx-unprivileged:1.30.6-alpine3.24` | `sha256:782bb89768cc87b7f95c18b95baa1af250e5d451f26794f59363540161147c01` |
| `postgres:18.6-alpine3.24` | `sha256:77f585114c32fbca283dc835b0596f4e52b51b4c6662d7810b2f4084f60a1873` |
| `rabbitmq:4.3.6-management-alpine` | `sha256:3505b6096cdbc083bcc363e74366f575ecd0c1a55be4dadcbc60fa08e34647e1` |
| `axllent/mailpit:v1.31.6` | `sha256:23fe39e81bde596a918000b3135c0f85dc8bb4c9ea6be274b051143f3e300387` |
| `gcr.io/distroless/static-debian13:nonroot` | `sha256:e2e927ec666bae08560abb3c55d0659eceabb657f56b6782ab500a9fc7f555e3` |

**Infrastruktur**

| Komponen | Fakta |
|---|---|
| Postgres 18 | PGDATA `/var/lib/postgresql/18/docker`, mount `/var/lib/postgresql`; initdb hanya pada volume kosong; TRUNCATE tidak memicu trigger DELETE; pemilik tabel bisa DISABLE TRIGGER |
| RabbitMQ 4.3 | delivery-limit default quorum 20; nack(requeue) tidak menaikkan delivery-count; TTL per queue (bukan per pesan); plugin delayed-message diarsipkan; hostname harus tetap; user guest default diizinkan dari jaringan, jadi diganti |
| nginx 1.30.6 | `resolve` butuh `zone`; DNS Docker TTL 600, jadi `valid=10s`; X-Accel-* disembunyikan secara default; aturan pewarisan add_header/proxy_set_header; `limit_req_status` default 503; image unprivileged listen 8080, UID 101 |
| Docker | distroless tanpa shell, jadi healthcheck exec form; port yang dipublish melewati ufw (bind 127.0.0.1 aman di Engine ≥28); lokal: Engine 29.8.2, Compose v5.6.0, VM 16,7 GB / 10 CPU |

**Go**
- go1.27.2. Versi pustaka:

  | Pustaka | Versi | Catatan |
  |---|---|---|
  | chi | v5.5.0 | |
  | pgx | v5.11.0 | |
  | goose | v3.29.0 | |
  | amqp091-go | v1.15.0 | |
  | go-oidc | v3.21.0 | `Verify` tidak mengecek nonce |
  | x/oauth2 | v0.37.0 | |
  | go-mail | v0.8.1 | wajib ≥0.7.1; hindari fallback ke port 25 |
  | gopdf | v0.38.2 | hanya TrueType |
  | boombuler/barcode | v1.1.0 | tanpa quiet zone |
  | jwt/v5 | v5.3.1 | |
  | x/crypto | v0.58.0 | |
  | client_golang | v1.25.0 | |
  | testcontainers-go | v0.44.0 | pakai BasicWaitStrategies |
  | x/vuln | v1.9.0 | |
  | httprate | v0.16.1 | |

**Frontend**
- Versi paket seperti di §7.
- `typescript@latest` = 7.0.2 tanpa JS API.
- `react-router-dom` latest masih 7.18.4, padahal v8 menghapus paket ini.
- MSW 3 mengimpor dari `msw/http`.
- Vitest 5 tidak mendukung Node 23/25.
- Playwright 1.64.1 butuh ffmpeg revisi 1013.

**Google**
- Konfigurasi Console:
  - redirect URI harus sama persis;
  - biz.id ada di PSL, jadi authorized domain = `dandi.biz.id`;
  - user type External;
  - client secret hanya tampil sekali.
- Protokol:
  - embedded webview diblokir;
  - kunci identitas = `sub`, bukan email;
  - issuer `https://accounts.google.com`.

**UU PDP**
- Pasal kunci: 4, 20–22, 24–25, 27–28, 30–32, 34–40, 42–46, 51–52, 56, 57, 65–70.
- Putusan MK 151/PUU-XXII/2024 memaknai Pasal 53(1)b sebagai "dan/atau".
- PP 33/2026 diundangkan 16-07-2026, berlaku 16-01-2027, belum ada di JDIH.

**Cloudflare**
- DNS dan IP:
  - record A 104.21.74.224 dan 172.67.164.12 (proxied);
  - IP asli pengunjung ada di header CF-Connecting-IP.
- Konfigurasi:
  - mode Flexible + redirect di origin = loop, jadi pakai Full (strict);
  - Bot Fight Mode bisa men-challenge trafik API;
  - proxy read timeout 125 dtk.
- Sertifikat TLS:
  - Let's Encrypt tanpa OCSP, jadi jangan pakai `ssl_stapling`;
  - masa berlaku sertifikat turun ke 64 hari pada 10-02-2027.

**Dokumen**
- docx dan Word:
  - docx 9.11.0 menyediakan `docx/layout` (estimatePageNumbers, layoutDocument);
  - heading bawaannya biru, jadi wajib di-override;
  - Word 16.114 mendukung save as PDF, update TOC, dan statistik.
- Slide dan diagram:
  - pptxgenjs 4.0.1 tidak bisa menanam font;
  - slide yang di-hidden tetap terhitung sebagai slide;
  - draw.io cask 32.4.1 menyediakan CLI.

**Desain**
- CSS situs UNIPI: `--unipi-bg: #0a6370`, `--unipi-bg-secondary: #058a9e`.
- WCAG 2.2: teks 4,5:1, non-teks 3:1, target sentuh ≥24 px.
- TTF statis Fontsource bertipe sfnt 0x00010000 (TrueType, cocok untuk gopdf).

**Platform web**
- Cookie dan CSRF:
  - SameSite=Lax tetap terkirim pada navigasi top-level GET lintas situs;
  - prefix `__Host-` mewajibkan Secure, Path=/, tanpa Domain;
  - CrossOriginProtection selalu meloloskan GET/HEAD/OPTIONS.
- Koneksi dan perangkat:
  - EventSource di HTTP/1.1 dibatasi 6 koneksi per domain;
  - getUserMedia hanya jalan di secure context;
  - WebAssembly butuh `'wasm-unsafe-eval'` di CSP;
  - BarcodeDetector tidak tersedia di Safari/iOS maupun Firefox.

**Lain-lain**

| Topik | Fakta |
|---|---|
| Standard Webhooks & Crockford | lihat §4e dan §4d |
| Repo & berkas | kolaborator repo personal = akses tulis; berkas >100 MiB → Releases; lampiran Gmail ≤25 MB |
| Kerangka laporan | TOGAF 10th Edition; NIST CSF 2.0 (6 fungsi); NIST SP 800-30 Rev.1; OWASP API Top 10 2023 |

**Kondisi mesin (02:00)**

| Aspek | Kondisi |
|---|---|
| Disk | 18 GiB bebas (96% terpakai) |
| Memori | swap 6,38 / 7,17 GB; memory free 56% |
| Time Machine | 9 snapshot lokal |
| Docker lain | uji-zetset 8 kontainer, Up 10 jam (tidak disentuh) |
| Daya & update | SleepDisabled=1; auto-install macOS=1, tetapi tidak ada pembaruan yang tertunda |
| Aplikasi | Word/PowerPoint 16.114; cloudflared tunnel lain sedang berjalan (tidak disentuh) |
| Belum terpasang | gitleaks, drawio, soffice |

### Keputusan user & default
- **Dijawab user pukul 02:05:**
  - H 09:00 WIB;
  - sistem tidak disentuh;
  - tanpa pernyataan AI;
  - Google & SMTP lengkap.
- **Default yang dipakai:**
  - absensi path-mode;
  - identitas kelompok placeholder (sesuai jawaban sebelumnya);
  - bypass dipilih saat persetujuan.

## 17. Di luar cakupan prototipe

Dicatat juga di DECISIONS.md dan sebagai batasan masalah di Bab 1.

**Notifikasi & UI**
- Pusat notifikasi dengan status sudah-dibaca. Notifikasi in-app cukup berupa kartu status + toast + feed aktivitas.
- Dark mode.
- Editor teks kaya.

**Fitur event & tiket**
- Waitlist.
- Event multi-sesi, online, atau hybrid.
- Tier tiket dan diskon.
- Wallet pass.
- Pengingat H-1.
- Survei.

**Gerbang & integrasi**
- Validasi gerbang offline penuh.
- Verifikasi identitas di gerbang.
- Adapter Midtrans, kecuali dosen mewajibkan.
- Host-mode absensi, kecuali disetujui user.
- Refund otomatis, karena Tripay tidak punya API refund.
- JSON-LD.
