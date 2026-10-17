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
| `GET /absensi/`, `GET /absensi/pasang` | - | UI petugas gerbang (statis, `go:embed` dari `web/static/`), `no-cache` |
| `GET /absensi/v/{versi}/...` | - | aset UI berversi (`app.css`, `js/*`), `immutable`; versi = 16 hex SHA-256 isi aset, lihat `<meta name="absensi-build">` |
| `PUT /absensi/api/v1/passes/{ticket_ref}` | core-api-key | upsert berversi; 201 baru, 200 diperbarui/versi tersimpan (`applied`) |
| `GET /absensi/api/v1/passes/{ticket_ref}` | core-api-key | status satu pass ("Cek sinkron mitra") |
| `GET /absensi/api/v1/passes?event_ref=&after=&limit=` | core-api-key | daftar per event untuk deteksi drift |
| `POST /absensi/api/v1/passes/{ticket_ref}/checkin` | core-api-key | check-in manual dari panel (`entry_method=manual`) |
| `POST/GET /absensi/api/v1/devices` | core-api-key | buat perangkat (+ token sekali pakai TTL 15 mnt + kode 8 karakter) / daftar |
| `DELETE /absensi/api/v1/devices/{device_id}` | core-api-key | cabut seketika (idempoten, 204) |
| `POST /absensi/api/v1/devices/enroll` | public | tukar token/kode dengan kunci perangkat 32 byte (base64url) |
| `POST /absensi/api/v1/scans` | device-key | pemindaian; selalu 200 dengan `result` |
| `GET /absensi/api/v1/scans/offline-pack` | device-key | paket verifikasi offline event perangkat (tanpa PII dan kode mentah), ETag/304, 4 beruntun lalu 1 per 15 dtk |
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

### UI pemindai (`web/static/`)

- Aset aplikasi disajikan di URL berversi `/absensi/v/<versi>/` (dihitung saat
  start dari isi berkas) dengan `immutable`; `index.html` tetap `no-cache` dan
  ditulis ulang agar menunjuk versi itu. Impor `./core.js` di `app.js` relatif,
  jadi selalu satu versi dengan `app.js`. URL versi lain dialihkan (302,
  `no-store`) ke versi berjalan; URL tanpa versi tetap tersaji `no-cache` untuk
  halaman lama yang masih terbuka. Cek setelah deploy:
  `curl -sD- -o /dev/null https://<host>/absensi/` (harus `no-cache`) lalu
  `curl -sD- -o /dev/null https://<host>/absensi/v/<versi>/js/app.js` (harus
  `max-age=31536000, immutable`).
- Hasil pemindaian dianggap final hanya bila absensi yang menjawab (ScanResult,
  atau `application/problem+json` dengan `code`). HTML 403 tantangan CDN, galat
  JSON gateway, 5xx, dan timeout tampil netral ("Belum terverifikasi" atau
  "Menunggu sinyal") lalu diantrekan ulang dengan `client_scan_id` yang sama.
  Antrean tidak pernah dibuang: jawaban final absensi (4xx) dan antrean milik
  perangkat yang dicabut dipindah ke daftar "Pemindaian gagal kirim" di beranda.
- Umpan balik suara WebAudio (VALID dua nada naik, DITOLAK/SUDAH DIPAKAI dengung
  rendah, lainnya satu nada tengah); AudioContext dibuka saat "Mulai memindai" atau
  input manual, tombol bisu diingat di `localStorage`.
- Kunci perangkat disimpan di `localStorage` (bertahan saat tab ditutup) sampai
  `valid_until` + 6 jam, sama dengan kelonggaran server. Rekaman versi lama di
  `sessionStorage` dipindah otomatis. Tombol "Lepas perangkat dari HP ini" hanya
  menghapus kunci di peramban; pencabutan tetap lewat panel.
- Antrean disimpan satu kunci per pemindaian (`ebh_absensi_scan_v2:<id>`), aman
  bila dua tab memakai perangkat yang sama. Antrean pemasangan lama yang kuncinya
  sudah tidak ada dikirim ulang dengan kunci perangkat baru (id sama; server
  menjawab DUPLIKAT bila sudah pernah diterima) hanya bila event-nya sama. Kartu
  "Pemindaian tertunda" di beranda menampilkan kode pendek untuk check-in manual
  di panel.
- Di peramban dalam aplikasi (WebView Instagram, Facebook, Line, TikTok, dan
  sejenisnya) tampil peringatan "Buka di Chrome atau Safari" dengan tombol salin
  tautan sebelum token pemasangan ditukar.
- Service worker `/absensi/sw.js` (scope `/absensi/`) menyimpan index, aset
  berversi, vendor, dan font, sehingga pemindai tetap bisa dimuat ulang tanpa
  sinyal. Navigasi memakai jaringan dulu (index tersimpan bila gagal, lambat, atau
  dijawab galat), aset berversi memakai cache dulu, dan `/absensi/api/*` tidak
  pernah disentuh. Server mengisi versi dan daftar berkas ke baris `const BUNDLE`
  saat start. Pendaftarannya lewat kebijakan Trusted Types `absensi-sw`. Manifest
  `standalone` beserta ikon ada di `/absensi/manifest.webmanifest`.
  Cek setelah deploy: `curl -sD- https://<host>/absensi/sw.js | head -20` (harus
  `no-cache`, `text/javascript`, dan `"build"` sama dengan meta `absensi-build`
  di index) lalu `curl -sD- -o /dev/null https://<host>/absensi/manifest.webmanifest`
  (harus `application/manifest+json`).
- Verifikasi offline (BL-61): selagi ada sinyal, pemindai mengunduh paket pass
  event perangkat (`GET /absensi/api/v1/scans/offline-pack`, diperbarui tiap 3
  menit dengan `If-None-Match`). Paket hanya berisi 16 hex pertama
  sha256(pass_code), tag 20 bit kode pendek, jendela berlaku, status, dan untuk
  pass terpakai waktu serta label perangkatnya; tanpa `ticket_ref`, tanpa kode
  mentah, tanpa data pribadi. Bila server tidak terjangkau (tanpa sinyal,
  timeout, halaman CDN, 5xx), QR yang cocok tampil **Lolos offline** (teal,
  ikon centang putus-putus, tidak pernah Valid) dan diantrekan seperti biasa;
  kode pendek yang cocok dengan pass aktif tidak pernah lolos offline (tag 20 bit
  bisa bertabrakan dengan kode karangan) dan tampil netral **Minta QR tiket**;
  tiket yang tidak ada di paket, dicabut, di luar jendela, atau sudah dipakai
  menurut HP ini ditolak di tempat tanpa diantrekan. Selama 20 detik setelah
  kiriman langsung gagal, pindaian berikutnya langsung diperiksa offline. Saat
  sinkron server tetap yang memutuskan; pindaian lolos offline yang ditolak
  server (mis. duplikat lintas perangkat) tampil di kartu "Hasil sinkron offline
  perlu dicek". Paket kosong, lebih tua dari 12 jam, atau peramban tanpa
  WebCrypto kembali ke alur "Menunggu sinyal". Cek setelah deploy: baris
  "Daftar offline" di beranda HP terpasang menampilkan `N tiket, diperbarui
  HH.MM WIB`.
- Uji logika murni: `node --test absensi/web/tests/*.test.mjs` dari root repo.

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
  10/menit per perangkat (ke-11 = 429 `MANUAL_ENTRY_LOCKED` + `Retry-After`).
  Yang dihitung gagal hanya `TIDAK_DIKENAL` dan `INVALID_FORMAT` (tanda
  tebakan); `DUPLIKAT`, `SALAH_EVENT`, `DICABUT`, `BELUM_DIBUKA`, dan
  `KEDALUWARSA` membuktikan kodenya ada sehingga tidak mengunci input manual.
  Pemasangan gagal 10/menit per IP (`X-Real-IP` dari gateway).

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
