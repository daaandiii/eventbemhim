# EventBEMHIM

Prototipe integrasi sistem **Event BEM/HIMA: Pendaftaran, Tiket, dan Absensi QR**. Tugas kelompok MK Arsitektur dan Integrasi Sistem (Kelompok 3), Prodi Teknologi Informasi, Universitas Insan Pembangunan Indonesia.

EventBEMHIM menggantikan alur manual (Google Form, transfer bank, konfirmasi lewat WhatsApp, absen kertas) dengan satu alur terhubung: peserta mendaftar dan membayar lewat payment gateway, tiket QR terbit otomatis, petugas gerbang memindai tiket memakai sistem absensi mitra yang terpisah, kehadiran dikirim balik lewat webhook, lalu sertifikat PDF terbit dan bisa diverifikasi publik.

> Status: prototipe tugas kuliah. Pembayaran memakai **Tripay mode sandbox** (tidak ada uang nyata), sertifikat diberi watermark SPESIMEN, dan semua data demo **sintetis**. Rencana lengkap: [`docs/PLAN.md`](docs/PLAN.md); progres: [`docs/PROGRESS.md`](docs/PROGRESS.md).

## Fitur utama

- **Peserta:** daftar akun (email + sandi dengan OTP, atau Google), daftar event gratis/berbayar, bayar via QRIS, virtual account, atau e-wallet (Tripay), tiket QR, status perjalanan real-time (SSE), unduh sertifikat, unduh data pribadi, hapus akun.
- **Panitia (per organisasi BEM/HIMA):** kelola event, daftar peserta dengan email dimasking, view 360 peserta (diaudit), gerbang dan perangkat pemindai, absensi manual, tutup event dan terbitkan sertifikat, buku kas (ledger) dan refund.
- **Admin:** kelola organisasi dan anggota, audit trail lintas org dengan verifikasi rantai, panel integrasi (kesehatan per sistem, antrean dan DLQ, alur macet).
- **Sistem absensi mitra:** layanan Go terpisah dengan database sendiri, UI pemindai web untuk HP petugas (BarcodeDetector + fallback WebAssembly), antrean offline, webhook bertanda tangan ke core.

## Arsitektur ringkas

![Blueprint arsitektur EventBEMHIM](docs/diagrams/png/G3.1.png)

Gambar lain (context map, sequence, topologi deployment, ERD) ada di [`docs/diagrams/`](docs/diagrams/README.md).

| Komponen | Teknologi | Peran |
|---|---|---|
| `gateway` | nginx (unprivileged) | Satu-satunya port yang dipublish (**3017**); routing `/`, `/api/`, `/absensi/`; rate limit; header keamanan |
| `web` | React 19 + Vite + TypeScript + Tailwind | SPA peserta, panitia, admin |
| `api` | Go (chi, pgx) | REST `/api/v1`, OIDC Google, callback Tripay, webhook absensi, SSE, audit trail |
| `worker` | Go | Relay outbox → RabbitMQ, consumer (tiket, sinkron pass mitra, sertifikat PDF, email), sweeper pembayaran |
| `postgres` | PostgreSQL 18 | DB inti `eventbem` (role app least-privilege; `audit_log` append-only) |
| `rabbitmq` | RabbitMQ 4 (quorum queue) | Antrean `ticketing`, `absensi-sync`, `certificates`, `notifications` + retry + DLQ |
| `absensi` + `absensi-db` | Go + PostgreSQL 18 | Sistem mitra: pass, perangkat gerbang, pemindaian, webhook keluar |
| one-shot | `db-init`, `absensi-db-init`, `rabbitmq-init`, `migrate` | Bootstrap role, vhost, dan migrasi secara idempoten |

Pola integrasi kunci: **transactional outbox** (perubahan data dan event dalam satu transaksi), **webhook bertanda tangan + idempotensi** (callback Tripay dan webhook absensi), **retry bertingkat + DLQ** dengan requeue dari panel admin. Keputusan arsitektur dicatat di [`docs/adr/`](docs/adr/README.md).

## Menjalankan secara lokal

Prasyarat: Docker Engine + Compose v2, `make`, dan sekitar 3 GB RAM serta 5 GB disk kosong. `curl` dan `jq` dipakai skrip uji.

```bash
cp .env.example .env
chmod 600 .env
# isi nilai di .env (lihat tabel di bawah), lalu validasi tanpa mencetak nilai:
make config-check
make env-check
docker compose up -d --build
docker compose ps -a        # one-shot Exited (0), service lain healthy
make seed                   # akun dan event demo (idempoten)
```

Buka **http://localhost:3017**. UI pemindai mitra ada di **http://localhost:3017/absensi/**.

Yang perlu diisi di `.env` (semua rahasia sengaja kosong di `.env.example`):

| Kelompok | Kunci | Cara mengisi |
|---|---|---|
| Rahasia acak | `POSTGRES_PASSWORD`, `EVENTBEM_OWNER_PASSWORD`, `EVENTBEM_APP_PASSWORD`, `ABSENSI_DB_PASSWORD`, `ABSENSI_DB_OWNER_PASSWORD`, `ABSENSI_DB_APP_PASSWORD`, `RABBITMQ_DEFAULT_PASS`, `RABBITMQ_APP_PASSWORD`, `RABBITMQ_MONITOR_PASSWORD`, `JWT_SIGNING_KEYS`, `AUDIT_HMAC_KEY`, `AUTH_CODE_KEY`, `OAUTH_COOKIE_KEY`, `ABSENSI_API_KEY`, `ABSENSI_WEBHOOK_SECRET` | `openssl rand -hex 32` per kunci (kunci aplikasi minimal 32 byte) |
| Aplikasi | `ADMIN_EMAILS`, `DEMO_PASSWORD`, `PDP_CONTROLLER_NAME`, `PDP_CONTACT_EMAIL`, `RABBITMQ_DEFAULT_USER` | Email admin (dipisah koma), sandi akun demo (minimal 12 karakter), identitas pengendali data untuk halaman `/privasi`, nama user admin RabbitMQ. `PUBLIC_BASE_URL` sudah berisi `http://localhost:3017` |
| Tripay sandbox | `TRIPAY_MERCHANT_CODE`, `TRIPAY_API_KEY`, `TRIPAY_PRIVATE_KEY` | Dasbor Tripay mode sandbox |
| Google OIDC (opsional) | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | Cloud Console, redirect `http://localhost:3017/api/v1/auth/google/callback` |
| Email (opsional) | `MAIL_DELIVERY` (default `log`), `MAIL_FROM_ADDRESS`, `SMTP_*`, `MAIL_SMTP_RECIPIENT_ALLOWLIST`, `MAIL_SMTP_MAX_SENDS` | Mode `log` tidak mengirim email apa pun (tercatat `suppressed`, isi dan kode OTP tidak pernah di-log), jadi pendaftaran akun baru tidak bisa diverifikasi; pakai akun demo, atau isi SMTP dengan allowlist penerima |

Pemasangan di server di belakang nginx existing dan Cloudflare: [`docs/ops/deploy.md`](docs/ops/deploy.md).

## Akun demo

Dibuat oleh `make seed` (atau `make demo-seed`, yang sekaligus menyiapkan gerbang Event A dan memeriksa angka demo). Akun yang bisa masuk sudah terverifikasi dan bersandi nilai `DEMO_PASSWORD` di `.env`. Daftar email dicetak `make demo-accounts`; sandi tidak pernah dicetak skrip.

| Peran | Email | Catatan |
|---|---|---|
| Admin | email pertama di `ADMIN_EMAILS` | Admin efektif selama email ada di `ADMIN_EMAILS` |
| Panitia BEM | `panitia.bem@example.com` | Anggota org **BEM UNIPI** |
| Panitia HIMA | `panitia.hima@example.com` | Anggota org **HIMA Teknologi Informasi** |
| Peserta | `peserta@example.com` | Punya sertifikat di event yang sudah selesai (Event D) |
| Peserta | `peserta2@example.com` | Punya tiket Event B yang sengaja belum tersinkron ke mitra (pulih otomatis sekitar 75 detik, untuk demo "macet lalu pulih") |

Peserta massal `peserta001` sampai `peserta120@example.com` hanya data sintetis untuk angka dasbor dan tidak bisa masuk (tanpa sandi).

| Event | Org | Keadaan demo |
|---|---|---|
| A `seminar-nasional-bem` | BEM | Berbayar Rp25.000, sedang berlangsung; 120 pendaftar (95 lunas, 87 hadir), buku kas berisi pemasukan tiket, sponsor, dan pengeluaran |
| B `workshop-git-hima` | HIMA | Gratis, 3 hari lagi |
| C `talkshow-karier-bem` | BEM | Berbayar Rp15.000, kapasitas 2 ("sisa 2 kursi") |
| D `webinar-keamanan-siber-hima` | HIMA | Sudah selesai 14 hari lalu; 30 pendaftar, 26 hadir, 26 sertifikat terbit |

Untuk menandai pembayaran sandbox sebagai lunas: dasbor Tripay → Simulator → Transaksi → Ubah Status → Dibayar (Kirim Callback: Ya), atau `docker compose --profile tools run --rm -T tripaysim -reference <REFERENSI_TRIPAY> -fetch -scenario paid` (perlu `TRIPAY_CALLBACK_VERIFY=off` di mesin lokal).

## Target `make`

| Target | Fungsi |
|---|---|
| `make help` | Daftar target |
| `make up` / `make down` | Bangun dan jalankan stack / hentikan (volume data tetap) |
| `make ps` / `make logs` | Status semua service / ikuti log |
| `make build` | Bangun semua image |
| `make config-check` | Validasi compose tanpa mencetak isi (`docker compose config -q`) |
| `make env-check` | Daftar kunci `.env` beserta panjang nilai (nilai tidak dicetak) |
| `make seed` | Isi data demo ke stack yang berjalan (idempoten) |
| `make demo-seed` | Seed + gerbang Event A + self-check angka demo, tanpa reset |
| `make demo-check` | Self-check angka demo lewat API (longgar untuk stack yang sudah dipakai e2e) |
| `make demo-accounts` | Cetak email akun demo (sandi tidak dicetak) |
| `scripts/ops/contoh.sh <host>` | Data contoh aman-produksi: 6 event gratis + 1 berbayar berpendaftaran tertutup (`seed --contoh`, [docs/ops/contoh.md](docs/ops/contoh.md)) |
| `make demo-reset DEMO_MODE=true CONFIRM=1` | Reset data demo, **destruktif** (hanya mesin demo; lihat runbook) |
| `make test` | Tes unit Go (backend + absensi) dan vitest; hasil JSON ke `artifacts/` |
| `make test-go` / `make test-web` / `make test-summary` | Tes per bagian dan ringkasannya |
| `make ci` | Setara CI lokal: gofmt, vet, tes, lint dan build web |
| `make e2e` | Uji irisan vertikal terhadap stack berjalan (butuh seed + kredensial Tripay sandbox) |
| `make dod` | Cek Definition of Done (D1 sampai D7) |
| `make report-metrics` | Segarkan `docs/laporan/metrics.json` |
| `make laporan` / `make slides` | Bangun laporan DOCX/PDF dan slide PPTX (`npm --prefix docs/tools run build:*`) |

## Struktur repo

```
eventbemhim/
  docker-compose.yml  docker-compose.test.yml  .env.example  Makefile  README.md  THIRD_PARTY_NOTICES.md
  backend/    Go: cmd/{api,worker,seed,tripaysim}, internal/<domain>, migrations/, api/openapi.yaml
  absensi/    Go: sistem absensi mitra (cmd/absensi, internal/, migrations/, web/static = UI pemindai)
  web/        React + Vite + TypeScript (src/pages, src/components, src/copy = teks UI)
  gateway/    nginx: templates/default.conf.template
  deploy/     skrip db-init, absensi-db-init, konfigurasi RabbitMQ
  scripts/    e2e/vertical-slice.sh, demo/ (reset, seed, akun, self-check), verify-dod.sh, agent/ (utilitas operasional)
  docs/       PLAN, adr/, architecture/, design/, diagrams/, pdp/, ops/, laporan/, slides/
  .github/workflows/ci.yml
```

## Pengujian

| Lapisan | Perintah | Catatan |
|---|---|---|
| Unit Go | `make test-go` (atau `cd backend && go test ./...`) | Tanpa Docker; `make test-summary` meringkas hasil |
| Integrasi Go | `cd backend && go test -tags integration ./...` (juga `absensi/`) | Butuh Docker (testcontainers PostgreSQL/RabbitMQ) |
| Web | `make test-web` (vitest) | Tanpa Docker |
| End-to-end | `make e2e` | Stack berjalan + `make seed`; membayar ke Tripay sandbox, scan, webhook, sertifikat, verifikasi audit |
| Definition of Done | `make dod` | Ringkasan D1 sampai D7 |
| Stack uji terpisah | `docker compose -f docker-compose.yml -f docker-compose.test.yml up --build -d` | Project `ebh-test`, tanpa port publik, email ke Mailpit; volume stack utama tidak tersentuh |

CI (`.github/workflows/ci.yml`) menjalankan `go mod verify`, `go vet`, tes unit Go, govulncheck, `npm ci`, `npm audit --omit=dev`, build web, vitest, dan gitleaks atas seluruh riwayat. Tes integrasi dan e2e dijalankan lokal karena butuh Docker.

## Keamanan dan pelindungan data pribadi (ringkas)

- **Autentikasi:** argon2id, OTP 6 digit ber-HMAC (TTL 10 menit, maks 5 percobaan), JWT 15 menit di memori SPA, refresh token di cookie `__Host-` HttpOnly dengan rotasi dan deteksi reuse, Google OIDC dengan PKCE + state + nonce.
- **Otorisasi:** keanggotaan org dicek ke DB per permintaan; objek org lain dijawab 404; akses admin lintas org diaudit.
- **Audit trail tamper-evident:** rantai HMAC-SHA256 dengan checkpoint; role DB aplikasi hanya punya INSERT/SELECT pada `audit_log`.
- **Least privilege:** role DB terpisah (owner vs app), rahasia per service, kontainer `read_only` + `cap_drop: ALL`, hanya port 3017 di loopback.
- **UU 27/2022 (PDP):** persetujuan eksplisit dan terpisah, halaman `/privasi`, ekspor data (`GET /api/v1/me/export`), hapus akun (`POST /api/v1/me/erase`), tarik persetujuan, minimisasi (ke Tripay hanya nama + email; ke mitra hanya referensi tiket), akun belum terverifikasi dihapus setelah 7 hari. Dokumen: [ROPA](docs/pdp/ROPA.md), [retensi](docs/pdp/RETENSI.md), [DPIA view 360](docs/pdp/DPIA.md), [prosesor](docs/pdp/PROSESOR.md), [matriks kepatuhan](docs/pdp/COMPLIANCE_MATRIX.md), [prosedur insiden 3 x 24 jam](docs/ops/pdp-incident.md).

Laporkan celah keamanan secara privat ke kontak `PDP_CONTACT_EMAIL` pengelola, bukan lewat issue publik.

## Operasional dan langkah manual

- [`docs/ops/runbook.md`](docs/ops/runbook.md): kesehatan, DLQ dan requeue, seed dan demo reset, backup/restore, rotasi kredensial.
- [`docs/ops/deploy.md`](docs/ops/deploy.md) dan [`docs/ops/cloudflare.md`](docs/ops/cloudflare.md): pemasangan di server dan Cloudflare.
- [`docs/ops/manual-steps.md`](docs/ops/manual-steps.md): langkah yang harus dilakukan manusia (server, Cloudflare, Google Console, DNS email, rotasi kredensial, pengumpulan).
- [`docs/ops/pengumpulan.md`](docs/ops/pengumpulan.md): tag rilis, aset Release, dan email ke dosen.

## Lisensi

Lisensi komponen pihak ketiga (pustaka Go dan npm, font OFL, pemindai WebAssembly) tercantum di [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md). Repositori ini belum menyertakan lisensi untuk kode proyek sendiri; tanpa lisensi tersebut, hak cipta tetap pada penulisnya.
