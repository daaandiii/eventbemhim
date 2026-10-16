# Runbook operasional

Perintah dijalankan dari direktori repo (tempat `docker-compose.yml`), di server atau di Mac. Nama project Compose adalah `eventbemhim`. Untuk pemasangan awal lihat [deploy.md](deploy.md); untuk insiden data pribadi lihat [pdp-incident.md](pdp-incident.md).

Prinsip:
- Jangan pernah `docker compose down -v` kecuali memang ingin **menghapus semua data** (volume `pgdata`, `absensidata`, `rabbitmqdata`).
- Jangan menjalankan `docker compose config` tanpa `-q` dan jangan menempel isi `.env` ke chat: keluarannya memuat rahasia. Untuk memeriksa kunci tanpa nilai: `make env-check`.
- Jangan memakai perintah prune global (`docker system prune` dan sejenisnya) di mesin yang juga menjalankan proyek lain.

## Start, stop, restart

| Tujuan | Perintah |
|---|---|
| Menyalakan semua (sekaligus build bila ada perubahan) | `docker compose up -d --build` (setara `make up`) |
| Melihat status, termasuk one-shot | `docker compose ps -a` (setara `make ps`) |
| Menghentikan tanpa menghapus kontainer | `docker compose stop` |
| Menyalakan lagi setelah `stop` | `docker compose start` |
| Mematikan dan menghapus kontainer (data tetap aman di volume) | `docker compose down` (setara `make down`) |
| Restart satu service | `docker compose restart api` (ganti `api` dengan service lain) |
| Membaca ulang `.env` setelah diubah | `docker compose up -d` (kontainer yang env-nya berubah dibuat ulang; `restart` saja **tidak** membaca env baru) |
| Log satu service | `docker compose logs -f --tail=200 api` (semua service: `make logs`) |

Urutan start diatur `depends_on`:
- `postgres` sehat → `db-init` → `migrate` → `api` dan `worker`;
- `rabbitmq` sehat → `rabbitmq-init` → `worker`;
- `absensi-db` sehat → `absensi-db-init` → `absensi`;
- `gateway` dan `web` tidak menunggu siapa pun (gateway membalas 502 dengan pesan JSON sampai upstream siap).

One-shot `db-init`, `absensi-db-init`, `rabbitmq-init`, dan `migrate` normalnya berstatus **Exited (0)**. Service profil `tools` (`seed`, `tripaysim`, `mailtest`) hanya jalan bila dipanggil dengan `docker compose --profile tools run --rm <nama>`.

## Cek kesehatan

### Dari host (port 3017 hanya di loopback)

```bash
curl -fsS http://127.0.0.1:3017/gw-healthz && echo                          # gateway nginx
curl -fsS http://127.0.0.1:3017/api/healthz && echo                         # {"service":"api","status":"ok"}
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/           # SPA (200)
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/absensi/   # UI pemindai mitra (200)
curl -s  -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/metrics     # harus 404
```

Jalur berikut sengaja **404 di gateway** karena hanya untuk lalu lintas internal: `/metrics`, `/api/v1/webhooks/absensi`, `/absensi/api/v1/passes`, `/absensi/api/v1/devices` (kecuali `enroll`), `/absensi/api/v1/webhook-deliveries`, dan `/absensi/api/v1/status`. Jangan memakainya sebagai cek kesehatan dari luar.

### Di dalam kontainer

Image Go berbasis distroless (tanpa shell atau curl), jadi pakai subcommand `healthcheck` milik biner:

```bash
docker compose exec api     /app/api healthcheck     && echo api OK
docker compose exec worker  /app/worker healthcheck  && echo worker OK
docker compose exec absensi /app/absensi healthcheck && echo absensi OK
docker compose exec postgres   pg_isready -h 127.0.0.1 -U postgres
docker compose exec absensi-db pg_isready -h 127.0.0.1 -U absensi -d absensi
docker compose exec rabbitmq rabbitmq-diagnostics -q check_port_connectivity && echo rabbitmq OK
```

Kolom STATUS di `docker compose ps` menampilkan `healthy`/`unhealthy` dari healthcheck yang sama.

### Kesehatan per sistem (admin)

`GET /api/v1/admin/system/health` (peran admin, di-cache 15 detik) mengembalikan:
- `status`: `ok` bila semua cek `ok`, selain itu `degraded`;
- `checks`: `database`, `rabbitmq`, `absensi`, `smtp`, `tripay`, `google`, masing-masing dengan `status` dan `latency_ms`;
- `config`: `mail_delivery` (`log`/`sink`/`smtp`), `tripay_callback_verify` (`off`/`detail`), `db_least_privilege` (true bila role app bukan superuser dan tidak bisa mengubah `audit_log`).

Kesiapan `api` (`readyz`) hanya bergantung pada database. Broker, absensi, SMTP, Tripay, dan Google yang bermasalah hanya membuat status `degraded`, tidak mematikan API.

Endpoint admin lain yang berguna saat diagnosis:

| Endpoint | Isi |
|---|---|
| `GET /api/v1/admin/queues` | Semua antrean (utama, retry, DLQ): jumlah pesan, consumer, `is_dlq` |
| `GET /api/v1/admin/integrations/flows` | Alur macet per tahap, ringkasan email 24 jam, flag config |
| `GET /api/v1/admin/audit/verify` | `valid`, `valid_until_seq`, `first_broken_seq`, `head`, status checkpoint |

Halaman panel admin di SPA (`/admin`) memakai endpoint yang sama. Bila halamannya belum lengkap di versi yang berjalan, panggil API langsung dengan token admin.

### Token admin dari terminal

Token akses berlaku 15 menit. Sandi diketik di prompt (tidak tersimpan di riwayat shell):

```bash
read -r -p 'Email admin: ' EMAIL; read -r -s -p 'Sandi: ' PASS; echo
TOKEN=$(curl -fsS -X POST http://127.0.0.1:3017/api/v1/auth/login -H 'Content-Type: application/json' \
  -d "$(jq -nc --arg e "$EMAIL" --arg p "$PASS" '{email:$e,password:$p}')" | jq -r .access_token); unset PASS
curl -fsS -H "Authorization: Bearer $TOKEN" http://127.0.0.1:3017/api/v1/admin/system/health | jq .
```

Admin efektif adalah akun terverifikasi yang emailnya ada di `ADMIN_EMAILS`.

### Gejala umum

| Gejala | Kemungkinan penyebab | Tindakan |
|---|---|---|
| `migrate` Exited (1) | password role salah di `.env` atau migrasi gagal | `docker compose logs migrate`; perbaiki lalu `docker compose up -d` |
| `api` restart terus | DB belum siap, kunci rahasia kosong, atau role DB ternyata superuser (ditolak sengaja) | `docker compose logs api` (pesan menyebut nama variabel, bukan nilainya) |
| `worker` unhealthy | RabbitMQ belum siap atau kredensial `eventbem_app` salah | `docker compose logs rabbitmq-init worker`; lalu `docker compose up -d rabbitmq-init worker` |
| `absensi` tidak start | `absensi-db-init` gagal (password owner/app absensi) | `docker compose logs absensi-db-init absensi` |
| 502 dari gateway | upstream belum siap | tunggu healthcheck; cek `docker compose ps` |
| Callback Tripay tidak masuk | diblok Cloudflare atau `PUBLIC_BASE_URL` salah | [cloudflare.md](cloudflare.md) bagian A nomor 3; periksa `payment_callbacks` (signature, outcome) |
| Callback simulasi ditolak | `TRIPAY_CALLBACK_VERIFY=detail` mengecek ulang ke sandbox yang statusnya masih UNPAID | untuk demo lokal dengan `tripaysim`, pakai `off`; untuk produksi tetap `detail` |
| Sudah bayar tetapi tiket belum terbit | consumer berhenti, circuit breaker terbuka, atau pesan masuk DLQ | `GET /api/v1/admin/integrations/flows` dan bagian DLQ di bawah |
| `status: degraded` | salah satu dependensi luar mati | lihat `checks[].status`; API tetap melayani |

Metrik Prometheus (`/metrics` di port internal api dan worker) tidak dirutekan gateway. Gauge yang penting: `audit_chain_valid`, `outbox_pending`, `outbox_lag_seconds`, `registrations_stuck{stage}`, `email_throttled_total`.

## DLQ (dead letter queue)

Antrean utama: `ticketing`, `absensi-sync`, `certificates`, `notifications` (vhost `eventbem`, tipe quorum). Pesan yang gagal transien dicoba ulang lewat antrean retry `eventbem.retry.10s`, `eventbem.retry.1m`, `eventbem.retry.10m`. Setelah percobaan ke-4, atau bila galatnya permanen, pesan dipindah ke DLQ `eventbem.<antrean>.dlq` agar tidak hilang.

1. **Lihat jumlah pesan:**
   ```bash
   curl -fsS -H "Authorization: Bearer $TOKEN" http://127.0.0.1:3017/api/v1/admin/queues \
     | jq -r '.queues[] | select(.is_dlq) | "\(.name)\t\(.messages)"'
   # alternatif CLI broker:
   docker compose exec rabbitmq rabbitmqctl list_queues -p eventbem name messages consumers
   ```
   Normalnya semua DLQ bernilai 0.
2. **Intip isi** (tidak menghapus; pesan dikembalikan ke DLQ setelah dibaca):
   ```bash
   curl -fsS -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:3017/api/v1/admin/queues/ticketing/dlq?limit=10' | jq .
   ```
   Parameter `{q}` adalah **nama antrean utama** (`ticketing`, `absensi-sync`, `certificates`, `notifications`), bukan nama DLQ. Payload dimasking: hanya field `*_id` bernilai UUID yang tampil. Header `eb-last-error` menjelaskan penyebab tanpa data pribadi.
3. **Perbaiki penyebabnya dulu** (mis. sistem absensi mati, kredensial SMTP salah). Requeue tanpa perbaikan hanya mengembalikan pesan ke DLQ.
4. **Requeue:**
   ```bash
   # semua (dibatasi limit) atau pilih message_ids dari hasil intip
   curl -fsS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
     -d '{"limit": 50}' http://127.0.0.1:3017/api/v1/admin/queues/ticketing/requeue | jq .
   ```
   Server mengirim salinan ke exchange `eventbem.requeue` dengan routing key `manual.<antrean>` (publisher confirm, hitungan percobaan direset ke 0), lalu meng-ack pesan di DLQ, lalu mencatat audit `ops.dlq.requeued`. Pesan yang tidak dipilih dikembalikan ke DLQ. Consumer idempoten, jadi pesan yang sebenarnya sudah diproses tidak menimbulkan efek ganda.
5. **Jangan purge DLQ** dari CLI kecuali yakin pesannya tidak dibutuhkan; purge tidak tercatat di audit aplikasi.

Bila broker sempat mati, event yang belum terkirim tetap tersimpan di tabel `outbox` dan dikirim ulang otomatis oleh relay di `worker` setelah broker kembali. Baris outbox yang sudah terkirim dihapus otomatis setelah 7 hari.

## Seed dan demo reset

### Seed data demo

```bash
make seed            # = docker compose --profile tools run --rm seed
make demo-seed       # seed + gerbang Event A (perangkat absensi panitia BEM) + self-check angka demo
make demo-check      # self-check saja (longgar: angka boleh >= target pada stack yang sudah dipakai e2e)
make demo-accounts   # cetak email akun demo; sandi tidak dicetak
```

Seed idempoten: org dan akun di-upsert tanpa menimpa sandi, blok data dilewati bila event sudah berisi pendaftaran seed, dan jadwal event yang sudah ada tidak digeser (jadwal segar hanya lewat demo reset). Seed menulis audit dengan `source_system = seed`, jadi rantai audit tetap valid. Akun demo yang bisa masuk (sandi = `DEMO_PASSWORD` di `.env`):

| Peran | Email |
|---|---|
| Admin | email pertama di `ADMIN_EMAILS` |
| Panitia BEM UNIPI | `panitia.bem@example.com` |
| Panitia HIMA Teknologi Informasi | `panitia.hima@example.com` |
| Peserta | `peserta@example.com`, `peserta2@example.com` |

Seed menolak mempromosikan akun non-seed yang belum terverifikasi menjadi admin (mencegah pengambilalihan akun); bila itu terjadi, seed berhenti dengan pesan galat dan akun tersebut harus dibereskan manual.

### Demo reset

Mengembalikan data ke kondisi demo awal dengan jadwal segar. **Menghapus seluruh data DB `eventbem` dan `absensi` serta isi antrean.** Hanya untuk mesin demo.

```bash
docker compose ls                                        # pastikan project aktif bernama "eventbemhim"
make demo-reset DEMO_MODE=true CONFIRM=1 DRY_RUN=1       # tampilkan langkah tanpa menjalankan
make demo-reset DEMO_MODE=true CONFIRM=1                 # jalankan (opsional DEMO_EVENT_HOURS=8)
```

`DEMO_MODE` dan `CONFIRM` di sini adalah variabel di baris perintah, bukan nilai di `.env`; tanpa keduanya target menolak (exit 2). Skrip juga menolak bila nama project Compose bukan `eventbemhim`.

Yang dijalankan `scripts/demo/reset.sh`, berurutan:
1. menghentikan `api`, `worker`, `absensi`;
2. mem-purge semua antrean di vhost `eventbem`;
3. `DROP DATABASE ... WITH (FORCE)` untuk `eventbem` dan `absensi`, lalu membuatnya ulang lewat psql superuser di kontainer DB (volume **tidak** dihapus);
4. menjalankan ulang one-shot `db-init`, `absensi-db-init`, `migrate`;
5. seed data demo (Event A sedang berlangsung selama `DEMO_EVENT_HOURS`, default 8 jam);
6. menyalakan service lagi;
7. `scripts/demo/post-seed.sh`: gerbang Event A + self-check angka demo lewat API.

Bila skrip berhenti di tengah, jalankan ulang perintah yang sama. Sebagai jalan terakhir di mesin demo: `docker compose down -v` (menghapus volume `pgdata`, `absensidata`, `rabbitmqdata`), `docker compose up -d --build`, lalu `make demo-seed`.

Uji cepat setelah reset: login sebagai `peserta@example.com`, buka event, daftar, lalu bayar lewat simulator Tripay (dasbor sandbox: Simulator → Transaksi → Ubah Status → Dibayar, Kirim Callback: Ya) atau lewat `tripaysim`:

```bash
docker compose --profile tools run --rm -T tripaysim -reference <REFERENSI_TRIPAY> -fetch -scenario paid
```

Di server dengan peserta nyata, jangan pernah menjalankan reset. Guard-nya hanya variabel baris perintah dan nama project, bukan nilai `DEMO_MODE` di `.env`, jadi pengaman utamanya adalah disiplin operator; ambil backup lebih dulu bila ragu.

## Backup dan restore

Prosedur `pg_dump`/`pg_restore` lengkap (manual dan cron harian, retensi 14 hari) ada di [deploy.md bagian 6](deploy.md#6-backup-dan-restore-pg_dump). Ringkasnya:

```bash
mkdir -p ~/backup/eventbemhim && chmod 700 ~/backup/eventbemhim && TS=$(date +%Y%m%d-%H%M)
docker compose exec -T postgres   pg_dump -U postgres -d eventbem -Fc > ~/backup/eventbemhim/eventbem-$TS.dump
docker compose exec -T absensi-db pg_dump -U absensi  -d absensi  -Fc > ~/backup/eventbemhim/absensi-$TS.dump
```

Hal yang wajib diingat saat **restore** (UU PDP):
- Akun yang dihapus pemiliknya **setelah** waktu backup akan muncul lagi. Setelah restore, cari penghapusan yang hilang lewat audit. Belum ada perintah admin untuk menghapus akun atas nama pengguna, jadi tim pengembang mengulang langkah anonimisasi `backend/internal/registration/pdp.go` untuk setiap ID tersebut sebelum stack dibuka lagi, dan mencatatnya di log operasional:
  ```bash
  docker compose exec -T postgres psql -U postgres -d eventbem -c \
    "SELECT seq, ts, subject_user_id FROM audit_log WHERE action = 'user.erased' AND ts > '<WAKTU_BACKUP>' ORDER BY seq"
  ```
  Bila audit setelah waktu backup ikut hilang (DB rusak total), gunakan log kontainer atau salinan bukti insiden untuk merekonstruksi daftar tersebut.
- Rantai audit diverifikasi ulang setelah restore (`GET /api/v1/admin/audit/verify`); checkpoint yang lebih baru dari backup akan terlihat sebagai ekor yang terpotong, dan itu memang benar terjadi. Catat di log operasional.
- Berkas backup memuat data pribadi: izin 600, di luar repo, tidak diunggah ke layanan publik.

## Rotasi kredensial

Lakukan sebelum URL dibagikan ke peserta nyata (butir 9 [manual-steps.md](manual-steps.md)), dan segera bila ada dugaan bocor. Pola umum: buat nilai baru → ubah `.env` → `docker compose up -d` (membuat ulang service yang env-nya berubah) → uji → cabut nilai lama.

Format kunci multi-nilai `JWT_SIGNING_KEYS` dan `AUDIT_HMAC_KEY`: `kid:hex,kid2:hex`, masing-masing minimal 32 byte, **entri pertama yang menandatangani**. Entri tanpa `kid` diberi kid otomatis `k<posisi>` (entri pertama = `k1`). Karena itu, saat menambah kunci di depan, tulis kunci lama dengan kid eksplisit, mis. `k2:<hex-baru>,k1:<hex-lama>`, agar kid kunci lama tidak bergeser.

| Kredensial | Langkah | Service yang dibuat ulang |
|---|---|---|
| Tripay API key dan private key | Dasbor Tripay → regenerasi kunci → isi `TRIPAY_API_KEY`, `TRIPAY_PRIVATE_KEY` | `api`, `worker` |
| Google client secret | Cloud Console → Credentials → OAuth client → tambah secret baru → isi `GOOGLE_CLIENT_SECRET` → uji login → nonaktifkan secret lama | `api` |
| Password SMTP | Ganti di server mail → isi `SMTP_PASSWORD` → uji `docker compose --profile tools run --rm mailtest` | `worker` |
| `JWT_SIGNING_KEYS` | Tambah kunci baru di posisi pertama (`k2:<baru>,k1:<lama>`); hapus kunci lama setelah 15 menit (umur token akses) | `api` |
| `AUDIT_HMAC_KEY` | Tambah kunci dengan kid baru di posisi pertama; **jangan pernah hapus kunci lama**, karena baris audit lama diverifikasi dengan kunci sesuai kid-nya ([ADR-0004](../adr/0004-audit-trail-rantai-hmac.md)) | `api`, `worker` (dan `seed` bila dijalankan) |
| `AUTH_CODE_KEY` | Ganti nilai; OTP yang sedang berjalan harus diminta ulang, dan email konfirmasi hapus akun untuk event `user.erased` yang belum terproses tidak bisa didekripsi | `api`, `worker` |
| `OAUTH_COOKIE_KEY` | Ganti nilai; login Google yang sedang berjalan harus diulang | `api` |
| `ABSENSI_API_KEY` | Ganti nilai; core dan absensi harus memakai nilai yang sama | `api`, `worker`, `absensi` |
| `ABSENSI_WEBHOOK_SECRET` | Ganti nilai di core dan absensi bersamaan. Sistem absensi menyimpan `webhook_secret_previous`, sehingga masa transisi dua secret dimungkinkan | `api`, `absensi` |
| Password role DB (`EVENTBEM_APP_PASSWORD`, `EVENTBEM_OWNER_PASSWORD`) | Ubah `.env`, lalu `docker compose up -d`: `db-init` dijalankan ulang dan menyetel ulang password role dengan `ALTER ROLE ... PASSWORD` (idempoten) | `db-init`, `migrate`, `api`, `worker` |
| Password role DB absensi (`ABSENSI_DB_OWNER_PASSWORD`, `ABSENSI_DB_APP_PASSWORD`) | Sama, lewat `absensi-db-init` | `absensi-db-init`, `absensi` |
| Password RabbitMQ (`RABBITMQ_APP_PASSWORD`, `RABBITMQ_MONITOR_PASSWORD`) | Ubah `.env`, lalu `docker compose up -d rabbitmq-init api worker`; `rabbitmq-init` memperbarui user lewat management API secara idempoten | `rabbitmq-init`, `api`, `worker` |

Setelah rotasi:
- uji login (email dan Google), satu pembayaran sandbox, satu pemindaian di `/absensi/`, dan `GET /api/v1/admin/audit/verify`;
- token akses yang ditandatangani kunci JWT lama ditolak setelah kunci itu dihapus; SPA otomatis meminta token baru lewat cookie refresh (refresh token bukan JWT, disimpan di DB), jadi pengguna tidak perlu masuk ulang. Untuk memaksa satu akun masuk ulang, gunakan **Keluar dari semua perangkat** atau reset sandi (keduanya mencabut semua refresh token akun itu dan menaikkan `token_version`);
- bila kunci JWT **bocor**, jangan menunggu 15 menit: hapus kunci lama saat itu juga, karena pemegang kunci bisa memalsukan token akses untuk akun mana pun;
- simpan cadangan `.env` terenkripsi di luar repo; jangan pernah commit `.env`.
