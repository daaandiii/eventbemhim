# Runbook operasional

Perintah dijalankan dari direktori repo (tempat `docker-compose.yml`), di server (`/home/dandi/eventbemhim`) atau di Mac. Nama project Compose adalah `eventbemhim`. Untuk pemasangan awal lihat [deploy.md](deploy.md); untuk hari-H event lihat [hari-h.md](hari-h.md); untuk insiden data pribadi lihat [pdp-incident.md](pdp-incident.md).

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
curl -s  http://127.0.0.1:3017/api/readyz && echo                           # 200 ok bila DB dan monitor worker sehat; 503 degraded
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
- `checks`: `database`, `privacy_notice`, `rabbitmq`, `absensi`, `smtp`, `email` (mode efektif pengiriman: allowlist, batas, kuota), `tripay`, `payment_mode` (sandbox atau produksi, dan keamanan konfigurasi callback), `payment_review` (pembayaran yang perlu ditinjau), `google`, masing-masing dengan `status`, `detail`, dan `latency_ms`;
- `config`: `mail_delivery` (`log`/`sink`/`smtp`), `tripay_callback_verify` (`off`/`detail`), `db_least_privilege` (true bila role app bukan superuser dan tidak bisa mengubah `audit_log`).

Kesiapan internal `api` (`/readyz`, tidak terjangkau publik) hanya bergantung pada database. `/api/readyz` publik (untuk monitor luar) menjawab 200 bila database menjawab dan putaran monitor worker terakhir berumur paling lama 2 menit, selain itu 503 tanpa rincian. Broker, absensi, SMTP, Tripay, dan Google yang bermasalah hanya membuat status health `degraded`, tidak mematikan API; masalah alur dikabarkan lewat alert monitor (`ALERT_WEBHOOK_URL`, `ALERT_EMAILS`).

Endpoint admin lain yang berguna saat diagnosis:

| Endpoint | Isi |
|---|---|
| `GET /api/v1/admin/queues` | Semua antrean (utama, retry, DLQ): jumlah pesan, consumer, `is_dlq` |
| `GET /api/v1/admin/integrations/flows` | Alur macet per tahap, ringkasan email 24 jam, flag config |
| `GET /api/v1/admin/audit/verify` | `valid`, `valid_until_seq`, `first_broken_seq`, `head`, status checkpoint |

Halaman panel admin di SPA (`/admin`) memakai endpoint yang sama. Bila halamannya belum lengkap di versi yang berjalan, panggil API langsung dengan token admin.

### Token admin dari terminal

Token akses berlaku 15 menit. Sandi diketik di prompt (tidak tersimpan di riwayat shell) dan dikirim lewat stdin, sehingga tidak terlihat di daftar proses (`ps`) server bersama:

```bash
read -r -p 'Email admin: ' EMAIL; read -r -s -p 'Sandi: ' PASS; echo
TOKEN=$(printf '%s' "$PASS" | jq -Rsc --arg e "$EMAIL" '{email:$e,password:.}' \
  | curl -fsS -X POST http://127.0.0.1:3017/api/v1/auth/login -H 'Content-Type: application/json' --data-binary @- \
  | jq -r .access_token); unset PASS
curl -fsS -H "Authorization: Bearer $TOKEN" http://127.0.0.1:3017/api/v1/admin/system/health | jq .
```

Admin efektif adalah akun terverifikasi yang emailnya ada di `ADMIN_EMAILS`. Bila `ADMIN_REQUIRE_GOOGLE=true`, sesi hasil login sandi tidak pernah admin; endpoint admin lalu dijawab 403. Token di argumen `curl -H` terlihat di `ps` selama perintah berjalan; di server bersama, jalankan perintah ini seperlunya dan `unset TOKEN` setelah selesai.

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

**Hanya untuk instans demo** (Mac lokal atau stack demo terpisah [../../deploy/demo/README.md](../../deploy/demo/README.md)), **tidak pernah di produksi** `/home/dandi/eventbemhim`. Pagar instans demo (BL-13) menolak seed, `demo-seed`, dan `demo-reset` kecuali:

- `.env` berisi `DEMO_MODE=true`, **dan**
- host demo terverifikasi: `PUBLIC_BASE_URL` di `.env` menunjuk `localhost`/`127.0.0.1`/`::1`, atau berkas penanda `.demo-host` di root repo (di-gitignore) berisi nama host mesin ini (`hostname > .demo-host`, hanya di checkout demo).

Pengecualian: mode `seed --contoh` (`scripts/ops/contoh.sh <host>`) memang untuk produksi, tanpa pembayaran/ledger/akun yang bisa masuk, berpagar `CONTOH_CONFIRM=<host PUBLIC_BASE_URL>`; lihat [contoh.md](contoh.md).

Di produksi (`DEMO_MODE=false`) akun demo dan sandi `DEMO_PASSWORD` juga ditolak saat login dan refresh, jadi data seed yang tertinggal tidak bisa dipakai masuk. Di stack demo server, pakai `deploy/demo/stack.sh seed` / `reset` (menolak project `eventbemhim` dan port 3017).

### Seed data demo

```bash
make seed            # = docker compose --profile tools run --rm seed (lewat pagar)
make demo-seed       # seed + gerbang Event A (perangkat absensi panitia BEM) + self-check angka demo
make demo-check      # self-check saja (longgar: angka boleh >= target pada stack yang sudah dipakai e2e)
make demo-accounts   # cetak email akun demo; sandi tidak dicetak
make demo-guard-test # uji jalur penolakan pagar dengan compose tiruan (tanpa docker)
```

Seed idempoten: org dan akun di-upsert tanpa menimpa sandi, blok data dilewati bila event sudah berisi pendaftaran seed, dan jadwal event yang sudah ada tidak digeser (jadwal segar hanya lewat demo reset). Seed menulis audit dengan `source_system = seed`, jadi rantai audit tetap valid. Akun buatan seed ditandai `is_demo`. Akun demo yang bisa masuk (sandi = `DEMO_PASSWORD` di `.env`, hanya saat `DEMO_MODE=true`):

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
docker compose ls                                                  # pastikan project aktif bernama "eventbemhim" (Mac lokal)
make demo-reset DEMO_MODE=true CONFIRM="$(hostname)" DRY_RUN=1     # tampilkan langkah tanpa menjalankan
make demo-reset DEMO_MODE=true CONFIRM="$(hostname)"               # jalankan (opsional DEMO_EVENT_HOURS=8)
```

Selain pagar `.env` di atas, target ini butuh variabel baris perintah `DEMO_MODE=true` dan `CONFIRM=<nama host mesin ini>` (keluaran `hostname`; `CONFIRM=1` ditolak). Tanpa itu target menolak (exit 2), begitu juga bila nama project Compose bukan `eventbemhim`. Sebelum DROP, kedua DB dicadangkan otomatis ke `artifacts/backups/` (wajib sukses; 10 terbaru per DB disimpan).

Yang dijalankan `scripts/demo/reset.sh`, berurutan:
1. mencadangkan DB `eventbem` dan `absensi` (`pg_dump -Fc`);
2. menghentikan `api`, `worker`, `absensi`;
3. mem-purge semua antrean di vhost `eventbem`;
4. `DROP DATABASE ... WITH (FORCE)` untuk `eventbem` dan `absensi`, lalu membuatnya ulang lewat psql superuser di kontainer DB (volume **tidak** dihapus);
5. menjalankan ulang one-shot `db-init`, `absensi-db-init`, `migrate`;
6. seed data demo (Event A sedang berlangsung selama `DEMO_EVENT_HOURS`, default 8 jam);
7. menyalakan service lagi;
8. `scripts/demo/post-seed.sh`: gerbang Event A + self-check angka demo lewat API.

Bila skrip berhenti di tengah, jalankan ulang perintah yang sama. Sebagai jalan terakhir di mesin demo: `docker compose down -v` (menghapus volume `pgdata`, `absensidata`, `rabbitmqdata`), `docker compose up -d --build`, lalu `make demo-seed`.

Uji cepat setelah reset: login sebagai `peserta@example.com`, buka event, daftar, lalu bayar lewat simulator Tripay (dasbor sandbox: Simulator → Transaksi → Ubah Status → Dibayar, Kirim Callback: Ya) atau lewat `tripaysim`:

```bash
docker compose --profile tools run --rm -T tripaysim -reference <REFERENSI_TRIPAY> -fetch -scenario paid
```

Di server dengan peserta nyata, jangan pernah menjalankan reset. Guard-nya hanya variabel baris perintah dan nama project, bukan nilai `DEMO_MODE` di `.env`, jadi pengaman utamanya adalah disiplin operator; ambil backup lebih dulu bila ragu.

## Deploy dan rollback

Deploy produksi hanya lewat `scripts/ops/deploy.sh <tag>` ([deploy.md bagian 5](deploy.md#5-update-versi)) dengan tag dari workflow `release` ([ci.md bagian 1](ci.md#1-membuat-rilis)): gerbang rilis, backup pra-deploy, tag `:prev`, build, `up -d`, tunggu sehat, smoke test, dan rollback otomatis bila gagal. Status cepat: `scripts/ops/deploy.sh --status`.

| Kode keluar | Arti | Tindakan |
|---|---|---|
| 0 | sukses | pantau 15 menit (log, panel Kesehatan); bila ada masalah: `scripts/ops/deploy.sh --rollback` |
| 1 | gagal **sebelum** stack diubah (backup, fetch, config, build, atau dibatalkan) | versi lama tetap berjalan; baca log, perbaiki, ulangi |
| 2 | pemakaian salah atau butuh `--yes` di sesi non-interaktif | `scripts/ops/deploy.sh --help` |
| 3 | deploy gagal setelah stack diubah, rollback otomatis **berhasil** | versi lama berjalan dan lolos smoke test; selidiki log deploy dan baca catatan skema di log |
| 4 | rollback **gagal** | darurat, ikuti "Bila rollback gagal" di bawah |
| 5 | ditolak: freeze, repo kotor, deploy lain sedang berjalan, atau ref tidak lolos gerbang rilis | baca pesan; untuk gerbang rilis lihat "Gerbang rilis" di bawah |

Jejak deploy (izin 700, di luar repo): log lengkap `~/.local/state/eventbemhim/logs/deploy-<UTC>.log`, riwayat satu baris per deploy `~/.local/state/eventbemhim/deploy-history.log`, dan state terakhir `~/.local/state/eventbemhim/last-deploy.state` (commit dan ID image sebelum/sesudah, set backup pra-deploy, status gerbang rilis).

### Gerbang rilis

`deploy.sh` hanya menerima tag anotasi buatan workflow `release`, yang memuat `Gerbang-Rilis: lulus` dan `Commit:` yang sama dengan commit tag itu, artinya `ci` dan tes integrasi lulus pada commit tersebut. Commit, cabang (`main`), dan tag yang dibuat manual ditolak dengan exit 5. Cara biasa: buat tag baru lewat workflow (`gh workflow run release.yml --ref main -f tag=vX.Y.Z`), lalu deploy tag itu.

Darurat, misalnya perbaikan kritis saat GitHub Actions gangguan atau kuota menit habis: jalankan `make test-integration` di Mac pada commit yang sama sampai lulus, lalu `scripts/ops/deploy.sh <ref> --allow-unverified "<alasan>"` atas persetujuan penanggung jawab teknis. Alasannya tercatat di riwayat deploy (`unverified=...`) dan `last-deploy.state` (`release_gate=TIDAK TERVERIFIKASI ...`). Buat tag rilis resmi untuk commit itu setelah layanan kembali normal.

### Freeze deploy H-1 sampai H+1

- **Otomatis:** deploy ditolak (exit 5) bila ada event `published` atau `closed` dalam jendela **00:00 hari H-1 sampai 24:00 hari H+1** menurut zona waktu event. Daftar event dibaca dari DB saat deploy; bila DB tidak terbaca, deploy juga ditolak (gagal-tertutup).
- **Manual:** freeze tambahan, misalnya saat puncak pendaftaran: `echo "<alasan>" > ~/.local/state/eventbemhim/FREEZE`; hapus berkas itu untuk mengakhiri.
- **Masa pendaftaran:** deploy tidak diblokir, tetapi lakukan di jam sepi (22.00 sampai 06.00 WIB), beri tahu panitia lebih dulu, dan hindari rilis yang mengubah skema menjelang pendaftaran ditutup.
- **Darurat** (misalnya bug kritis di pemindaian saat hari-H): `scripts/ops/deploy.sh <tag> --allow-freeze "<alasan>"` atas persetujuan penanggung jawab teknis; alasannya tercatat di riwayat deploy. Rollback (`--rollback`) tidak diblokir freeze karena mengembalikan versi yang sudah terbukti.

### Rollback manual

`scripts/ops/deploy.sh --rollback` mengembalikan versi sebelum deploy sukses terakhir dalam beberapa menit: image `:prev` dipasang kembali tanpa build, commit sebelumnya di-checkout, `up -d --no-build`, tunggu sehat, lalu smoke test. Backup pra-rollback dijalankan lebih dulu. Hanya satu langkah ke belakang yang didukung; untuk versi yang lebih lama, deploy tag lama itu seperti biasa (`scripts/ops/deploy.sh <tag-lama>`).

Skema DB **tidak** ikut kembali. Migrasi wajib aditif sehingga versi lama tetap berjalan di skema baru. Bila versi lama gagal karena skema, pulihkan dari set backup pra-deploy ([backup.md](backup.md) bagian 8); nama setnya ada di `last-deploy.state` dan riwayat deploy.

### Bila rollback gagal (exit 4)

1. Cari penyebab: `docker compose ps -a` dan `docker compose logs --tail=200 <service>`.
2. Baca `~/.local/state/eventbemhim/last-deploy.state` untuk `prev_commit`, `prev_images`, dan `backup_set`.
3. Pasang image lama secara manual lalu nyalakan:

   ```bash
   for s in gateway web api worker absensi; do docker image tag eventbemhim/$s:prev eventbemhim/$s:local; done
   git checkout --detach <prev_commit>
   docker compose up -d --no-build && docker compose ps -a
   scripts/ops/deploy.sh --smoke
   ```

4. Bila penyebabnya skema atau data, restore dari set pra-deploy ([backup.md](backup.md) bagian 8).
5. Bila image `:prev` tidak ada lagi: `git checkout --detach <prev_commit>` lalu `docker compose up -d --build` (lebih lambat karena build ulang).

## Backup dan restore

Backup otomatis terenkripsi (DB `eventbem`, DB `absensi`, dan `.env`; per jam saat masa pendaftaran dan H-1 sampai H+1, harian di luar itu, dan sebelum setiap deploy), uji restore, RPO/RTO, serta prosedur restore produksi lengkap ada di [backup.md](backup.md). Ringkasnya:

```bash
scripts/ops/backup.sh                                   # backup sekarang (terenkripsi)
cat ~/eventbemhim-backups/.last-run                     # status backup terakhir
scripts/ops/restore-test.sh --identity ~/restore.key    # uji restore set terbaru di project terpisah ebh-restore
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
- Pulihkan DB `eventbem` dan `absensi` dari set yang sama, lalu minta panitia menekan **Sinkronkan ulang gerbang** untuk event aktif; cocokkan transaksi Tripay yang dibayar setelah waktu set ([backup.md](backup.md) bagian 8 langkah 9).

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
