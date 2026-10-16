# Keputusan agen B2: UI pemindai petugas gerbang (§4d bagian UI)

Lingkup: `absensi/web/**` saja (go:embed M0 tidak diubah, tanpa kode Go). Tanpa commit.

## Berkas
- `static/index.html`: satu halaman untuk `/absensi/` dan `/absensi/pasang` (router M0 menyajikan index.html yang sama). Judul `<title>` dan `lang="id"` dipertahankan (dicek `TestUI`).
- `static/app.css`: palet scanner MASTER §11 (chrome `#0B1416`, VALID `#2F6B0A`, SUDAH DIPAKAI `#FFC21A`/teks `#141100`, DITOLAK `#A8201A`, MENUNGGU SINYAL `#3E5468`, netral `#33464B`, ring `#7FD3DF`). Font Atkinson Hyperlegible Next 400/700 woff2 di-host sendiri.
- `static/js/core.js`: logika murni (normalisasi Crockford, klasifikasi isi QR, mesin status, antrean, backoff+jitter, Retry-After, jam WIB, pemetaan hasil ke MICROCOPY §18). `static/js/app.js`: DOM, kamera, decoder, API.
- `static/vendor/`: `barcode-detector-3.2.2/ponyfill.js` (build IIFE dari `npm pack`), `zxing-wasm-3.1.3/zxing_reader.wasm`, LICENSE MIT keduanya, lisensi Apache-2.0 zxing-cpp, `NOTICE.txt` (sha256 tarball dan wasm; sha256 wasm sama dengan `ZXING_WASM_SHA256` di ponyfill).
- `tests/core.test.mjs`: uji unit Node (`node --test absensi/web/tests/*.test.mjs`), di luar `static/` agar tidak ikut di-embed.

## Keputusan
1. ES module + satu skrip IIFE vendor yang dimuat statis (`defer`), tanpa skrip/gaya inline, tanpa `innerHTML`: lolos CSP gateway `/absensi/` termasuk `require-trusted-types-for 'script'` (diuji dengan CSP versi enforce, nol pelanggaran). Ponyfill tidak dimuat dinamis karena `script.src` adalah sink Trusted Types.
2. Decoder: `BarcodeDetector` native hanya bila `getSupportedFormats()` memuat `qr_code`; selain itu `prepareZXingModule({overrides:{locateFile}, fireImmediately:true})` menunjuk `/absensi/vendor/zxing-wasm-3.1.3/`. Beranda (cek perangkat) langsung menyiapkan decoder agar wasm sudah terunduh sebelum gerbang dibuka. Parameter `?decoder=zxing` memaksa ponyfill untuk uji.
3. Tautan `/absensi/pasang#t=<token>` tidak ditukar otomatis saat halaman dimuat; petugas mengetuk "Pasang perangkat" (token sekali pakai tidak terbakar oleh pratinjau atau pemindai tautan). Sukses: device key di `sessionStorage`, fragmen dibuang (`replaceState` ke `/absensi/`). Galat final membuang token dan menampilkan form kode 8 karakter.
4. Isi QR: bila berupa kode pendek 8 karakter (setelah normalisasi Crockford) dikirim sebagai `short_code`; selain itu dikirim apa adanya (hanya di-trim) sebagai `code` bila 16 sampai 128 karakter ASCII cetak tanpa spasi, sama dengan `codes.ValidPassCode` absensi yang meng-hash string mentah (normalisasi huruf pada kode penuh justru bisa merusak hash). Di luar itu INVALID_FORMAT lokal tanpa request. Input manual selalu `short_code`.
5. Kode sama dalam 10 dtk sejak dikirim: tidak dikirim ulang, toast netral (dibatasi sekali per 2,5 dtk). Kode yang masih di antrean: tampilkan status "Menunggu sinyal" yang ada, tanpa kiriman baru.
6. Timeout 5,5 dtk (AbortController). Boleh diulang: timeout, galat jaringan, 408, 425, 429 dari kamera, 5xx, dan 2xx tanpa body sah (aman karena server dedupe `client_scan_id`). Bila `navigator.onLine === false`, langsung masuk antrean tanpa menunggu timeout. Antrean `localStorage` per perangkat (`ebh_absensi_queue_v1:<device_id>`), dikirim berurutan FIFO dengan id sama, backoff 2 dtk x 2^n maks 60 dtk dengan jitter, menghormati Retry-After, dipicu event `online`, `visibilitychange`, dan timer. Jeda 350 ms antar kiriman (batas 3 r/s). 4xx final dibuang dengan toast.
7. 429 untuk kiriman `short_code` dianggap kunci input manual gagal (scan.rateLimited), tombol periksa dinonaktifkan selama Retry-After (bawaan 60 dtk); tidak masuk antrean.
8. 401 pada `/scans` = perangkat tidak aktif: kunci dihapus dari sessionStorage, layar sesuai kode (`DEVICE_REVOKED` "Perangkat dicabut", `DEVICE_EXPIRED` "Masa tugas berakhir", `DEVICE_KEY_INVALID` "Perangkat tidak dikenal") lalu beranda. Antrean perangkat itu tetap disimpan tetapi tidak bisa dikirim. Galat enroll 401/409/410/429 memakai `detail` server bila ada (mis. token sudah dipakai).
9. Layar hasil menutupi viewport, ikon + judul (sentence case di DOM, kapital lewat CSS) + detail + jam WIB. VALID tertutup sendiri 1,5 dtk (ketuk untuk lebih cepat); hasil lain dan MENUNGGU SINYAL harus diketuk. Overlay "Memeriksa tiket" baru muncul bila respons lebih dari 300 ms. Live region persisten `aria-live="assertive"` membacakan judul + detail; tampilan di belakang overlay diberi `inert`.
10. Detail DUPLIKAT memakai templat MICROCOPY dari `first_used_at` + `first_used_device_label`; BELUM_DIBUKA/KEDALUWARSA memakai `message` server (ScanResult tidak memuat jendela pass). Teks enroll untuk kode salah: "Kode pemasangan salah atau kedaluwarsa..." (MICROCOPY hanya punya varian kedaluwarsa).
11. Kamera: `getUserMedia` facingMode `ideal: environment` 1280x720, `<video playsinline muted autoplay>`, dinyalakan ulang bila track `ended` (maks 3 kali, lalu instruksi), dicek ulang saat halaman terlihat. Wake Lock diminta saat masuk pemindai dan saat halaman terlihat lagi, dilepas saat selesai. Izin ditolak: instruksi langkah Chrome/Safari + tombol Coba lagi + input manual. Konteks tidak aman: pesan HTTPS.
12. Riwayat: masuk pemindai menambah entri `#pindai`, tombol kembali Android menutup kamera. `beforeunload` memperingatkan bila antrean belum kosong (kunci perangkat hilang bila tab ditutup).
13. Font Atkinson Hyperlegible Next diambil dari `@fontsource/atkinson-hyperlegible-next@5.2.7` (subset latin 400/700, OFL).

## Catatan uji manual (Chrome lokal, 17 Okt 2026)
Server mock Node di scratchpad (bukan repo) menyajikan `static/` di `/absensi/` dengan CSP gateway versi enforce, plus mock `devices/enroll` dan `scans` (replay per `client_scan_id`, mode hang, 401, 429). Kamera dipalsukan dengan `canvas.captureStream()` berisi QR yang dibangkitkan `boombuler/barcode`. Viewport 390x844 mobile.
- Enroll kode: validasi panjang, normalisasi `k7q2 9mx` menjadi `K7Q2-9MX`, kode salah memberi pesan 401. Enroll tautan `#t=`: ketuk, sukses, URL bersih, status perangkat terisi, bertahan setelah reload.
- Kamera native: VALID tampil lalu tertutup 1,5 dtk, QR yang sama masih di bingkai memicu toast netral, hanya 1 request. DUPLIKAT kuning harus diketuk, fokus ke tombol. QR URL dikirim mentah sebagai `code` dan dijawab TIDAK_DIKENAL; isi di luar aturan ValidPassCode menjadi "Format salah" tanpa request.
- Sinyal hilang (mock hang): timeout 5,5 dtk, layar MENUNGGU SINYAL biru-abu, lencana "1 pemindaian menunggu sinyal"; setelah pulih terkirim ulang dengan `client_scan_id` yang sama, antrean kosong, toast terkirim. `navigator.onLine=false`: langsung antre (153 ms), event `online` langsung mengirim.
- Manual: huruf U ditolak dengan pesan, `v0lo-2345` dikirim `V0102345`, meta "input manual". 429 mengunci tombol dengan hitung mundur, bertahan saat sheet dibuka ulang. Dari beranda, setelah hasil kembali ke form manual.
- Perangkat dicabut (401): layar "Perangkat dicabut", kembali ke beranda dengan form pasang, sessionStorage kosong.
- Izin kamera ditolak: panel instruksi + Coba lagi; input manual saat kamera ditolak kembali ke form setelah hasil.
- Track kamera `ended`: getUserMedia dipanggil ulang, pemindaian lanjut. Tombol Selesai dan tombol kembali mematikan track kamera.
- Ponyfill (`?decoder=zxing`): wasm dimuat dari `/absensi/vendor/zxing-wasm-3.1.3/`, status "Siap (zxing-wasm 3.1.3)", QR terbaca kurang dari 0,4 dtk.
- Konsol: nol galat dan nol pelanggaran CSP di semua alur.
- Belum diuji: HP fisik (iPhone/Android), Wake Lock nyata, performa ponyfill di HP kelas bawah, backend absensi asli dengan DB (kontrak diselaraskan dengan kode B1: `ScanInput`, `codes.ValidPassCode`, galat `ENROLL_*` dan `DEVICE_*`).

## Uji otomatis
- `node --test absensi/web/tests/*.test.mjs`: 20 tes (normalisasi Crockford, format input, klasifikasi QR, UUID, status retry, backoff, Retry-After, jam WIB, pemetaan hasil, offline tidak pernah VALID, penjaga 10 dtk, mesin status, antrean termasuk storage rusak/melempar galat, aturan aset tanpa em-dash/innerHTML/CDN/inline, hash wasm vendor).
- `go test ./internal/httpapi/...` di `absensi/` tetap lulus (judul, lang, tanpa dash, aset).
