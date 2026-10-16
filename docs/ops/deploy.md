# Deploy ke server dengan nginx existing

Target: `https://bemhim.dandi.biz.id` → Cloudflare (proxied) → nginx existing di server (TLS) → `127.0.0.1:3017` → kontainer `gateway`. Hanya port 3017 yang dipublish oleh Compose, dan secara default hanya di loopback.

Dokumen terkait: [nginx-existing.conf.example](nginx-existing.conf.example), [cloudflare.md](cloudflare.md), [runbook.md](runbook.md), [manual-steps.md](manual-steps.md).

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
    git clone git@github.com:daaandiii/eventbemhim.git /opt/eventbemhim
  ```

- **GitHub CLI:** `gh auth login` lalu `gh repo clone daaandiii/eventbemhim /opt/eventbemhim`.

Lokasi `/opt/eventbemhim` hanya contoh; pakai direktori mana pun milik user deploy.

## 2. Siapkan `.env`

```bash
cd /opt/eventbemhim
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
| `DEMO_MODE` | `false` untuk peserta nyata | Saat ini hanya penanda konfigurasi (dibaca dan divalidasi, belum mengubah perilaku aplikasi). Guard `make demo-reset` memakai variabel make `DEMO_MODE=true` di baris perintah, bukan nilai ini. |
| `CERT_OFFICIAL` | `false` sampai sertifikat disetujui | `false` menambah watermark spesimen. |
| `TRIPAY_CALLBACK_VERIFY` | `detail` | Core mengonfirmasi ulang status ke Tripay sebelum memproses callback. `off` hanya untuk demo lokal dengan `tripaysim`. |
| `ADMIN_EMAILS` | email admin, dipisah koma | Admin efektif = akun terverifikasi dengan email di daftar ini; menghapus email dari daftar langsung mencabut hak admin setelah `docker compose up -d api`. |
| `PDP_CONTROLLER_NAME`, `PDP_CONTACT_EMAIL` | identitas pengendali dan kontak PDP | Tampil di `/privasi`; dipakai prosedur insiden ([pdp-incident.md](pdp-incident.md)). |
| `MAIL_DELIVERY` | `smtp` | Default `log` tidak mengirim email apa pun (OTP tidak sampai ke pengguna). |
| `MAIL_SMTP_RECIPIENT_ALLOWLIST`, `MAIL_SMTP_MAX_SENDS` | kosongkan allowlist dan `0` setelah review | Selama allowlist terisi, email hanya terkirim ke alamat di allowlist. |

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
- **Demo:** `docker compose --profile tools run --rm seed` (setara `make seed`) membuat org BEM/HIMA, akun demo bersandi `DEMO_PASSWORD`, dan tiga event contoh.
- **Peserta nyata:** jangan menjalankan seed. Admin mendaftar biasa (email + OTP atau Google) memakai email yang ada di `ADMIN_EMAILS`, lalu membuat org dan menambahkan panitia lewat panel admin (`POST /api/v1/admin/orgs`, `POST /api/v1/admin/orgs/{orgID}/members`).

Uji dari server:

```bash
curl -fsS http://127.0.0.1:3017/gw-healthz && echo
curl -fsS http://127.0.0.1:3017/api/healthz && echo
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/absensi/
curl -s  -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3017/metrics   # harus 404
```

## 4. Pasang di nginx existing

1. Salin [nginx-existing.conf.example](nginx-existing.conf.example) ke `/etc/nginx/sites-available/bemhim.dandi.biz.id.conf` (atau `conf.d/`, sesuai pola server).
2. Sesuaikan path sertifikat. Periksa dulu apakah `map $http_upgrade $connection_upgrade` sudah ada di config lain (`sudo grep -R "connection_upgrade" /etc/nginx/`); bila sudah ada, hapus blok `map` dari file contoh.
3. Aktifkan dan muat ulang:

   ```bash
   sudo ln -s /etc/nginx/sites-available/bemhim.dandi.biz.id.conf /etc/nginx/sites-enabled/
   sudo nginx -t && sudo systemctl reload nginx
   ```

4. Atur Cloudflare sesuai [cloudflare.md](cloudflare.md), lalu uji `https://bemhim.dandi.biz.id/gw-healthz` dari luar.

## 5. Update versi

```bash
cd /opt/eventbemhim
git fetch --tags
git pull --ff-only            # atau: git checkout v1.0-pengumpulan
docker compose up -d --build  # migrate one-shot jalan otomatis sebelum api/worker
docker compose ps -a
```

Rollback: `git checkout <tag-sebelumnya>` lalu `docker compose up -d --build`. Migrasi skema tidak otomatis di-*down*; bila rilis baru mengubah skema, pulihkan dari backup (bagian 6) sebelum rollback.

## 6. Backup dan restore (`pg_dump`)

Backup kedua database (core dan mitra) dalam format custom:

```bash
mkdir -p ~/backup/eventbemhim && chmod 700 ~/backup/eventbemhim
TS=$(date +%Y%m%d-%H%M)
docker compose exec -T postgres   pg_dump -U postgres -d eventbem -Fc > ~/backup/eventbemhim/eventbem-$TS.dump
docker compose exec -T absensi-db pg_dump -U absensi  -d absensi  -Fc > ~/backup/eventbemhim/absensi-$TS.dump
ls -lh ~/backup/eventbemhim
```

Jadwal harian (crontab user deploy, simpan 14 hari):

```cron
30 2 * * * cd /opt/eventbemhim && TS=$(date +\%Y\%m\%d) && docker compose exec -T postgres pg_dump -U postgres -d eventbem -Fc > $HOME/backup/eventbemhim/eventbem-$TS.dump && docker compose exec -T absensi-db pg_dump -U absensi -d absensi -Fc > $HOME/backup/eventbemhim/absensi-$TS.dump && find $HOME/backup/eventbemhim -name '*.dump' -mtime +14 -delete
```

Restore (menimpa isi DB; hentikan penulis lebih dulu):

```bash
docker compose stop api worker absensi
docker compose exec -T postgres   pg_restore -U postgres -d eventbem --clean --if-exists < ~/backup/eventbemhim/eventbem-YYYYMMDD-HHMM.dump
docker compose exec -T absensi-db pg_restore -U absensi  -d absensi  --clean --if-exists < ~/backup/eventbemhim/absensi-YYYYMMDD-HHMM.dump
docker compose up -d
```

Catatan:
- Ganti `YYYYMMDD-HHMM` dengan nama file backup yang dipilih.
- File backup berisi data pribadi peserta (UU PDP): simpan di luar repo, izin 700/600, dan jangan diunggah ke layanan publik. Masa simpan 14 hari tercatat di [../pdp/RETENSI.md](../pdp/RETENSI.md).
- Setelah restore, akun yang dihapus pemiliknya sesudah waktu backup akan muncul kembali; ulangi penghapusannya sesuai [runbook.md bagian Backup dan restore](runbook.md#backup-dan-restore).
- Role (`eventbem_owner`, `eventbem_app`) dibuat ulang oleh `db-init` setiap `docker compose up`, jadi restore ke server baru cukup setelah stack pernah dijalankan sekali.
- RabbitMQ tidak perlu di-backup: pesan yang belum terkirim masih tersimpan di tabel outbox.
