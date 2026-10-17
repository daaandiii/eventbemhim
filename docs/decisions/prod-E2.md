# Jalur E2 (siap produksi): pemindai mitra absensi

Ditulis oleh agen jalur E2. Sumber: `.agent/backlog/prod-readiness.json` (gelombang 1: BL-69, BL-32, BL-33, BL-70;
gelombang 2/3: BL-52, BL-53; gelombang 3/3: BL-61), temuan asal L5-14, L5-05, L5-08, L5-06, L5-15, L5-04, L5-16, L5-07,
L1-14. Wilayah: `absensi/**` saja (tanpa migrasi DB dan tanpa variabel env baru). Satu-satunya perubahan API adalah
operasi baru BL-61 `GET /absensi/api/v1/scans/offline-pack`; kontrak `POST /scans` tidak berubah.

Berkas: `absensi/internal/service/{scans.go, service.go, service_test.go}`,
`absensi/internal/httpapi/{router.go, ui_test.go, integration_test.go}`,
`absensi/web/static/{index.html, app.css, js/app.js, js/core.js}`, `absensi/web/tests/core.test.mjs`,
`absensi/README.md`, `absensi/api/openapi.yaml` (deskripsi saja). Gelombang 2/3 menambah
`absensi/web/static/{sw.js, manifest.webmanifest, icons/*.png}` dan `absensi/web/tests/sw.test.mjs`. Gelombang 3/3
(BL-61) menambah `absensi/internal/service/{offline.go, offline_test.go}`,
`absensi/internal/httpapi/{handlers.go, policy_test.go, offline_integration_test.go}`,
`absensi/web/tests/offline.test.mjs`, dan path serta skema baru di `absensi/api/openapi.yaml`.

## BL-69: kunci input manual hanya menghitung tebakan

- `isManualFailure` kini hanya menghitung `TIDAK_DIKENAL` dan `INVALID_FORMAT`. `DUPLIKAT`, `SALAH_EVENT`,
  `DICABUT`, `BELUM_DIBUKA`, dan `KEDALUWARSA` membuktikan kodenya ada, jadi tidak dihitung. Peserta keluar-masuk
  saat kamera rusak tidak lagi mengunci input manual. `TIDAK_DIKENAL` beralasan `conflict` (balapan 3 kali, sangat
  jarang) tetap dihitung karena di layar tampil sama dengan kode tidak dikenal.
- Batas tetap 10 per menit per perangkat. Gagal ke-11 dijawab 429 `MANUAL_ENTRY_LOCKED`, dan kunci dicek sebelum
  pencarian (kode benar pun ditolak selama terkunci). Replay `client_scan_id` tidak dihitung. Kontrak respons tidak
  berubah; hanya teks detail menjadi "kode tidak dikenal".
- Layar 429 di UI kini netral dengan judul "Input manual dikunci", detik dari `Retry-After`, dan kalimat "Kode ini
  belum diperiksa". Sebelumnya layar ini merah "Ditolak" dan berbunyi "Tunggu 1 menit", padahal tiket belum
  diperiksa sama sekali.
- Tes: unit `TestIsManualFailure` mencakup semua hasil. Integrasi `TestIntegrationRateLimits`: 12 hasil
  `DUPLIKAT`/`SALAH_EVENT`/`BELUM_DIBUKA` tidak mengunci; 9 `TIDAK_DIKENAL` + 1 `INVALID_FORMAT` lalu gagal ke-11 = 429;
  kuncinya per perangkat (Gerbang B tetap jalan); QR kamera tidak terkena.

## BL-32: hasil final hanya bila absensi yang menjawab

- `classifyScanResponse` di `core.js` mengembalikan salah satu dari:
  - `result`: 2xx JSON dengan `result`.
  - `revoked`: 401 dari absensi.
  - `locked`: 429 `MANUAL_ENTRY_LOCKED`.
  - `invalid`: 400/422 dari absensi.
  - `failed`: 4xx lain dari absensi.
  - `retry`: selain semua di atas.

  "Dari absensi" berarti `Content-Type: application/problem+json` dengan field `code`. Galat bawaan gateway nginx
  memakai `application/json` `{"error": ...}` dan halaman Cloudflare berupa HTML, jadi keduanya selalu `retry`.
- 401 hanya mencabut perangkat bila datang dari absensi. 401/403 HTML dari proxy tidak pernah menghapus kunci
  perangkat.
- Kiriman langsung (`retry`): pindaian diantrekan lalu tampil layar tunda. Bila tidak ada respons HTTP sama sekali
  (status 0), layar "Menunggu sinyal" (teks MICROCOPY lama). Bila ada respons tetapi bukan dari absensi, layar "Belum
  terverifikasi: Server belum bisa memeriksa tiket ini. Pemindaian disimpan dan dikirim ulang otomatis." Keduanya
  memakai warna pending. Tidak ada lagi layar merah "Ditolak" untuk galat infrastruktur.
- Kiriman langsung yang dijawab 4xx problem oleh absensi tampil "Tidak bisa diperiksa" dengan detail dari server dan
  arahan "Arahkan ke meja panitia". Pindaian ini tidak disimpan karena petugas melihatnya langsung.
- Antrean (`settleQueued`) tidak pernah membuang entri:
  - Jawaban final absensi: entri dipindah ke daftar gagal kirim. Daftar ditulis dulu, baru entri dihapus dari
    antrean, jadi tidak ada celah entri hilang.
  - 401: seluruh antrean perangkat dipindah ke daftar gagal kirim (`retireQueue`), lalu kunci perangkat dihapus.
  - `retry`: dijadwalkan ulang dengan backoff (menghormati `Retry-After`) dan `client_scan_id` yang sama.
- Daftar gagal kirim disimpan di satu kunci localStorage, `ebh_absensi_failed_v1`, untuk semua perangkat di peramban
  itu. Dengan begitu daftar tetap terlihat setelah perangkat dicabut lalu dipasang ulang.
  - Tampil sebagai kartu di beranda: kode pendek utuh (tercetak di tiket, dipakai panitia mencari peserta), kode QR
    hanya 4 karakter terakhir, waktu pindai (WIB), alasan, dan label perangkat.
  - Kode QR penuh tidak disimpan: kode itu kredensial dan tidak pernah dikirim ulang dari daftar ini.
  - Tombol "Hapus daftar" meminta konfirmasi. Tidak ada retensi otomatis (daftar jarang terisi, dan tidak boleh ada
    penghapusan diam-diam).
- 401 dari antrean saat layar hasil masih tampil: layar "Perangkat dicabut" ditunda sampai hasil itu ditutup.
  Sebelumnya flush mengulang 401 setiap 250 ms selama layar hasil tampil; kini perangkat langsung dipensiunkan.
- Pemasangan perangkat: token tautan hanya dibuang bila absensi sendiri menolaknya (problem+json 4xx selain 429).
  HTML 403 dari CDN tidak lagi membakar tautan pemasangan.
- Lencana antrean menjadi "N pemindaian menunggu dikirim", karena antrean kini juga berisi pindaian yang tertahan
  gangguan server.
- Instruksi kebijakan MENUNGGU SINYAL (BL-36) belum ditambahkan karena kebijakan gerbang belum diputuskan user
  (langkah_user 16). Teks tunda tetap netral. Satu baris instruksi bisa ditambahkan ke `PENDING_VIEW`/
  `SERVER_PENDING_VIEW` setelah keputusan ada.
- Batasan yang sudah diketahui:
  - `fetch` memakai `credentials: 'omit'` (desain awal: mitra tidak menerima cookie domain inti). Bila Cloudflare
    memberi challenge pada `/absensi/api/*`, cookie `cf_clearance` tidak ikut terkirim, sehingga antrean menunggu
    terus. Pindaian tetap terlihat di lencana dan tidak hilang. Penanganannya di Cloudflare (BL-35).
  - Entri yang terus terkena gangguan non-absensi diulang tanpa batas (jeda maksimal 60 detik) sampai absensi
    menjawab. Entri itu sengaja tidak dipindah otomatis ke gagal kirim, agar pemadaman panjang tidak menuntut tindakan
    manual setelah layanan pulih.
- Tes 403 HTML: klasifikasi (403/401/404/502/200 HTML, galat JSON gateway, timeout), layar netral, dan antrean
  (entri tetap ada dengan `attempts` naik dan backoff, lalu kosong setelah absensi menjawab).

## BL-33: aset pemindai berversi

- Versi = 16 hex pertama SHA-256 seluruh berkas `web/static` selain `vendor/` dan `fonts/` (path + panjang + isi,
  urut leksikal), dihitung sekali saat start oleh `newUIBundle`. Tidak butuh langkah build tambahan, dan nilainya
  deterministik per isi: perubahan yang hanya menyentuh kode Go tidak mengganti versi.
- `index.html`: setiap `"/absensi/<aset>"` ditulis ulang menjadi `/absensi/v/<versi>/<aset>`, dan
  `<meta name="absensi-build" content="dev">` diganti versi nyata. Respons index tetap `no-cache`.
- `GET /absensi/v/{versi}/*` hanya melayani aset dalam bundle (bukan index, vendor, atau font).
  - Versi cocok: `public, max-age=31536000, immutable`.
  - Versi lain: 302 `no-store` ke versi yang berjalan, sehingga index lama yang termuat tepat saat deploy tetap memuat
    `app.js` dan `core.js` dari versi yang sama.
  - Dipilih versi di path, bukan `?v=`, agar impor relatif `./core.js` otomatis ikut versi tanpa menulis ulang JS.
- URL tanpa versi tetap tersaji `no-cache` untuk halaman lama yang masih terbuka. Vendor dan font tetap immutable
  seperti sebelumnya.
- Tes: `TestUIVersionedAssets` (index, aset, redirect versi lama, 404 untuk non-aset dan `..`, kompatibilitas),
  `TestUIBundleVersion` (deterministik; ganti `core.js` mengganti versi; vendor/font tidak), dan tes JS (impor relatif,
  serta semua id DOM yang dipakai `app.js` ada di `index.html`).

## BL-70: umpan balik suara

- Memakai oscillator WebAudio, tanpa berkas audio:
  - VALID: 880 lalu 1320 Hz sinus.
  - DITOLAK dan SUDAH DIPAKAI: 196 Hz square, dua kali.
  - Menunggu sinyal dan netral: satu nada 523 Hz triangle.

  Setiap bunyi paling lama 0,4 detik, dengan amplop 10 ms agar tidak terdengar "klik".
- AudioContext hanya dibuat atau dilanjutkan di dalam ketukan pengguna: "Mulai memindai", "Ketik kode manual", "Periksa
  kode", "Pindai berikutnya", dan tombol suara. Saat tab terlihat lagi, konteks dicoba dilanjutkan.
- iPhone: `navigator.audioSession.type = 'playback'` (Safari 16.4+, hanya bila API ada) agar bunyi tetap keluar walau
  sakelar senyap aktif. Efek sampingnya, musik dari aplikasi lain di HP petugas berhenti. Peramban lain mengabaikan
  pengaturan ini.
- Tombol bisu berupa ikon di bilah pemindai: `aria-pressed="true"` berarti bisu, nama aksesnya "Bisukan suara".
  Preferensi disimpan sebagai `ebh_absensi_sound_v1` = `on`/`off` di localStorage (bawaan menyala). Beranda
  menampilkan status "Suara hasil pindai". Menyalakan suara kembali memutar bunyi uji untuk mengatur volume.
- Getaran (`navigator.vibrate`) tetap dipakai.
- Tata letak bilah pemindai di HP (lebar 30rem ke bawah): lencana antrean turun ke baris kedua. Dulu lencana
  menimpa judul; masalah ini sudah ada sebelumnya dan makin terlihat setelah tombol suara ditambahkan.

## Teks baru untuk disinkronkan ke MICROCOPY §18 (berkas di luar wilayah jalur ini)

| Konteks | Teks |
|---|---|
| Respons bukan dari absensi | Belum terverifikasi / Server belum bisa memeriksa tiket ini. Pemindaian disimpan dan dikirim ulang otomatis. |
| 4xx final absensi (langsung) | Tidak bisa diperiksa / {detail server} Arahkan ke meja panitia. |
| scan.rateLimited (layar) | Input manual dikunci / Terlalu banyak kode tidak dikenal dari perangkat ini. Kode ini belum diperiksa. Tunggu {n} detik, lalu ketik ulang. |
| scan.rateLimited (kolom) | Terlalu banyak kode tidak dikenal. Tunggu {n} detik sebelum mengetik lagi. |
| scan.queue | {n} pemindaian menunggu dikirim |
| Kartu gagal kirim | Pemindaian gagal kirim / Pemindaian berikut tidak diterima server dan tidak akan dikirim ulang. Laporkan ke panitia agar kehadiran peserta dicek di panel. / Hapus daftar |
| Alasan gagal kirim | Perangkat dicabut panitia sebelum pemindaian ini terkirim. / Masa tugas perangkat berakhir sebelum pemindaian ini terkirim. / Kunci perangkat tidak dikenal server. |
| Suara | Suara hasil pindai: Aktif / Dibisukan / Tidak didukung; tombol "Bisukan suara" |

## Uji manual (Chromium otomatis, server mock lokal port 4317 di scratchpad, CSP gateway enforce)

- Aset dimuat dari `/absensi/v/<versi>/` (app.css, js/app.js, dan js/core.js lewat impor relatif). Setelah CSS diubah,
  versi berganti dan peramban langsung memakai berkas baru. Dengan versi tetap, berkas lama tertahan di cache: bukti
  bahwa versi harus berupa hash isi, seperti yang dilakukan server Go.
- HTML 403 (tantangan CDN), JSON 502 gateway, dan HTML 401 proxy: layar netral, pindaian diantrekan, kunci perangkat
  tetap ada. Setelah pulih, pindaian dikirim ulang dengan `client_scan_id` yang sama, dan jeda backoff terlihat naik.
- 404 problem absensi: kiriman langsung tampil "Tidak bisa diperiksa"; dari antrean, entri masuk kartu gagal kirim
  disertai toast. Kunci manual tampil netral dengan hitung mundur 42 detik dari `Retry-After`.
- 401 `DEVICE_REVOKED` saat flush di beranda: perangkat dipensiunkan, antrean pindah ke kartu gagal kirim, dan
  kartu tetap ada setelah perangkat dipasang ulang. 401 saat kiriman langsung: layar "Perangkat dicabut", lalu
  beranda.
- Suara: VALID memutar 880/1320 Hz sinus, DUPLIKAT 196 Hz square dua kali, mode bisu tidak membuat oscillator, dan
  preferensi bisu bertahan setelah muat ulang.
- Konsol: tanpa galat JS dan tanpa pelanggaran CSP/Trusted Types. Yang tercatat hanya galat sumber daya yang memang
  disimulasikan dan favicon mock.
- Belum diuji: HP fisik (iPhone dengan sakelar senyap, Android kelas bawah), Cloudflare asli, dan backend absensi
  asli di compose. Ketiganya masuk gladi (BL-24).

## BL-52: kunci perangkat persisten dan antrean yatim

- Kunci perangkat pindah dari `sessionStorage` ke `localStorage` dengan nama kunci yang sama
  (`ebh_absensi_device_v1`), lewat `DeviceStore` di `core.js`. Kunci tetap ada saat tab ditutup, halaman dimuat ulang,
  tautan dibuka di tab baru, atau Android membuang tab latar.
  - Kedaluwarsa: `valid_until` + 6 jam, sama dengan `DeviceGrace` server, karena server masih menerima kunci selama
    itu agar antrean yang tersinkron belakangan diterima. Saat dimuat, rekaman yang lewat batas itu dihapus dan
    beranda menampilkan "Masa tugas perangkat ... sudah berakhir". Rekaman rusak atau tanpa `valid_until` yang
    terbaca dianggap belum terpasang (gagal tertutup). Pencabutan dari panel tetap berlaku lewat 401 (alur BL-32).
  - Migrasi: bila `localStorage` kosong tetapi `sessionStorage` berisi rekaman versi lama (tab yang dimuat ulang
    setelah deploy), rekaman dipindah ke `localStorage` lalu dihapus dari `sessionStorage`.
  - Cadangan bila `localStorage` diblokir: `sessionStorage`, lalu memori selama tab terbuka.
  - Tombol baru "Lepas perangkat dari HP ini" (dengan konfirmasi) menghapus kunci dari peramban, misalnya untuk HP
    pinjaman. Antrean tidak ikut dihapus. Pencabutan di server tetap lewat panel; teks pemberitahuan menyebutkannya.
  - Setelah pemasangan, `navigator.storage.persist()` diminta tanpa memblokir agar kunci dan antrean tidak dibuang
    saat memori HP penuh. Chrome dan Safari memutuskan sendiri; Firefox menampilkan dialog izin.
- Konsekuensi keamanan: `localStorage` dipakai bersama seluruh origin, termasuk SPA utama, sedangkan
  `sessionStorage` per tab. Risikonya sama dengan antrean (kode QR penuh) yang sejak awal sudah ada di
  `localStorage`. Mitigasinya: CSP ketat dengan nonce/Trusted Types di kedua aplikasi, umur kunci dibatasi, ada
  pencabutan di panel, ada tombol lepas perangkat, dan SPA tidak memakai `localStorage` sama sekali. Catatan untuk
  pengembangan berikutnya: jangan pernah memanggil `localStorage.clear()` atau mengirim `Clear-Site-Data`
  (`"storage"`, `"cache"`, `"*"`) di origin ini, karena kunci, antrean, dan cache service worker pemindai ikut
  terhapus.
- Antrean menjadi satu kunci per pemindaian (`ebh_absensi_scan_v2:<client_scan_id>`). Setiap entri mencatat
  `device_id`, `event_ref`, dan `device_label`. `ScanQueue(store, device)` adalah tampilan satu perangkat.
  - Alasan: setelah kunci persisten, dua tab bisa memakai perangkat yang sama. Pada format lama (satu array per
    perangkat), tulis-ulang array di satu tab bisa menghapus entri yang baru ditambahkan tab lain. Dengan satu kunci
    per entri, tambah dan hapus tidak saling menimpa, dan `update` tidak menghidupkan lagi entri yang sudah terkirim
    di tab lain. Kiriman ganda dari dua tab aman karena server men-dedupe `(device_id, client_scan_id)`.
  - Event `storage` diikuti: bila tab lain memasang, melepas, atau mempensiunkan perangkat, tab ini menghentikan
    pemindai dan memakai rekaman terbaru (pemberitahuan "... dari tab lain").
- Migrasi antrean format lama (`ebh_absensi_queue_v1:<device_id>`): entri ditulis ke format baru dengan `device_id`
  dari nama kunci. `event_ref` dan label hanya diisi bila perangkatnya sama dengan perangkat aktif. Kunci lama baru
  dihapus setelah semua entri tersimpan, dan entri yang sudah ada tidak ditimpa, jadi migrasi aman diulang
  (termasuk bila tab versi lama masih menulis). Bila penyimpanan penuh, kunci lama dibiarkan. Data rusak tidak
  dihapus diam-diam.
- Adopsi antrean yatim (entri yang kunci perangkatnya sudah tidak ada di HP), saat dimuat, setelah pasang, dan saat
  perangkat berubah di tab lain:
  - Event sama dengan perangkat aktif: diadopsi tanpa batas umur. `client_scan_id` dan `scanned_at` dipertahankan,
    lalu dikirim dengan kunci baru. Server men-dedupe per perangkat, jadi pemindaian yang ternyata sudah diterima
    dari pemasangan lama dijawab DUPLIKAT dan tidak dicatat dua kali (dibuktikan
    `TestIntegrationAdoptedQueueResend`). Bila `scanned_at` lebih dari 6 jam lalu, server memakai `received_at`
    (aturan `EffectiveTime` yang sudah ada).
  - Format lama tanpa event: hanya diadopsi bila dipindai paling lama 6 jam lalu, karena hampir pasti berasal dari
    event yang sama. Entri yang lebih lama berstatus "lebih dari 6 jam lalu, tidak dikirim otomatis".
  - Event lain: tidak pernah dikirim dengan perangkat ini (server akan menjawab SALAH_EVENT dan kehadiran tidak
    tercatat). Entri tetap terlihat sampai dihapus petugas.
  - Antrean perangkat yang dicabut atau kedaluwarsa menurut server (401) tetap dipindah ke "Pemindaian gagal kirim"
    seperti BL-32, tidak diadopsi.
  - Pilihan yang tidak diambil: menyimpan kunci lama per entri agar antrean event lain tetap terkirim dengan kunci
    lamanya. Itu menyimpan lebih banyak kredensial lebih lama untuk kasus yang jarang (HP dipasang ke event lain saat
    antrean event lama belum terkirim), dan backlog meminta kirim ulang dengan kunci baru.
- Kartu "Pemindaian tertunda" di beranda (di audit disebut "Pindaian tertunda"; dipakai kata "pemindaian" agar
  seragam dengan "Pemindaian gagal kirim"):
  - Isinya semua entri antrean di HP ini, terlama dulu: kode pendek utuh (dipakai panitia mencari peserta untuk
    check-in manual di panel) atau "QR berakhiran XXXX", waktu pindai WIB, dan status.
  - Kode QR penuh tidak pernah ditampilkan karena itu kredensial dan panel memang tidak mencarinya. Untuk entri QR
    ada petunjuk agar petugas meminta kode pendek dari tiket peserta bila perlu check-in manual.
  - Status beranda "Antrean" ikut menghitung entri pemasangan lama.
  - Tombol "Kirim sekarang" (antrean perangkat aktif) dan "Hapus pemindaian lama" (hanya entri yang bukan milik
    perangkat aktif, dengan konfirmasi). Antrean perangkat aktif tidak bisa dihapus dari UI karena masih akan
    terkirim.
- Peramban dalam aplikasi (`isInAppBrowser`): penanda WebView Android `; wv)`, Facebook (FBAN/FBAV/FB_IAB),
  Instagram, Line, TikTok/Bytedance, Snapchat, WeChat, LinkedIn, Pinterest, KakaoTalk, Twitter, WhatsApp, dan
  Google app iOS (`GSA/`), ditambah WebView iOS tanpa token `Safari/`. Aplikasi Layar Utama iOS dikecualikan
  (`navigator.standalone` atau `display-mode: standalone`).
  - Di kartu pemasangan tampil peringatan kuning "Buka di Chrome atau Safari" dengan tombol "Salin tautan". Bila
    papan klip ditolak WebView, tautan ditampilkan di kolom yang sudah terpilih.
  - Dalam mode token, tombol berubah menjadi sekunder "Tetap pasang di sini". Token tetap tidak pernah ditukar
    otomatis dan tidak pernah diblokir.
  - Tautan `intent://` untuk Chrome tidak dipakai, karena token ada di fragmen URL yang tidak bisa dibawa intent.
    Memindahkannya ke query akan membocorkannya ke log proxy.
- Teks di beranda diganti: "Kunci perangkat hanya tersimpan di tab ini" menjadi "Perangkat tetap terpasang di HP
  ini walau tab ditutup ...". `beforeunload` tetap memperingatkan selama antrean belum kosong, karena antrean hanya
  dikirim selama halaman terbuka.
- Tes:
  - JS: kunci persisten dan kedaluwarsa, migrasi dari `sessionStorage`, rekaman rusak, cadangan penyimpanan,
    antrean per entri lintas tab, migrasi antrean format lama (diulang, penyimpanan penuh, data rusak), status dan
    adopsi yatim, alur pasang ulang sampai DUPLIKAT, teks kartu tertunda, deteksi peramban dalam aplikasi.
  - Integrasi Go: `TestIntegrationAdoptedQueueResend` (`client_scan_id` sama dengan kunci baru menghasilkan
    DUPLIKAT, replay, VALID dengan `scanned_at` asli, perangkat event lain menghasilkan SALAH_EVENT).

## BL-53: service worker dan manifest

- `web/static/sw.js` (skrip klasik, tanpa `importScripts`/`eval`) tersaji di `/absensi/sw.js` dengan scope
  `/absensi/`, `no-cache`, `text/javascript`. Server mengganti tepat satu baris `const BUNDLE = ...;` saat start
  dengan versi bundle (sama dengan meta `absensi-build`) dan daftar berkas:
  - `app`: aset berversi.
  - `stable`: manifest dan ikon.
  - `immutable`: `.js`, `.wasm`, `.woff2` di `vendor/` dan `fonts/`.

  Isi skrip berubah tiap versi, sehingga peramban memasang worker baru. Daftar dihitung server, jadi berkas baru
  otomatis ikut tanpa mengedit `sw.js`.
- Strategi:
  - Navigasi `/absensi/` dan `/absensi/pasang`: jaringan dulu. Index tersimpan dipakai bila jaringan gagal, lebih
    lambat dari 3,5 detik, atau menjawab bukan 2xx/3xx (502 gateway, halaman tantangan CDN), agar gerbang tetap
    terbuka dan pemindaian masuk antrean (BL-32). Respons cache tetap membawa header CSP asli, jadi Trusted Types
    tetap berlaku saat offline.
  - `/absensi/v/<versi>/*`, vendor, dan font: cache dulu. Respons jaringan hanya disimpan bila 200, tidak dialihkan,
    dan versinya sama dengan worker. Pengalihan 302 server ke versi berjalan tidak pernah disimpan di bawah URL versi
    lain.
  - `/absensi/api/*`, metode selain GET, origin lain, URL tanpa versi milik halaman lama, dan path di luar scope:
    tidak disentuh (jaringan saja, tidak pernah disimpan).
- Pemasangan worker:
  - Index diambil dengan `cache: 'no-store'` dan wajib memuat meta versi yang sama. Bila deploy terjadi di tengah
    pemasangan, pemasangan gagal dan diulang peramban dengan worker baru.
  - Semua unduhan wajib selesai dulu baru ditulis, sehingga cache versi tidak setengah jadi.
  - Wasm (sekitar 1 MB) diunduh sebisanya. Bila gagal, worker tetap terpasang dan wasm disimpan saat pertama
    dipakai. Vendor yang sudah tersimpan tidak diunduh ulang.
  - `skipWaiting` dan `clients.claim`: perbaikan langsung terpakai pada muat ulang berikutnya. Halaman tidak pernah
    dimuat ulang otomatis.
  - Aktivasi menghapus `absensi-shell-*` versi lain dan vendor yang tidak lagi terdaftar. Cache lain di origin
    tidak disentuh.
- Pendaftaran di `app.js` setelah event `load`, hanya di konteks aman (HTTPS atau localhost, sehingga demo lokal
  ikut). `register()` adalah sink TrustedScriptURL di bawah `require-trusted-types-for 'script'`, jadi URL-nya lewat
  kebijakan `trustedTypes.createPolicy('absensi-sw')` yang hanya meloloskan `/absensi/sw.js`. Peramban tanpa Trusted
  Types menerima string biasa. Kegagalan pendaftaran tidak mengganggu pemindai. `registration.update()` dipanggil
  paling sering 15 menit sekali saat tab kembali terlihat atau online, karena halaman gerbang bisa terbuka berjam-jam
  tanpa navigasi.
- `manifest.webmanifest`:
  - Isi: `id`/`start_url`/`scope` `/absensi/`, `display: standalone`, nama "Absensi QR untuk Petugas Gerbang",
    `short_name` "Absensi QR", warna `#0B1416`, ikon PNG 192 dan 512 (`any`) serta 512 `maskable`.
  - Tersaji `application/manifest+json`, karena tipe ini tidak ada di tabel MIME Go maupun image distroless.
  - Ikon digambar program kecil berbasis stdlib Go (sudut pembidik teal dan glyph QR putih, isi maskable di dalam
    lingkaran aman 40%). Ditambah `apple-touch-icon` 180 px, ikon favicon, dan meta `mobile-web-app-capable` serta
    `apple-mobile-web-app-*`.
  - Manifest, ikon, dan `sw.js` ber-URL tetap (tidak ditulis ulang ke URL berversi), karena scope worker dan
    identitas aplikasi Layar Utama bergantung pada alamatnya. Isinya tetap dihitung dalam versi.
- `overscroll-behavior-y: none` di `html, body` mencegah tarik-untuk-muat-ulang di Chrome Android.
- iOS: aplikasi Layar Utama memakai penyimpanan terpisah dari Safari. Langkah 4 "Cara memakai" meminta petugas
  memasang perangkat dari ikon Layar Utama bila memakainya. Safari menghapus penyimpanan situs yang tidak dibuka 7
  hari, jadi pemasangan sebaiknya dilakukan pada hari event.
- Header gateway (milik F2) tidak perlu diubah: `worker-src 'self'` mengizinkan `sw.js`, `manifest-src` jatuh ke
  `default-src 'self'`, dan tidak ada direktif `trusted-types` yang membatasi nama kebijakan.
- Tes:
  - Go: `TestUIServiceWorker` (versi sama dengan index, daftar tepat, semua URL di daftar tersaji 200 tanpa
    pengalihan, berkas tetap 404 di URL berversi), `TestUIManifest` (bidang manifest, ukuran PNG sesuai deklarasi,
    tautan di index), `TestUIBundleServiceWorker` (berkas tetap memengaruhi versi tetapi tidak berversi, baris
    BUNDLE wajib tepat satu, tanpa `sw.js` rute 404).
  - JS `sw.test.mjs` dengan sandbox `node:vm`, Cache API dan fetch palsu: pemasangan, gagal karena versi atau
    pengalihan, wasm opsional, aktivasi, permintaan yang tidak disentuh, navigasi offline/galat/lambat/pengalihan,
    aturan simpan aset, dan mode pesawat penuh. Tes ini dicek dengan mutasi: menghapus cek pengalihan, cek versi
    index, penggantian galat jaringan, atau aturan simpan versi lain membuat tes gagal.

## Uji peramban BL-52/BL-53

Chromium headless (Playwright) melawan router UI asli absensi yang dibangun lewat `go build -overlay` (berkas harness
di scratchpad, tidak masuk repo), dengan header CSP gateway (Trusted Types) dan API palsu. "Mode pesawat" berarti
server memutus koneksi tanpa respons. Hasil:

- Worker aktif setelah pasang. Cache shell berisi 9 berkas, cache static 4 berkas (termasuk wasm). Kunci ada di
  `localStorage`, tidak di `sessionStorage`.
- Mode pesawat lalu muat ulang: halaman terbuka dari cache dan perangkat tetap terpasang. Pindai manual tampil
  "Menunggu sinyal". Setelah muat ulang lagi, antrean tetap ada dan kartu "Pemindaian tertunda" menampilkan
  "Kode AB12-CD34". Tab ditutup lalu dibuka lagi (masih offline): perangkat dan antrean tetap ada.
- Sinyal kembali ("Kirim sekarang"): antrean terkirim dengan kunci yang sama.
- Lepas perangkat dengan antrean berisi: kunci terhapus, entri tampil "Dari pemasangan lama ... Dikirim otomatis
  setelah HP ini dipasang lagi untuk event yang sama". Pasang ulang ke event yang sama: entri terkirim dengan kunci
  baru dan `client_scan_id` sama. Pasang ke event lain: entri event lama tidak dikirim, tampil "Untuk event lain",
  dan bisa dihapus setelah konfirmasi.
- Migrasi versi lama (`sessionStorage` + antrean array milik sendiri dan yatim 1 jam): kunci pindah ke
  `localStorage`, kunci array lama hilang, kedua entri terkirim dengan id sama.
- Dua tab: perangkat yang dilepas di tab B langsung diikuti tab A (pemindai berhenti, ada pemberitahuan).
- User agent Instagram iOS dengan tautan `#t=`: peringatan tampil, tombol token menjadi "Tetap pasang di sini",
  "Salin tautan" jatuh ke kolom tautan (papan klip headless ditolak), dan token tidak ditukar. Peramban biasa: tanpa
  peringatan.
- Konsol: 0 galat JS dan 0 pelanggaran CSP/Trusted Types. Yang tercatat hanya 3 galat jaringan yang memang
  disimulasikan.
- Belum diuji: HP fisik (Android Chrome dan iPhone Safari, termasuk Layar Utama), Cloudflare asli, dan pemasangan
  worker lewat gateway asli. Ketiganya masuk gladi (BL-24); langkah ceknya ada di catatan operasi.

## Teks baru BL-52 untuk disinkronkan ke MICROCOPY §18

| Konteks | Teks |
|---|---|
| Petunjuk beranda | Perangkat tetap terpasang di HP ini walau tab ditutup, sampai masa tugas berakhir. Pemindaian yang belum terkirim ikut tersimpan dan dikirim saat halaman ini dibuka lagi. |
| Tombol | Lepas perangkat dari HP ini |
| Konfirmasi lepas | Lepas perangkat {label} dari HP ini? {n} pemindaian yang belum terkirim tetap disimpan dan dikirim setelah HP ini dipasang lagi untuk event yang sama. / ... Anda perlu kode pemasangan baru dari panitia untuk memindai lagi. |
| Setelah dilepas | Perangkat dilepas dari HP ini. Bila HP ini tidak bertugas lagi, minta panitia mencabut perangkatnya di panel. |
| Kedaluwarsa saat dibuka | Masa tugas perangkat {label} sudah berakhir. Minta panitia memasang ulang bila masih bertugas. |
| Adopsi | {n} pemindaian dari pemasangan lama akan dikirim dengan perangkat ini. |
| Pasang ulang | ... Memasang ulang akan mengganti pemasangan lama. {n} pemindaian yang belum terkirim tetap disimpan dan dikirim ulang bila event-nya sama. |
| Kartu | Pemindaian tertunda / Pemindaian berikut belum diterima server. Bila tetap tidak terkirim sampai acara selesai, laporkan kode pendeknya ke panitia untuk check-in manual di panel. |
| Petunjuk QR | Untuk pemindaian QR, kode pendek tidak tersimpan. Bila perlu check-in manual, minta kode pendek dari tiket peserta. |
| Status entri | Menunggu dikirim. / Menunggu dikirim, sudah dicoba {n} kali. / Dari pemasangan lama ({label}). Dikirim otomatis setelah HP ini dipasang lagi untuk event yang sama. / ... Untuk event lain, tidak dikirim dengan perangkat ini. / ... Dipindai lebih dari 6 jam lalu, tidak dikirim otomatis. |
| Antrean (status) | {n} menunggu dikirim, {m} dari pemasangan lama / {m} pemindaian dari pemasangan lama |
| Tombol kartu | Kirim sekarang / Hapus pemindaian lama |
| Konfirmasi hapus | Hapus {n} pemindaian dari pemasangan lama? Pemindaian ini belum diterima server dan tidak bisa dikembalikan. Pastikan kodenya sudah dilaporkan ke panitia. |
| Tab lain | Perangkat di HP ini diganti dari tab lain menjadi {label}. / Perangkat dilepas atau dicabut dari tab lain. |
| Peramban dalam aplikasi | Buka di Chrome atau Safari / Halaman ini terbuka di peramban dalam aplikasi lain. Kamera dan penyimpanan kunci perangkat bisa tidak berfungsi di sini, padahal tautan dan kode pemasangan hanya bisa dipakai sekali. Salin tautan, lalu buka di Chrome atau Safari sebelum memasang perangkat. / Salin tautan / Tetap pasang di sini / Tekan lama tautan di bawah, lalu pilih Salin. / Tautan disalin. Buka Chrome atau Safari, lalu tempel di kolom alamat. |
| Langkah 4 | Halaman ini tetap bisa dibuka tanpa sinyal setelah sekali dibuka. Bila ditambahkan ke Layar Utama di iPhone, pasang perangkat dari ikon itu karena penyimpanannya terpisah dari Safari. |

## BL-61: verifikasi offline penuh di pemindai

Masalah: tanpa sinyal, pemindai hanya bisa menyimpan "Menunggu sinyal" (belum terverifikasi), sehingga petugas harus
memilih antara meloloskan tanpa pemeriksaan atau menahan antrean.

### Paket offline (server)

- Operasi baru `GET /absensi/api/v1/scans/offline-pack`, `x-authz: device-key`, hanya untuk event perangkat itu
  (`device.event_ref`). Tidak ada parameter ID, jadi tidak ada celah IDOR. Path di bawah `/scans/` sengaja dipilih:
  gateway memblokir `^~ /absensi/api/v1/devices` dan `/passes`, sedangkan `/absensi/api/v1/scans/offline-pack` masuk
  `location /absensi/` (dibatasi zona `gw_api`). Header gateway (milik F2) tidak perlu diubah: `connect-src 'self'`.
- Isi paket (`service/offline.go`), tanpa data pribadi, tanpa `ticket_ref`, tanpa kode mentah:
  - `code_hash`: 16 hex pertama sha256(pass_code), yaitu awalan `passes.code_hash` yang sudah ada. pass_code acak 160
    bit, jadi awalan hash tidak bisa dibalik dan bukan kredensial, karena server meng-hash kode yang dikirim.
  - `short_tag`: 5 hex pertama (20 bit) sha256(`absensi-offline-v1:` + event_ref + `:` + short_code). Kode pendek hanya
    40 bit, sehingga hash utuhnya bisa dibalik dengan GPU dalam beberapa menit dan paket akan membuka semua kode pendek.
    Tag 20 bit menyisakan sekitar 2^20 kandidat per tag; menebak kode sah lewat server tetap butuh sekitar 2^20 tebakan
    per kode, padahal input manual dibatasi 10 kegagalan per menit per perangkat (BL-69). Tag tetap per event (tanpa
    garam acak per unduhan) agar unduhan berulang tidak bisa digabung untuk mempersempit kandidat.
  - Jendela berlaku dikelompokkan (`windows`, pass merujuk indeks), `status` (`active`/`used`/`revoked`; pass erased
    tidak dimuat karena tanpa kode), dan untuk pass terpakai `used_at` serta `used_by`. `used_by` diambil dari label
    perangkat (`devices.label`) atau "Panel panitia" untuk check-in manual, bukan dari `actor_label` bebas, agar paket
    tidak pernah memuat nama orang walau klien lain mengirim nama. Label perangkat sudah terlihat di pesan DUPLIKAT
    daring, jadi tidak ada data baru yang terbuka.
- `version` = 16 hex pertama sha256 isi paket tanpa `generated_at`, dikirim juga sebagai `ETag`. `If-None-Match`
  dibandingkan secara lemah (awalan `W/` diabaikan karena CDN boleh melemahkan ETag saat mengompresi). Cocok berarti 304
  tanpa body. Kebenaran tidak bergantung pada 304: bila proxy membuang ETag, klien hanya mengunduh ulang paket penuh.
- Paket tidak pernah dipotong. Event dengan lebih dari 20.000 pass dijawab 422 `OFFLINE_PACK_TOO_LARGE`, karena paket
  sebagian akan membuat tiket sah tampil "tidak ada di daftar". Batas ini `Service.OfflinePackLimit` (bawaan
  `OfflinePackMax`) agar bisa diuji.
- Batas laju `Limits.PackRate`: 4 unduhan beruntun lalu 1 per 15 detik per perangkat (429 `RATE_LIMITED` dengan
  `Retry-After`), di atas batas 3 r/s per perangkat yang sudah ada. Kueri memakai indeks `passes_event_ref_idx`
  (`event_ref, ticket_ref`) dengan `LIMIT` batas+1.
- Tidak ada migrasi dan tidak ada perubahan `POST /scans`. Keputusan "lolos offline" tidak dikirim ke server: field baru
  di body akan ditolak `DisallowUnknownFields` bila server di-rollback, dan antrean akan pindah ke daftar gagal kirim.
  Akibatnya panel inti belum bisa membedakan DUPLIKAT dari pemindaian lolos offline dengan DUPLIKAT biasa. Daftar
  konflik di HP petugas menjadi sumbernya untuk sekarang (lihat tindak lanjut).

### Pemeriksaan di HP (`core.js`, `app.js`)

- Unduhan: saat dibuka, setelah pasang, saat "Mulai memindai", saat sinyal kembali, setelah antrean terkirim, dan
  berkala tiap 3 menit, dengan jarak minimum 30 detik untuk unduhan yang tidak dipaksa. Gagal diulang dengan backoff
  30 detik sampai 5 menit (menghormati `Retry-After`); 422 terlalu besar dicoba lagi setelah 30 menit. 401 dari absensi
  memensiunkan perangkat seperti 401 di antrean (BL-32); 401 HTML proxy tidak. Paket rusak, format lain, atau milik
  event/perangkat lain ditolak utuh dan paket lama tetap dipakai.
- Penyimpanan: `ebh_absensi_offline_v1:<device_id>` (paket, `checked_at`, `offset_ms`) dan
  `ebh_absensi_offline_use_v1:<device_id>` (pemakaian lokal). Paket dan pemakaian perangkat lain dihapus saat perangkat
  berganti, dilepas, atau dicabut. Penyimpanan penuh atau diblokir: cadangan memori selama tab terbuka.
- Paket tidak dipakai bila terakhir dikonfirmasi server lebih dari 12 jam lalu, bila kosong (pass belum tersinkron dari
  core, sehingga semua tiket akan ditolak), atau bila peramban tanpa WebCrypto (`crypto.subtle` hanya ada di HTTPS atau
  localhost). Dalam semua kasus itu alur lama "Menunggu sinyal" yang berlaku. Demo lokal di `http://localhost` tetap
  konteks aman.
- Kapan diperiksa offline:
  - `navigator.onLine === false`: langsung, tanpa request.
  - Kiriman langsung tidak dijawab absensi (`retry` menurut `classifyScanResponse`: tanpa respons, timeout, halaman CDN,
    galat JSON gateway, 5xx, 429 `RATE_LIMITED`). Selama 20 detik setelahnya, pindaian berikutnya langsung diperiksa
    offline agar tiap tiket tidak menunggu timeout 5,5 detik. Jawaban absensi apa pun, baik langsung maupun dari
    antrean, atau event `online` menutup jendela itu.
  - Tidak pernah untuk jawaban absensi yang final: 429 `MANUAL_ENTRY_LOCKED` (kontrol keamanan; dari kamera tetap
    diantrekan sesuai `Retry-After`), 400/422, dan 4xx lain.
- Urutan putusan sama dengan `classify()` di server: pemakaian (lokal lalu paket), dicabut, belum dibuka, kedaluwarsa.
  - Lolos: diantrekan dengan `client_scan_id` yang sama seperti antrean biasa, dengan tanda `offline: 'lolos'` dan
    kunci pemakaian lokal. Kiriman langsung yang gagal mungkin sudah sampai ke server; replay server menjamin satu efek.
  - Menolak (sudah dipakai, dicabut, belum berlaku, kedaluwarsa, tidak ada di daftar): tampil di tempat dan tidak
    diantrekan. Peserta diarahkan ke meja panitia, yang bisa check-in manual lewat panel. Alasannya, mengantrekan
    penolakan bisa mencatat kehadiran orang yang ditolak bila paketnya basi (mis. pass baru), dan kode pendek tidak
    dikenal di antrean bisa mengunci input manual saat sinyal kembali.
  - Kode yang sama dalam 30 detik di HP yang sama tampil "Sudah tercatat" (netral, seperti `ALREADY_RECORDED`); setelah
    itu "Sudah dipakai ... di HP ini".
- Pemakaian lokal dikunci per kode: `c:<code_hash>` untuk QR, `s:<16 hex>` untuk kode pendek (hash, kode pendek tidak
  disimpan mentah). Bila tag kode pendek hanya dimiliki satu pass, `c:` pass itu ikut ditandai, sehingga tiket yang
  lolos lewat QR tidak lolos lagi lewat kode pendek di HP yang sama, dan sebaliknya. Tag yang dimiliki dua pass
  (tabrakan 20 bit) lolos bila salah satunya lolos, tetapi hanya kode itu yang ditandai. Jawaban server ikut dicatat:
  VALID dan `ALREADY_RECORDED` sebagai pemakaian HP ini, DUPLIKAT sebagai pemakaian perangkat lain. Pindaian lolos
  offline yang ditolak server selain DUPLIKAT menghapus tandanya, karena pass itu ternyata tidak terpakai.
- Kode pendek tidak dikenal yang diketik offline dihitung seperti di server (10 per menit). Kegagalan ke-11 menampilkan
  layar kunci input manual yang sama (BL-69).
- Jam: `offset_ms` = `generated_at` paket dikurangi jam HP saat paket diterima, dipakai hanya bila selisihnya minimal 1
  menit (di bawah itu dianggap derau jaringan; timeout unduhan 20 detik). Jam terkoreksi dipakai untuk jendela berlaku
  offline, jendela 30 detik, dan `scanned_at` semua pindaian baru, agar putusan HP dan `EffectiveTime` server memakai jam
  yang sama. Untuk HP dengan jam yang benar (hampir semua), perilaku daring tidak berubah.

### Tampilan

- "Lolos offline" punya warna sendiri `--sc-offline: #155E63` (teks putih 7,46:1; terhadap chrome 2,50:1, sama seperti
  VALID dan DITOLAK yang aman karena panel hasil menutupi seluruh layar) dan ikon centang dalam lingkaran putus-putus.
  Judulnya tidak pernah "Valid" (PLAN §4d, MASTER §11). Layar menutup sendiri setelah 2 detik (VALID 1,5 detik) agar
  antrean gerbang tetap jalan saat aula tanpa sinyal, dan boleh diketuk untuk menutup lebih cepat. Nada 587 lalu 784 Hz
  triangle: tetap terdengar "diterima", tetapi lebih rendah dan lembut dari VALID (880/1320 Hz sinus). Getar 80-60-80 ms.
- Semua putusan offline menambah "diperiksa offline" di baris meta, termasuk penolakan.
- Beranda: baris status "Daftar offline" (`N tiket, diperbarui HH.MM WIB`; peringatan bila lebih dari 30 menit, kosong,
  atau belum diunduh) dan kartu "Hasil sinkron offline perlu dicek" (tepi merah seperti gagal kirim, tombol "Hapus
  daftar" dengan konfirmasi, disimpan di `ebh_absensi_conflicts_v1`, kode QR hanya 4 karakter terakhir). Kartu
  "Pemindaian tertunda" menandai entri "Lolos offline, menunggu dikirim", dan daftar gagal kirim menambah "Peserta sudah
  lolos offline, tetapi kehadirannya belum tercatat di server" bila entri seperti itu tidak pernah diterima.
- Duplikat lintas perangkat: HP yang menyinkron belakangan mendapat DUPLIKAT dengan `first_used_device_label` perangkat
  lain. Kartu menampilkan "Duplikat lintas perangkat: tiket sudah dipakai pukul HH.MM WIB di {label}". Toast setelah
  sinkron mendahulukan konflik, lalu gagal kirim, lalu jumlah terkirim.
- Langkah 5 baru di "Cara memakai" menjelaskan daftar offline.

### Tes

- Go unit (`offline_test.go`): vektor hash bersama dengan tes JS (`b93d45a3e2f3a36c`, `a8bdb`), penyusunan paket
  (jendela dikelompokkan, label panel, erased dan baris rusak dibuang, tanpa kode mentah atau `ticket_ref` di JSON,
  awalan hash tepat 64 bit, versi deterministik yang berubah saat pass dipakai, array kosong bukan null).
- Go integrasi (`offline_integration_test.go`, testcontainers): hanya event perangkat, erased dan event lain tidak
  dimuat, `used_by` perangkat dan panel, hash dihitung ulang di tes, ETag dan 304 (kuat, lemah, daftar), versi berubah
  setelah pemindaian, 401 tanpa kunci dan perangkat dicabut, 422 terlalu besar tanpa paket sebagian, batas laju per
  perangkat yang tidak mengganggu pemindaian. Seluruh suite integrasi absensi lulus.
- JS (`offline.test.mjs`, 18 tes): hash, validasi paket gagal tertutup, semua cabang putusan termasuk batas jendela dan
  tag ganda, pemakaian lokal lintas QR dan kode pendek, tampilan (tanpa Valid dan tanpa dash), penyimpanan (umur, 304,
  pangkas, penyimpanan diblokir), koreksi jam, klasifikasi respons unduhan dan backoff, kunci manual offline, status
  beranda, simulasi dua HP yang meloloskan tiket sama lalu sinkron (HP kedua melihat duplikat lintas perangkat), kartu
  tertunda dan gagal kirim, nada, dan aset.

### Uji peramban

Chromium headless (Playwright dari cache lokal, tanpa unduhan) melawan router UI asli absensi yang dibangun lewat
`go build -overlay` dengan API palsu (berkas harness di scratchpad, tidak masuk repo), header CSP gateway (Trusted Types):

- Pasang, lalu paket terunduh: "3 tiket, diperbarui 13.48 WIB". localStorage tidak memuat kode mentah.
- API diputus tanpa respons: kode valid tampil "Lolos offline" (teal) dengan meta "diperiksa offline". Kode sama lagi
  "Sudah tercatat", kode tidak dikenal "Tidak ada di daftar", pass dicabut "Ditolak". Pass yang dipakai Gerbang A saat
  HP ini offline tetap "Lolos offline" (belum mungkin diketahui).
- Sinyal kembali ("Kirim sekarang"): satu VALID, satu DUPLIKAT; kartu menampilkan "Duplikat lintas perangkat: tiket sudah
  dipakai pukul 13.47 WIB di Gerbang A. Perangkat: Gerbang B.", toast konflik tampil, dan antrean kosong.
- `navigator.onLine` false lalu muat ulang: halaman dari service worker, paket tetap terbaca, dan pass duplikat tadi
  tampil "Sudah dipakai pukul 13.47 WIB di Gerbang A" dari pemakaian lokal.
- Konsol: 0 galat JS dan 0 pelanggaran CSP/Trusted Types (hanya galat jaringan yang disimulasikan).
- Belum diuji: HP fisik, kamera (jalur QR diuji di unit test lewat hash yang sama), dan Cloudflare asli. Ketiganya masuk
  gladi BL-24: dua HP, mode pesawat, tiket yang sama di keduanya, lalu sambungkan lagi.

### Tindak lanjut di luar wilayah jalur ini

- Panel inti (opsional, perlu perubahan kontrak terkoordinasi): field opsional di `POST /scans` dan kolom `scans` agar
  DUPLIKAT dari pemindaian lolos offline (peserta sudah masuk) bisa dibedakan dari DUPLIKAT biasa (peserta ditolak).
- `docs/design/MASTER.md` §11: tambahkan `--sc-offline` `#155E63` (7,46:1). MICROCOPY §18: teks di bawah.
- CI belum menjalankan `node --test absensi/web/tests/*.test.mjs`.

## Teks baru BL-61 untuk disinkronkan ke MICROCOPY §18

| Konteks | Teks |
|---|---|
| Lolos offline | Lolos offline / Tiket cocok dengan daftar offline di HP ini. Silakan masuk. Pemindaian dikirim ke server saat sinyal kembali. |
| Baru saja lolos | Sudah tercatat / Tiket ini baru saja lolos di HP ini. Tidak perlu memindai ulang. |
| Sudah dipakai (offline) | Sudah dipakai / Sudah lolos pukul {jam} WIB di HP ini. / Sudah dipakai pukul {jam} WIB di {label}. / Tiket ini sudah dipakai sebelumnya. |
| Dicabut (offline) | Ditolak / Tiket ini sudah dicabut. Arahkan ke meja panitia. |
| Jendela (offline) | Belum berlaku / Tiket baru berlaku mulai {tanggal jam} WIB. ; Kedaluwarsa / Masa berlaku tiket berakhir {tanggal jam} WIB. Arahkan ke meja panitia. |
| Tidak ada di paket | Tidak ada di daftar / Kode ini tidak ada di daftar offline HP ini (diperbarui {tanggal jam} WIB). Arahkan ke meja panitia untuk dicek. |
| Meta hasil | ..., diperiksa offline |
| Status beranda | Daftar offline: {n} tiket, diperbarui {jam} WIB / Belum ada tiket, diperbarui {jam} WIB / Mengunduh / Belum diunduh / Event terlalu besar, hanya daring / Tidak didukung peramban ini / Belum ada |
| Kartu hasil sinkron | Hasil sinkron offline perlu dicek / Peserta berikut sudah masuk dengan status lolos offline, tetapi server menolak pemindaiannya setelah sinyal kembali, misalnya karena tiketnya sudah dipakai di perangkat lain. Laporkan ke panitia. / Hapus daftar |
| Baris hasil sinkron | {kode}, lolos offline {tanggal jam} WIB / Duplikat lintas perangkat: tiket sudah dipakai pukul {jam} WIB di {label}. / Tiket ini ternyata sudah dipakai sebelumnya pukul {jam} WIB. / Ditolak server: tiket sudah dicabut. (dan alasan lain) / Perangkat: {label}. |
| Konfirmasi hapus | Hapus daftar hasil sinkron offline dari HP ini? Pastikan daftarnya sudah dilaporkan ke panitia. |
| Toast sinkron | {n} pemindaian yang lolos offline ditolak server, misalnya duplikat lintas perangkat. Lihat daftarnya di beranda, lalu laporkan ke panitia. |
| Kartu tertunda | Lolos offline, menunggu dikirim. / Lolos offline, menunggu dikirim, sudah dicoba {n} kali. |
| Gagal kirim | Peserta sudah lolos offline, tetapi kehadirannya belum tercatat di server. |
| Langkah 5 | Selagi ada sinyal, HP ini mengunduh daftar tiket event. Tanpa sinyal, QR tiket yang cocok tampil Lolos offline dan dikirim ke server saat sinyal kembali. Kode pendek perlu sinyal; tanpa sinyal minta QR tiket. Tiket yang tidak ada di daftar diarahkan ke meja panitia. |
| Kode pendek offline | Minta QR tiket / Kode pendek tidak bisa dipastikan tanpa sinyal. Pindai QR tiket peserta, atau arahkan ke meja panitia. |
| 429 paket | Daftar offline baru saja diunduh. Tunggu sebentar lalu coba lagi. |
| 422 paket | Event ini memiliki lebih dari {n} tiket, jadi daftar offline tidak dibuat. Pemindai tetap memeriksa tiket lewat server. |

## BL-61 revisi: kode pendek tidak pernah lolos offline (temuan reviewer)

- Temuan valid. Paket hanya memuat tag 20 bit per kode pendek, jadi kode karangan atau salah ketik cocok dengan tag
  pass aktif dengan peluang sekitar A/2^20 per kode (A = pass aktif): sekitar 0,19% untuk 2.000 pass dan 1,9% untuk
  20.000 pass (rata-rata sekitar 53 percobaan). Sebelumnya cocok tag langsung tampil "Lolos offline", dan pembatas
  offline hanya berlaku untuk input yang diketik, padahal QR berisi 8 karakter Crockford juga dikirim sebagai
  `short_code`. Penolakan baru terlihat saat sinkron, setelah orangnya masuk.
- Keputusan: `offlineVerdict` mengembalikan `short_check` (bukan `lolos`) bila kode pendek cocok dengan pass aktif.
  Layarnya netral "Minta QR tiket", tidak diantrekan, dan tidak menandai pemakaian lokal. Hanya QR (awalan hash 64 bit,
  peluang tabrakan diabaikan) yang bisa lolos offline. Kode pendek tetap dicek penuh oleh server selagi ada sinyal,
  dan peserta tanpa QR diarahkan ke meja panitia (check-in manual lewat panel).
- Tag tidak diperlebar: tag yang lebih panjang mempercepat pembalikan kode pendek 40 bit dari paket (lihat bagian
  isi paket di atas), sedangkan manfaatnya hilang karena kode pendek tidak lagi meloloskan siapa pun offline.
- Penolakan offline untuk kode pendek (dicabut, di luar jendela, sudah dipakai) tetap tampil karena gagal-tertutup.
- Pembatas offline (`FailureWindow` 10 per menit) kini berlaku untuk setiap `short_code`, diketik maupun dari kamera,
  sama dengan kunci `ManualFailures` server; kode pendek tidak dikenal dari sumber mana pun dihitung sebagai kegagalan.
  Saat terkunci, input manual menampilkan layar kunci dan kamera menampilkan "Minta QR tiket". Pembatas tetap di
  memori (tidak di `localStorage`): setelah revisi ini, menebak kode pendek offline tidak bisa meloloskan siapa pun,
  sehingga reset saat muat ulang hanya membuka kembali pengecekan keberadaan tag, bukan jalan masuk.
- Tes: `web/tests/offline.test.mjs` mencari kode karangan yang tagnya benar-benar bertabrakan dengan pass aktif dan
  memastikan putusannya `short_check` dengan tampilan netral, sementara QR tiket yang sama tetap lolos.
