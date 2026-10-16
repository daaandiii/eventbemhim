# Keputusan agen backend-skeleton (M0)

Lingkup: `backend/**` kecuali `backend/api/openapi.yaml`. Dicatat 2026-10-17 ±04:33 WIB.

## Versi
- Semua pin Go tersedia persis di proxy, tidak ada fallback: chi/v5 v5.5.0, pgx/v5 v5.11.0, goose/v3 v3.29.0, amqp091-go v1.15.0, go-oidc/v3 v3.21.0, x/oauth2 v0.37.0, go-mail v0.8.1, gopdf v0.38.2, barcode v1.1.0, jwt/v5 v5.3.1, x/crypto v0.58.0, client_golang v1.25.0, testcontainers-go v0.44.0, httprate v0.16.1.
- Semuanya di-front-load lewat `backend/tools.go` (`//go:build tools`). `testcontainers-go/modules/postgres` tidak diimpor karena modul terpisah dan tidak ada di daftar pin.
- UUID memakai paket stdlib `uuid` Go 1.27 (`uuid.NewV7()`), jadi tidak butuh google/uuid.

## Dockerfile (`backend/Dockerfile`, context = `backend/`)
- Stage: `deps` (go mod download), `build` (kedua biner), target `worker`, lalu target `api` di posisi terakhir (build tanpa `--target` menghasilkan api).
- **Tanpa ENTRYPOINT**, hanya `CMD ["/app/api"]` / `CMD ["/app/worker"]`. Dengan begitu `command: ["/app/api","migrate","up"]` dan `["/app/worker","rabbit-init"]` di compose langsung jalan. Kalau ada ENTRYPOINT, nama biner akan terduplikasi.
- **Tanpa HEALTHCHECK di image**, karena image yang sama juga dipakai one-shot (migrate, rabbitmq-init). Compose wajib mendefinisikan `["CMD","/app/api","healthcheck"]` dan `["CMD","/app/worker","healthcheck"]`.
- `GOTOOLCHAIN=local` dan `GOFLAGS=-mod=readonly` dipasang di stage build. `.dockerignore` deny-by-default: hanya go.mod, go.sum, cmd/, internal/, migrations/, tanpa `*_test.go`.

## Konfigurasi
- `api config check` hanya mencetak NAMA variabel, tidak pernah nilainya. Isinya tiga bagian: wajib hilang, format tidak valid, dan "untuk milestone berikutnya". Exit 1 hanya kalau ada variabel wajib M0 yang hilang atau tidak valid (api: `PUBLIC_BASE_URL`, `DATABASE_URL`). Variabel milestone berikutnya cuma dilaporkan, exit tetap 0.
- Yang divalidasi: PUBLIC_BASE_URL (http/https, origin tanpa userinfo/query/fragment), DSN postgres, AMQP_URL, DEMO_MODE (bool), EDGE_SUBNET (CIDR, boleh dipisah koma), ADMIN_EMAILS, HTTP_ADDR, dan HEALTH_ADDR.
- `LOG_LEVEL` opsional (default info). Variabel ini tidak ada di .env.
- `migrate` memakai `DATABASE_URL_OWNER`. Kalau kosong, jatuh ke `DATABASE_URL` disertai warning.

## Runtime
- Saat start, api dan worker menunggu DB maksimal 60 detik (backoff 0,5 sampai 5 detik), lalu menolak jalan kalau `rolsuper` bernilai true. MaxConns api 10 dan worker 6, kecuali DSN menyetel `pool_max_conns`. Sesi berjalan dengan `timezone=UTC`.
- Request ID: `X-Request-ID` diterima kalau panjangnya ≤128 dan karakternya `[A-Za-z0-9._:-]`. Selain itu dibuat UUIDv7 baru. `X-Correlation-ID` default sama dengan request ID. Log slog JSON menyertakan `request_id` dan `correlation_id` dari context. Access log tidak mencatat query string.
- `/api/v1/ping` membalas `{"pong":true,"time":"<RFC3339 UTC>"}`. 404/405 membalas RFC 9457 `application/problem+json` (type `/problems/notfound`, code `NOT_FOUND`/`METHOD_NOT_ALLOWED`, request_id) sesuai skema Problem di openapi.
- Catatan untuk pemilik openapi: skema `Health` ber-`additionalProperties: false` tanpa field `service`, sedangkan kontrak M0 menetapkan `/api/healthz` = `{"status":"ok","service":"api"}`. Implementasi mengikuti kontrak M0; openapi perlu menambah `service`.
- Worker `/metrics` memakai registry Prometheus sendiri (collector Go dan process).
- WIB di idfmt memakai `time.FixedZone("WIB", +7)` karena distroless static tidak membawa tzdata.

## rabbit-init
- Hanya memakai PUT ke management API, jadi idempoten. Password user disetel ulang sesuai .env di setiap run. Izin monitor: configure `^$`, write `^$`, read `.*`, dengan tag `monitoring`.
- Menunggu `/api/overview` maksimal 120 detik. Kalau dapat 401/403, langsung gagal. `RABBITMQ_MGMT_URL` default `http://rabbitmq:15672`.

## Verifikasi
- Parser SQL goose (disalin ke scratchpad) mengurai `00001_init.sql`: 4 statement up dan 3 down, dalam satu transaksi.
- Belum diuji terhadap Postgres/RabbitMQ sungguhan (tanpa docker, sesuai aturan). Uji itu diserahkan ke integrator.
