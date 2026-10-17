# Deploy ke server dengan nginx existing

Target: `https://bemhim.dandi.biz.id` → Cloudflare (proxied) → nginx existing di server (TLS) → `127.0.0.1:3017` → kontainer `gateway`. Hanya port 3017 yang dipublish oleh Compose, dan secara default hanya di loopback.

Dokumen terkait: [nginx-existing.conf.example](nginx-existing.conf.example), [cloudflare.md](cloudflare.md), [runbook.md](runbook.md), [manual-steps.md](manual-steps.md), [backup.md](backup.md), [ci.md](ci.md) (CI, tag rilis, pemindaian keamanan).

## 0. Cek server lebih dulu

Server belum pernah dicek (butir 1 [manual-steps.md](manual-steps.md)). Jalankan di server:

```bash
uname -a; cat /etc/os-release          # OS dan arsitektur (catat amd64 atau arm64)
docker version; docker compose version  # butuh Docker Engine + plugin Compose v2
nginx -v                                # versi nginx existing
sudo ss -ltnp | grep ':3017' || echo "port 3017 bebas"
df -h /var/lib/docker; free -h          # perkiraan kebutuhan: disk >= 5 GB, RAM >= 3 GB (total mem_limit ~2,3 GB)
```

Catat juga lokasi fisik VPS (negara). Ini relevan untuk penjelasan transfer data pribadi menurut UU PDP di laporan.

## 1. Ambil kode (repo privat)

Pilih salah satu cara autentikasi:

- **Deploy key (disarankan, read-only):** buat kunci khusus server, daftarkan sebagai *Deploy key* di GitHub repo `daaandiii/eventbemhim` tanpa akses tulis.

  ```bash
  ssh-keygen -t ed25519 -f ~/.ssh/eventbemhim_deploy -C "deploy bemhim" -N ""
  cat ~/.ssh/eventbemhim_deploy.pub   # tempel di GitHub: Settings → Deploy keys → Add
  GIT_SSH_COMMAND='ssh -i ~/.ssh/eventbemhim_deploy -o IdentitiesOnly=yes' \
    git clone git@github.com:daaandiii/eventbemhim.git /home/dandi/eventbemhim
  ```

- **GitHub CLI:** `gh auth login` lalu `gh repo clone daaandiii/eventbemhim /home/dandi/eventbemhim`.

Server produksi memakai `/home/dandi/eventbemhim` (user `dandi`, anggota grup `docker`); sesuaikan path di dokumen ini dan di unit systemd ([backup.md](backup.md)) bila server Anda berbeda. Untuk deploy key, simpan `GIT_SSH_COMMAND` di konfigurasi repo agar `git fetch` oleh skrip deploy ikut memakainya: `git -C /home/dandi/eventbemhim config core.sshCommand 'ssh -i ~/.ssh/eventbemhim_deploy -o IdentitiesOnly=yes'`.

## 2. Siapkan `.env`

```bash
cd /home/dandi/eventbemhim
umask 077
cp .env.example .env
chmod 600 .env
nano .env    # atau editor lain; jangan menempel isi .env ke chat atau issue
```

Isi semua kunci yang tercantum di `.env.example` (daftar nama ada juga di [PLAN.md §8.3](../PLAN.md#83-db-least-privilege--rahasia)). Nilai yang **wajib berbeda** di server produksi:

| Kunci | Nilai di server | Keterangan |
|---|---|---|
| `PUBLIC_BASE_URL` | `https://bemhim.dandi.biz.id` | Dipakai untuk redirect Google, callback Tripay, tautan email, flag `Secure` cookie. |
| `GATEWAY_BIND` | `127.0.0.1` | Port 3017 hanya terbuka di loopback; publik masuk lewat nginx existing. |
| `EDGE_SUBNET` | biarkan default `172.30.17.0/24` | Ganti hanya bila bentrok dengan jaringan Docker lain di server (`docker network inspect`). |
| `DEMO_MODE` | `false` untuk peserta nyata | `false`: akun demo (`is_demo`) dan sandi `DEMO_PASSWORD` ditolak saat login dan refresh; seed dan `make demo-reset` menolak berjalan (pagar butuh `DEMO_MODE=true` di `.env` plus host demo terverifikasi). Hapus juga baris `DEMO_PASSWORD` di server produksi. |
| `CERT_OFFICIAL` | `false` sampai sertifikat disetujui | `false` menambah watermark spesimen. |
| `TRIPAY_CALLBACK_VERIFY` | `detail` | Core mengonfirmasi ulang status ke Tripay sebelum memproses callback. `off` hanya untuk demo lokal dengan `tripaysim`. |
| `ADMIN_EMAILS` | email admin, dipisah koma | Admin efektif = akun terverifikasi dengan email di daftar ini; menghapus email dari daftar langsung mencabut hak admin setelah `docker compose up -d api`. |
| `PDP_CONTROLLER_NAME`, `PDP_CONTACT_EMAIL` | identitas pengendali dan kontak PDP | Tampil di `/privasi`; dipakai prosedur insiden ([pdp-incident.md](pdp-incident.md)). |
| `MAIL_DELIVERY` | `smtp` | Default `log` tidak mengirim email apa pun (OTP tidak sampai ke pengguna). |
| `MAIL_SMTP_RECIPIENT_ALLOWLIST`, `MAIL_SMTP_MAX_SENDS` | `*` dan `0` saat go-live ([manual-steps.md](manual-steps.md) langkah 12) | `*` = semua penerima, `0` = tanpa batas total. Allowlist **kosong berarti tidak ada email yang dikirim** (gagal tertutup), jadi jangan dikosongkan. Selama berisi daftar alamat, email hanya terkirim ke alamat itu. Mode efektif tampil di cek `email` pada `GET /api/v1/admin/system/health`. |

Rahasia acak (`JWT_SIGNING_KEYS`, `AUDIT_HMAC_KEY`, `AUTH_CODE_KEY`, `OAUTH_COOKIE_KEY`, `ABSENSI_API_KEY`, `ABSENSI_WEBHOOK_SECRET`, password role DB dan RabbitMQ) dibangkitkan dalam format hex:

```bash
openssl rand -hex 32
```

Validasi tanpa mencetak nilai:

```bash
docker compose config -q && echo "compose OK"
bash scripts/agent/env-check.sh     # setara make env-check: nama kunci + panjang nilai, tanpa nilai
```

Jangan menjalankan `docker compose config` tanpa `-q`, karena keluarannya memuat nilai rahasia.

## 3. Jalankan

```bash
docker compose up -d --build
docker compose ps -a
```

Yang diharapkan:
- `db-init`, `absensi-db-init`, `rabbitmq-init`, dan `migrate` berstatus **Exited (0)** (one-shot, jalan sekali tiap `up`, idempoten);
- `gateway`, `web`, `api`, `worker`, `absensi`, `postgres`, `absensi-db`, `rabbitmq` berstatus **running (healthy)**.

Data awal:
- **Demo:** tidak di stack produksi. Seed (`make seed`) ditolak pagar instans demo bila `DEMO_MODE` bukan `true` atau host bukan host demo. Demo kelas memakai stack demo terpisah ([../../deploy/demo/README.md](../../deploy/demo/README.md), `deploy/demo/stack.sh seed`) atau demo lokal di Mac ([pengumpulan.md](pengumpulan.md) bagian 3).
- **Data contoh (opsional):** `scripts/ops/contoh.sh bemhim.dandi.biz.id` mengisi event contoh gratis + 1 event berbayar berpendaftaran tertutup tanpa pembayaran ([contoh.md](contoh.md)); bukan seed demo.
- **Peserta nyata:** jangan menjalankan seed demo. Admin mendaftar biasa (email + OTP atau Google) memakai email yang ada di `ADMIN_EMAILS`, lalu membuat org dan menambahkan panitia lewat panel admin (`POST /api/v1/admin/orgs`, `POST /api/v1/admin/orgs/{orgID}/members`).

Uji dari server:

```bash
curl -fsS http://127.0.0.1:3017/gw-healthz && echo
curl -fsS http://127.0.0.1:3017/api/healthz && echo
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/absensi/
curl -s  -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/metrics   # harus 404
```

## 4. Pasang di nginx existing

Keputusan 17-10-2026: Cloudflare tetap **SSL Flexible** ([cloudflare.md](cloudflare.md) bagian 2). Produksi memakai vhost HTTP yang sudah ada di nginx-proxy (port 808 ke `127.0.0.1:3017`) **tanpa redirect** http ke https; redirect di origin menyebabkan loop. Langkah di bawah (TLS di origin) hanya dipakai bila kelak beralih ke Full (strict), dengan urutan: ubah mode Cloudflare lebih dulu, baru pasang redirect.

1. Salin [nginx-existing.conf.example](nginx-existing.conf.example) ke `/etc/nginx/sites-available/bemhim.dandi.biz.id.conf` (atau `conf.d/`, sesuai pola server).
2. Sesuaikan path sertifikat. Periksa dulu apakah `map $http_upgrade $connection_upgrade` sudah ada di config lain (`sudo grep -R "connection_upgrade" /etc/nginx/`); bila sudah ada, hapus blok `map` dari file contoh.
3. Aktifkan dan muat ulang:

   ```bash
   sudo ln -s /etc/nginx/sites-available/bemhim.dandi.biz.id.conf /etc/nginx/sites-enabled/
   sudo nginx -t && sudo systemctl reload nginx
   ```

4. Atur Cloudflare sesuai [cloudflare.md](cloudflare.md), lalu uji `https://bemhim.dandi.biz.id/gw-healthz` dari luar.

## 5. Update versi

Setelah pemasangan awal, setiap update memakai [`scripts/ops/deploy.sh`](../../scripts/ops/deploy.sh) dengan **tag rilis dari workflow `release`**, yaitu tag yang hanya dibuat bila CI dan tes integrasi lulus pada commit itu ([ci.md bagian 1](ci.md#1-membuat-rilis)):

```bash
gh workflow run release.yml --ref main -f tag=v1.2.0   # di laptop; tunggu run selesai hijau
```

Siapkan juga backup terenkripsi lebih dulu ([backup.md](backup.md) bagian 3), karena deploy menolak jalan bila backup pra-deploy gagal.

```bash
cd /home/dandi/eventbemhim
scripts/ops/deploy.sh v1.2.0 --dry-run   # cek prasyarat, freeze, gerbang rilis, dan rencana tanpa mengubah apa pun
scripts/ops/deploy.sh v1.2.0             # minta konfirmasi "ya"; --yes untuk non-interaktif
scripts/ops/deploy.sh --status           # versi berjalan, gerbang rilis, deploy terakhir, freeze, backup terakhir
```

Urutan yang dijalankan skrip: kunci (satu deploy dalam satu waktu), repo bersih dan `docker compose config -q`, cek freeze H-1 sampai H+1, `git fetch --tags`, gerbang rilis (ref harus tag anotasi buatan workflow `release` untuk commit yang sama; commit, cabang, dan tag manual ditolak dengan exit 5 kecuali `--allow-unverified "<alasan>"` untuk darurat), backup pra-deploy, tag image yang sedang berjalan sebagai `:prev`, checkout tag, `docker compose config -q` versi baru, build (stack lama tetap melayani selama build), `up -d --no-build` (one-shot `migrate` jalan sebelum api/worker), tunggu semua service sehat, lalu smoke test (`/gw-healthz`, `/api/healthz`, `/api/readyz` bila ada, readyz internal api dan absensi, `/`, `/absensi/`, dan `/metrics` harus 404). Bila langkah setelah build gagal, skrip **otomatis rollback**: image `:prev` dipasang kembali, commit sebelumnya di-checkout, `up -d --no-build`, lalu smoke test lagi (exit 3). Kode keluar lain, freeze, dan rollback manual dijelaskan di [runbook.md bagian Deploy dan rollback](runbook.md#deploy-dan-rollback).

Override Compose produksi (misalnya berkas tambahan) diatur lewat `COMPOSE_FILE` di `.env` server, contoh `COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml`; semua perintah `docker compose`, termasuk skrip deploy dan backup, ikut memakainya.

Skema DB tidak di-rollback otomatis. Migrasi wajib aditif (kolom baru nullable atau berdefault) sehingga versi lama tetap berjalan di skema baru; bila tidak, pulihkan dari set backup pra-deploy ([backup.md](backup.md) bagian 8).

**Deploy pertama dengan skrip.** Bila versi yang sedang berjalan di server belum memuat `scripts/ops/`, jangan checkout tag baru lebih dulu: skrip harus memotret image dan commit yang sedang berjalan agar rollback otomatis bisa kembali ke sana. Jalankan skrip dari salinan sementara tag baru, dengan repo server tetap di versi lama:

```bash
cd /home/dandi/eventbemhim && git fetch --tags origin
rm -rf ~/ebh-ops-baru && mkdir ~/ebh-ops-baru
git archive v1.2.0 scripts/ops | tar -x -C ~/ebh-ops-baru
OPS_REPO_DIR=/home/dandi/eventbemhim bash ~/ebh-ops-baru/scripts/ops/deploy.sh v1.2.0 --dry-run
OPS_REPO_DIR=/home/dandi/eventbemhim bash ~/ebh-ops-baru/scripts/ops/deploy.sh v1.2.0
rm -rf ~/ebh-ops-baru
```

Setelah itu `scripts/ops/` sudah ada di repo server, dan deploy berikutnya memakai perintah biasa di atas.

Cara manual (tanpa backup, tanpa smoke test, tanpa rollback cepat; hanya bila skrip tidak bisa dipakai):

```bash
git fetch --tags && git checkout --detach v1.2.0
docker compose up -d --build
docker compose ps -a
```

## 6. Backup dan restore (`pg_dump`)

Backup otomatis terenkripsi (age, atau gpg simetris) untuk DB `eventbem`, DB `absensi`, dan `.env`, dengan validasi `pg_restore --list`, retensi 14 hari, timer systemd (per jam saat masa pendaftaran dan H-1 sampai H+1, harian di luar itu), uji restore ke project compose terpisah, RPO/RTO, dan prosedur restore produksi: semuanya di **[backup.md](backup.md)**.

Ringkasnya:

```bash
scripts/ops/backup.sh --dry-run                         # cek konfigurasi tanpa menulis
scripts/ops/backup.sh                                   # backup sekarang ke /home/dandi/eventbemhim-backups/<UTC>-manual/
scripts/ops/restore-test.sh --identity ~/restore.key    # uji restore set terbaru (tidak menyentuh stack produksi)
```

Catatan:
- File backup berisi data pribadi peserta (UU PDP): disimpan di luar repo dengan izin 700/600 dan tidak diunggah ke layanan publik. Masa simpan 14 hari tercatat di [../pdp/RETENSI.md](../pdp/RETENSI.md).
- Setelah restore, akun yang dihapus pemiliknya sesudah waktu backup akan muncul kembali; ulangi penghapusannya sesuai [runbook.md bagian Backup dan restore](runbook.md#backup-dan-restore).
- Role (`eventbem_owner`, `eventbem_app`, `absensi_owner`, `absensi_app`) dibuat oleh `db-init` dan `absensi-db-init` setiap `docker compose up`, jadi restore ke server baru dilakukan setelah stack pernah dijalankan sekali.
- RabbitMQ tidak perlu di-backup: pesan yang belum terkirim masih tersimpan di tabel outbox.
