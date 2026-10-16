# Keputusan track infra (M0)

Berkas milik: docker-compose.yml, docker-compose.test.yml, .env.example, Makefile, gateway/**, deploy/**, .github/workflows/ci.yml, scripts/verify-dod.sh.

## Compose
- `worker` juga bergantung pada `rabbitmq-init` (completed): user `eventbem_app` dan vhost `eventbem` harus ada sebelum worker login AMQP.
- `api` diberi `AMQP_URL`, `RABBITMQ_MGMT_URL`, `RABBITMQ_MONITOR_PASSWORD` untuk Panel Integrasi (antrean/DLQ lewat user monitor, requeue lewat AMQP). Tetap tanpa `depends_on` rabbitmq. `api` juga menerima `ABSENSI_WEBHOOK_SECRET` (verifikasi HMAC webhook absensi) dan `ABSENSI_BASE_URL` (proxy widget pemindaian).
- `worker` hanya menerima `TRIPAY_API_KEY`/`TRIPAY_MERCHANT_CODE`/`TRIPAY_BASE_URL` (cukup untuk transaction/detail), tanpa `TRIPAY_PRIVATE_KEY`.
- SMTP_* hanya di `worker` dan service `mailtest` (profil `tools`, image api, `command: ["/app/api","mailtest"]`), sesuai §8.3. `api` tidak memegang kredensial SMTP.
- `absensi` menerima `ABSENSI_DB_APP_PASSWORD` (opsional) bila migrasi mitra ingin membuat role aplikasi terpisah; DSN tetap memakai user `absensi` sesuai kontrak.
- Rahasia infra/kunci wajib memakai `${VAR:?...}` sehingga `docker compose config -q` gagal (hanya menyebut nama variabel) bila kosong. Rahasia opsional (Google, Tripay, SMTP) memakai `${VAR:-}`.
- Healthcheck `absensi-db` memakai `pg_isready -h 127.0.0.1 -U absensi -d absensi` (tambahan `-h` mencegah status sehat palsu saat initdb).
- Image resmi (postgres, rabbitmq) hanya diberi `no-new-privileges`; `cap_drop`/`read_only` hanya untuk image buatan sendiri dan one-shot (entrypoint postgres butuh chown).
- `db-init` jalan sebagai uid 70 (postgres alpine), read_only, skrip di-mount read-only, `entrypoint: ["/bin/sh","/db-init.sh"]`.
- tmpfs web: `/tmp` dan `/var/cache/nginx` saja (nginx.conf web tidak memakai conf.d; tmpfs di conf.d tidak diperlukan).
- `GW_TRUSTED_PROXY` default `172.30.17.1` (IP .1 jaringan edge = sumber koneksi port publish). Bila `EDGE_SUBNET` diganti, set `GW_TRUSTED_PROXY` (opsional di .env.example).
- Profil `tools`: `mailtest` aktif; `seed`/`tripaysim` placeholder dikomentari (biner belum ada di target Dockerfile).
- `docker-compose.test.yml` adalah override (`-f docker-compose.yml -f docker-compose.test.yml`): `name: ebh-test`, `ports: !reset []` pada gateway, Mailpit di jaringan core, worker `MAIL_DELIVERY=sink`, `SMTP_HOST=mailpit`, `MAIL_SINK_ADDR=mailpit:1025`, `MAIL_SMTP_MAX_SENDS=0`. Backend perlu membaca alamat sink (MAIL_SINK_ADDR atau SMTP_HOST:1025).

## Gateway
- `nginx.conf` sendiri (worker_processes 2, pid & temp di /tmp) agar ramah read_only dan muat di 64 MiB.
- Snippet `/etc/nginx/snippets/proxy-common.conf` di-include di level server dan diulang di location absensi (yang menambah `Cookie ""`/`proxy_hide_header Set-Cookie`), karena nginx tidak mewarisi direktif sejenis.
- Header keamanan dari upstream disembunyikan lalu ditulis ulang gateway (tidak ganda). CSP enforce dari upstream (unggahan) tidak disembunyikan.
- Rute auth diasumsikan berprefix `/api/v1/auth/` (regex `login|register|forgot|reset|verify|resend|google`), refresh `= /api/v1/auth/refresh`. Bila backend memakai prefix lain, ubah regex ini.
- Callback Tripay `= /api/v1/payments/callback/tripay`: tanpa rate limit gateway (allowlist IP di aplikasi via `TRIPAY_CALLBACK_IP_ALLOWLIST`), body 64k.
- `/absensi/api/v1/devices/enroll` diberi zona rate limit auth; `/absensi/api/v1/scans` tanpa rate limit; sisa `/absensi/` dan `/api/` zona api 50r/s burst 100.
- gzip tidak mencakup `application/json` (mitigasi BREACH pada respons token).
- HSTS hanya dikirim bila `X-Forwarded-Proto: https` dari proxy tepercaya.
- 404/429/5xx buatan gateway dibalas JSON berbahasa Indonesia.
- Diverifikasi: `nginx -t` pada image nginx-unprivileged terpin dengan template hasil envsubst: OK.

## CI
- Action dipin SHA (tag ringan, diverifikasi `git ls-remote`): checkout v7.0.1, setup-go v7.0.0, setup-node v7.1.0, gitleaks-action v3.0.0. govulncheck v1.9.0 (ada di proxy.golang.org).
- Go 1.27.2 eksplisit + `GOTOOLCHAIN=local`. Job e2e compose (workflow_dispatch) belum dibuat.
