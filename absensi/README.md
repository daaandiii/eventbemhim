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
publik terdaftar lengkap dengan prefiksnya. Setiap operasi API punya kebijakan
otorisasi eksplisit (`routes()` di `internal/httpapi/router.go`, selaras
`x-authz` di `api/openapi.yaml`; tes `TestEveryRouteHasPolicy`).

| Rute | Otorisasi | Keterangan |
|---|---|---|
| `GET /healthz` | - | liveness internal (tanpa DB), dipakai `absensi healthcheck` |
| `GET /readyz` | - | readiness internal (ping DB) |
| `GET /absensi/`, `GET /absensi/pasang` | - | UI petugas gerbang (statis, `go:embed` dari `web/static/`) |
| `PUT /absensi/api/v1/passes/{ticket_ref}` | core-api-key | upsert berversi; 201 baru, 200 diperbarui/versi tersimpan (`applied`) |
| `GET /absensi/api/v1/passes/{ticket_ref}` | core-api-key | status satu pass ("Cek sinkron mitra") |
| `GET /absensi/api/v1/passes?event_ref=&after=&limit=` | core-api-key | daftar per event untuk deteksi drift |
| `POST /absensi/api/v1/passes/{ticket_ref}/checkin` | core-api-key | check-in manual dari panel (`entry_method=manual`) |
| `POST/GET /absensi/api/v1/devices` | core-api-key | buat perangkat (+ token sekali pakai TTL 15 mnt + kode 8 karakter) / daftar |
| `DELETE /absensi/api/v1/devices/{device_id}` | core-api-key | cabut seketika (idempoten, 204) |
| `POST /absensi/api/v1/devices/enroll` | public | tukar token/kode dengan kunci perangkat 32 byte (base64url) |
| `POST /absensi/api/v1/scans` | device-key | pemindaian; selalu 200 dengan `result` |
| `GET /absensi/api/v1/scans/recent?event_ref=` | core-api-key | pemindaian terbaru |
| `GET /absensi/api/v1/webhook-deliveries?status=` | core-api-key | pending, retrying, delivered, failed |
| `POST /absensi/api/v1/webhook-deliveries/{id}/retry` | core-api-key | kirim ulang sekarang (202; 409 bila sudah terkirim) |
| `GET /absensi/api/v1/status` | core-api-key | PartnerStatus untuk panel Integrasi |

Header: core memakai `X-Api-Key` (dibandingkan sebagai sha256, constant-time);
perangkat memakai `X-Device-Key`. Galat API berupa `application/problem+json`
(RFC 9457) dengan `code` dan `request_id` (= header `X-Request-Id`).

Endpoint internal (`passes`, `devices` kecuali `devices/enroll`,
`webhook-deliveries`, `status`) diblokir 404 oleh gateway dari internet dan hanya
dipanggil lewat `http://absensi:8080` di jaringan `partner`.

### Pemindaian (`POST /scans`)

Satu transaksi READ COMMITTED: cek replay `(device_id, client_scan_id)` (hasil
tersimpan dengan `replayed:true`), lalu `UPDATE passes SET status='used' ...
WHERE code_hash/short_code AND event_ref perangkat AND status='active' AND
dalam jendela RETURNING`; 0 baris diklasifikasikan menjadi `ALREADY_RECORDED`
(perangkat sama, maksimal 30 dtk), `DUPLIKAT` ("Sudah dipakai pukul 09.12 WIB di
Gerbang A."), `SALAH_EVENT`, `DICABUT`, `BELUM_DIBUKA`, `KEDALUWARSA`,
`TIDAK_DIKENAL`, atau `INVALID_FORMAT`. Dua scan paralel menghasilkan tepat satu
`VALID` (kunci baris + unik parsial `scans(pass_id) WHERE result='valid'`).

- `entry_method` ditentukan server: `qr` (field `code`), `short_code` (field
  `short_code`, dinormalkan Crockford: huruf besar, buang spasi/strip, O jadi 0,
  I/L jadi 1, tolak U), `manual` (check-in panel).
- Waktu jendela memakai `scanned_at` bila mundur maksimal 6 jam atau maju
  maksimal 2 menit dari `received_at`; selain itu `received_at`. Antrean offline
  yang tersinkron setelah `valid_until` tetap VALID bila dipindai di dalam
  jendela. Kunci perangkat masih diterima 6 jam setelah `valid_until`.
- Batas laju: semua permintaan 3 r/s per perangkat; kode pendek yang gagal
  10/menit per perangkat (ke-11 = 429 + `Retry-After`); pemasangan gagal
  10/menit per IP (`X-Real-IP` dari gateway).

### Webhook ke core

Setiap scan baru (bukan replay) masuk `webhook_deliveries` di transaksi yang
sama (`scan.accepted` untuk VALID, selain itu `scan.rejected`). Dispatcher
(`internal/webhook`) mengklaim baris jatuh tempo dengan `FOR UPDATE SKIP LOCKED`
+ lease, lalu mengirim di luar transaksi:

- `webhook-id` tetap (`msg_...`), `webhook-timestamp` dan
  `webhook-signature: v1,<base64 HMAC-SHA256(secret, id.timestamp.body)>`
  dihitung per percobaan. Kunci HMAC = byte mentah `ABSENSI_WEBHOOK_SECRET`;
  saat rotasi, secret lama (`ABSENSI_WEBHOOK_SECRET_PREVIOUS`) menambah tanda
  tangan kedua dipisah spasi. Referensi verifikasi: `webhook.Verify`.
- Retry 10 dtk, 30 dtk, 2 mnt, 10 mnt, 30 mnt, 1 jam, lalu per jam sampai 24 jam
  sejak dibuat, kemudian `failed`. 2xx apa pun = terkirim; redirect tidak diikuti.

## Perintah

```text
absensi [serve]      jalankan migrasi DB lalu server HTTP
absensi healthcheck  GET http://127.0.0.1:<port>/healthz, exit 0 bila 200
```

## Pengembangan

```sh
cd absensi
go vet ./...
go test ./...
go build ./...
```

Tes integrasi (build tag `integration`) menyalakan Postgres lewat testcontainers
(`postgres:18.6-alpine3.24`, sama dengan compose) atau memakai
`ABSENSI_TEST_DATABASE_URL` bila diisi. Jalankan dari root repo lewat kunci
global:

```sh
bash scripts/agent/heavy.sh sh -c 'cd absensi && go test -tags integration -count=1 ./...'
```

Cakupan: versi pass dan tombstone, replay = 1 efek, dua scan paralel = satu
VALID, klasifikasi semua hasil, normalisasi Crockford, gagal ke-11 = 429, 3 r/s,
siklus perangkat (enroll sekali pakai, kedaluwarsa, cabut), retry webhook
(webhook-id tetap, timestamp baru, tanda tangan valid, failed setelah 24 jam,
retry manual), check-in manual, dan bootstrap + dispatcher lewat `serve`.

Image dibangun dari `absensi/Dockerfile` (multi-stage, runtime
`distroless/static-debian13:nonroot`, biner `/app/absensi`).
