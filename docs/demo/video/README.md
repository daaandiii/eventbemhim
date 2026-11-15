# Segmen motion graphic video demo

Segmen animasi dari kode untuk video demo EventBEMHIM (Kelompok 3, MK Arsitektur dan Integrasi Sistem). Inti video tetap rekaman layar aplikasi nyata; berkas di sini hanya pembuka, diagram arsitektur, kartu bab, dan penutup.

## Isi

| Berkas | Fungsi |
|---|---|
| `index.html` | panggung 1920x1080, token warna arah B, @font-face Bricolage Grotesque, Plus Jakarta Sans, JetBrains Mono dari `web/node_modules/@fontsource` |
| `comp.js` | semua segmen; setiap frame fungsi murni dari waktu lewat `window.seek(t)` (`?seg=pembuka`, `arsitektur`, `bab1`..`bab5`, `penutup`) |
| `lib/motion.js` | pegas closed-form, hash berbenih, shake, punch, ekstrusi teks, core-shadow SVG |
| `render.mjs` | server http lokal + Playwright (Chrome sistem, cadangan Chromium di cache) + ffmpeg |
| `audio.py` | musik latar dan SFX sintetis (numpy saja) dari daftar cue tiap segmen |

## Render ulang

```bash
node docs/demo/video/render.mjs                    # semua segmen
node docs/demo/video/render.mjs pembuka bab3       # segmen tertentu
node docs/demo/video/render.mjs --sheet arsitektur # contact sheet saja
node docs/demo/video/render.mjs --no-music         # hanya SFX, tanpa musik
node docs/demo/video/render.mjs --silent           # tanpa audio
```

Hasil di `artifacts/video/` (gitignored):

- `<seg>.mp4`: H.264 High yuv420p CRF 18, AAC 192k, `+faststart` (untuk disunting/diunggah)
- `master/<seg>_master.mov`: H.264 High 4:4:4 CRF 12 + PCM 24-bit (master)
- `audio/<seg>.{music,sfx,mix,norm}.wav`: stem musik dan SFX terpisah agar bisa dicampur ulang; `norm` sudah loudnorm -14 LUFS (dua tahap, TP -1 dB)
- `sheet/<seg>.png`: contact sheet satu frame per beat

## Catatan

- Segmen diawali dan diakhiri panel ink penuh (transisi diagonal), jadi aman disambung potong langsung dengan rekaman layar.
- Bagian "masalah" di pembuka sengaja dibuat 12 fps bertahap dengan grain lebih kasar sebagai kontras terhadap bagian solusi yang halus.
- Teks karangan (bisa diganti di `comp.js`): label rasa sakit di kartu masalah, kalimat "Bagaimana jika semua langkah itu terhubung dalam satu alur?", subjudul kartu bab, deskripsi 12 langkah diagram, dan tiga poin ringkasan penutup.

## Video demo final (rekaman nyata + motion)

Video final `artifacts/video/Demo_Kelompok3_EventBEMHIM.mp4` (gitignored) dirakit dari segmen motion di atas dan rekaman layar aplikasi NYATA pada stack lokal `http://127.0.0.1:3017` (Tripay mode sandbox). Urutan: pembuka, arsitektur, lalu bab1 + rekaman 01 sampai bab5 + rekaman 05, penutup. Target 4:15 sampai 4:45, batas dosen 5 menit.

| Berkas | Fungsi |
|---|---|
| `record-demo.mjs` | merekam alur demo lewat Playwright (Chrome sistem, `channel: 'chrome'`): CDP `Page.startScreencast` JPEG, cap waktu jam dinding, kursor tiruan dan ketikan berjeda; menulis `timeline.json` (interval terpakai, caption, overlay, cue klik) |
| `assemble.mjs` | merender caption lower-third, chip "Rekaman nyata", kartu terminal tripaysim, kartu PDF sertifikat, layar terbelah pemindai + panel; musik latar dari `audio.py`; menyambung semua bagian, loudnorm -14 LUFS, encode 2-pass ~8 Mbps, contact sheet |

```bash
make demo-reset DEMO_MODE=true CONFIRM=$(hostname -s)   # data segar (destruktif, mesin demo saja)
node docs/demo/video/record-demo.mjs --shots             # +/- 4 menit, keluaran artifacts/video/rec/run/
node docs/demo/video/assemble.mjs                        # --draft untuk cepat; contact sheet di artifacts/video/sheet/final_*.png
```

Alur yang direkam (semua lewat UI, kecuali yang ditandai):

1. Daftar dan bayar: peserta (sudah login sebelum rekaman, form login tidak terekam) membuka Event A, mencentang persetujuan PDP, memilih QRIS, mencentang S&K, membuat transaksi Tripay sandbox. Callback PAID dikirim `tripaysim` (biner dibangun ke `artifacts/video/rec/bin/`, HMAC asli dengan kunci sandbox dari `.env`, tidak dicetak); status berubah lewat SSE. Keluaran tripaysim yang tampil disamarkan (`EBH-****`).
2. Tiket terbit: tiket QR + kode pendek, riwayat aktivitas.
3. Scan QR di gerbang: perangkat gerbang baru dibuat di panel (tidak terekam), pemindai `/absensi/` berjalan di Chrome kedua dengan kamera palsu `--use-file-for-fake-video-capture` berisi Y4M yang dibuat dari PNG QR tiket asli. VALID (bingkai beku 2,2 dtk karena layar VALID menutup sendiri 1,5 dtk), kartu "Hadir sekarang" panel naik langsung, pindai ulang setelah jeda >30 dtk (dipotong) menjadi SUDAH DIPAKAI.
4. Hadir dan sertifikat: tutup event dengan konfirmasi, daftar sertifikat terbit (jeda tunggu worker dipotong), peserta mengunduh PDF (ditampilkan sebagai kartu gambar hasil `pdftoppm`), verifikasi `/verify/<kode>`.
5. View 360 dan audit trail: view 360 dengan badge sistem sumber, ledger keuangan event, verifikasi rantai audit HMAC (admin), panel Integrasi dan isi pesan DLQ (disamarkan).

Catatan kejujuran yang tampil sebagai caption: callback disimulasikan dengan tripaysim (HMAC asli, mode sandbox) dan kamera HP disimulasikan dengan berkas video berisi QR tiket asli. Bagian yang menunggu (worker, jendela pindai ulang) dipotong; tidak ada layar yang dibuat-buat.

Catatan teknis: screencast CDP mengabaikan emulasi `deviceScaleFactor`, jadi Chrome dijalankan dengan `--force-device-scale-factor` (viewport 1440x810 CSS menghasilkan bingkai 1920x1080). Sandi akun demo hanya dibaca dari `.env` di dalam proses; email admin tidak pernah diketik di layar.

## Versi 2: papercut + narasi

`node docs/demo/video/assemble.mjs --pc` merakit `Demo_Kelompok3_EventBEMHIM_v2.mp4`: segmen motion diganti segmen papercut (`docs/demo/papercut`, lihat README di sana) dan narasi suara ditaruh per baris pada detik caption rekamannya; musik diredam di bawah suara (sidechain). Rekaman layar s1 sampai s5 sama dengan versi pertama.
