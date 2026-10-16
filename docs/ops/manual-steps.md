# Langkah manual user (setelah bangun)

Salinan lengkap [PLAN.md §14](../PLAN.md#14-langkah-manual-user), diurutkan dari yang paling menentukan demo. Centang setiap butir setelah selesai. Langkah ini tidak bisa dikerjakan agen karena butuh akun, server, atau keputusan Anda.

Urutan yang disarankan: **1 → 2 → 3** (situs bisa diakses publik), lalu **4 → 5 → 6** (pembayaran, login Google, email), lalu **9** sebelum tautan dibagikan, kemudian **7, 8, 10**, dan **11** kapan saja pagi ini.

---

## Deploy & jaringan

### 1. Server produksi
- [ ] Cek server tempat nginx existing berjalan: OS, Docker + Compose v2, versi nginx, port 3017 bebas, dan **lokasi VPS** (negara, relevan untuk UU PDP di laporan). Perintah cek ada di [deploy.md bagian 0](deploy.md#0-cek-server-lebih-dulu).
- [ ] Ikuti [deploy.md](deploy.md): clone repo privat, isi `.env` (dengan `PUBLIC_BASE_URL=https://bemhim.dandi.biz.id` dan `GATEWAY_BIND=127.0.0.1`), lalu `docker compose up -d`.
- [ ] Pastikan `docker compose ps -a` menunjukkan `db-init`, `rabbitmq-init`, `migrate` = Exited (0), dan service lain healthy.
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
- [ ] `sudo nginx -t && sudo systemctl reload nginx`, lalu buka `https://bemhim.dandi.biz.id/gw-healthz` dari HP.

## Integrasi pihak ketiga

### 4. Tripay
- [ ] Aktivasi kanal pembayaran sudah dilakukan di M0a; cek ulang di dashboard bahwa kanal yang ingin ditampilkan aktif.
- [ ] Callback URL di dashboard **opsional**, karena aplikasi mengirim `callback_url` per transaksi (`<PUBLIC_BASE_URL>/api/v1/payments/callback/tripay`).
- [ ] Latih alur demo pembayaran: dashboard Tripay → **Simulator → Transaksi → Ubah Status → Dibayar**, pilih **Kirim Callback: Ya**. Status pendaftaran di aplikasi harus berubah menjadi terkonfirmasi dan tiket terbit.
- [ ] Bila kelak memakai mode produksi: set `TRIPAY_CALLBACK_VERIFY=detail`, ganti `TRIPAY_BASE_URL` ke `https://tripay.co.id/api`, dan isi kredensial produksi di `.env`, lalu `docker compose up -d`.

### 5. Google Cloud Console (login Google)
- [ ] OAuth consent screen: User type **External**.
- [ ] Daftarkan **Authorized domain** `dandi.biz.id` lebih dulu (domain `biz.id` ada di Public Suffix List, jadi yang didaftarkan adalah `dandi.biz.id`).
- [ ] Isi homepage `https://bemhim.dandi.biz.id/` dan kebijakan privasi `https://bemhim.dandi.biz.id/privasi`.
- [ ] Authorized redirect URI, tulis **persis**:
  - `https://bemhim.dandi.biz.id/api/v1/auth/google/callback`
  - `http://localhost:3017/api/v1/auth/google/callback`
- [ ] Klik **Publish app** (scope dasar `openid email profile` tidak butuh verifikasi Google). Tunggu 5 menit sampai beberapa jam, lalu uji login Google di situs live.

### 6. Email
- [ ] DNS domain pengirim `dandi.biz.id`: SPF `v=spf1 mx -all` (sesuaikan bila server pengirim bukan MX domain) dan DKIM 2048-bit di server `mail.dandi.biz.id`.
- [ ] Setelah review, **kosongkan** `MAIL_SMTP_RECIPIENT_ALLOWLIST` dan `MAIL_SMTP_MAX_SENDS` di `.env`, lalu `docker compose up -d worker`. Selama keduanya terisi, email ke alamat lain hanya tercatat sebagai `suppressed`.

## Dokumen & pengumpulan

### 7. Identitas laporan
- [ ] Isi `docs/laporan/identitas.local.json`: nama kelompok (placeholder saat ini "Gate3 Integrators"), nama + **NPM** semua anggota, dan tanggal.
- [ ] Jalankan `make laporan slides` untuk membangun ulang laporan dan slide dengan identitas tersebut.

### 8. Sebelum pengumpulan Minggu ke-9
- [ ] Beri akses repo ke dosen. Catatan GitHub: kolaborator di repo personal selalu mendapat akses **tulis**; akses read-only hanya tersedia lewat organisasi. Bila ingin repo publik, publikasikan dari snapshot bersih (tanpa riwayat yang memuat rahasia).
- [ ] Konsultasikan ke dosen: (a) Tripay sebagai pengganti Midtrans/Xendit ([ADR-0002](../adr/0002-payment-gateway-tripay.md)), (b) kebijakan penggunaan AI, (c) cara menghitung batas 20 halaman, (d) kelompok beranggotakan 7 orang. Lihat catatan prioritas di [KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md).
- [ ] Buat tag `v1.0-pengumpulan` pada commit final.
- [ ] Unggah PDF, PPTX, dan video demo sebagai aset GitHub Release, lalu kirim email ke dosen (lampiran Gmail maksimal 25 MB; berkas lebih besar kirim sebagai tautan Release). Nama berkas: `Tugas_Kelompok3_[NamaKelompok].pdf`. Panduan rinci ada di `docs/ops/pengumpulan.md` bila sudah dibuat agen dokumen.

## Keamanan & tim

### 9. Rotasi kredensial
- [ ] Rotasi kredensial Tripay, Google client secret, dan password SMTP **sebelum** URL dibagikan ke peserta nyata, karena nilainya tersimpan di transkrip chat. Prosedurnya di [runbook.md](runbook.md#rotasi-kredensial).

### 10. Tim
- [ ] Setiap anggota mereview lewat akun masing-masing.
- [ ] Gladi presentasi dan konfirmasi pembagian pembicara (semua anggota tampil, topik merata).
- [ ] Uji di 2 HP dari tautan WhatsApp. Login Google diblokir di *in-app browser* WhatsApp/Instagram, jadi buka tautan di Chrome atau Safari.

## Beres-beres pagi

### 11. Bila belum dilakukan orkestrator
- [ ] Hentikan dead-man switch: `launchctl bootout gui/$(id -u)/com.eventbemhim.resume`, lalu hapus `~/Library/LaunchAgents/com.eventbemhim.resume.plist`.
- [ ] Hapus aturan deny `AskUserQuestion` dan `EnterPlanMode` dari `.claude/settings.local.json`.
- [ ] Jalankan `/goal clear` bila goal masih aktif.
