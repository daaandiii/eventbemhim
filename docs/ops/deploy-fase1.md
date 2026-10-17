# Deploy produksi fase 1 (paket siap-produksi)

Ringkasan untuk orkestrator/pemilik server. Rilis ini menggabungkan jalur A (akun, pagar demo),
B (pembayaran), C (email), D (event, sertifikat, poster, OG), E1 (peserta), E2 (pemindai),
F1 (backup, deploy, CI), dan F2 (observability, jaringan). Server: `/home/dandi/eventbemhim`,
domain `https://bemhim.dandi.biz.id` (Cloudflare SSL Flexible, nginx host -> 127.0.0.1:3017).
Rincian tiap topik: `deploy.md`, `backup.md`, `ci.md`, `cloudflare.md`, `runbook.md`.

Aturan: jangan mencetak isi `.env`. Validasi hanya dengan `docker compose config -q` dan
`make env-check`. Deploy di luar jam event (gateway, web, api, absensi, worker dibuat ulang).

## 1. Variabel `.env` server

### WAJIB (sebelum deploy)

| Variabel | Nilai | Alasan |
|---|---|---|
| `TRIPAY_CALLBACK_VERIFY` | `detail` (atau hapus barisnya; compose default `detail`) | API **menolak start** (restart berulang) bila `off` dan `PUBLIC_BASE_URL` publik. Audit menemukan `off` di server. |
| `DEMO_MODE` | `false` | Mengaktifkan kill-switch akun demo dan pagar seed/reset. Audit (L4-13) menemukan `true`. |
| `PUBLIC_BASE_URL` | `https://bemhim.dandi.biz.id` | Dasar URL callback, email, OG, QR. |
| `GW_TRUSTED_PROXY` | `172.30.17.1` | Wajib begitu overlay produksi aktif; compose menolak jalan tanpanya. |
| `BACKUP_AGE_RECIPIENT` (atau `BACKUP_GPG_PASSPHRASE_FILE`) | kunci publik `age1...` | `scripts/ops/deploy.sh` menjalankan backup pra-deploy yang wajib sukses; backup menolak jalan tanpa kunci enkripsi. |
| Rahasia lama (tetap wajib) | `POSTGRES_PASSWORD`, `EVENTBEM_OWNER_PASSWORD`, `EVENTBEM_APP_PASSWORD`, `ABSENSI_DB_PASSWORD`, `ABSENSI_DB_OWNER_PASSWORD`, `ABSENSI_DB_APP_PASSWORD`, `RABBITMQ_DEFAULT_USER`, `RABBITMQ_DEFAULT_PASS`, `RABBITMQ_APP_PASSWORD`, `RABBITMQ_MONITOR_PASSWORD`, `JWT_SIGNING_KEYS`, `AUDIT_HMAC_KEY`, `AUTH_CODE_KEY`, `OAUTH_COOKIE_KEY`, `ABSENSI_API_KEY`, `ABSENSI_WEBHOOK_SECRET` | Ditandai `:?` di compose. `AUTH_CODE_KEY` kini juga menurunkan kunci token berhenti langganan. |

Disarankan sekaligus (bertahap, lihat langkah 3): `COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml`
(log journald + batas CPU/memori, BL-27/BL-72). Hanya aktifkan setelah journal host persisten.

### Opsional (bawaan aman bila dikosongkan)

- Akun: `AUTH_RATE_REGISTER_PER_HOUR` (60), `AUTH_RATE_FORGOT_PER_HOUR` (30), `AUTH_RATE_RESEND_PER_HOUR` (30),
  `ADMIN_REFRESH_TTL` (12h), `ADMIN_REQUIRE_GOOGLE` (false), `TURNSTILE_SITE_KEY` + `TURNSTILE_SECRET_KEY`
  (berpasangan; sebelum diisi, CSP gateway harus mengizinkan `https://challenges.cloudflare.com`).
- Pembayaran: `PAYMENT_MAX_ATTEMPTS` (3), `PAYMENT_MAX_HOLD_MINUTES` (180), `PAYMENT_RECONCILE_HOUR` (5 WIB, `off` = mati),
  `PAYMENT_RECONCILE_DAYS` (3), `TRIPAY_CALLBACK_IP_ALLOWLIST` (biarkan kosong sampai IP callback di log terbukti IP resmi Tripay).
- Email: `MAIL_GLOBAL_PER_HOUR` (200, set di bawah limit mail.dandi.biz.id), `MAIL_PER_RECIPIENT_24H` (10),
  `MAIL_PAYMENT_PENDING` (on), `MAIL_PAYMENT_REMINDER_MINUTES` (30), `MAIL_EVENT_REMINDERS` (on).
  Go-live email: `MAIL_DELIVERY=smtp`, `MAIL_SMTP_RECIPIENT_ALLOWLIST=*`, `MAIL_SMTP_MAX_SENDS=0`.
- Event: `CERT_EARLY_CLOSE_STRICT` (false; true setelah web dengan dialog `confirm_early` live).
- Alert: `ALERT_WEBHOOK_URL` (Discord/Slack/ntfy), `ALERT_WEBHOOK_FORMAT` (auto), `ALERT_EMAILS` (kosong = ADMIN_EMAILS),
  `MONITOR_AUDIT_INTERVAL` (10m).
- Jaringan: `UPSTREAM_NET` (172.30.18; ganti hanya bila /24 bentrok), `GATEWAY_PORT` (3017).
  `EDGE_SUBNET` di `.env` hanya mengatur jaringan edge. api/absensi memercayai IP gateway
  `${UPSTREAM_NET}.2/32` (ditulis langsung di compose, bukan dari `.env`).
- Backup host: `BACKUP_DIR`, `BACKUP_RETENTION_DAYS` (14), `BACKUP_REMOTE`, `BACKUP_HEALTHCHECK_URL`.
- Jangan diisi di produksi: `COMPOSE_PROJECT_NAME` (khusus stack demo), `DEMO_HOST_VERIFIED`.

## 2. Pra-deploy (read-only, di server)

```sh
cd /home/dandi/eventbemhim
# 172.30.18.0/24 harus bebas (kosong = aman)
docker network ls -q | xargs docker network inspect -f '{{.Name}} {{range .IPAM.Config}}{{.Subnet}} {{end}}' | grep ' 172\.30\.18\.'
# vhost host hanya boleh menuju gateway (127.0.0.1:3017), bukan api/web/absensi atau IP kontainer
grep -nE 'proxy_pass|server .*:[0-9]+' /home/dandi/docker-nginx-amplify/conf.d/bemhim.dandi.biz.id.conf
make env-check            # daftar kunci + panjang nilai, tanpa nilai
```

## 3. Urutan deploy

1. **Set `TRIPAY_CALLBACK_VERIFY=detail` dulu** (atau hapus barisnya), `DEMO_MODE=false`,
   `GW_TRUSTED_PROXY=172.30.17.1`, `BACKUP_AGE_RECIPIENT=age1...` di `.env` (chmod 600).
2. Validasi: `docker compose config -q` (dan, bila overlay produksi dipakai,
   `docker compose -f docker-compose.yml -f docker-compose.prod.yml config -q`).
3. Deploy dengan skrip (backup pra-deploy, tag `:prev`, build, up, smoke, rollback otomatis):
   ```sh
   scripts/ops/deploy.sh --dry-run vX.Y.Z   # cek prasyarat dan rencana
   scripts/ops/deploy.sh vX.Y.Z             # tag anotasi dari workflow release
   ```
   Di dalamnya: backup -> checkout -> `docker compose build` (stack lama tetap melayani) ->
   `up -d --no-build`. Migrasi berjalan otomatis lewat one-shot `migrate` sebelum api/worker.
   Manual (tanpa skrip): `scripts/ops/backup.sh` lalu `docker compose build && docker compose up -d`.
4. Migrasi rilis ini: `00080`-`00083` (A), `00090`-`00095` (B), `00100`-`00103` (C), `00110`-`00112` (D),
   `00120`-`00121` (E1); absensi tanpa migrasi baru. Produksi masih di `00070`, jadi semua diterapkan berurutan
   dalam satu rilis (goose tanpa allow-missing menolak nomor lebih kecil setelah nomor lebih besar).
   Semua memakai `lock_timeout 5s`; bila gagal karena menunggu lock, ulangi deploy (aman diulang).
   DB demo/dev yang pernah menerapkan nomor tinggi dari build lama harus di-reset dulu.
5. Overlay produksi (BL-27, terpisah, di luar jam event): arsipkan log json-file, jadikan journal
   host persisten (sepakati dengan pemilik host), tambah `COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml`
   ke `.env`, `docker compose config -q`, lalu `docker compose up -d` (semua kontainer dibuat ulang).

## 4. Rollback

- Otomatis: `deploy.sh` memasang kembali image `:prev` dan commit sebelumnya bila up/sehat/smoke gagal
  (exit 3 = rollback berhasil, exit 4 = butuh tindakan manual).
- Manual: `scripts/ops/deploy.sh --rollback` (kembali ke versi sebelum deploy sukses terakhir).
- Skema DB **tidak** di-rollback. Migrasi rilis ini aditif (kolom/tabel baru, CHECK diperluas), jadi image
  lama tetap jalan di atas skema baru. Bila data rusak: pulihkan set backup pra-deploy (`docs/ops/backup.md`).
- Bila api restart berulang setelah deploy: cek dulu `docker compose logs --since 5m api | grep -i callback_verify`
  (hampir pasti `TRIPAY_CALLBACK_VERIFY` masih `off`); perbaiki `.env`, lalu `docker compose up -d api`.

## 5. Cek pasca-deploy

```sh
scripts/ops/deploy.sh --smoke
bash deploy/verify-ingress.sh                       # edge hanya gateway, EDGE_SUBNET api/absensi = 172.30.18.2/32, /metrics 404
curl -s -o /dev/null -w '%{http_code}\n' https://bemhim.dandi.biz.id/api/readyz   # 200, status ok
curl -s https://bemhim.dandi.biz.id/gw-healthz                                     # ok
docker compose logs --since 5m api | grep 'payment: Tripay aktif'                   # callback_verify=detail
docker compose logs --since 5m worker | grep 'alert monitor siap'
```

- Panel admin `GET /api/v1/admin/system/health`: `privacy_notice` = ok ("versi 1.0 berlaku"),
  `email` sesuai mode (setelah go-live: "SMTP terbuka"), `payment_mode` degraded "mode sandbox di domain
  publik" sampai kredensial Tripay produksi dipasang (diharapkan), `payment_review` ok.
- Uji satu pendaftaran akun email nyata dan satu pendaftaran event gratis.
- Absensi: `curl -sD- -o /dev/null https://bemhim.dandi.biz.id/absensi/` -> `cache-control: no-cache`;
  `curl -sD- -o /dev/null https://bemhim.dandi.biz.id/absensi/api/v1/scans/offline-pack` -> 401 problem+json dari absensi.
- OG: `curl -sA 'WhatsApp/2.23.20.0 A' https://bemhim.dandi.biz.id/events/<slug> | grep og:` menampilkan judul
  event dan og:image absolut; UA peramban tetap SPA; slug tak dikenal dengan UA WhatsApp -> 404 HTML.
- Overlay produksi aktif: `docker compose exec gateway sh -c 'ulimit -n'` = 8192; metrik api
  `go_gc_gomemlimit_bytes` = 209715200 (`docker compose exec -T gateway wget -qO- http://api:8081/metrics`).
- IP klien: buka situs dari HP data seluler, `docker logs eventbemhim-gateway-1 --since 2m | grep '"client"'`
  harus /24 pengunjung, bukan 172.30.17.x (bila ya, set `GW_TRUSTED_PROXY` ke IP nginx-proxy di edge).

## 6. Gateway dan nginx host

Gateway (`gateway/templates/default.conf.template`, sudah di repo, perlu rebuild image gateway):

```nginx
# level http
map $http_user_agent $gw_og_crawler {
    default 0;
    "~*(facebookexternalhit|Facebot|WhatsApp/|Twitterbot|TelegramBot|Discordbot|LinkedInBot|Slackbot|Slack-ImgProxy|SkypeUriPreview|Pinterestbot|redditbot|Embedly|Iframely|vkShare|Cardyb|kakaotalk-scrap|Mastodon/)" 1;
}
# level server, sebelum location /
location ~ "^/events/[A-Za-z0-9-]{1,80}/?$" {
    if ($gw_og_crawler) {
        rewrite "^/events/([A-Za-z0-9-]+)/?$" /api/v1/events/$1/og last;
    }
    # selebihnya identik dengan location / (proxy-common, 3 proxy_set_header, sub_filter nonce, proxy_pass http://web)
}
```

Peramban in-app (Instagram/FBAN/Line/KAKAOTALK) dan Googlebot sengaja tidak dicocokkan. Tanpa redirect
http->https (aman untuk SSL Flexible). Diverifikasi `nginx -t` pada image gateway proyek.

Nginx host (`docs/ops/nginx-existing.conf.example`, dikerjakan user):
- `real_ip_header CF-Connecting-IP` + `set_real_ip_from` rentang Cloudflare, lalu
  `proxy_set_header X-Real-IP $remote_addr` ke gateway. Tanpa ini batas per IP di api nonaktif (aman, tanpa efek)
  dan WARN "IP klien tidak dapat dipercaya" muncul.
- Hapus `limit_conn addr 10` (atau naikkan >= 600) dan kecualikan `/api/v1/stream` serta
  `/absensi/api/v1/scans` dari `limit_req general` (SSE dan gerbang di Wi-Fi kampus).
- Cloudflare: jangan men-challenge `/absensi/*` (Bot Fight Mode/JS Detections), lihat `cloudflare.md`.

## 7. Pasca-rilis (tidak memblokir deploy)

- Monitor uptime eksternal 1 menit untuk `/api/readyz`, `/gw-healthz`, `/absensi/` (notifikasi ke >= 2 orang).
- Kredensial Tripay produksi (`TRIPAY_BASE_URL=https://tripay.co.id/api` + kunci produksi) dan rotasi kredensial: oleh user.
- Timer backup: `scripts/ops/systemd/eventbemhim-backup.{service,timer}` (`docs/ops/backup.md`).
