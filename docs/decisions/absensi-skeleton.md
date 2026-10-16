# Keputusan agen absensi-skeleton (M0)

Lingkup: `absensi/**` kecuali `absensi/api/openapi.yaml`. Tidak ada docker build/compose, tidak ada commit.

## Versi
- go.mod: `go 1.27.0` + `toolchain go1.27.2` (Go lokal 1.26.4 otomatis berpindah ke toolchain 1.27.2 yang sudah terunduh).
- Pin persis tersedia di proxy dan dipakai: chi/v5 v5.5.0, pgx/v5 v5.11.0, goose/v3 v3.29.0. Dependensi tidak langsung mengikuti go mod tidy.
- Tidak menarik testcontainers-go di M0; tes integrasi skema memakai build tag `integration` + `ABSENSI_TEST_DATABASE_URL` (skip bila kosong). M5 boleh menambah testcontainers v0.44.0.

## Skema (migrations/00001_init.sql)
- ID `uuid DEFAULT gen_random_uuid()` (bukan `uuidv7()` PG18) agar portabel dan bisa diuji di Postgres lokal 17; aplikasi M5 boleh mengisi UUIDv7 sendiri.
- Semua hash = sha256 mentah `bytea` 32 byte (CHECK panjang).
- `passes.status` di DB: active | used | revoked | erased (kontrak PUT hanya active|revoked|erased; `used` diset oleh scan). CHECK: erased wajib tanpa code_hash/short_code; status lain wajib punya keduanya; used wajib punya used_at. used_at tidak direset (aturan aplikasi M5).
- `passes.short_code char(8)` dibatasi alfabet Crockford `^[0-9A-HJKMNP-TV-Z]{8}$` (selaras normalisasi §4d). Core wajib membangkitkan kode dengan alfabet ini.
- `scans.result` disimpan huruf kecil (`valid`, `already_recorded`, `duplikat`, `salah_event`, `dicabut`, `belum_dibuka`, `kedaluwarsa`, `tidak_dikenal`, `invalid_format`) agar unik parsial persis `WHERE result = 'valid'` seperti PLAN; API memetakan ke huruf besar.
- `scans.entry_method`: `camera` | `manual`. `scans.pass_id` NULL untuk kode tidak dikenal/format salah; menyimpan `event_ref` perangkat untuk `GET scans/recent`.
- `devices` tanpa `client_id` (mitra single-tenant, persis kolom PLAN). `key_hash` NULL sampai enroll; CHECK `(key_hash IS NULL) = (enrolled_at IS NULL)`.
- `enroll_tokens`: `token_hash` (tautan `#t=`) dan `code_hash` (kode 8 karakter), keduanya UNIQUE; TTL diisi aplikasi via `expires_at` (tanpa CHECK terhadap now() agar tes dengan Clock tetap bisa).
- `clients`: `api_key_hash` (sha256), `webhook_secret` disimpan apa adanya karena dibutuhkan untuk HMAC, plus `webhook_secret_previous` untuk rotasi dua tanda tangan.
- `webhook_deliveries`: `webhook_id` UNIQUE (sama di setiap retry), status pending|delivered|failed, indeks parsial antrean jatuh tempo.

## Runtime
- Subcommand: (tanpa arg)|serve, healthcheck, help. Serve = migrasi goose (Provider + `WithSessionLocker` Postgres) lalu pool pgx (timezone UTC, application_name absensi) lalu HTTP.
- Tunggu DB saat start: 30 percobaan x 1 dtk.
- Rute: `/healthz` (tanpa DB), `/readyz` (ping DB, tambahan), `/absensi/` + `/absensi/pasang` (index.html), aset `/absensi/*`, `/absensi` redirect 301, `GET /absensi/api/v1/status` = `{"status":"ok","service":"absensi"}` (urutan kunci dijaga). 404/405 API berupa JSON berbahasa Indonesia.
- `status` belum diberi autentikasi di M0 (hanya internal, gateway 404 dari publik). M5 menambah `core-api-key`.
- Server: ReadHeaderTimeout 5 dtk, ReadTimeout 15 dtk, WriteTimeout 30 dtk, IdleTimeout 120 dtk, shutdown anggun 15 dtk. Body API dibatasi 64 KiB.
- Log slog JSON + atribut `service=absensi`, `request_id`; query string tidak dicatat; tipe `Secret` menyamarkan DSN/kunci.
- Env dibaca: HTTP_ADDR, ABSENSI_DATABASE_URL (wajib), CORE_WEBHOOK_URL, ABSENSI_WEBHOOK_SECRET, ABSENSI_API_KEY, PUBLIC_BASE_URL, LOG_LEVEL (opsional).

## UI placeholder
- Tanpa JavaScript dan tanpa CSS inline (CSS di `/absensi/app.css`) supaya aman terhadap CSP + Trusted Types gateway.

## Docker
- Tanpa baris `# syntax=` (menghindari tarikan image frontend yang tidak dipin); cache mount didukung BuildKit bawaan.
- Stage terakhir `absensi` = target default; HEALTHCHECK exec form; USER nonroot.

## Catatan untuk agen lain
- Integrasi/compose: DSN kontrak memakai user `absensi` (superuser image postgres). Role app terpisah (ABSENSI_DB_APP_PASSWORD) belum dipakai; kandidat hardening setelah M0.
- `graphify update .` tidak dijalankan (menulis di luar direktori milik agen ini).
