# Checklist go-live (langkah user)

Daftar ini memuat 19 langkah yang hanya bisa dikerjakan pemilik server dan pengurus organisasi, karena butuh akun, akses server, keputusan, atau tanda tangan. Sumbernya bagian `langkah_user` pada audit siap-produksi 17-10-2026 (`.agent/backlog/prod-readiness.json`), dengan urutan yang sama. Agen tidak mengerjakan langkah ini.

Cara memakai:

- Centang butir yang selesai, lalu isi **Tanggal** dan **Oleh** di akhir setiap langkah. Bila berkas ini di-commit, tulis peran atau inisial, bukan nama lengkap.
- **Jangan menulis nilai rahasia** (sandi, kunci, token, URL webhook) di berkas ini, di issue, atau di chat dengan agen.
- Penomoran lama (versi sebelum 17-10-2026) diganti. Rujukan "langkah manual butir 8" di [KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md) kini menjadi butir **T2** di bagian Tugas kuliah.

Kondisi per 17-10-2026: URL produksi **belum dibagikan** ke peserta (konfirmasi user). Produksi masih memakai Tripay sandbox dengan `PAYMENT_CHANNELS_ALLOWLIST=*`, dan akan dialihkan ke produksi setelah paket siap-produksi dirilis.

## Keputusan user (17-10-2026)

| Keputusan | Isi | Risiko yang diterima | Mitigasi yang tetap dijalankan |
|---|---|---|---|
| Cloudflare tetap **SSL Flexible** | pengunjung ke Cloudflare memakai HTTPS, Cloudflare ke server memakai HTTP. Tidak ada redirect http ke https di server atau gateway, dan tidak ada logika aplikasi yang bergantung pada `X-Forwarded-Proto=https` (risiko loop redirect) | lalu lintas antara edge Cloudflare dan server melintasi internet tanpa enkripsi: sandi, kode OTP, token, cookie sesi, data pendaftaran, dan callback Tripay bisa disadap atau diubah oleh pihak di jalur itu (penyedia jaringan atau pusat data). Header HSTS dari gateway tidak terkirim. Ini menyangkut kewajiban pengamanan data pribadi UU PDP | Always Use HTTPS dan HSTS di edge Cloudflare (langkah 3); callback Tripay diverifikasi ulang ke API Tripay (`TRIPAY_CALLBACK_VERIFY=detail`) dan bertanda tangan HMAC, sehingga callback palsu atau diubah tidak bisa menandai lunas; firewall host membatasi port web ke rentang IP Cloudflare (langkah 5); cookie tetap ber-flag Secure karena mengikuti skema `PUBLIC_BASE_URL`. Sertifikat origin sudah valid sampai 13-12-2026, jadi peralihan ke Full (strict) bisa dilakukan kapan saja: ubah mode di Cloudflare lebih dulu, baru (bila mau) redirect di server. Catat risiko ini di DPIA ([../pdp/DPIA.md](../pdp/DPIA.md)) |
| **Rotasi kredensial dikerjakan user sendiri** | agen tidak membaca, membuat, atau mengganti kredensial | rotasi bergantung pada satu orang | prosedur lengkap di [runbook.md](runbook.md#rotasi-kredensial); langkah 2 menjadi syarat sebelum URL dibagikan |
| **Tanpa backup di luar host** | backup terenkripsi disimpan lokal di server dengan retensi 14 hari; tujuan luar host (`BACKUP_REMOTE`) tetap opsional tanpa peringatan | bila server atau disknya hilang total, backup ikut hilang (RPO menjadi seluruh data, [backup.md](backup.md) bagian 2) | backup per jam saat masa sibuk, uji restore sebelum event, kunci dekripsi dipegang dua orang di luar server. Opsional tanpa mengubah keputusan: unduh manual set terbaru ke laptop pemegang kunci sebelum hari-H |
| **Tiket tidak dapat di-refund atas permintaan peserta** | tidak ada pembatalan oleh peserta untuk pendaftaran lunas dan tidak ada formulir rekening. Tiga pengecualian tetap dicatat sistem untuk diputuskan manual oleh panitia: pembayaran ganda, pembayaran terlambat saat kuota penuh, dan event yang dibatalkan penyelenggara. Setiap keputusan (dikembalikan atau tidak, dengan alasan) diaudit | keluhan peserta di luar tiga pengecualian; transfer pengembalian di luar sistem bergantung pada SOP keuangan | teks untuk peserta tidak menjanjikan refund di luar pengecualian dan tidak memuat klausula "uang tidak dapat dikembalikan dalam kondisi apa pun" (Pasal 18 UU Perlindungan Konsumen); SOP di [panduan-panitia.md](panduan-panitia.md) bagian 7 |

## Kapan URL boleh dibagikan

URL dibagikan ke peserta hanya setelah langkah **2 sampai 7 dan 9 sampai 15** selesai. Langkah 16 sampai 18 wajib sebelum event pertama, langkah 8 sebelum demo kelas berikutnya, dan langkah 19 sebelum sertifikat resmi berlogo terbit.

## Prasyarat sebelum deploy rilis siap-produksi pertama

Dikerjakan penanggung jawab teknis sebelum menjalankan `scripts/ops/deploy.sh` untuk rilis yang memuat paket siap-produksi.

- [ ] `TRIPAY_CALLBACK_VERIFY=detail` di `.env` server **sebelum** deploy. Rilis baru menolak start api bila kredensial Tripay terisi, `PUBLIC_BASE_URL` https publik, dan verify bukan `detail` (deploy akan rollback otomatis).
- [ ] Subnet jaringan internal baru `172.30.18.0/24` (`UPSTREAM_NET`) belum dipakai jaringan Docker lain. Sebelum deploy pertama, perintah berikut harus tidak mengeluarkan apa pun:
  `docker network inspect -f '{{.Name}} {{range .IPAM.Config}}{{.Subnet}} {{end}}' $(docker network ls -q) | grep '172\.30\.18\.'`
- [ ] Bila memakai override produksi (log journald dan penyetelan runtime): `.env` berisi `COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml` dan `GW_TRUSTED_PROXY=172.30.17.1`, lalu journal host dibuat persisten (`Storage=persistent`, `SystemMaxUse=2G`, `MaxRetentionSec=30day` di `/etc/systemd/journald.conf`, lalu `sudo systemctl restart systemd-journald`).
- [ ] Backup terenkripsi siap (langkah 14, butir pertama sampai ketiga), karena deploy menolak jalan bila backup pra-deploy gagal.
- [ ] Tag rilis dibuat lewat workflow `release` ([ci.md](ci.md) bagian 1). Deploy pertama memakai salinan skrip ([deploy.md](deploy.md#5-update-versi), "Deploy pertama dengan skrip").
- [ ] Setelah deploy: `scripts/ops/deploy.sh --status` dan `deploy/verify-ingress.sh` tanpa galat.

Tanggal: ________ Oleh: ________

## Ringkasan 19 langkah

| No | Langkah | Siapa | Selesai bila | Tanggal |
|---|---|---|---|---|
| 1 | Jaga produksi sebelum siap | semua anggota tim | URL belum dibagikan, tidak ada seed atau reset di server, tidak ada rahasia di chat | berlaku terus |
| 2 | Rotasi kredensial | pemilik server (user) | semua nilai lama dicabut; uji pasca-rotasi lulus | |
| 3 | Cloudflare (tetap Flexible) | pemilik akun Cloudflare | callback Tripay tidak terblokir; HSTS dari edge terlihat | |
| 4 | nginx-proxy di host | pemilik server | `limit_conn` dilonggarkan; log tanpa query string | |
| 5 | Pengerasan host bersama | pemilik server | Portainer dan port lain tertutup dari luar; firewall aktif | |
| 6 | Kebijakan data pribadi | ketua organisasi, pengendali data | DPIA ditandatangani; teks diserahkan ke dev | |
| 7 | Kebijakan keuangan dan S&K | ketua organisasi, bendahara | SOP keuangan dan teks S&K diserahkan ke dev | |
| 8 | Pemisahan lingkungan demo | pemilik server, dev | stack demo berjalan di subdomain sendiri | |
| 9 | Penyedia email | pemilik domain | limit dan lokasi tercatat; DKIM 2048 dan SPF baru | |
| 10 | Google Console | pemilik proyek Google | consent screen In production; login non-tester lulus | |
| 11 | Tripay produksi | pemilik merchant | merchant aktif; kanal final dipilih | |
| 12 | `.env` server ke mode produksi | penanggung jawab teknis | health produksi semua `ok` | |
| 13 | Uji email ke tiga penyedia | penanggung jawab teknis | SPF, DKIM, DMARC PASS | |
| 14 | Backup dan uji restore | penanggung jawab teknis, dua pemegang kunci | timer aktif; uji restore tercatat | |
| 15 | Monitor eksternal dan alert | penanggung jawab teknis | notifikasi uji diterima minimal dua anggota | |
| 16 | Kebijakan gerbang dan peran hari-H | ketua panitia | lembar kontak lengkap; mode MENUNGGU SINYAL ditetapkan | |
| 17 | Gladi paling lambat H-3 | panitia inti | semua butir gladi lulus dan dicatat | |
| 18 | Hari-H | panitia inti | linimasa [hari-h.md](hari-h.md) selesai | |
| 19 | Izin logo UNIPI | ketua organisasi | izin tertulis diarsipkan | |

## Rincian langkah

### 1. Jaga produksi sebelum siap

- [ ] Jangan bagikan URL ke peserta sampai syarat "Kapan URL boleh dibagikan" terpenuhi. Status 17-10-2026: belum dibagikan.
- [ ] Jangan menjalankan `make seed`, `make demo-seed`, atau `make demo-reset` di server produksi. Pagarnya kini menolak di server (butuh `DEMO_MODE=true` dan host demo terverifikasi), tetapi aturan ini tetap berlaku.
- [ ] Jangan menempelkan nilai rahasia ke chat, issue, atau agen. Pemeriksaan kunci tanpa nilai: `bash scripts/agent/env-check.sh`.

Tanggal: ________ Oleh: ________

### 2. Rotasi kredensial (BL-20), dikerjakan pemilik server

Keputusan 17-10-2026: dikerjakan user sendiri; agen tidak menyentuh kredensial. Prosedur dan service yang dibuat ulang: [runbook.md](runbook.md#rotasi-kredensial).

- [ ] Sandi SMTP baru (acak, minimal 16 karakter).
- [ ] Google client secret baru. Pisahkan OAuth client untuk localhost dari client produksi.
- [ ] Kunci Tripay dibuat langsung di server (bersamaan dengan langkah 11), tidak lewat chat.
- [ ] Bangkitkan ulang `JWT_SIGNING_KEYS`, `AUTH_CODE_KEY`, `OAUTH_COOKIE_KEY`, `ABSENSI_API_KEY`, `ABSENSI_WEBHOOK_SECRET`, serta sandi role DB dan RabbitMQ dengan `openssl rand -hex 32`.
- [ ] `AUDIT_HMAC_KEY`: tambahkan kunci dengan kid baru di depan, **jangan hapus kunci lama**.
- [ ] Hapus `.env.bak` lama di server.
- [ ] Ganti `~/.git-credentials` dengan deploy key read-only ([deploy.md](deploy.md) bagian 1), lalu cabut token lama di GitHub.

Selesai bila: nilai lama sudah dicabut di setiap penyedia; uji pasca-rotasi di runbook lulus (login email dan Google, satu pembayaran, satu pindaian, `GET /api/v1/admin/audit/verify` valid); `git -C /home/dandi/eventbemhim fetch` berhasil lewat deploy key; tidak ada `.env.bak` atau token di `~/.git-credentials`. Catatan: set backup lama memuat `.env` lama dalam bentuk terenkripsi sampai terhapus retensi 14 hari.

Tanggal: ________ Oleh: ________

### 3. Cloudflare (BL-08, BL-35), tetap SSL Flexible

Keputusan 17-10-2026: mode SSL **tetap Flexible**. Jangan membuat Configuration Rule Full (strict) dan **jangan** mengubah vhost menjadi `return 301 https://...`: dengan Flexible, Cloudflare selalu meminta origin lewat HTTP, sehingga redirect di origin menghasilkan loop. Risiko dan mitigasinya di tabel keputusan di atas. Rincian klik ada di [cloudflare.md](cloudflare.md).

- [ ] Izinkan IP callback Tripay `95.111.200.230` dan `2a04:3543:1000:2310:ac92:4cff:fe87:63f9` (IP Access Rule: Allow), atau matikan Bot Fight Mode/JS Detections minimal untuk `/api/*` dan `/absensi/*`.
- [ ] Browser Cache TTL: **Respect Existing Headers**. Purge cache setelah setiap deploy.
- [ ] **Always Use HTTPS** aktif dan HSTS dipasang di edge Cloudflare, `max-age` dinaikkan bertahap, tanpa `includeSubDomains` dan `preload` (mitigasi Flexible).
- [ ] Wildcard `*.dandi.biz.id` diperpanjang sebelum 13-12-2026. Di mode Flexible, sertifikat origin tidak dipakai Cloudflare untuk host ini, tetapi tetap dibutuhkan bila nanti beralih ke Full (strict) dan oleh subdomain lain.

Selesai bila: callback dari Simulator Tripay (sandbox) atau transaksi uji tercatat dengan tanda tangan valid,

```bash
docker compose exec -T postgres psql -U postgres -d eventbem -c \
  "SELECT received_at, signature_valid, outcome FROM payment_callbacks ORDER BY received_at DESC LIMIT 3"
```

`curl -sI https://bemhim.dandi.biz.id/ | grep -i strict-transport-security` mengeluarkan header, dan sumber halaman `/absensi/` tidak memuat skrip `cdn-cgi/challenge-platform`.

Tanggal: ________ Oleh: ________

### 4. nginx-proxy di host (BL-09, BL-78)

- [ ] Hapus `limit_conn` 10 per IP atau naikkan ke minimal 200, dan kecualikan `/api/v1/stream` serta `/absensi/api/v1/scans` (peserta satu Wi-Fi kampus dan HP gerbang berbagi IP).
- [ ] Log vhost bemhim tanpa query string, dengan rotasi paling lama 14 hari.
- [ ] Tidak ada redirect http ke https di vhost (keputusan SSL Flexible).

Selesai bila: uji konfigurasi nginx-proxy (`nginx -t`) lulus lalu reload; uji beban SSE di stack demo ([../../scripts/loadtest/README.md](../../scripts/loadtest/README.md)) tidak terhenti oleh batas proxy; baris log baru tanpa `?`.

Tanggal: ________ Oleh: ________

### 5. Host bersama (BL-55)

- [ ] Portainer hanya di 127.0.0.1 atau VPN, dengan HTTPS dan 2FA.
- [ ] Firewall aktif: port 80/443 hanya dari rentang IP Cloudflare, SSH hanya dari IP admin. Sebelum membatasi, inventaris situs lain di host ini: situs yang tidak lewat Cloudflare akan terputus.
- [ ] Catat siapa yang punya akses sudo dan grup docker (di luar repo).
- [ ] Dari jaringan luar (misalnya HP dengan data seluler), pastikan port 9000 dan port lain yang tidak perlu tertutup.

Selesai bila: pemindaian port dari luar hanya menemukan port yang memang dibuka; Portainer tidak terjangkau publik.

Tanggal: ________ Oleh: ________

### 6. Kebijakan data pribadi (BL-10)

- [ ] Tetapkan secara tertulis pengendali data dan PIC-nya; gunakan email peran organisasi, bukan Gmail pribadi.
- [ ] Tanda tangani [../pdp/DPIA.md](../pdp/DPIA.md), termasuk risiko SSL Flexible dan ekspor daftar peserta untuk LPJ.
- [ ] Isi [../pdp/RETENSI.md](../pdp/RETENSI.md) dan [../pdp/PROSESOR.md](../pdp/PROSESOR.md): lokasi VM, penyedia server mail.
- [ ] Serahkan teksnya ke dev untuk pemberitahuan privasi versi produksi (BL-12).

Selesai bila: DPIA ditandatangani; PROSESOR tanpa isian "Belum diketahui"; teks diserahkan; `/privasi` versi baru terbit setelah BL-12 rilis.

Tanggal: ________ Oleh: ________

### 7. Kebijakan keuangan dan S&K (BL-22, BL-23)

Keputusan 17-10-2026: tiket tidak dapat di-refund atas permintaan peserta; tiga pengecualian dicatat dan diputuskan panitia (tabel keputusan di atas).

- [ ] Pemilik merchant Tripay atas nama lembaga, bukan pribadi.
- [ ] Siapa yang boleh mengakses dasbor Tripay (dengan 2FA) dan jadwal pencairan per organisasi/event.
- [ ] Untuk pengecualian yang diputuskan "dikembalikan": sumber dana transfer, siapa yang mentransfer, tenggat keputusan (usulan: paling lambat 7 hari setelah acara), dan apakah biaya layanan ikut dikembalikan. Panel menampilkan nominal kasus dan total yang dibayar termasuk biaya layanan.
- [ ] Teks syarat dan ketentuan serta kebijakan pengembalian dana: tidak ada pembatalan oleh peserta, tiga pengecualian, jalur dan kontak, tenggat. Hindari kalimat "uang tidak dapat dikembalikan dalam kondisi apa pun".
- [ ] Serahkan teks ke dev untuk halaman S&K dan kebijakan refund (BL-07). SOP keuangan disimpan sebagai dokumen organisasi (nama orang di luar repo).

Selesai bila: teks diserahkan; halaman `/syarat` dan `/kebijakan-refund` terbit setelah BL-07 rilis; bendahara memegang SOP keuangan.

Tanggal: ________ Oleh: ________

### 8. Pemisahan lingkungan demo dan produksi (BL-57)

- [ ] Subdomain demo (misalnya `demo-bemhim.dandi.biz.id`): record DNS proxied, SSL Flexible sama dengan produksi, vhost proxy depan ke `127.0.0.1:3018` tanpa redirect.
- [ ] Redirect URI Google untuk subdomain demo (opsional) dan kredensial Tripay sandbox khusus demo.
- [ ] Stack demo dipasang dari checkout terpisah: [../../deploy/demo/README.md](../../deploy/demo/README.md) (`deploy/demo/stack.sh cek`, `up`, `seed`).
- [ ] Demo kelas tidak lagi dijalankan di produksi. Alternatif tanpa server: demo lokal di Mac ([pengumpulan.md](pengumpulan.md) bagian 3).

Selesai bila: `deploy/demo/stack.sh cek` semua OK dan demo terbuka di subdomainnya; checkout produksi tanpa `.demo-host` dan `.env` produksi `DEMO_MODE=false`.

Tanggal: ________ Oleh: ________

### 9. Penyedia email (BL-56)

- [ ] Tanyakan ke penyedia `mail.dandi.biz.id` berapa limit kirim per jam dan per hari, dan di mana lokasi servernya. Bila ternyata pihak ketiga, perbarui PROSESOR dan `/privasi`.
- [ ] Naikkan DKIM ke 2048-bit.
- [ ] Di SPF, ganti `+a` dengan `ip4:160.191.232.170`.
- [ ] Setel `MAIL_GLOBAL_PER_HOUR` di bawah limit penyedia (bawaan 200 per jam, 20% dicadangkan untuk OTP).

Selesai bila: jawaban penyedia tercatat; `dig +short TXT dandi.biz.id` menampilkan SPF baru dan selektor DKIM baru terbaca.

Tanggal: ________ Oleh: ________

### 10. Google Console (login Google)

- [ ] OAuth consent screen: User type External, authorized domain `dandi.biz.id`, homepage `https://bemhim.dandi.biz.id/`, kebijakan privasi `https://bemhim.dandi.biz.id/privasi`.
- [ ] Redirect URI client produksi persis `https://bemhim.dandi.biz.id/api/v1/auth/google/callback` (redirect localhost pindah ke client terpisah, langkah 2).
- [ ] Ubah status consent screen menjadi **In production** (scope dasar `openid email profile` tidak butuh verifikasi Google).

Selesai bila: login Google dengan akun yang bukan tester berhasil, dan cek `google` di `GET /api/v1/admin/system/health` = `ok`.

Tanggal: ________ Oleh: ________

### 11. Tripay produksi

- [ ] Aktivasi merchant produksi: identitas dan rekening pencairan atas nama lembaga (langkah 7).
- [ ] Aktifkan hanya kanal yang dipakai: satu varian QRIS, VA utama, DANA, ShopeePay. Saat ini `PAYMENT_CHANNELS_ALLOWLIST=*` menampilkan semua kanal aktif di dasbor; di langkah 12 tulis daftar kanal secara eksplisit.
- [ ] Biaya transaksi ditanggung pelanggan.
- [ ] Kunci produksi (API key, private key, kode merchant) dibuat dan diisi langsung di server.

Selesai bila: dasbor merchant produksi aktif dan daftar kode kanal final tercatat.

Tanggal: ________ Oleh: ________

### 12. Alihkan `.env` server ke mode produksi (BL-21)

Prasyarat: rilis yang memuat BL-02, BL-03, BL-04, dan BL-11 sudah ter-deploy (bagian prasyarat deploy di atas).

- [ ] `TRIPAY_BASE_URL=https://tripay.co.id/api` dengan kunci produksi dari langkah 11.
- [ ] `TRIPAY_CALLBACK_VERIFY=detail`.
- [ ] `TRIPAY_CALLBACK_IP_ALLOWLIST=95.111.200.230,2a04:3543:1000:2310:ac92:4cff:fe87:63f9`, **hanya setelah** `deploy/verify-ingress.sh` menunjukkan IP pengunjung asli sampai ke aplikasi dan log api mencatat callback sah dari alamat itu. Bila IP asli belum sampai (proxy depan belum meneruskan `CF-Connecting-IP`), semua callback akan ditolak 403; pembayaran tetap terekonsiliasi oleh worker tetapi tertunda. Bila ragu, biarkan kosong: callback tetap diverifikasi ulang ke Tripay.
- [ ] `PAYMENT_CHANNELS_ALLOWLIST` eksplisit, misalnya `QRIS,BRIVA,BNIVA,MANDIRIVA,BCAVA,DANA,SHOPEEPAY` (sesuaikan dengan kanal langkah 11).
- [ ] `CERT_OFFICIAL=true` (setelah izin logo langkah 19, atau logo diganti).
- [ ] `PDP_CONTROLLER_NAME` dan `PDP_CONTACT_EMAIL` definitif (langkah 6).
- [ ] `MAIL_DELIVERY=smtp`, `MAIL_SMTP_RECIPIENT_ALLOWLIST=*` (semua penerima) dan `MAIL_SMTP_MAX_SENDS=0` (tanpa batas total). Jangan mengosongkan allowlist: allowlist kosong berarti tidak ada email yang dikirim.
- [ ] `DEMO_MODE=false`, dan hapus baris `DEMO_PASSWORD`. Akun demo otomatis tidak bisa masuk.
- [ ] Terapkan:

  ```bash
  cd /home/dandi/eventbemhim
  scripts/ops/backup.sh --reason pra-konfigurasi
  nano .env                                   # jangan menampilkan atau menempel isi .env
  docker compose config -q && bash scripts/agent/env-check.sh
  docker compose up -d --build web            # nilai VITE_* (CERT_OFFICIAL, PDP_*) dibakar saat build web
  docker compose up -d                        # membuat ulang service yang env-nya berubah
  scripts/ops/deploy.sh --smoke
  ```

Selesai bila: `GET /api/v1/admin/system/health` menunjukkan `tripay` dan `payment_mode` (mode produksi) `ok`, `config.tripay_callback_verify` = `detail`, cek `email` menyebut SMTP terbuka untuk semua penerima, dan `db_least_privilege` = true; `GET /api/v1/payments/mode` = `production`; banner sandbox hilang; pratinjau sertifikat tanpa watermark SPESIMEN; `/privasi` menampilkan pengendali definitif.

Tanggal: ________ Oleh: ________

### 13. Uji email ke tiga penyedia (BL-56)

- [ ] Kirim email uji ke Gmail, Outlook, dan email kampus, masing-masing:
  `docker compose exec worker /app/worker mailtest -to <alamat>` (batas 3 email uji per alamat per 24 jam).
- [ ] Di "Tampilkan asli" (Show original) setiap email: SPF, DKIM, dan DMARC **PASS**, dan email tidak masuk spam.
- [ ] `email_log` tidak lagi berisi `not_allowlisted` atau `max_sends` (hanya angka, tanpa alamat):

  ```bash
  docker compose exec -T postgres psql -U postgres -d eventbem -c \
    "SELECT status, reason, count(*) FROM email_log WHERE created_at > now() - interval '1 day' GROUP BY 1, 2 ORDER BY 1, 2"
  ```

Selesai bila: ketiga penyedia PASS dan kueri tidak menampilkan kedua alasan itu.

Tanggal: ________ Oleh: ________

### 14. Backup dan uji restore (BL-14), tanpa tujuan luar host

Keputusan 17-10-2026: backup lokal saja (tabel keputusan di atas). Rincian: [backup.md](backup.md).

- [ ] Pasang `age` di server; buat kunci di laptop pemegang kunci (bukan di server). Kunci privat disimpan di dua tempat yang dipegang dua orang berbeda di luar server.
- [ ] Isi `BACKUP_AGE_RECIPIENT` (kunci publik) di `.env` server, lalu `scripts/ops/backup.sh --dry-run` dan `scripts/ops/backup.sh`.
- [ ] Pasang timer `eventbemhim-backup.timer` ([backup.md](backup.md) bagian 3 langkah 5).
- [ ] Uji restore sekali sebelum event (`scripts/ops/restore-test.sh`, [backup.md](backup.md) bagian 6) dan catat hasilnya di bagian 7.
- [ ] Opsional: unduh set terbaru ke laptop pemegang kunci sebelum hari-H.

Selesai bila: `systemctl list-timers eventbemhim-backup.timer` menampilkan jadwal berikutnya, `cat ~/eventbemhim-backups/.last-run` sukses, dan satu baris uji restore tercatat.

Tanggal: ________ Oleh: ________

### 15. Monitor eksternal dan alert (BL-15)

- [ ] UptimeRobot atau Better Stack, interval 1 menit, ke `https://bemhim.dandi.biz.id/gw-healthz`, `https://bemhim.dandi.biz.id/api/readyz`, dan `https://bemhim.dandi.biz.id/absensi/`, dengan notifikasi ke minimal dua anggota.
- [ ] `ALERT_WEBHOOK_URL` di `.env` server untuk alert monitor internal (ntfy, Discord, Slack, Mattermost, atau Google Chat; Telegram belum diuji). `ALERT_EMAILS` kosong berarti `ADMIN_EMAILS`; email alert hanya terkirim bila `MAIL_SMTP_MAX_SENDS=0`. Terapkan dengan `docker compose up -d worker`.
- [ ] Uji kanal webhook tanpa menampilkan URL-nya (nilai di `.env` tanpa tanda kutip):

  ```bash
  url=$(grep -m1 '^ALERT_WEBHOOK_URL=' .env | cut -d= -f2-)
  printf 'url = "%s"\n' "$url" | curl -fsS -o /dev/null -K - -H 'Content-Type: application/json' \
    -d '{"text":"Uji alert EventBEMHIM","content":"Uji alert EventBEMHIM"}' && echo terkirim; unset url
  ```

Selesai bila: notifikasi uji monitor luar dan webhook diterima minimal dua anggota, dan ketiga monitor hijau.

Tanggal: ________ Oleh: ________

### 16. Kebijakan gerbang dan peran hari-H (BL-36)

- [ ] Tetapkan kebijakan status MENUNGGU SINYAL. Bawaan di [sop-gerbang.md](sop-gerbang.md) bagian 5: mode longgar (peserta dengan kode terbaca boleh masuk, diperiksa setelah sinkron), dengan mode ketat sebagai pilihan kepala gerbang.
- [ ] Tetapkan penanggung jawab teknis (on-call) dan kepala gerbang (dua orang berbeda), lalu isi lembar kontak ([hari-h.md](hari-h.md) bagian 2) di luar repo.
- [ ] Siapkan hotspot khusus petugas.
- [ ] Cetak kartu gerbang ([kartu-gerbang.html](kartu-gerbang.html)) sejumlah petugas ditambah cadangan.

Selesai bila: lembar kontak lengkap dan dibagikan ke panitia inti, mode MENUNGGU SINYAL tertulis di lembar itu, kartu tercetak. Bila ingin satu baris instruksi kebijakan tampil di layar "Menunggu sinyal" pemindai, sampaikan ke dev.

Tanggal: ________ Oleh: ________

### 17. Gladi paling lambat H-3 (BL-24)

Pakai event uji bernominal kecil dengan judul jelas (misalnya "Uji gladi, abaikan"), lalu tutup setelah selesai.

- [ ] Bayar lewat QRIS sungguhan. Callback tercatat dengan tanda tangan valid, tiket terbit, email tiket dan "Pembayaran diterima" masuk.
- [ ] Dua sampai tiga HP (iPhone Safari dan Android murah): pasang perangkat, lebih dari 50 pindaian, mode pesawat (hasil **Lolos offline** atau **Menunggu sinyal**, lalu terkirim setelah sinyal kembali), layar tetap menyala, input kode pendek, dan check-in manual.
- [ ] Unduh dan cetak daftar hadir; uji backfill satu baris ([hari-h.md](hari-h.md) bagian 6).
- [ ] Tutup event, cek sertifikat (tanpa watermark bila `CERT_OFFICIAL=true`).
- [ ] Uji satu pengecualian pengembalian dana, misalnya pembayaran ganda pada event uji: putuskan "dikembalikan" lewat **Tandai sudah dikembalikan** setelah transfer manual, dan cek email peserta.
- [ ] Cek buku kas dan ekspor CSV-nya.
- [ ] Pastikan DB bersih dari data seed: `docker compose exec -T postgres psql -U postgres -d eventbem -tAc "SELECT count(*) FROM users WHERE is_demo"` = 0.
- [ ] Catat throughput (tiket per menit per gerbang) dan masalah yang ditemukan.

Selesai bila: semua butir lulus dan hasilnya dicatat di bawah.

| Butir | Hasil | Catatan |
|---|---|---|
| Pembayaran QRIS dan callback | | |
| Pemindai di HP fisik dan mode pesawat | | |
| Daftar hadir cetak dan backfill | | |
| Tutup event dan sertifikat | | |
| Pengecualian pengembalian dana | | |
| Throughput tiket per menit | | |

Tanggal: ________ Oleh: ________

### 18. Hari-H

- [ ] Freeze deploy dari H-1 sampai H+1 (otomatis di `scripts/ops/deploy.sh`). Tunda build Jenkins, deploy proyek lain, dan reboot host selama jendela itu.
- [ ] Unduh daftar hadir cadangan (BL-18) pada T-2 jam.
- [ ] Ikuti linimasa dan matriks cadangan di [hari-h.md](hari-h.md).

Selesai bila: daftar pasca acara di [hari-h.md](hari-h.md) bagian 3 selesai, termasuk pemusnahan daftar hadir cetak.

Tanggal: ________ Oleh: ________

### 19. Izin logo UNIPI

- [ ] Minta izin tertulis pemakaian logo UNIPI untuk sertifikat. Logo yang sama juga dipakai sebagai gambar pratinjau tautan event yang belum punya poster.

Selesai bila: izin tertulis diarsipkan (di luar repo). Bila tidak diizinkan, minta dev mengganti logo di templat sertifikat dan gambar pratinjau tautan sebelum `CERT_OFFICIAL=true`.

Tanggal: ________ Oleh: ________

## Tugas kuliah

Rincian dan urutan lengkapnya di [pengumpulan.md](pengumpulan.md). Tenggat pengumpulan laporan: Minggu ke-9 (online via email). Presentasi Kelompok 3: Minggu ke-11 sampai 12.

- [ ] **T1. Identitas laporan:** salin `docs/laporan/identitas.example.json` menjadi `docs/laporan/identitas.local.json` (di-`.gitignore`), isi nama kelompok, nama dan NPM semua anggota, tanggal, dan tautan video ([pengumpulan.md](pengumpulan.md) bagian 2).
- [ ] **T2. Konsultasi ke dosen (dulu butir 8):** (a) Tripay sebagai pengganti Midtrans/Xendit ([ADR-0002](../adr/0002-payment-gateway-tripay.md)), (b) kebijakan penggunaan AI, (c) cara menghitung batas 20 halaman, (d) kelompok beranggotakan 7 orang. Lihat [KETENTUAN_DOSEN.md](../KETENTUAN_DOSEN.md).
- [ ] **T3. Video demo** maksimal 5 menit dari stack demo, bukan produksi ([pengumpulan.md](pengumpulan.md) bagian 3).
- [ ] **T4. Bangun dan periksa dokumen:** `make laporan slides` lalu pemeriksaan `--final` ([pengumpulan.md](pengumpulan.md) bagian 4).
- [ ] **T5. Tag, Release, dan akses repo** untuk dosen ([pengumpulan.md](pengumpulan.md) bagian 5).
- [ ] **T6. Email ke dosen** sebelum tenggat Minggu ke-9 ([pengumpulan.md](pengumpulan.md) bagian 6).
- [ ] **T7. Presentasi:** gladi pembagian pembicara, semua anggota hadir dan tampil ([pengumpulan.md](pengumpulan.md) bagian 7).

## Setelah loop agen selesai

Butir dari versi lama yang masih berlaku.

- [ ] Hentikan dead-man switch bila masih ada: `launchctl bootout gui/$(id -u)/com.eventbemhim.resume`, lalu hapus `~/Library/LaunchAgents/com.eventbemhim.resume.plist`.
- [ ] Hapus aturan deny `AskUserQuestion` dan `EnterPlanMode` dari `.claude/settings.local.json`; jalankan `/goal clear` bila goal masih aktif.
- [ ] CI dan keamanan repo ([ci.md](ci.md)): aktifkan Dependency graph, Dependabot alerts, dan Dependabot security updates (Settings, Advanced Security); jalankan sekali workflow `security` dan `integration` lalu periksa Summary; opsional tag ruleset `v*` dengan Restrict updates dan Restrict deletions; pantau menit Actions repo privat setelah satu minggu.
- [ ] Setiap anggota tim mereview lewat akun masing-masing; uji situs dari tautan WhatsApp di dua HP (buka di Chrome atau Safari, karena login Google diblokir di peramban dalam aplikasi).
