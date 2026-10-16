# Keputusan agen B1: API sistem mitra absensi (M5)

Lingkup: `absensi/**` kecuali `absensi/web/**` dan `absensi/api/openapi.yaml`. Sumber: PLAN §4c (sisi mitra), §4d, §4e (sisi mitra), plan-delta §4c sampai §4e, kontrak `absensi/api/openapi.yaml`. Tidak ada commit, tidak ada docker compose.

## Struktur kode
- `internal/codes`: normalisasi Crockford, pembangkit kode 8 karakter dan token base64url, sha256.
- `internal/service`: logika bisnis (klien core, pass, perangkat, scan, webhook_deliveries, status). Transaksi READ COMMITTED. Galat bisnis = `*service.Error` (status, code, detail, fields) yang dipetakan langsung ke problem+json.
- `internal/webhook`: tanda tangan Standard Webhooks, jadwal retry, dispatcher.
- `internal/ratelimit`: token bucket dan penghitung kegagalan jendela geser (in-memory; satu instans di prototipe).
- `internal/httpapi`: router chi; `routes()` mendaftar 13 operasi dengan `Authz` eksplisit (public, core-api-key, device-key); tes `chi.Walk` gagal bila rute tanpa kebijakan.
- `internal/testpg` (build tag integration): Postgres testcontainers untuk semua tes integrasi.

## Dependensi
- Menambah `github.com/testcontainers/testcontainers-go v0.44.0` (pin sama dengan backend, sudah ada di module cache) karena tugas meminta tes integrasi testcontainers. Hanya diimpor file ber-tag `integration`.
- Dockerfile: langkah `go mod download` terpisah dihapus agar dependensi khusus tes tidak ikut diunduh saat build image; `go build` (dengan cache mount) hanya mengunduh modul biner. Build image diverifikasi lokal.

## Skema (migrasi 00002_scan_entry_method.sql)
- `scans.entry_method` mengikuti kontrak: `qr | short_code | manual` (M0 memakai `camera | manual`; baris lama dipetakan ke `qr`).
- `scans.device_id` boleh NULL hanya bila `entry_method = 'manual'` (check-in panel core tanpa perangkat). Di `GET scans/recent`, device_id check-in panel dilaporkan sebagai nil UUID `00000000-0000-0000-0000-000000000000` agar tetap memenuhi skema.
- `scans.device_label` (snapshot label perangkat/petugas) untuk pesan DUPLIKAT, `used_by_device_label`, dan payload webhook.
- Status pengiriman `retrying` tidak disimpan; diturunkan dari `pending` dengan `attempts > 0`. Status perangkat juga diturunkan (pending_enroll, active, revoked, expired).

## Autentikasi
- Klien core di-bootstrap saat start (upsert baris `clients` bernama `core`): `api_key_hash = sha256(ABSENSI_API_KEY)`, `webhook_url = CORE_WEBHOOK_URL`, `webhook_secret = ABSENSI_WEBHOOK_SECRET`, opsional `webhook_secret_previous = ABSENSI_WEBHOOK_SECRET_PREVIOUS`. Ketiga variabel utama wajib diisi bersama (atau tidak sama sekali, lalu semua endpoint ber-API key 401); API key dan secret minimal 16 karakter.
- `X-Api-Key`: dicari lewat sha256 lalu dibandingkan `subtle.ConstantTimeCompare`.
- `X-Device-Key`: base64url 32 byte (43 karakter); server menyimpan sha256 byte mentahnya. Perangkat dicabut = 401 `DEVICE_REVOKED`. Kunci masih diterima sampai 6 jam setelah `valid_until` (selaras toleransi scanned_at) agar antrean offline tetap tersinkron.
- `GET /status` kini core-api-key dan mengembalikan PartnerStatus (M0 membalas `{"status":"ok","service":"absensi"}` tanpa autentikasi; tes M0 disesuaikan).

## Pass
- PUT: `INSERT ... ON CONFLICT (ticket_ref) DO NOTHING` (201) lalu `SELECT ... FOR UPDATE`; hanya diterapkan bila versi lebih besar (200, `applied`). Versi baru berstatus active pada pass yang pernah dipakai tetap `used` (used_at tidak pernah direset). revoked menyimpan kode (scan = DICABUT); erased mengosongkan code_hash dan short_code (scan = TIDAK_DIKENAL). short_code dinormalkan Crockford sebelum disimpan. Kode bentrok dengan tiket lain = 422 `CODE_TAKEN`. ticket_ref dan event_ref wajib UUID (kontrak).

## Perangkat
- POST membuat perangkat + token sekali pakai (32 byte base64url) + kode 8 karakter, keduanya disimpan sha256, TTL 15 menit. valid_until wajib di masa depan (422 `WINDOW_PASSED`).
- Enroll menerima token atau kode (dinormalkan). Tidak dikenal/kedaluwarsa = 401, sudah dipakai = 409, perangkat dicabut/berakhir = 401. Gagal dibatasi 10/menit per IP (`X-Real-IP` dari gateway, fallback RemoteAddr).
- DELETE idempoten (204), mencabut seketika. Pencabutan otomatis saat `event.closed` dilakukan core dengan DELETE per perangkat (kontrak tidak punya endpoint massal).

## Scan
- Urutan: validasi (400 untuk request rusak), replay `(device_id, client_scan_id)` (`replayed:true`), pembatas kode pendek, lalu satu transaksi: `UPDATE passes SET status='used' ... RETURNING`; 0 baris diklasifikasikan; `INSERT scans ... ON CONFLICT DO NOTHING` (bila kalah balapan id yang sama, transaksi dibatalkan dan hasil pemenang dikembalikan sebagai replay); antrean webhook di transaksi yang sama.
- `scanned_at` yang disimpan adalah waktu efektif (scanned_at perangkat bila mundur maksimal 6 jam atau maju maksimal 2 menit, selain itu received_at), sehingga core memvalidasi jendela dengan waktu yang sama.
- ALREADY_RECORDED: perangkat yang sama (atau sama-sama panel) dan selisih maksimal 30 dtk dari used_at; selain itu DUPLIKAT dengan jam WIB (`15.04`) dan label.
- Kegagalan kode pendek = hasil selain VALID/ALREADY_RECORDED; batas 10/menit/perangkat diperiksa sebelum memproses (ke-11 = 429 walau kodenya benar, agar tidak bisa ditebak). QR kamera tidak terkena batas ini. Semua permintaan perangkat 3 r/s (burst 3).
- Check-in panel: `entry_method=manual`, `device_id` NULL, label = `actor_label` atau "Panel panitia", reason VALID = `manual_checkin`. Teks `reason` dari panitia tidak disimpan di mitra (minimisasi data; core sudah mengauditnya).

## Webhook
- Setiap scan baru (termasuk penolakan) membuat satu baris per klien aktif: `scan.accepted` untuk VALID, selain itu `scan.rejected`. webhook_id = `msg_<uuid tanpa tanda hubung>`.
- Kunci HMAC = byte mentah string `ABSENSI_WEBHOOK_SECRET` (tanpa dekode prefiks `whsec_`), sesuai teks kontrak core. Rotasi: tanda tangan kedua dari secret lama dipisah spasi.
- Dispatcher: klaim `FOR UPDATE SKIP LOCKED` + lease 2 menit (next_attempt_at dimajukan), kirim di luar transaksi (timeout 10 dtk, redirect tidak diikuti, maksimal 10 paralel per batch), dibangunkan segera setelah scan/retry, polling 1 dtk. 2xx = delivered. Jadwal 10s, 30s, 2m, 10m, 30m, 1h, lalu per jam; percobaan berikutnya yang melewati created_at + 24 jam membuat status failed. `ABSENSI_WEBHOOK_RETRY_DIVISOR` membagi jadwal untuk uji "TTL dipadatkan".
- Retry manual: pending/failed dijadwalkan sekarang (202); delivered = 409. Untuk baris failed lewat 24 jam, retry manual adalah satu percobaan tambahan.
- Status `degraded` bila DB tidak terbaca, ada pengiriman failed, atau ada yang sedang retrying.

## Format galat
- `application/problem+json` dengan `type` = `https://bemhim.dandi.biz.id/problems/<slug>` (slug sama dengan contoh kontrak), `title`, `status`, `detail`, `code`, `request_id` (= header `X-Request-Id`, kini dipantulkan di semua respons), `errors[]` untuk validasi. Body JSON memakai DisallowUnknownFields, satu objek, maksimal 64 KiB.

## Tes
- Unit: codes, webhook (tanda tangan, rotasi, jadwal), ratelimit, service (klasifikasi, waktu efektif, pesan WIB, validasi PUT, status perangkat, cursor), httpapi (kebijakan rute via chi.Walk, 401 tanpa kredensial, slug problem), platform (config baru).
- Integrasi (`-tags integration`, testcontainers `postgres:18.6-alpine3.24`): versi pass + tombstone + revoke lalu create basi, replay = 1 efek, used_at tidak direset, 8 scan paralel = satu VALID, semua klasifikasi + normalisasi + antrean setelah valid_until, gagal ke-11 = 429, 3 r/s, siklus perangkat, retry webhook (id tetap, timestamp baru, tanda tangan valid, failed setelah 24 jam, retry manual, 409), check-in, store/migrasi 00002, dan `serve` ujung ke ujung (bootstrap env, dispatcher, webhook sampai ke core palsu). Semua lulus, juga dengan `-race`.

## Tidak dikerjakan / catatan
- `graphify update .` tidak dijalankan (menulis di luar wilayah agen ini).
- Pembatas laju in-memory per proses; bila absensi diskalakan lebih dari satu instans, perlu penyimpanan bersama.
