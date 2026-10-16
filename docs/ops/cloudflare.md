# Cloudflare untuk `bemhim.dandi.biz.id`

Dua cara membuka aplikasi ke publik:

- **A. Utama:** Cloudflare (proxied) → nginx existing di server → `127.0.0.1:3017` ([deploy.md](deploy.md)).
- **B. Alternatif demo:** Cloudflare Tunnel dari Mac ini → `http://localhost:3017`, tanpa server.

Pilih **salah satu** untuk hostname yang sama. Record DNS A/AAAA (cara A) dan CNAME tunnel (cara B) tidak bisa berdampingan pada nama `bemhim`.

## A. Pengaturan Cloudflare untuk cara utama

Semua pengaturan di dashboard Cloudflare zona `dandi.biz.id`. Pengaturan per host dibuat dengan **Configuration Rules** / **Cache Rules** berfilter `Hostname equals bemhim.dandi.biz.id`, supaya situs lain di zona yang sama tidak ikut berubah.

### 1. DNS
- Record `A` (dan `AAAA` bila server punya IPv6) `bemhim` → IP publik server, status **Proxied** (awan oranye).
- Per pengecekan 02:10 WIB, nama ini masih mengarah (302) ke situs lain. Pastikan record lama sudah diganti.

### 2. SSL/TLS
- Mode enkripsi: **Full (strict)**. Jangan "Flexible" (menyebabkan loop redirect dan koneksi ke origin tanpa TLS).
- Sertifikat di origin (nginx existing), pilih satu:
  1. **certbot HTTP-01:** vhost contoh sudah mengecualikan `/.well-known/acme-challenge/` dari redirect. Bila penerbitan pertama gagal karena Full (strict) belum punya sertifikat origin, set sementara mode SSL host ini ke Full (bukan strict) lewat Configuration Rule, terbitkan sertifikat, lalu kembalikan ke Full (strict).
  2. **certbot DNS-01** dengan plugin `certbot-dns-cloudflare` dan API token berizin `Zone:DNS:Edit` khusus zona ini. Tidak bergantung pada HTTP.
  3. **Cloudflare Origin CA:** sertifikat gratis berumur panjang yang hanya dipercaya Cloudflare. Cocok karena host ini selalu proxied; tidak perlu `certbot renew`.
- Edge Certificates: biarkan "Always Use HTTPS" aktif.

### 3. Callback Tripay jangan terblokir
- Callback Tripay datang dari IP `95.111.200.230` dan `2a04:3543:1000:2310:ac92:4cff:fe87:63f9`.
- Buat **Security → WAF → Tools → IP Access Rules**: action **Allow** untuk kedua IP tersebut (cakupan zona ini), **atau** matikan **Bot Fight Mode** (Security → Bots).
- Uji: kirim callback dari simulator Tripay (Simulator → Transaksi → Ubah Status → Dibayar, Kirim Callback: Ya). Bila di **Security → Events** muncul challenge/block untuk IP Tripay, rule belum benar.

### 4. Fitur yang dimatikan untuk host ini
Lewat Configuration Rule (`Hostname equals bemhim.dandi.biz.id`):
- **Rocket Loader:** Off (mengubah urutan skrip dan melanggar CSP).
- **Email Obfuscation:** Off (menyuntik skrip ke HTML).
- **Web Analytics/RUM otomatis:** Off (menyuntik beacon; bentrok dengan CSP).
- Auto Minify (bila masih tersedia di akun): Off.

### 5. Cache
- **Cache Rule:** `Hostname equals bemhim.dandi.biz.id` **and** `URI Path starts with /api/` → **Bypass cache**. Tambahkan juga `URI Path starts with /absensi/api/` → Bypass.
- Aset statis SPA boleh di-cache sesuai header dari aplikasi.

### 6. HSTS
- Pasang HSTS **di satu tempat saja**. Disarankan di Cloudflare (SSL/TLS → Edge Certificates → HSTS); nginx existing pada contoh sengaja tidak mengirim HSTS.
- Naikkan bertahap: `max-age` 300 dtk → 1 hari → 1 minggu → 6 bulan, setelah yakin HTTPS stabil. Jangan aktifkan `preload` dan `includeSubDomains` sebelum semua subdomain `dandi.biz.id` siap HTTPS.

### 7. SSE melewati Cloudflare
- Cloudflare memutus koneksi yang tidak mengirim data selama sekitar 100 detik. Stream `/api/v1/stream` harus mengirim *heartbeat* lebih cepat dari itu; klien SPA otomatis menyambung ulang bila terputus.

### 8. Pemeriksaan akhir
```bash
curl -sI https://bemhim.dandi.biz.id/gw-healthz          # 200, header server dari Cloudflare
curl -s  -o /dev/null -w '%{http_code}\n' https://bemhim.dandi.biz.id/metrics   # 404
curl -sI https://bemhim.dandi.biz.id/api/healthz | grep -i cf-cache-status       # DYNAMIC atau BYPASS
```

## B. Alternatif: Cloudflare Tunnel dari Mac ini

Dipakai bila server belum siap. `cloudflared` sudah terpasang di Mac ini dan **sudah ada tunnel lain yang berjalan: jangan disentuh**. Buat tunnel baru dengan nama dan file konfigurasi sendiri, lalu jalankan di terminal (foreground), tanpa memasangnya sebagai service, supaya tidak ada perubahan permanen di sistem.

1. Pastikan stack lokal jalan dan `PUBLIC_BASE_URL=https://bemhim.dandi.biz.id` di `.env` (lalu `docker compose up -d` agar terbaca). Akses aplikasi lewat URL publik itu, karena redirect Google dan callback Tripay dibangun dari nilai ini.
2. Login (sekali saja, bila belum pernah untuk zona ini):
   ```bash
   cloudflared tunnel login
   ```
3. Buat tunnel dan arahkan DNS. Bila record A/AAAA `bemhim` masih ada, hapus dulu di dashboard, karena `route dns` membuat CNAME:
   ```bash
   cloudflared tunnel create eventbemhim
   cloudflared tunnel route dns eventbemhim bemhim.dandi.biz.id
   ```
4. Buat `~/.cloudflared/eventbemhim.yml` (file terpisah dari config tunnel yang sudah ada):
   ```yaml
   tunnel: eventbemhim
   credentials-file: /Users/dandi/.cloudflared/<UUID-tunnel>.json   # UUID dicetak oleh langkah 3
   ingress:
     - hostname: bemhim.dandi.biz.id
       service: http://localhost:3017
       originRequest:
         connectTimeout: 10s
     - service: http_status:404
   ```
5. Jalankan selama demo:
   ```bash
   cloudflared tunnel --config ~/.cloudflared/eventbemhim.yml run eventbemhim
   ```
   Hentikan dengan Ctrl+C setelah selesai.
6. Pengaturan bagian A nomor 3–7 (IP Access Rule Tripay, fitur yang dimatikan, Cache Rule, HSTS, heartbeat SSE) tetap berlaku. Nomor 1–2 tidak perlu karena TLS ke origin ditangani tunnel.

Keterbatasan cara B:
- Mac harus menyala, tidak tidur, dan terhubung internet selama demo.
- Semua permintaan tiba di gateway dari alamat lokal yang sama, sehingga rate limit per IP di gateway berlaku per tunnel, bukan per pengunjung. Cukup untuk demo kelas, tidak untuk event sungguhan.
- Quick tunnel (`cloudflared tunnel --url http://localhost:3017`) memberi URL acak `trycloudflare.com` yang tidak cocok dengan `PUBLIC_BASE_URL` dan redirect URI Google, jadi login Google dan callback Tripay tidak akan berfungsi.
