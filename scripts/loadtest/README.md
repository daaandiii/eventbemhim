# Uji beban k6 (BL-39)

Tiga skenario untuk memvalidasi batas per IP gateway dan kapasitas server sebelum event nyata:
lonjakan daftar dan login dari satu Wi-Fi kampus atau banyak jaringan, perangkat gerbang yang
memindai terus-menerus, dan ratusan koneksi SSE peserta yang terbuka bersamaan.

Uji hanya dijalankan terhadap STACK DEMO (`deploy/demo/README.md`) atau demo lokal di laptop,
tidak pernah terhadap produksi. `run.sh` menolak bila checkout bukan instans demo (pagar jalur A:
`DEMO_MODE=true` dan `.demo-host`), bila di host bersama project-nya bukan `eventbemhim-demo`, dan
bila `BASE_URL` bukan gateway atau host publik stack yang sama. Stack demo berbagi CPU, memori,
dan disk dengan produksi: jalankan di luar jam event dan beri tahu panitia lebih dulu.

## Prasyarat

1. Stack demo berjalan dan sudah di-seed: `deploy/demo/stack.sh up` lalu `deploy/demo/stack.sh seed`
   (Event A `seminar-nasional-bem` berstatus published).
2. Akun uji: `scripts/loadtest/run.sh siapkan`. Akun seed `peserta001..120@example.com` mendapat
   sandi akun demo (`DEMO_PASSWORD`), hanya di DB stack ini. Kembalikan dengan
   `scripts/loadtest/run.sh bersihkan`, atau reset demo.
3. Docker (image `grafana/k6:1.6.1` dipin digest, `--network host`) atau k6 lokal (`K6_RUNNER=lokal`,
   bawaan di macOS bila `k6` terpasang). Laporan pemakaian k6 dimatikan (`K6_NO_USAGE_REPORT`).
4. Untuk uji lewat URL publik (Cloudflare dan nginx-proxy): naikkan atau hapus dulu
   `limit_conn addr 10` di vhost (temuan L4-06). Tanpa itu skenario SSE dan gerbang mengukur batas
   proxy depan, bukan batas aplikasi.

## Menjalankan

```bash
scripts/loadtest/run.sh cek                    # pagar dan target saja
scripts/loadtest/run.sh auth satu-ip           # A: 200 daftar lalu 200 login dari satu IP, sebaran 60 dtk
scripts/loadtest/run.sh auth banyak-ip         # A: sama, tiap pengguna dari jaringan /24 berbeda
scripts/loadtest/run.sh gerbang                # B: 4 gerbang x 30 pindaian/menit selama 5 menit
scripts/loadtest/run.sh sse satu-ip            # C: 300 koneksi SSE dari satu IP + probe API
scripts/loadtest/run.sh sse banyak-ip          # C: sama, IP per koneksi
```

Parameter lewat env, mis. `PENGGUNA=400 SEBARAN=0 scripts/loadtest/run.sh auth banyak-ip`:

| Skenario | Env (bawaan) |
|---|---|
| auth | `PENGGUNA` (200), `SEBARAN` detik kedatangan (60; 0 = serentak), `ALUR` (keduanya, daftar, masuk), `NOTICE_VERSION` (1.0), `AKUN_UJI` (120) |
| gerbang | `GERBANG` (4, maks. 8), `SCAN_PER_MENIT` (30), `DURASI` detik (300), `PANITIA_EMAIL`, `ORG_SLUG`, `EVENT_SLUG` |
| sse | `KONEKSI` (300), `PER_AKUN` (3), `NAIK` detik (60), `TAHAN` detik (180) |
| semua | `BASE_URL`, `K6_RUNNER` (docker, lokal), `K6_IMAGE`, `OUT_DIR` (artifacts/loadtest), `RUN_ID` |

Satu IP dan banyak IP: k6 mengirim `X-Real-IP` dari rentang benchmark `198.18.0.0/15` (RFC 2544).
Gateway hanya mempercayai header itu dari proxy tepercaya, dan koneksi dari host ke
`127.0.0.1:<GATEWAY_PORT>` masuk sebagai IP `.1` jaringan edge (yang dipercaya). Karena itu
`banyak-ip` hanya berlaku lewat `127.0.0.1`. Lewat URL publik, semua permintaan memakai IP asli
mesin penguji. Rentang `198.18.0.0/15` dianggap publik oleh api, jadi batas per jaringan `/24`
aplikasi ikut teruji. `deploy/verify-ingress.sh` tidak menghitungnya sebagai pengunjung.

Data yang ditinggalkan: akun `ub-<run>-*@example.com` (skenario daftar; email ke domain
example.com tidak terkirim), sesi login akun uji, dan baris scan "tidak dikenal" di DB absensi
demo. Gerbang uji dicabut lagi di akhir skenario gerbang. Semuanya hilang saat reset demo.

## Batas yang diuji

Di proxy depan (nginx-proxy, di luar repo, milik user): `limit_req general` 30 r/s burst 20 dan
`limit_conn addr 10` per IP (L4-06).

Di gateway (`gateway/templates/default.conf.template`, setelah penyetelan paket ini):

| Lokasi | Per IP | Global |
|---|---|---|
| login, register, reset-password, `/api/v1/me/erase` | `gw_auth` 60/menit, burst 30 (erase: `gw_api`) | `gw_hash` 6 r/s, antre maks. 30 (5 detik), paling banyak 2 berjalan bersamaan |
| verify-email, resend-verification, forgot-password, google, pemasangan gerbang | `gw_auth_light` 180/menit, burst 60 | - |
| `/api/v1/auth/refresh` | `gw_refresh` 600/menit, burst 200 | - |
| `/api/v1/stream` (SSE) | `gw_sse` 500 koneksi | kira-kira 4000 koneksi (2 worker x 4096, tiap SSE 2 koneksi) |
| `/api/`, `/absensi/` lainnya, callback Tripay | `gw_api` 50 r/s, burst 100 | - |
| `/absensi/api/v1/scans` | tanpa batas gateway | - |

Di aplikasi:

| Batas | Nilai | Kode 429 |
|---|---|---|
| Daftar akun per jaringan `/24` (IPv6 `/48`) | `AUTH_RATE_REGISTER_PER_HOUR` (60/jam) | `RATE_LIMITED` |
| Lupa sandi dan kirim ulang kode per jaringan | 30/jam masing-masing | `RATE_LIMITED` |
| Login gagal per (akun, jaringan) dan per akun | jendela 15 menit | `LOGIN_THROTTLED` |
| Stream SSE per pengguna | 3 | `too_many_streams` |
| Laju per perangkat gerbang (absensi) | 3 r/s | `RATE_LIMITED` |
| Pemasangan gerbang gagal per IP (absensi) | 10/menit | `ENROLL_LOCKED` |

Alamat privat, loopback, CGNAT, dan edge Cloudflare tidak dibatasi per jaringan oleh aplikasi
(dianggap salah konfigurasi proxy, bukan klien).

## Perkiraan hasil dari analisis konfigurasi

Angka di bawah dihitung dari konfigurasi, belum diukur. Uji beban mengonfirmasinya.

- auth satu-ip, 200 pengguna dalam 60 detik (3,3/detik): gateway meloloskan sekitar 90
  permintaan per alur (burst 30 + 1/detik), sisanya 429 `rate_limited`. Dari yang lolos ke register,
  api menerima 60 lalu menolak `RATE_LIMITED` (60/jam per `/24`). Untuk pendaftaran massal di satu
  Wi-Fi, naikkan `AUTH_RATE_REGISTER_PER_HOUR` (mis. 500) pada hari itu. Dengan `SEBARAN=300` (5
  menit) gateway tidak lagi menolak, tetapi batas aplikasi tetap berlaku.
- auth banyak-ip, sebaran 60 detik: tanpa 429 per IP. Antrean global `gw_hash` (6 r/s) menahan
  hash argon2id; p95 sekitar waktu satu hash ditambah antre. `SEBARAN=0` (200 serentak): sekitar
  32 dilayani dalam 5 detik, sisanya 429 `rate_limited`, tanpa 5xx. Sebelum batas global, lonjakan
  seperti ini (atau 4 login bersamaan) memakai lebih dari 256 MiB di api dan berakhir OOM-kill.
- gerbang, 4 x 30/menit: 0,5 r/s per perangkat (batas 3 r/s), tanpa 429, p95 jauh di bawah 1 detik,
  semua hasil `tidak_dikenal` (kode sintetis).
- sse satu-ip 300: semua tertahan (batas 500 per IP; sebelumnya 100, jadi 200 ditolak). Probe API
  tetap cepat. Lewat URL publik dengan `limit_conn addr 10`: hampir semua ditolak proxy depan.

## Membaca hasil

`run.sh` mencetak ringkasan dalam Bahasa Indonesia, menyimpan JSON lengkap ke
`artifacts/loadtest/<run>-<skenario>-<mode>.json` (tanpa token dan kunci perangkat), lalu
membandingkan kondisi kontainer sebelum dan sesudah uji.

- `Waktu respons (p50 / p95 / p99 / maks)` per nama permintaan: `register`, `login`, `scan`,
  `stream-ticket`, `probe-events`, `login-persiapan`. Waktu `stream` adalah lama koneksi ditahan,
  bukan latensi.
- `ditolak_429_gateway` dan `ditolak_429_aplikasi` (per skenario di bagian Ambang): 429 dari gateway
  berbadan `{"error":"rate_limited"}`; 429 aplikasi berbadan problem+json dengan `code` seperti
  pada tabel di atas.
- `galat_5xx` lebih dari 0: api atau absensi tidak tersedia (gateway menjawab 502). Lihat baris
  `PERINGATAN <service> berubah selama uji: restart ... OOMKilled=true` di akhir keluaran.
- `galat_jaringan`: koneksi gagal sebelum ada jawaban (batas koneksi proxy depan, port salah).
- SSE: `sse_tertahan` = koneksi bertahan sampai `TAHAN` (yang diharapkan); `sse_ditolak_gateway`
  (batas per IP), `sse_ditolak_api` (lebih dari 3 stream per akun), `sse_putus_dini` (server menutup
  stream, mis. api restart). k6 mencetak "request timeout" untuk setiap koneksi yang ditahan; itu
  normal untuk skenario ini.
- Gerbang: `hasil_pindai{hasil:...}`; `checks{skenario:gerbang}` harus di atas 99%.
- Kode keluar 99 = ada ambang yang terlewati (baris `GAGAL` di bagian Ambang).

Selama uji, dari checkout yang sama:

```bash
docker stats --no-stream $(docker compose ps -q)
docker compose exec -T gateway wget -qO- http://api:8081/metrics | grep -E '^(auth_rate_limited_total|auth_login_throttled_total|auth_rate_limit_untrusted_ip_total|process_resident_memory_bytes|go_memstats_heap_inuse_bytes)'
docker compose logs --since 10m gateway | grep -c '"status":429'
```

`auth_rate_limit_untrusted_ip_total` naik berarti api tidak menerima IP klien (cek `EDGE_SUBNET`
api dan `GW_TRUSTED_PROXY`, `deploy/verify-ingress.sh`).

## Penyetelan gateway

Diterapkan di paket ini (aman dari analisis konfigurasi):

- `worker_connections` 1024 menjadi 4096, `worker_rlimit_nofile` dan `ulimits nofile` 8192: kapasitas
  sekitar 4000 SSE atau permintaan bersamaan (sebelumnya sekitar 1000 untuk seluruh pengunjung).
- SSE `limit_conn` per IP 100 menjadi 500. Koneksi hanya bisa ditahan dengan tiket sekali pakai
  milik akun yang masuk (maks. 3 per akun), jadi 500 per IP butuh lebih dari 160 akun.
- Refresh 120/menit burst 30 menjadi 600/menit burst 200. Web mengosongkan sesi bila refresh gagal,
  jadi 429 saat ratusan peserta membuka aplikasi di satu Wi-Fi sama dengan "keluar sendiri", lalu
  login ulang yang mahal.
- Endpoint auth murah dan pemasangan gerbang mendapat zona sendiri (`gw_auth_light` 180/menit burst
  60), sehingga login massal tidak menghabiskan kuota verifikasi kode atau pemasangan gerbang.
- Batas global endpoint argon2id (6 r/s, antre 5 detik, maks. 2 bersamaan) dan `GOMEMLIMIT=200MiB`
  api di compose dasar: argon2id memakai 64 MiB per hash dengan `mem_limit` api 256m.

Diusulkan, belum diterapkan:

- Batas per IP login/register (`gw_auth` 60/menit burst 30) baru dinaikkan (mis. 120/menit, burst 60)
  setelah api membatasi konkurensi argon2id sendiri (semaphore dengan antrean dan batas waktu,
  jalur pemilik `authn`). Tanpa itu, melonggarkan batas per IP hanya memindahkan antrean ke batas
  global.
- `AUTH_RATE_REGISTER_PER_HOUR` dinaikkan pada hari pendaftaran massal di satu Wi-Fi.
- Proxy depan: hapus atau naikkan `limit_conn addr 10` (minimal 600) dan kecualikan
  `/api/v1/stream` serta `/absensi/api/v1/scans` dari `limit_req general` (L4-06, langkah user).
- `gw_api` 50 r/s per IP cukup untuk sekitar 250 peserta di satu Wi-Fi yang membuka halaman
  pembayaran (polling 5 detik). Naikkan ke 100 r/s bila uji dengan peserta lebih banyak menunjukkan
  429 pada API umum.

## Hasil uji (isi setelah menjalankan)

Salin baris ini ke `docs/ops/runbook.md` bagian kapasitas setelah uji di stack demo.

| Tanggal | Commit | Skenario | Mode | Parameter | p95 utama | 429 gateway / aplikasi | 5xx | Restart/OOM | Catatan |
|---|---|---|---|---|---|---|---|---|---|
| | | auth | satu-ip | PENGGUNA=200 SEBARAN=60 | | | | | |
| | | auth | banyak-ip | PENGGUNA=200 SEBARAN=60 | | | | | |
| | | gerbang | - | GERBANG=4 SCAN_PER_MENIT=30 | | | | | |
| | | sse | satu-ip | KONEKSI=300 | | | | | |

## Tes skrip

```bash
node --test scripts/loadtest/tests/murni.test.mjs   # fungsi murni (IP, klasifikasi, ringkasan)
bash scripts/loadtest/tests/run.test.sh             # pagar dan argumen run.sh (docker/k6 tiruan)
k6 inspect scripts/loadtest/sse.js                  # sintaks dan opsi skenario, tanpa beban
```
