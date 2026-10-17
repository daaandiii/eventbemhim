# Backup, uji restore, dan restore produksi

Dokumen ini menjelaskan backup otomatis Eventbemhim di server produksi (`/home/dandi/eventbemhim`), cara menguji restore secara berkala, dan prosedur restore saat darurat. Perintah dijalankan dari direktori repo sebagai user deploy (anggota grup `docker`). Dokumen terkait: [deploy.md](deploy.md), [runbook.md](runbook.md), [pdp-incident.md](pdp-incident.md), [../pdp/RETENSI.md](../pdp/RETENSI.md).

Keputusan yang mendasari (17-10-2026): backup **disimpan lokal di server** (terenkripsi, ada retensi), tanpa tujuan wajib di luar host. Salinan ke luar host tetap tersedia sebagai opsi (`BACKUP_REMOTE`) dan tidak memunculkan peringatan bila dikosongkan.

## 1. Ringkasan

| Komponen | Isi | Cara |
|---|---|---|
| DB core `eventbem` | akun, event, pendaftaran, pembayaran, ledger, tiket, kehadiran, sertifikat, rantai audit | `pg_dump -Fc` di dalam kontainer `postgres` |
| DB mitra `absensi` | pass gerbang, perangkat, pindaian, pengiriman webhook | `pg_dump -Fc` di dalam kontainer `absensi-db` |
| `.env` | kunci aplikasi (termasuk `AUDIT_HMAC_KEY` dan `AUTH_CODE_KEY` untuk memverifikasi rantai audit dan membuka data terenkripsi), kredensial pihak ketiga | salinan terenkripsi |

Yang sengaja **tidak** dibackup: isi RabbitMQ (event yang belum terkirim tetap tersimpan di tabel `outbox` dan dikirim ulang worker), image Docker (dibangun ulang dari git), kode (GitHub), konfigurasi nginx host dan Cloudflare (di luar repo; catat manual di [cloudflare.md](cloudflare.md) dan [nginx-existing.conf.example](nginx-existing.conf.example)).

Berkas yang terlibat:

| Berkas | Fungsi |
|---|---|
| [`scripts/ops/backup.sh`](../../scripts/ops/backup.sh) | backup terenkripsi + validasi + retensi + ping healthchecks |
| [`scripts/ops/restore-test.sh`](../../scripts/ops/restore-test.sh) | uji restore ke project compose terpisah `ebh-restore` |
| [`scripts/ops/systemd/`](../../scripts/ops/systemd/) | contoh unit `eventbemhim-backup.service` dan `.timer` |
| [`scripts/ops/tests/run.sh`](../../scripts/ops/tests/run.sh) | uji skrip tanpa Docker (juga dijalankan CI) |
| [`scripts/ops/tests/docker-integration.sh`](../../scripts/ops/tests/docker-integration.sh) | uji nyata backup lalu restore terhadap PostgreSQL sungguhan |

## 2. RPO dan RTO

RPO adalah rentang data terakhir yang bisa hilang; RTO adalah target waktu sampai layanan pulih setelah keputusan restore diambil.

| Situasi | RPO | RTO (target) |
|---|---|---|
| Masa sibuk: pendaftaran sedang dibuka, atau 00:00 hari H-1 sampai 24:00 hari H+1 event | maksimal 1 jam (backup tiap jam) | 60 menit |
| Di luar masa sibuk | maksimal 24 jam (backup harian) | 60 menit |
| Deploy bermasalah | 0 untuk data sebelum deploy (backup pra-deploy wajib sukses); DB tidak ikut di-rollback sehingga data setelah deploy tetap ada | rollback image beberapa menit ([runbook.md](runbook.md#deploy-dan-rollback)) |
| Salah perintah, data rusak, migrasi gagal | sejak set terakhir sebelum kejadian | 60 menit |
| Server atau disk hilang total | **seluruh backup lokal ikut hilang** (konsekuensi keputusan tanpa tujuan luar host) | bergantung pada pembuatan server baru |

Rincian RTO 60 menit: menghentikan penulis dan memilih set (10 menit), restore kedua DB (angka nyata dari baris `RTO komponen DB` keluaran `restore-test.sh`; dengan data uji hitungan detik, dengan data produksi catat di bagian 7), menyalakan stack dan smoke test (10 menit), lalu langkah wajib pasca-restore (bagian 8 langkah 9). RTO ini mengandaikan kunci privat age bisa dijangkau dalam 10 menit oleh salah satu pemegangnya.

Untuk risiko server hilang total, dua opsi tanpa mengubah keputusan "lokal saja": isi `BACKUP_REMOTE` (bagian 4), atau unduh manual set terbaru ke laptop pemegang kunci sebelum hari-H (`scp -r server:eventbemhim-backups/<set> .`). Set sudah terenkripsi sehingga aman disimpan di laptop.

Transaksi Tripay yang dibayar setelah waktu backup tetap tercatat di dasbor Tripay (`merchant_ref` berawalan `EBH-`), sehingga selisihnya bisa direkonsiliasi (bagian 8 langkah 9).

## 3. Persiapan sekali di server

1. **Pasang age** (enkripsi yang disarankan): `sudo apt install age` (Ubuntu 22.04+ atau Debian 12+). Bila age tidak tersedia, skrip bisa memakai gpg simetris (langkah 3b).
2. **Buat kunci di laptop pemegang kunci, bukan di server:**

   ```bash
   age-keygen -o ~/eventbemhim-backup.key     # mencetak "Public key: age1..."
   chmod 600 ~/eventbemhim-backup.key
   ```

   Simpan berkas kunci privat itu di **dua tempat terpisah** yang dipegang dua orang berbeda (misalnya pengelola sandi ketua tim dan penanggung jawab teknis). Tanpa kunci ini backup tidak bisa dibuka oleh siapa pun. Alternatif: kunci SSH ed25519 yang sudah ada juga bisa menjadi penerima (`BACKUP_AGE_RECIPIENT="ssh-ed25519 AAAA..."`, dekripsi dengan `age -d -i ~/.ssh/id_ed25519`).
3. **Isi konfigurasi di `.env` server** (nama variabel ada di `.env.example`, bagian `[F]`):

   ```bash
   BACKUP_AGE_RECIPIENT=age1...                  # kunci PUBLIK dari langkah 2
   BACKUP_DIR=/home/dandi/eventbemhim-backups    # default bila kosong: $HOME/eventbemhim-backups
   BACKUP_HEALTHCHECK_URL=                       # opsional, langkah 6
   ```

   3b. Bila memakai gpg: buat passphrase acak di luar repo, simpan juga di pengelola sandi (tanpa salinan itu backup tidak bisa dibuka bila server hilang):

   ```bash
   install -d -m 700 ~/.config/eventbemhim
   (umask 077; openssl rand -base64 32 > ~/.config/eventbemhim/backup.pass)
   # .env: BACKUP_GPG_PASSPHRASE_FILE=/home/dandi/.config/eventbemhim/backup.pass
   ```

4. **Uji konfigurasi lalu backup pertama:**

   ```bash
   scripts/ops/backup.sh --dry-run     # cek enkripsi, service DB, ruang disk, retensi; tidak menulis apa pun
   scripts/ops/backup.sh               # backup nyata; baris terakhir: BACKUP_SET=<nama set>
   ls -l ~/eventbemhim-backups/latest/
   ```

   Tanpa enkripsi yang siap, skrip **menolak jalan** (exit 2). Backup tanpa enkripsi hanya mungkin dengan `BACKUP_ENCRYPTION=none` secara sadar, dan salinan luar host otomatis ditolak pada mode itu.
5. **Pasang timer systemd** (butuh sudo sekali; sesuaikan `User=` dan path di berkas unit bila server berbeda):

   ```bash
   sudo install -m 644 scripts/ops/systemd/eventbemhim-backup.service scripts/ops/systemd/eventbemhim-backup.timer /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl enable --now eventbemhim-backup.timer
   systemctl list-timers eventbemhim-backup.timer
   sudo systemctl start eventbemhim-backup.service && journalctl -u eventbemhim-backup.service -n 20 --no-pager
   ```

6. **(Opsional) healthchecks.io:** buat satu check dengan period 1 hari dan grace 2 jam, lalu isi URL ping-nya ke `BACKUP_HEALTHCHECK_URL`. Skrip mengirim `/start` saat mulai, ping biasa saat sukses, dan `/fail` beserta alasannya saat gagal. URL ini diperlakukan sebagai rahasia ringan dan tidak pernah dicetak.
7. **Uji restore pertama** (bagian 6) dan catat hasilnya di bagian 7.

## 4. Konfigurasi

Urutan baca: variabel lingkungan (termasuk `Environment=` di unit systemd), lalu `.env` repo, lalu default. Nilai kosong di `.env` berarti default.

| Variabel | Default | Arti |
|---|---|---|
| `BACKUP_DIR` | `$HOME/eventbemhim-backups` | folder backup; wajib path absolut, di luar folder repo, bukan `$HOME` itu sendiri; dibuat dengan izin 700 |
| `BACKUP_RETENTION_DAYS` | 14 | umur maksimal set (sesuai [RETENSI.md](../pdp/RETENSI.md)) |
| `BACKUP_HOURLY_KEEP_HOURS` | 48 | semua set yang lebih muda dari ini disimpan; yang lebih tua ditipiskan menjadi satu per tanggal |
| `BACKUP_KEEP_MIN` | 3 | jumlah set terbaru yang selalu disimpan, walau sudah tua |
| `BACKUP_MIN_FREE_MB` | 1024 | sisa disk minimal setelah backup; skrip juga memperhitungkan 2x ukuran kedua DB |
| `BACKUP_SCHEDULE` | `auto` | `auto` (per jam saat masa sibuk, harian di luar itu), `hourly`, atau `daily`; hanya berlaku untuk `--if-due` |
| `BACKUP_ENCRYPTION` | `auto` | `auto` (age bila terpasang dan penerima diisi, lalu gpg), `age`, `gpg`, atau `none` |
| `BACKUP_AGE_RECIPIENT` | kosong | satu kunci publik `age1...` atau `ssh-ed25519 ...` |
| `BACKUP_AGE_RECIPIENTS_FILE` | kosong | berkas berisi beberapa kunci publik (satu per baris), misalnya kunci dua pemegang |
| `BACKUP_AGE_IDENTITY_FILE` | kosong | kunci privat di mesin ini. Bila diisi, setiap berkas didekripsi ulang dan dicocokkan sha256-nya; bila kosong (disarankan di server), hanya header age yang diperiksa |
| `BACKUP_GPG_PASSPHRASE_FILE` | kosong | berkas passphrase gpg (izin 600; izin lebih longgar ditolak) |
| `BACKUP_REMOTE` | kosong | opsional, salinan luar host: `rclone:<remote>:<path>` atau `rsync:<user@host:/path>`; kosong = lokal saja tanpa peringatan |
| `BACKUP_HEALTHCHECK_URL` | kosong | opsional, URL ping healthchecks |

Salinan luar host hanya menyalin set terenkripsi (`rclone copy --immutable` atau `rsync -a`) dan tidak menghapus apa pun di tujuan; atur retensi tujuan (lifecycle bucket) maksimal 14 hari agar sesuai RETENSI.md.

## 5. Jadwal, isi set, dan retensi

**Jadwal.** Timer berdetak tiap jam pada menit ke-17 dan menjalankan `backup.sh --if-due --reason timer`. Skrip membaca DB:

- **masa sibuk** bila ada event `published` yang pendaftarannya sedang dibuka (`registration_opens_at`, atau `published_at` bila kosong, sampai `registration_closes_at`, atau akhir event bila kosong), atau event `published`/`closed` yang sedang dalam jendela 00:00 hari H-1 sampai 24:00 hari H+1 (zona waktu event). Backup jalan bila set terbaru berumur 55 menit atau lebih;
- di luar itu backup jalan bila set terbaru berumur 23,5 jam atau lebih (harian);
- bila DB tidak terbaca, dianggap masa sibuk (lebih baik backup berlebih daripada kurang).

`deploy.sh` selalu menjalankan backup pra-deploy (`--reason pre-deploy`) dan menunggu bila backup timer sedang berjalan. Dua backup tidak pernah jalan bersamaan: proses kedua keluar dengan kode 75 (unit systemd menganggapnya bukan kegagalan) atau menunggu dengan `--wait-lock`.

**Isi satu set** (nama `<waktu UTC>-<alasan>`, misalnya `20261020T021700Z-timer`; WIB = UTC+7):

```
/home/dandi/eventbemhim-backups/            (700)
├── 20261020T021700Z-timer/                 (700, berkas 600)
│   ├── eventbem.dump.age                   pg_dump -Fc DB core, terenkripsi
│   ├── absensi.dump.age                    pg_dump -Fc DB mitra, terenkripsi
│   ├── env.age                             salinan .env, terenkripsi
│   ├── MANIFEST.txt                        metadata tanpa rahasia: waktu UTC/WIB, alasan, commit, image dan versi
│   │                                       postgres, metode enkripsi, penerima, ukuran, sha256 isi asli, jumlah entri TOC
│   └── SHA256SUMS                          sha256 berkas di set (format sha256sum -c)
├── latest -> 20261020T021700Z-timer
├── .last-run                               "ok|fail <waktu> <set atau alasan>"
└── .restore-test-last                      hasil uji restore terakhir
```

Sebelum dienkripsi, setiap dump divalidasi: diawali penanda format kustom `PGDMP`, terbaca oleh `pg_restore --list` (di kontainer DB, versi sama dengan server), memuat minimal sejumlah entri `TABLE DATA`, dan memuat data tabel kunci (`users`, `events`, `registrations`, `payments`, `ledger_entries`, `audit_log`, `goose_db_version`; untuk absensi `passes`, `scans`, `goose_db_version`). Dump teks-asli hanya ada sesaat di folder `.partial-*` (izin 700) dan dihapus segera setelah dienkripsi; set yang gagal tidak pernah tampil sebagai set lengkap dan sisa `.partial-*` dihapus pada backup berikutnya.

**Retensi** (dijalankan hanya setelah backup sukses):

- 3 set terbaru selalu disimpan (melindungi set terakhir yang baik bila backup gagal berhari-hari);
- semua set berumur 48 jam atau kurang disimpan;
- setelah itu disimpan satu set (yang terbaru) per tanggal UTC;
- set berumur lebih dari 14 hari dihapus.

Perkiraan ruang: paling banyak sekitar 60 set (48 set per jam + 12 set harian). Ukuran satu set kira-kira ukuran dump terkompresi kedua DB; lihat `du -sh ~/eventbemhim-backups/*`.

## 6. Uji restore (`restore-test.sh`)

Uji restore membuktikan backup benar-benar bisa dipulihkan dan mengukur RTO. Skrip **tidak menyentuh stack produksi**: ia membuat project compose terpisah `ebh-restore` (nama lain ditolak) dari berkas compose sementara yang hanya berisi dua kontainer postgres dengan image yang sama dengan produksi (dibaca dari MANIFEST), jaringan internal sendiri, tanpa port, dan volume anonim yang dihapus di akhir.

Langkahnya: cek `SHA256SUMS`, salin set ke folder kerja, dekripsi dan cocokkan sha256 dengan MANIFEST, naikkan project uji, siapkan role dan DB persis seperti `deploy/db-init.sh` dan `deploy/absensi-db-init.sh`, alirkan hasil dekripsi langsung ke `pg_restore --single-transaction --exit-on-error` (tidak ada dump teks-asli di disk), lalu periksa:

- jumlah baris tabel kunci (hanya angka, tanpa data pribadi) dan versi migrasi;
- struktur rantai audit tanpa kunci HMAC: `seq` tanpa celah, setiap `prev_mac` sama dengan `mac` baris sebelumnya, baris pertama berawal dari genesis, dan `audit_head` menunjuk ekor rantai;
- hak role aplikasi ikut pulih: `eventbem_app` bisa membaca `users` tetapi tidak bisa `UPDATE audit_log` atau `DELETE ledger_entries`; `absensi_app` bisa `INSERT scans` tetapi tidak `DELETE`.

Kunci privat sengaja tidak disimpan di server, jadi pilih salah satu cara:

```bash
# A. Di server, kunci dibawa sementara lalu dihapus
(umask 077; cat > ~/restore.key)              # tempel isi kunci privat, akhiri dengan Ctrl-D
scripts/ops/restore-test.sh --identity ~/restore.key
shred -u ~/restore.key

# B. Di laptop pemegang kunci (butuh Docker dan salinan repo)
scp -r server:eventbemhim-backups/<set> ./
scripts/ops/restore-test.sh --set ./<set> --identity ~/eventbemhim-backup.key
```

Pemeriksaan cepat tanpa Docker dan tanpa kunci (hanya `SHA256SUMS`): `scripts/ops/restore-test.sh --dry-run`. Dengan `--identity`, mode ini juga mendekripsi dan mencocokkan isi. Opsi `--keep` membiarkan project uji menyala untuk diperiksa (perintah bongkarnya dicetak).

Contoh keluaran yang lulus:

```
== Hasil uji restore ==
set              : 20261020T021700Z-timer (dibuat 2026-10-20 09:17 WIB, umur 35 menit)
enkripsi         : age
integritas       : SHA256SUMS cocok; isi dump cocok dengan MANIFEST
  baris eventbem   : organizations=2 users=... audit_log=...
  migrasi eventbem : versi 70
  rantai audit     : 152 baris, seq tanpa celah, tautan prev_mac utuh, audit_head cocok
  hak eventbem_app : sesuai (baca users; tanpa UPDATE audit_log; tanpa DELETE ledger_entries)
  baris absensi    : clients=1 devices=... passes=... scans=... webhook_deliveries=...
  migrasi absensi  : versi 2
  hak absensi_app  : sesuai (INSERT scans; tanpa DELETE)
RTO komponen DB  : 4 detik (dekripsi + pg_restore kedua DB); total uji 41 detik
HASIL            : LULUS
```

Jadwal uji restore: sekali sebelum URL dibagikan ke peserta nyata, sebelum setiap event (H-2 atau H-1, sebelum freeze), dan setelah rilis yang mengubah skema.

## 7. Catatan hasil uji restore

Isi satu baris setiap kali uji restore dijalankan di server produksi.

| Tanggal (WIB) | Set | Cara (A/B) | Hasil | RTO komponen DB | Pelaksana | Catatan |
|---|---|---|---|---|---|---|
| | | | | | | |

## 8. Restore produksi (darurat)

Lakukan hanya atas keputusan penanggung jawab teknis. Restore **menimpa** DB; semua perubahan sesudah waktu set yang dipilih hilang dari DB.

1. **Umumkan pemeliharaan** ke panitia. Pilih set terakhir **sebelum** kejadian (`ls ~/eventbemhim-backups`, cek `MANIFEST.txt`).
2. **Hentikan penulis**; gateway tetap menyala dan membalas pesan JSON "Layanan sedang tidak tersedia":

   ```bash
   cd /home/dandi/eventbemhim
   docker compose stop api worker absensi
   ```

3. **Backup kondisi sekarang** untuk forensik (bila DB masih hidup): `scripts/ops/backup.sh --reason pra-restore`.
4. **Siapkan kunci dan verifikasi set** (cara A bagian 6):

   ```bash
   (umask 077; cat > ~/restore.key)    # tempel isi kunci privat, akhiri dengan Ctrl-D
   SET=/home/dandi/eventbemhim-backups/<set>
   scripts/ops/restore-test.sh --set "$SET" --identity ~/restore.key    # disarankan: membuktikan set utuh
   ```

5. **Restore DB core** ke DB kosong yang disiapkan sama seperti `db-init` (role sudah ada di server):

   ```bash
   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U postgres -d postgres \
     -c 'DROP DATABASE IF EXISTS eventbem WITH (FORCE)' \
     -c 'CREATE DATABASE eventbem OWNER eventbem_owner' \
     -c 'REVOKE ALL ON DATABASE eventbem FROM PUBLIC' \
     -c 'GRANT CONNECT ON DATABASE eventbem TO eventbem_app'
   age -d -i ~/restore.key "$SET/eventbem.dump.age" \
     | docker compose exec -T postgres pg_restore -U postgres -d eventbem --exit-on-error --single-transaction
   ```

6. **Restore DB mitra:**

   ```bash
   docker compose exec -T absensi-db psql -X -v ON_ERROR_STOP=1 -U absensi -d postgres \
     -c 'DROP DATABASE IF EXISTS absensi WITH (FORCE)' \
     -c 'CREATE DATABASE absensi OWNER absensi_owner' \
     -c 'REVOKE ALL ON DATABASE absensi FROM PUBLIC' \
     -c 'GRANT CONNECT ON DATABASE absensi TO absensi_app'
   age -d -i ~/restore.key "$SET/absensi.dump.age" \
     | docker compose exec -T absensi-db pg_restore -U absensi -d absensi --exit-on-error --single-transaction
   ```

   Selalu pulihkan kedua DB dari **set yang sama** agar pass di sistem mitra sejalan dengan tiket di core. Untuk set gpg, ganti `age -d -i ~/restore.key` dengan `gpg --batch --pinentry-mode loopback --passphrase-file <berkas> -d`.
7. **Server baru saja:** pulihkan `.env` lalu periksa tanpa mencetak nilai: `(umask 077; age -d -i ~/restore.key "$SET/env.age" > .env)` lalu `make env-check`.
8. **Nyalakan dan uji:** `docker compose up -d` (one-shot `db-init`, `absensi-db-init`, dan `migrate` jalan ulang secara idempoten; migrasi yang lebih baru dari set diterapkan), lalu `scripts/ops/deploy.sh --smoke`.
9. **Langkah wajib pasca-restore:**
   - **PDP:** ulangi penghapusan akun yang terjadi setelah waktu set ([runbook.md bagian Backup dan restore](runbook.md#backup-dan-restore)).
   - **Audit:** `GET /api/v1/admin/audit/verify` dengan token admin; checkpoint yang lebih baru dari set tampil sebagai ekor terpotong, dan itu memang benar terjadi. Catat di log operasional.
   - **Pembayaran:** daftar transaksi `EBH-...` berstatus PAID di dasbor Tripay yang dibayar setelah waktu set; pendaftarannya tidak ada lagi di DB. Hubungi peserta tersebut bersama panitia. Bila peserta mendaftar ulang dan membayar lagi, pembayaran lamanya dicatat sebagai pengecualian (pembayaran ganda) yang ditangani manual oleh panitia.
   - **Gerbang:** untuk event aktif, panitia menekan **Sinkronkan ulang gerbang** di panel event agar pass di sistem mitra sesuai dengan tiket di core.
   - Hapus kunci sementara: `shred -u ~/restore.key`.
   - Catat waktu kejadian, set yang dipakai, RPO aktual (selisih waktu kejadian dan waktu set), dan RTO aktual di log operasional; bila menyangkut data pribadi, ikuti [pdp-incident.md](pdp-incident.md).

## 9. Operasi rutin

| Tujuan | Perintah |
|---|---|
| Status timer dan backup terakhir | `systemctl list-timers eventbemhim-backup.timer`, `cat ~/eventbemhim-backups/.last-run`, atau `scripts/ops/deploy.sh --status` |
| Log backup | `journalctl -u eventbemhim-backup.service -n 50 --no-pager` |
| Backup manual (misalnya sebelum event) | `scripts/ops/backup.sh --reason pra-event` atau `sudo systemctl start eventbemhim-backup.service` |
| Melihat isi set tanpa membuka data | `cat ~/eventbemhim-backups/latest/MANIFEST.txt` |
| Rencana retensi saat ini | `scripts/ops/backup.sh --dry-run` |

Daftar periksa sebelum setiap event: backup manual (`--reason pra-event`), uji restore (bagian 6) dan catat di bagian 7, pastikan `.last-run` berstatus `ok`, opsional unduh set terbaru ke laptop pemegang kunci.

## 10. Keamanan dan PDP

- Set backup memuat data pribadi peserta. Folder backup berizin 700 dan berkasnya 600, berada di luar folder repo, dan tidak boleh diunggah ke layanan publik. Masa simpan maksimal 14 hari sesuai [RETENSI.md](../pdp/RETENSI.md); data yang sudah dihapus subjek masih ada di backup sampai set itu kedaluwarsa.
- Isi set terenkripsi untuk penerima age (kunci publik). Kunci privat disarankan tidak disimpan di server: peretas yang hanya mendapat folder backup tidak bisa membukanya. Bila kunci privat disimpan di server (`BACKUP_AGE_IDENTITY_FILE`) demi verifikasi otomatis, perlindungannya turun menjadi setara izin berkas.
- Log, MANIFEST, dan ping healthchecks tidak memuat isi `.env`, nilai rahasia, atau data pribadi; MANIFEST hanya memuat kunci publik penerima dan sha256.
- Restore memunculkan kembali data yang sudah dihapus setelah waktu set; langkah PDP di bagian 8 wajib dijalankan sebelum layanan dibuka lagi.

## 11. Pemecahan masalah

| Gejala | Penyebab | Tindakan |
|---|---|---|
| exit 2 "enkripsi belum siap" | `BACKUP_AGE_RECIPIENT` atau `BACKUP_GPG_PASSPHRASE_FILE` belum diisi, atau alatnya belum terpasang | ikuti bagian 3 |
| exit 2 "BACKUP_DIR harus di luar folder repo" | folder backup di dalam repo | pindahkan, misalnya `/home/dandi/eventbemhim-backups` |
| "ruang disk kurang" | sisa disk di bawah `BACKUP_MIN_FREE_MB` + 2x ukuran DB | bebaskan ruang (log lama, image proyek ini yang tidak dipakai); jangan memakai prune global di server bersama |
| exit 75 "backup lain sedang berjalan" | backup timer dan pra-deploy bertumpuk | normal; tunggu selesai |
| "service postgres tidak berjalan" | stack mati | `docker compose ps`, nyalakan dulu |
| "arsip ... tidak memuat data tabel" | DB yang dibackup kosong atau salah (misalnya setelah reset) | jangan abaikan; periksa DB sebelum backup berikutnya menipiskan set lama |
| uji restore: "rantai audit RUSAK" | baris audit hilang atau diubah | perlakukan sebagai insiden ([pdp-incident.md](pdp-incident.md)) |
| uji restore: "hak ... TIDAK SESUAI" | hak role aplikasi di produksi bergeser | `docker compose up -d` (menjalankan ulang `db-init`), lalu selidiki perubahan hak |
| ping `/fail` dari healthchecks | backup gagal; alasan ada di isi ping dan `journalctl` | perbaiki penyebab, jalankan `scripts/ops/backup.sh` manual |
