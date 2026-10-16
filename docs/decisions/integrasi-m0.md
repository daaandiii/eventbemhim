# Keputusan agen integrasi M0

Lingkup: menyatukan hasil agen backend, absensi, web, infra, openapi, docs, design, dan laporan
menjadi stack compose yang berjalan (D1/D2). Tidak ada commit/push, isi `.env` tidak dicetak,
proyek lain (uji-zetset) tidak disentuh, stack dibiarkan berjalan.

## Urutan kerja
1. Pemeriksaan cepat per modul: `go build ./...` + `go vet ./...` (backend, absensi), `npm run build` (web).
2. `docker compose config -q` (dan override tes), `scripts/agent/disk-guard.sh check`, lalu
   `bash scripts/agent/heavy.sh docker compose build` (log di scratchpad, tidak di repo).
3. `docker compose pull --ignore-buildable` dijalankan paralel dengan build supaya image rabbitmq
   sudah ada saat `up` (koneksi lambat, sekitar 0,2 MB/s per koneksi).
4. `docker compose up -d`, polling `docker compose ps -a` sampai semua healthy.
5. Verifikasi curl lewat gateway 127.0.0.1:3017 dan `bash scripts/verify-dod.sh`.

## Keputusan
- Service data (postgres, absensi-db, rabbitmq) dan one-shot `db-init` dinyalakan lebih dulu dengan
  `docker compose up -d --no-build <svc>` selagi image aplikasi masih dibangun; absensi dan gateway
  juga dinyalakan begitu image-nya jadi. `docker compose up -d` penuh tetap dijalankan di akhir
  (db-init idempoten, aman dijalankan ulang).
- Disk 11 GiB (status WARN, bukan STOP): build tetap dijalankan; tidak ada prune global.
  `disk-guard.sh clean` tidak dijalankan karena hanya menghapus artefak proyek dan belum perlu.
- Build backend tidak di-restart walau tahap `deps` mengunduh seluruh modul di go.mod
  (sekitar 84 MB zip, termasuk testcontainers-go) padahal biner hanya butuh sekitar 14 MB.
  Optimasi dicatat sebagai tindak lanjut (lihat bawah) agar tidak mengulang unduhan base image.

## Perbaikan yang dilakukan
- Gateway: pemutus loop proxy. Temuan: saat kontainer `web` belum jalan/mati, DNS Docker
  (127.0.0.11) meneruskan nama `web` ke DNS publik yang menjawab `127.0.53.53` (TLD `.web`,
  "name collision controlled interruption"). Karena itu alamat loopback, gateway mem-proxy ke
  dirinya sendiri dan permintaan berputar (terlihat di log: request_id sama berulang, upstream
  127.0.53.53:8080). Nama `api`/`absensi` aman (NXDOMAIN). Perbaikan tanpa mengubah kontrak rute
  (`web:8080` tetap): `proxy_set_header X-Eventbem-Gw-Hop "1"` di `snippets/proxy-common.conf`
  dan `if ($http_x_eventbem_gw_hop) { return 502; }` di level server template, sehingga hop kedua
  langsung dibalas 502 JSON "Layanan sedang tidak tersedia". `nginx -t` pada config hasil render: OK.
  Alternatif yang tidak dipilih: alias jaringan `*.internal` untuk upstream (mengubah nama host
  di kontrak).

- Gateway: `proxy_hide_header X-Request-ID` di `snippets/proxy-common.conf`. Sebelumnya respons
  `/api/*` membawa dua header X-Request-ID (dari api dan dari `add_header` gateway, nilainya sama).
  Sekarang hanya satu, ditulis gateway.

## Hasil verifikasi (04:46 WIB)
- `go build` + `go vet` (backend, absensi), `npm run build` (web): OK.
- `docker compose config -q` (utama dan override tes): OK. `docker compose build`: exit 0.
- 8 service long-running healthy; `db-init`, `migrate`, `rabbitmq-init` Exited(0).
- Lewat 127.0.0.1:3017: `/api/healthz` 200 `{"service":"api","status":"ok"}`; `/`, `/absensi/`,
  `/gw-healthz`, `/api/v1/ping`, rute SPA 200; `/metrics` dan endpoint internal 404.
  `lsof`: 3017 hanya di 127.0.0.1.
- `scripts/verify-dod.sh`: D1 PASS, D2 PASS; D3a sampai D7 FAIL "belum diimplementasikan"
  (milestone berikutnya).
- DB: ekstensi citext ada, goose versi 1, eventbem_app punya USAGE di schema public, 2 default
  ACL milik eventbem_owner. RabbitMQ: vhost eventbem, eventbem_app `.* .* .*`,
  eventbem_monitor (tag monitoring) `^$ ^$ .*`.
- `graphify update .` tidak dijalankan: repo ini belum punya `graphify-out/`.

## Tindak lanjut
- Dockerfile backend: tahap `deps` bisa memakai `go mod download` selektif (hanya modul untuk
  `./cmd/...`) atau dihapus sehingga `go build` mengunduh modul yang dibutuhkan saja. Hemat
  sekitar 70 MB unduhan pada cache kosong (CI, mesin baru).
- RabbitMQ: user admin default otomatis mendapat izin penuh di vhost `eventbem` karena vhost dibuat
  lewat management API dengan kredensial admin. Bila ingin lebih ketat, `rabbit-init` bisa
  menghapus izin admin di vhost itu (DELETE /api/permissions/eventbem/<admin>).
- Opsional: alias jaringan `*.internal` untuk upstream gateway agar nama `web` tidak pernah bocor
  ke DNS publik (pemutus loop sudah mencegah dampaknya).
