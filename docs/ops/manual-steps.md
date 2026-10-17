# Langkah manual user (setelah bangun)

Salinan [PLAN.md §14](../PLAN.md#14-langkah-manual-user) yang dicocokkan dengan perintah yang benar-benar ada di repo per 17-10-2026, diurutkan dari yang paling menentukan demo. Langkah ini tidak bisa dikerjakan agen karena butuh akun, server, atau keputusan Anda. Centang setiap butir setelah selesai.

Urutan yang disarankan: **1 → 2 → 3** (situs bisa diakses publik), lalu **4 → 5 → 6** (pembayaran, login Google, email), lalu **9** sebelum tautan dibagikan, kemudian **7, 8, 10, 12**, dan **11** kapan saja pagi ini.

Status stack lokal saat dokumen ini ditulis: compose berjalan sehat di `http://127.0.0.1:3017` dengan seed demo, irisan vertikal `make e2e` lulus 20/20.

---

## Deploy & jaringan

### 1. Server produksi
- [ ] Cek server tempat nginx existing berjalan: OS, Docker + Compose v2, versi nginx, port 3017 bebas, dan **lokasi VPS** (negara). Perintah cek ada di [deploy.md bagian 0](deploy.md#0-cek-server-lebih-dulu). Catat lokasinya di [../pdp/PROSESOR.md](../pdp/PROSESOR.md) (baris penyedia VPS), karena menentukan ada tidaknya transfer lintas negara.
- [ ] Ikuti [deploy.md](deploy.md): clone repo privat, isi `.env` (dengan `PUBLIC_BASE_URL=https://bemhim.dandi.biz.id` dan `GATEWAY_BIND=127.0.0.1`), validasi `docker compose config -q`, lalu `docker compose up -d --build` (image dibangun di server; tidak ada registry).
- [ ] Pastikan `docker compose ps -a` menunjukkan `db-init`, `absensi-db-init`, `rabbitmq-init`, `migrate` = Exited (0), dan `gateway`, `web`, `api`, `worker`, `absensi`, `postgres`, `absensi-db`, `rabbitmq` = healthy.
- [ ] Untuk demo: `make seed` (akun dan event demo). Untuk peserta nyata: **jangan** menjalankan seed (akun demo bersandi `DEMO_PASSWORD` yang sama); admin cukup mendaftar biasa dengan email yang ada di `ADMIN_EMAILS`, lalu membuat org lewat panel admin.
- Alternatif bila server belum siap: demo dari Mac ini dengan **Cloudflare Tunnel** (`cloudflared` sudah terpasang) `bemhim.dandi.biz.id → http://localhost:3017`. Langkahnya di [cloudflare.md bagian B](cloudflare.md#b-alternatif-cloudflare-tunnel-dari-mac-ini). Jangan ubah tunnel lain yang sudah berjalan.

### 2. Cloudflare
Rincian klik demi klik ada di [cloudflare.md bagian A](cloudflare.md#a-pengaturan-cloudflare-untuk-cara-utama).
- [ ] SSL/TLS mode **Full (strict)**.
- [ ] Sertifikat origin: certbot dengan pengecualian `acme-challenge`, **atau** DNS-01, **atau** Cloudflare Origin CA.
- [ ] IP Access Rule **Allow** untuk IP callback Tripay `95.111.200.230` dan `2a04:3543:1000:2310:ac92:4cff:fe87:63f9`, **atau** matikan Bot Fight Mode.
- [ ] Matikan Rocket Loader, Email Obfuscation, dan RUM untuk host ini.
- [ ] Cache Rule: bypass `/api/*`.
- [ ] HSTS di satu tempat saja, `max-age` dinaikkan bertahap.

### 3. nginx existing
Gunakan [nginx-existing.conf.example](nginx-existing.conf.example) sebagai dasar.
- [ ] Header dan IP: `set_real_ip_from` rentang Cloudflare + `real_ip_header CF-Connecting-IP`; `proxy_http_version 1.1`; header `Host`, `X-Real-IP`, `X-Forwarded-*`, `X-Request-ID`.
- [ ] Upstream dan location: `map $connection_upgrade` (cek dulu belum ada di config lain); upstream `127.0.0.1:3017` dengan `keepalive`; location SSE `/api/v1/stream` (buffering off, timeout 1 jam); `client_max_body_size 10m`.
- [ ] TLS: tanpa `ssl_stapling`; jalankan `sudo certbot renew --dry-run` (bila memakai certbot).
- [ ] `sudo nginx -t && sudo systemctl reload nginx`, lalu buka `https://bemhim.dandi.biz.id/gw-healthz` dan `https://bemhim.dandi.biz.id/api/healthz` dari HP.

## Integrasi pihak ketiga

### 4. Tripay
- [ ] Aktivasi kanal pembayaran sudah dilakukan di M0a; cek ulang di dasbor bahwa kanal yang ingin ditampilkan aktif (kanal yang ditawarkan = aktif di dasbor Tripay dan lolos `PAYMENT_CHANNELS_ALLOWLIST`, cache 5 menit; kosong = QRIS, BRIVA, BNIVA, MANDIRIVA, BCAVA, DANA, SHOPEEPAY; `*` = ikuti dasbor Tripay sepenuhnya, kecuali kanal yang wajib nomor HP seperti OVO).
- [ ] Callback URL di dasbor **opsional**, karena aplikasi mengirim `callback_url` per transaksi (`<PUBLIC_BASE_URL>/api/v1/payments/callback/tripay`).
- [ ] Latih alur demo pembayaran: dasbor Tripay → **Simulator → Transaksi → Ubah Status → Dibayar**, pilih **Kirim Callback: Ya**. Status pendaftaran harus berubah menjadi terkonfirmasi dan tiket terbit. Di Mac tanpa domain publik, gunakan `docker compose --profile tools run --rm -T tripaysim -reference <REFERENSI_TRIPAY> -fetch -scenario paid` (butuh `TRIPAY_CALLBACK_VERIFY=off`).
- [ ] Di server publik dan untuk produksi: `TRIPAY_CALLBACK_VERIFY=detail` (core mengecek ulang status ke API Tripay). Untuk kredensial produksi, ganti juga `TRIPAY_BASE_URL` ke `https://tripay.co.id/api` dan isi kunci produksi, lalu `docker compose up -d`.

### 5. Google Cloud Console (login Google)
- [ ] OAuth consent screen: User type **External**.
- [ ] Daftarkan **Authorized domain** `dandi.biz.id` lebih dulu (domain `biz.id` ada di Public Suffix List, jadi yang didaftarkan adalah `dandi.biz.id`).
- [ ] Isi homepage `https://bemhim.dandi.biz.id/` dan kebijakan privasi `https://bemhim.dandi.biz.id/privasi`.
- [ ] Authorized redirect URI, tulis **persis**:
  - `https://bemhim.dandi.biz.id/api/v1/auth/google/callback`
  - `http://localhost:3017/api/v1/auth/google/callback`
- [ ] Klik **Publish app** (scope dasar `openid email profile` tidak butuh verifikasi Google). Tunggu 5 menit sampai beberapa jam, lalu uji login Google di situs live. Status integrasi Google juga terlihat di `GET /api/v1/admin/system/health` (cek `google`).

### 6. Email
- [ ] DNS domain pengirim `dandi.biz.id`: SPF `v=spf1 mx -all` (sesuaikan bila server pengirim bukan MX domain) dan DKIM 2048-bit di server `mail.dandi.biz.id`.
- [ ] Pastikan `MAIL_DELIVERY=smtp` dan `MAIL_FROM_ADDRESS` terisi. Uji satu kiriman ke email admin pertama di `ADMIN_EMAILS`: `docker compose --profile tools run --rm mailtest` (allowlist, `MAIL_SMTP_MAX_SENDS`, dan throttle tetap berlaku; kiriman ini ikut dihitung).
- [ ] Setelah review, **kosongkan** `MAIL_SMTP_RECIPIENT_ALLOWLIST` dan setel `MAIL_SMTP_MAX_SENDS=0` (tanpa batas) di `.env`, lalu `docker compose up -d worker`. Selama allowlist terisi, email ke alamat lain hanya tercatat sebagai `suppressed`. Alamat domain contoh (`example.com` dan sejenisnya) tidak pernah dikirimi.

## Dokumen & pengumpulan

### 7. Identitas laporan
- [ ] Isi `docs/laporan/identitas.local.json`: nama kelompok (placeholder saat ini "Gate3 Integrators"), nama + **NPM** semua anggota, dan tanggal. Berkas ini di-`.gitignore`.
- [ ] Jalankan `make laporan slides` (memanggil `npm --prefix docs/tools run build:laporan` dan `build:slides`; bila `docs/tools/node_modules` belum ada, jalankan `npm --prefix docs/tools ci` lebih dulu). Bila skrip generator belum ada, cek status agen dokumen di [PROGRESS.md](../PROGRESS.md).

### 8. Sebelum pengumpulan Minggu ke-9
Panduan lengkap: [pengumpulan.md](pengumpulan.md).
- [ ] Beri akses repo ke dosen. Catatan GitHub: kolaborator di repo personal selalu mendapat akses **tulis**; akses read-only hanya tersedia lewat organisasi. Bila ingin repo publik, publikasikan dari snapshot bersih (tanpa riwayat yang memuat rahasia).
- [ ] Konsultasikan ke dosen: (a) Tripay sebagai pengganti Midtrans/Xendit ([ADR-0002](../adr/0002-payment-gateway-tripay.md)), (b) kebijakan penggunaan AI, (c) cara menghitung batas 20 halaman, (d) kelompok beranggotakan 7 orang. Lihat [KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md).
- [ ] Buat tag `v1.0-pengumpulan` pada commit final: `git tag -a v1.0-pengumpulan -m "..." && git push origin v1.0-pengumpulan`.
- [ ] Unggah PDF, PPTX, dan video demo sebagai aset GitHub Release (`gh release create v1.0-pengumpulan <berkas...>`), lalu kirim email ke dosen (lampiran Gmail maksimal 25 MB; berkas lebih besar dikirim sebagai tautan Release). Nama berkas: `Tugas_Kelompok3_[NamaKelompok].pdf` dan `.pptx`.

## Keamanan & tim

### 9. Rotasi kredensial
- [ ] Rotasi kredensial Tripay, Google client secret, dan password SMTP **sebelum** URL dibagikan ke peserta nyata, karena nilainya tersimpan di transkrip chat. Prosedurnya di [runbook.md](runbook.md#rotasi-kredensial). Sekalian pertimbangkan membangkitkan ulang kunci aplikasi yang dibuat selama pengembangan (`JWT_SIGNING_KEYS`, `AUTH_CODE_KEY`, `OAUTH_COOKIE_KEY`, `ABSENSI_*`); untuk `AUDIT_HMAC_KEY` tambahkan kunci baru tanpa menghapus yang lama.

### 10. Tim
- [ ] Setiap anggota mereview lewat akun masing-masing.
- [ ] Gladi presentasi dan konfirmasi pembagian pembicara (semua anggota tampil, topik merata).
- [ ] Uji di 2 HP dari tautan WhatsApp. Login Google diblokir di *in-app browser* WhatsApp/Instagram, jadi buka tautan di Chrome atau Safari. Uji juga pemindai di `/absensi/` (izin kamera).

## Beres-beres pagi

### 11. Bila belum dilakukan orkestrator
- [ ] Hentikan dead-man switch: `launchctl bootout gui/$(id -u)/com.eventbemhim.resume`, lalu hapus `~/Library/LaunchAgents/com.eventbemhim.resume.plist`.
- [ ] Hapus aturan deny `AskUserQuestion` dan `EnterPlanMode` dari `.claude/settings.local.json`.
- [ ] Jalankan `/goal clear` bila goal masih aktif.

## Tambahan (di luar §14): pelindungan data pribadi

### 12. Sebelum ada peserta nyata
- [ ] Isi `PDP_CONTROLLER_NAME` dan `PDP_CONTACT_EMAIL` di `.env` (tampil di `/privasi`), lalu `docker compose up -d`.
- [ ] Pengendali membaca dan menyetujui [../pdp/DPIA.md](../pdp/DPIA.md), serta menetapkan angka yang masih kosong di [../pdp/RETENSI.md](../pdp/RETENSI.md) (akun tidak aktif, log insiden).
- [ ] Simpan syarat layanan atau DPA Tripay, Google, Cloudflare, dan penyedia VPS bersama [../pdp/PROSESOR.md](../pdp/PROSESOR.md).
- [ ] Pastikan tim tahu prosedur insiden 3 x 24 jam: [pdp-incident.md](pdp-incident.md).
- [ ] Pasang cron backup harian ([deploy.md bagian 6](deploy.md#6-backup-dan-restore-pg_dump)) dan uji satu kali restore di mesin lain.
