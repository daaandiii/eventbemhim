# Sistem Absensi QR (mitra)

Modul ini adalah **sistem mitra yang terpisah** dari aplikasi inti Eventbemhim.
Ia mensimulasikan layanan absensi pihak ketiga yang dipakai panitia di gerbang
acara, sehingga integrasinya benar-benar lintas sistem, bukan sekadar tabel lain
di database yang sama.

## Apa yang membuatnya terpisah

| Aspek | Core (`backend/`) | Mitra (`absensi/`) |
|---|---|---|
| Modul Go | `github.com/daaandiii/eventbemhim/backend` | `github.com/daaandiii/eventbemhim/absensi` |
| Kontainer | `api`, `worker` | `absensi` |
| Database | `postgres` (DB `eventbem`) | `absensi-db` (DB `absensi`), kontainer sendiri |
| Migrasi | service one-shot `migrate` | dijalankan oleh `absensi` sendiri saat start (goose, embed FS) |
| Jaringan DB | `core` | `absensi_db` (internal, hanya `absensi` dan `absensi-db`) |

Core dan mitra **tidak pernah** berbagi database. Komunikasi hanya lewat:

1. **REST** core ke mitra: `worker` memanggil `PUT /absensi/api/v1/passes/{ticket_ref}`
   (idempoten per versi), panel memanggil `POST/GET/DELETE /absensi/api/v1/devices`.
2. **Webhook** mitra ke core: `scan.accepted` / `scan.rejected` ke
   `CORE_WEBHOOK_URL` (format Standard Webhooks, HMAC-SHA256, retry sampai 24 jam).

Mitra hanya menyimpan `sha256(pass_code)` dan `short_code`, tidak pernah data
pribadi peserta.

## Rute

Gateway meneruskan `/absensi/` **tanpa men-strip prefiks**, jadi semua rute
publik terdaftar lengkap dengan prefiksnya.

| Rute | Keterangan |
|---|---|
| `GET /healthz` | liveness internal (tanpa DB), dipakai `absensi healthcheck` |
| `GET /readyz` | readiness internal (ping DB) |
| `GET /absensi/` | UI petugas gerbang (statis, `go:embed` dari `web/static/`) |
| `GET /absensi/pasang` | tautan pendaftaran perangkat (`#t=<token>`), UI yang sama |
| `GET /absensi/api/v1/status` | `{"status":"ok","service":"absensi"}` |

Endpoint internal (`passes`, `devices` kecuali `devices/enroll`,
`webhook-deliveries`, `status`) diblokir 404 oleh gateway dari internet dan hanya
dipanggil lewat `http://absensi:8080` di jaringan `partner`. Kontrak lengkap ada
di `api/openapi.yaml`. Endpoint passes, devices, scans, dan webhook diisi di M5.

## Skema database

Migrasi `migrations/00001_init.sql` membuat tabel: `clients`, `devices`,
`enroll_tokens`, `passes`, `scans` (unik `(device_id, client_scan_id)` dan unik
parsial `(pass_id) WHERE result = 'valid'`), serta `webhook_deliveries`.

## Konfigurasi (environment)

| Variabel | Wajib | Keterangan |
|---|---|---|
| `ABSENSI_DATABASE_URL` | ya | DSN Postgres milik mitra (`absensi-db`) |
| `HTTP_ADDR` | tidak | alamat listen, bawaan `:8080` |
| `CORE_WEBHOOK_URL` | M5 | tujuan webhook ke core |
| `ABSENSI_WEBHOOK_SECRET` | M5 | kunci HMAC webhook |
| `ABSENSI_API_KEY` | M5 | kunci API klien core (disimpan sebagai hash) |
| `PUBLIC_BASE_URL` | tidak | untuk tautan pendaftaran perangkat |
| `LOG_LEVEL` | tidak | `debug`, `info` (bawaan), `warn`, `error` |

Nilai rahasia tidak pernah dicatat ke log (tipe `platform.Secret`).

## Perintah

```text
absensi [serve]      jalankan migrasi DB lalu server HTTP
absensi healthcheck  GET http://127.0.0.1:<port>/healthz, exit 0 bila 200
```

## Pengembangan

```sh
cd absensi
go mod tidy
go vet ./...
go test ./...
go build ./...

# Tes integrasi skema (butuh Postgres kosong):
ABSENSI_TEST_DATABASE_URL='postgres://...' go test -tags integration ./internal/store/
```

Image dibangun dari `absensi/Dockerfile` (multi-stage, runtime
`distroless/static-debian13:nonroot`, biner `/app/absensi`).
