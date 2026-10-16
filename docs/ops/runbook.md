# Runbook operasional

Perintah dijalankan dari direktori repo (tempat `docker-compose.yml`), di server atau di Mac. Nama project Compose adalah `eventbemhim`. Untuk pemasangan awal lihat [deploy.md](deploy.md).

Prinsip:
- Jangan pernah `docker compose down -v` kecuali memang ingin **menghapus semua data** (volume DB dan RabbitMQ).
- Jangan menjalankan `docker compose config` tanpa `-q` dan jangan menempel isi `.env` ke chat: keluarannya memuat rahasia.
- Jangan memakai perintah prune global (`docker system prune` dan sejenisnya) di mesin yang juga menjalankan proyek lain.

## Start, stop, restart

| Tujuan | Perintah |
|---|---|
| Menyalakan semua (sekaligus build bila ada perubahan) | `docker compose up -d --build` |
| Melihat status, termasuk one-shot | `docker compose ps -a` |
| Menghentikan tanpa menghapus kontainer | `docker compose stop` |
| Menyalakan lagi setelah `stop` | `docker compose start` |
| Mematikan dan menghapus kontainer (data tetap aman di volume) | `docker compose down` |
| Restart satu service | `docker compose restart api` (ganti `api` dengan service lain) |
| Membaca ulang `.env` setelah diubah | `docker compose up -d` (kontainer yang env-nya berubah dibuat ulang; `restart` saja **tidak** membaca env baru) |
| Log satu service | `docker compose logs -f --tail=200 api` |

Urutan start diatur `depends_on`: `postgres` sehat → `db-init` → `migrate` → `api`/`worker`; `rabbitmq` sehat → `rabbitmq-init` → `worker`; `absensi-db` sehat → `absensi`. One-shot `db-init`, `rabbitmq-init`, dan `migrate` normalnya berstatus **Exited (0)**.

## Cek kesehatan

Dari host (port 3017 hanya di loopback):

```bash
curl -fsS http://127.0.0.1:3017/gw-healthz && echo         # gateway nginx
curl -fsS http://127.0.0.1:3017/api/healthz && echo        # API inti lewat gateway
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/          # SPA (200)
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/absensi/  # UI sistem mitra (200)
```

Di dalam kontainer (image distroless tidak punya shell atau curl, jadi pakai subcommand `healthcheck` milik biner):

```bash
docker compose exec api     /app/api healthcheck     && echo api OK
docker compose exec worker  /app/worker healthcheck  && echo worker OK
docker compose exec absensi /app/absensi healthcheck && echo absensi OK
docker compose exec postgres   pg_isready -h 127.0.0.1
docker compose exec absensi-db pg_isready -h 127.0.0.1
docker compose exec rabbitmq rabbitmq-diagnostics -q check_port_connectivity && echo rabbitmq OK
```

Kolom STATUS di `docker compose ps` juga menampilkan `healthy`/`unhealthy` dari healthcheck yang sama.

Gejala umum:

| Gejala | Kemungkinan penyebab | Tindakan |
|---|---|---|
| `migrate` Exited (1) | password role salah di `.env` atau migrasi gagal | `docker compose logs migrate`; perbaiki lalu `docker compose up -d` |
| `api` restart terus | DB belum siap, kunci rahasia kosong, atau role DB ternyata superuser (ditolak sengaja) | `docker compose logs api` (pesan menyebut nama variabel, bukan nilainya) |
| `worker` unhealthy | RabbitMQ belum siap atau kredensial `eventbem_app` salah | `docker compose logs rabbitmq-init worker`; jalankan ulang `docker compose up -d rabbitmq-init worker` |
| 502 dari gateway | upstream belum siap | tunggu healthcheck; cek `docker compose ps` |
| Callback Tripay tidak masuk | diblok Cloudflare atau `PUBLIC_BASE_URL` salah | [cloudflare.md](cloudflare.md) bagian A nomor 3; cek tabel `payment_callbacks` lewat panel |
| Status macet (mis. sudah bayar tetapi tiket belum terbit) | consumer berhenti, circuit breaker terbuka, atau pesan masuk DLQ | lihat panel **Integrasi** (metrik `registrations_stuck{stage}`) dan bagian DLQ di bawah |

Endpoint `/metrics` sengaja diblokir di gateway (404). Metrik dibaca Prometheus di jaringan internal (profil `observability`).

## DLQ (dead letter queue)

Pesan yang gagal permanen, atau gagal lebih dari batas percobaan, dipindahkan ke DLQ agar tidak hilang. Nama DLQ: `eventbem.<queue>.dlq` untuk queue `ticketing`, `absensi-sync`, `certificates`, `notifications` (vhost `eventbem`).

1. **Lihat jumlah pesan:**
   ```bash
   docker compose exec rabbitmq rabbitmqctl list_queues -p eventbem name messages consumers
   ```
   Normalnya semua `*.dlq` bernilai 0. Panel admin juga menandai "DLQ > 0".
2. **Intip isi** lewat **panel admin → DLQ**. Panel mengambil pesan dengan masking data pribadi lalu mengembalikannya ke antrean (tidak menghapus). Header `eb-last-error` menjelaskan penyebab (tanpa PII), `eb-origin-queue` menunjukkan antrean asal.
3. **Perbaiki penyebabnya dulu** (mis. sistem absensi mati, kredensial SMTP salah, data tidak valid). Requeue tanpa perbaikan hanya mengembalikan pesan ke DLQ.
4. **Requeue** lewat tombol di panel DLQ. Panel mengirim salinan pesan ke exchange `eventbem.requeue` dengan routing key `manual.<queue>`, lalu mencatatnya di audit trail. Consumer bersifat idempoten, jadi pesan yang sebenarnya sudah diproses tidak menimbulkan efek ganda.
5. **Jangan purge DLQ** dari CLI kecuali yakin pesannya tidak dibutuhkan lagi; purge tidak tercatat di audit aplikasi.

Bila broker sempat mati, event yang belum terkirim tetap tersimpan di tabel outbox dan dikirim ulang otomatis oleh relay di `worker` setelah broker kembali.

## Demo reset

Mengembalikan data ke kondisi demo awal. **Menghapus seluruh data kedua database.** Hanya untuk lingkungan demo.

Syarat: `DEMO_MODE=true` di `.env` dan konfirmasi eksplisit `CONFIRM=1`.

```bash
docker compose ls                 # pastikan project yang aktif adalah "eventbemhim", bukan stack lain
make demo-reset CONFIRM=1
```

Yang dilakukan target `demo-reset` (lihat [PLAN.md §10.7](../PLAN.md#107-seed--data-demo)):
1. menghentikan service;
2. purge semua queue `eventbem.*`;
3. `DROP DATABASE … WITH (FORCE)` untuk `eventbem` dan `absensi`;
4. membuat ulang DB → migrasi → seed demo → self-check.

Akun demo memakai alamat `@example.com` dengan sandi dari `DEMO_PASSWORD` (lihat target `make demo-accounts`). Setelah reset, uji cepat: login akun demo, buka event, lakukan satu pembayaran lewat simulator Tripay.

Di server produksi dengan peserta nyata, biarkan `DEMO_MODE=false` agar reset tidak bisa dijalankan.

## Rotasi kredensial

Lakukan sebelum URL dibagikan ke peserta nyata (butir 9 [manual-steps.md](manual-steps.md)), dan segera bila ada dugaan bocor. Pola umum: buat nilai baru → ubah `.env` → `docker compose up -d` (membuat ulang service yang env-nya berubah) → uji → cabut nilai lama.

| Kredensial | Langkah | Service yang dibuat ulang |
|---|---|---|
| Tripay API key dan private key | Dashboard Tripay → regenerasi kunci → isi `TRIPAY_API_KEY`, `TRIPAY_PRIVATE_KEY` | `api`, `worker` |
| Google client secret | Cloud Console → Credentials → OAuth client → tambah secret baru → isi `GOOGLE_CLIENT_SECRET` → uji login → nonaktifkan secret lama | `api` |
| Password SMTP | Ganti di server mail → isi `SMTP_PASSWORD` → uji kirim | `worker` |
| `JWT_SIGNING_KEYS` | Tambahkan kunci baru (≥32 byte hex) di **posisi pertama**, biarkan kunci lama di belakangnya sampai semua token lama kedaluwarsa, lalu hapus kunci lama | `api` |
| `AUDIT_HMAC_KEY` | Tambahkan kunci dengan `kid` baru untuk entri berikutnya (format multi-kunci mengikuti `.env.example`); **jangan hapus kunci lama**, karena baris audit lama diverifikasi dengan kunci lamanya ([ADR-0004](../adr/0004-audit-trail-rantai-hmac.md)) | `api`, `worker` |
| `AUTH_CODE_KEY`, `OAUTH_COOKIE_KEY` | Ganti nilai; proses login, OTP, atau verifikasi yang sedang berjalan harus diulang pengguna | `api` |
| `ABSENSI_API_KEY` | Ganti nilai; core dan absensi harus memakai nilai yang sama | `api`, `worker`, `absensi` |
| `ABSENSI_WEBHOOK_SECRET` | Ganti nilai di core dan absensi bersamaan. Standard Webhooks mendukung beberapa tanda tangan sekaligus (dipisah spasi), sehingga masa transisi tanpa gangguan dimungkinkan bila didukung konfigurasi | `api`, `absensi` |
| Password role DB (`EVENTBEM_APP_PASSWORD`, `EVENTBEM_OWNER_PASSWORD`) | Ubah `.env`, lalu `docker compose up -d`: `db-init` dijalankan ulang dan menyetel ulang password role secara idempoten (cek log `db-init`; bila password lama tetap berlaku, ubah manual dengan `ALTER ROLE ... PASSWORD` lewat `docker compose exec postgres psql -U postgres`) | `db-init`, `migrate`, `api`, `worker` |
| Password RabbitMQ (`RABBITMQ_APP_PASSWORD`, `RABBITMQ_MONITOR_PASSWORD`) | Ubah `.env`, lalu `docker compose up -d rabbitmq-init api worker`; `rabbit-init` memperbarui user lewat management API secara idempoten | `rabbitmq-init`, `api`, `worker` |

Setelah rotasi:
- uji login (email dan Google), satu pembayaran sandbox, satu pemindaian di `/absensi/`, dan verifikasi audit di panel admin;
- token sesi lama bisa tidak valid setelah `JWT_SIGNING_KEYS` berubah, sehingga pengguna perlu masuk ulang;
- simpan cadangan `.env` terenkripsi di luar repo.
