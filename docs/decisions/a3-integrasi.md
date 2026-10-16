# A3: integrasi irisan vertikal (gate G2)

Ditulis oleh agen A3 (integrasi). Wilayah: lintas paket (diizinkan prompt), `backend/cmd/seed/**`, `scripts/e2e/**`,
compose, Dockerfile backend, Makefile.

## Hasil

- `scripts/e2e/vertical-slice.sh` terhadap stack compose (`http://127.0.0.1:3017`): 20 langkah PASS, termasuk pembayaran
  BRIVA nyata ke Tripay sandbox, callback tripaysim PAID, tiket siap pindai, scan VALID/ALREADY_RECORDED/DUPLIKAT,
  webhook absensi ke core, tutup event, sertifikat terbit, verifikasi publik, rantai audit valid, ledger `ticket_income`.
- `go build/vet/test ./...` hijau di `backend/` dan `absensi/`; tes integrasi (tag `integration`) untuk migrations,
  certificate, events, registration hijau lewat `heavy.sh`.

## Perbaikan integrasi

- `cmd/api`: `authHooks` memakai `auth.Hooks(d)` (sebelumnya nil sehingga rute Participant/Admin selalu 401);
  `mailtest` memanggil `mailer.RunMailtest` (exit 1 bila gagal); `TestRouterPolicies` bentrok `GET /me` dengan rute asli,
  rute uji diganti `/uji-peserta` dan `/orgs/{orgID}/uji-x`.
- `cmd/api`: `http.CrossOriginProtection` dengan `AddTrustedOrigin(PUBLIC_BASE_URL)` (PLAN §8.1). Penolakan berupa Problem
  403 `CROSS_ORIGIN_FORBIDDEN`. Permintaan tanpa `Sec-Fetch-Site`/`Origin` (callback Tripay, webhook absensi, curl) lolos.
- `cmd/api`: `GET /metrics` internal (gateway 404) berisi kolektor Go/proses + `auditapi.Collectors()`.
  `cmd/worker`: `/metrics` ditambah `outbox`, `mailer`, `monitor` Collectors.
- Migrasi `00070_event_slug.sql`: `events.slug citext UNIQUE` (pola `^[a-z0-9-]{3,80}$`) dan `events.summary` (<= 280),
  permintaan A2-events. Paket events mendeteksi kolom saat start, jadi tidak ada perubahan kode.
- Bug lintas paket: skema event menyimpan penandatangan sebagai `{name,title}`, renderer sertifikat membaca `{name,role}`
  sehingga jabatan kosong di PDF. `certificate.Signatory` kini punya `Title` sebagai cadangan bila `Role` kosong.
- absensi: `/absensi/vendor/*` dan `/absensi/fonts/*` disajikan `Cache-Control: public, max-age=31536000, immutable`
  (permintaan B2; wasm 1,1 MB tidak diunduh ulang). Berkas lain tetap `no-cache`.

## Compose dan image

- worker: `AUTH_CODE_KEY` (notify membuka `code_enc` OTP), `TRIPAY_PRIVATE_KEY` (provider payment baru aktif bila
  kredensial lengkap; tanpa ini sweeper hanya meng-expire tanpa `transaction/detail`), `MQ_RETRY_TTLS` opsional.
- api: `TRIPAY_CALLBACK_URL`, `PAYMENT_EXPIRY_MINUTES`, `PAYMENT_EXPIRY_SHORT_MINUTES` (opsional), `SMTP_HOST`/`SMTP_MODE`
  hanya untuk cek koneksi panel kesehatan (tanpa kredensial SMTP).
- Profil `tools`: service `seed` (`/app/seed`) dan `tripaysim` (`/app/tripaysim`, entrypoint dengan
  `-url http://api:8080/api/v1/payments/callback/tripay`, jaringan partner + egress untuk `-fetch`). Kedua biner dibangun
  di stage build dan disalin ke target `api` (tidak ada image baru).
- Makefile: `make seed`, `make e2e`. `.env.example`: kunci opsional di atas.

## Seed (`backend/cmd/seed`)

- Jalankan: `docker compose --profile tools run --rm seed` (role `eventbem_app`, audit lewat `db.InTx` + rantai HMAC,
  `source_system=seed`). Rahasia tidak pernah dicetak.
- Org: `bem-unipi` (BEM UNIPI, kode `BEM`), `hima-ti` (HIMA Teknologi Informasi, kode `HIMATI`).
- Akun (sandi `DEMO_PASSWORD`, terverifikasi): admin dari `ADMIN_EMAILS` (role admin, `is_demo=false`),
  `panitia.bem@example.com`, `panitia.hima@example.com` (anggota org), `peserta@example.com`, `peserta2@example.com`.
- Event (published): A `seminar-nasional-bem` Rp25.000, kapasitas 150, mulai now-1 jam, selesai now+8 jam (BEM);
  B `workshop-git-hima` gratis (HIMA, +3 hari); C `talkshow-karier-bem` Rp15.000 kapasitas 2 = "sisa 2 kursi" (default,
  tanpa membuat 38 pendaftar palsu).
- `privacy_notices` versi `1.0` (sama dengan `web/src/config.ts`), sha256 dari teks kanonik di kode seed.
- Idempoten: org/user upsert tanpa menimpa sandi; event yang sudah ada dibiarkan (jadwal tidak digeser).

## E2E

- Default membuat klon Event A per run (`e2e-<epoch>`, berbayar Rp25.000, sedang berlangsung, milik BEM) lewat API panitia,
  karena langkah "tutup event" tidak bisa dibatalkan dan Event A hasil seed harus tetap berlangsung untuk demo.
  `E2E_EVENT_SLUG=seminar-nasional-bem` memakai Event A langsung (sekali pakai).
- Scan ulang di perangkat yang sama dalam 30 detik = `ALREADY_RECORDED` sesuai desain absensi (PLAN §4d); `DUPLIKAT`
  diuji dengan gerbang kedua.
- tripaysim memakai `-fetch` (data dari `transaction/detail` sandbox nyata). `.env` memakai `TRIPAY_CALLBACK_VERIFY=off`
  sehingga callback simulasi diterima; dengan `detail`, core akan menolak karena status sandbox masih UNPAID.
- Output memasking token, kode tiket, kode verifikasi, dan merchant_ref.
