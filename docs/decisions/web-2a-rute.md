# Keputusan agen web-2a rute-konten-bundel (2026-10-17)

Wilayah: `web/src/router.tsx`, `web/src/pages/Syarat.tsx`, `web/src/pages/KebijakanRefund.tsx`, `web/src/copy/syarat.ts`, `web/src/config.ts` (konstanta), `web/index.html`, `web/public/**`, `web/vite.config.ts`, `web/scripts/check-bundle.mjs`, `web/package.json` (hanya `scripts`), tes baru `web/src/router.test.tsx` dan `web/src/pages/syarat.test.tsx`. Tanpa commit, tanpa docker, tanpa port 3017, `graphify update` tidak dijalankan. `RootLayout.tsx`, `EventDetail.tsx`, dan `copy/id.ts` tidak disentuh.

## BL-07: /syarat dan /kebijakan-refund

- **Teks kedua halaman adalah DRAF yang perlu ditinjau user (BL-23)** sebelum dianggap final. Teks ada di `web/src/copy/syarat.ts` (satu modul untuk kedua halaman). Kebijakan refund mengikuti keputusan user 17-10 di `docs/DECISIONS.md`.
- `web/src/config.ts`: `TERMS_VERSION = "1.0"`, `TERMS_EFFECTIVE = "2026-10-17"` (ekspor bernama). Kedua halaman menampilkan "Versi 1.0, berlaku sejak Sabtu, 17 Oktober 2026." di pita teal. Bila teks diubah setelah ditinjau, naikkan `TERMS_VERSION` dan tanggalnya.
- Tata letak sama dengan `/privasi` arah B: pita teal (h1, ringkasan, versi), isi dalam satu kartu putih yang menumpang pita, tiap bagian `<section aria-labelledby>` dengan h2. Kerangka `TermsDocument`, `TermsSectionBlock`, dan `TermsList` diekspor dari `Syarat.tsx` dan dipakai ulang `KebijakanRefund.tsx`. Tiga pengecualian refund tampil sebagai kartu (h3, ikon dekoratif `aria-hidden`). Tautan antardokumen ditulis `{tautan}` di salinan dan dirender sebagai `Link` teal bergaris bawah.
- Judul h1 "Syarat dan Ketentuan" (baku); label footer buatan agen lain "Syarat & Ketentuan". Keduanya menuju `/syarat`, boleh diselaraskan nanti.
- Isi sengaja hanya menyebut perilaku sistem saat ini, tanpa tenggat atau nominal pengembalian:
  - Pembatalan pendaftaran belum dibayar ditulis "boleh dibatalkan sendiri", **bukan "kapan saja"**, karena backend menolak pembatalan selama ada kode pembayaran aktif (`PAYMENT_IN_PROGRESS`, `registration.go` cancel). Halaman refund menjelaskan: tunggu kode kedaluwarsa, lalu batalkan. Pendaftaran gratis dapat dibatalkan sebelum event dimulai (perilaku backend yang sama).
  - Keputusan pengecualian ditulis "dikembalikan di luar sistem atau tidak dikembalikan, disertai alasan" sesuai keputusan user. Panel saat ini baru punya "Tandai sudah dikembalikan" dengan catatan wajib; status "tidak dikembalikan + alasan" bergantung pada alur refund backend baru.
  - "Kontak panitia di halaman event" bergantung pada BL-29 dan "perubahan jadwal/lokasi diberitahukan lewat email" bergantung pada BL-42. Keduanya ditulis sesuai tugas; pastikan sudah live sebelum S&K difinalkan.
  - Butir biaya kasir gerai ritel ditambahkan agar selaras dengan `pay.retail.cashierFee` (agen checkout).
- Tindak lanjut di luar wilayah: (1) daftarkan `web/src/copy/syarat.ts` sebagai modul salinan di `docs/design/MICROCOPY.md` (aturan MASTER §12 butir 12); (2) `journey.expired_refund.help` di `copy/id.ts` masih berbunyi "Panitia akan mengembalikan dana Anda", bertentangan dengan kebijakan (keputusan manual). Usul: "Pembayaran Anda tercatat, tetapi kursi sudah habis. Panitia akan menghubungi Anda tentang pengembalian dana."

## BL-67: robots.txt, ikon, og, twitter

- `web/public/robots.txt`: `Allow: /` dan `/events`; `Disallow: /app`, `/panel`, `/admin`, `/absensi`, `/api`. Tambahan: `Disallow: /verify/` karena halaman verifikasi sertifikat memuat nama penerima (PDP), dan `Allow: /apple-touch-icon.png` karena awalan `/app` ikut mencocokkannya (aturan terpanjang menang, RFC 9309).
- Ikon dari `public/brand/unipi.png` asli (825 px, 180.917 B), diubah ukurannya dengan `sips -z`, lalu ditulis ulang dengan skrip Node sekali pakai di scratchpad (filter PNG per baris terbaik, deflate level 9, metadata dibuang; alfa diratakan ke putih untuk ikon iOS dan og):
  - `public/brand/unipi.png` diganti versi 120 x 120 (18.876 B, di bawah 20 KB) untuk logo header/footer (tampil 34 dan 38 px, cukup sampai DPR 3). `Logo.tsx` tidak diubah karena path tetap. Berkas asli 825 px masih ada di `backend/internal/certificate/assets/unipi.png` (identik) dan riwayat git.
  - `public/brand/favicon-32x32.png` (2.618 B), `public/favicon.ico` 32 px (4.414 B, dari `sips -s format ico`, agar `/favicon.ico` tidak lagi dijawab index.html), `public/apple-touch-icon.png` 180 x 180 latar putih (24.416 B), `public/brand/unipi-og.png` 600 x 600 latar putih (116.925 B).
- `index.html`: `link rel=icon` 32 px, `apple-touch-icon`, `og:site_name`, `og:url`, `og:image` absolut beserta type, ukuran, dan alt, serta `twitter:card=summary` (gambar persegi). URL absolut diisi plugin `ebh-public-base-url` di `vite.config.ts` yang mengganti `%PUBLIC_BASE_URL%` saat dev dan build: bawaan `https://bemhim.dandi.biz.id`, bisa ditimpa variabel build `VITE_PUBLIC_BASE_URL` (http/https saja, garis miring penutup dibuang, nilai tidak valid menggagalkan build). Belum ada variabel domain lain di web, jadi tidak ada yang dipakai ulang.
- Catatan og:url: SPA hanya punya satu index.html, jadi og:url selalu beranda. Facebook memperlakukan og:url sebagai URL kanonik, sehingga tautan event yang dibagikan di Facebook bisa diarahkan ke beranda (WhatsApp dan Telegram tidak terpengaruh). Bila ini mengganggu, orkestrator dapat menyuntik og:url per path di `web/nginx.conf`, misalnya `sub_filter 'og:url" content="https://bemhim.dandi.biz.id/"' 'og:url" content="https://$host$uri"';`.
- Untuk menimpa domain di image Docker perlu `ARG/ENV VITE_PUBLIC_BASE_URL` di `web/Dockerfile` dan build arg di compose (berkas orkestrator). Tanpa itu bawaan yang dipakai.

## BL-82: lazy-load dan anggaran bundle

- `router.tsx`: halaman auth (login, register, verifikasi email, lupa dan atur ulang sandi) serta halaman dokumen (`/privasi`, `/syarat`, `/kebijakan-refund`) kini `React.lazy`. Beranda, daftar dan detail event, `/verify/:code` (halaman pendaratan dari QR sertifikat), dan 404 tetap di bundle awal agar tidak ada air terjun chunk di halaman pendaratan.
- Fallback ringan dan aksesibel tanpa animasi: `AuthFallback` (kerangka kartu tiket seukuran AuthCard) dan `DocFallback` (pita teal dan kartu putih), keduanya berisi `role="status"` "Memuat halaman…". Area `/app`, panel, dan admin tetap memakai `PageLoading`.
- Setiap elemen rute lazy diberi `key` unik. React Router tidak memberi key per rute, sehingga tanpa key batas Suspense dipakai ulang antar-rute dan, karena navigasi dibungkus `startTransition`, halaman lama (beserta h1-nya) tetap tampil selama chunk baru dimuat; RootLayout lalu memfokus h1 lama. Dengan key, fallback langsung menggantikan halaman lama.
- `FocusHeadingOnReveal` memfokus h1 saat halaman lazy tampil, menutup celah `useFocusHeadingOnNavigate` (RootLayout hanya mencoba sekitar 1 detik). Tidak berjalan pada muatan pertama (kunci lokasi awal dibaca seperti React Router) dan tidak merebut fokus isian. Diuji dengan chunk yang ditahan 1,3 detik (vitest) dan 1,8 detik (Chromium headless).
- `vite.config.ts`: grup `codeSplitting` Rolldown menyatukan modul awal menjadi `vendor` (node_modules) dan chunk entri. Tanpa grup ini Rolldown memecah modul yang dipakai bersama bundle awal dan chunk lazy menjadi 10 chunk awal kecil; tiap berkas dikompres sendiri sehingga lazy-load hampir tidak terasa. Vendor terpisah agar tetap ter-cache antar-deploy.
- `RegisterDialog` **tidak** di-lazy-load: komponennya ada di dalam `EventDetail.tsx`, di luar wilayah, dan kemungkinan sedang diubah agen checkout. Simulasi di salinan scratchpad (dialog dipindah ke berkas sendiri, `lazy()` + `<Suspense fallback={null}>` saat `registerOpen`) menurunkan JS awal ke 170,03 KiB karena Radix Dialog keluar dari bundle awal. Ini tindak lanjut untuk pemilik `EventDetail.tsx`.

Ukuran JS awal (gzip zlib level 6, KiB, diukur `scripts/check-bundle.mjs`; kolom gzip `vite build` sedikit berbeda karena memakai kB dan kompresor lain):

| Keadaan | JS awal |
|---|---|
| Awal tugas (4 chunk awal) | 190,84 |
| Lazy-load saja (10 chunk awal, termasuk perubahan agen lain yang sedang berjalan) | 189,73 |
| Lazy-load + grup vendor/entri (vendor 146,78, entri 36,30, runtime 0,36) | **183,44** |
| Simulasi tambahan: RegisterDialog lazy | 170,03 |

- Anggaran `BUDGET_KIB = 202` = 183,44 + 10%, dibulatkan ke atas. Chunk lazy kecil: `/login` menambah 3,8 KiB, `/syarat` 3,3 KiB, `/kebijakan-refund` 4,5 KiB, `/privasi` 3,3 KiB.
- Target 150 KiB belum tercapai. Perkiraan komposisi (proporsional, kasar): react-dom sekitar 57, react-router 29, ikon Phosphor 19 (setiap ikon membawa enam bobot), Radix Dialog dari RegisterDialog 13, TanStack Query 11, paket `cn` 8, `copy/id.ts` 6 (seluruh salinan termasuk panel), kode halaman awal sekitar 35. Langkah berikutnya, semuanya di luar wilayah ini: lazy RegisterDialog (sekitar 170), ganti `cn` di `lib/utils.ts` dengan varian lebih ringan, pecah `copy/id.ts` per area, kurangi ikon di halaman awal. Turunkan anggaran setiap kali ukuran turun.
- `npm run check:bundle` = `node scripts/check-bundle.mjs [--dist dir] [--budget-kib n]`: membaca `dist/index.html`, menjumlahkan `<script type="module">` dan `modulepreload` beserta impor statis turunannya, keluar 1 bila melewati anggaran, 2 bila dist tidak ada. `web/scripts/` tidak masuk konteks Docker (`web/.dockerignore` deny-by-default), jadi skrip dijalankan di CI setelah `npm run build`. Tindak lanjut orkestrator: tambahkan langkah itu di `ci.yml`.

## Verifikasi

- `npx vitest run`: seluruh suite web lolos (15 berkas, 168 tes pada pemeriksaan terakhir, termasuk perubahan agen lain), termasuk 13 tes baru (dua halaman baru, salinan tanpa em-dash/titik tengah/emoji, rute lazy merender h1 dan judul tab, fallback tampil, fokus h1 setelah chunk lambat, muatan pertama tidak memindah fokus). Tes fokus dipastikan gagal bila `FocusHeadingOnReveal` dimatikan.
- `npm run build` lolos, `npm run check:bundle` OK (183,44 dari 202 KiB), `npx biome check` bersih untuk berkas wilayah ini. `VITE_PUBLIC_BASE_URL=https://contoh.example/sub/` menghasilkan og:url `https://contoh.example/sub/`; `ftp://...` menggagalkan build.
- Uji asap build produksi di Chromium headless lewat server statis privat (port 479x, `/api` dijawab 503, tanpa 3017 dan tanpa suite e2e): semua rute publik dan auth merender h1 dan judul tab, navigasi lazy antar-halaman memindah fokus ke h1, muatan pertama tidak, tanpa galat konsol; `/robots.txt`, `/favicon.ico`, `/apple-touch-icon.png`, dan berkas `/brand/` dilayani dengan tipe yang benar; tanpa scroll horizontal di 320 dan 360 px.
- Temuan lama (sama persis di build sebelum perubahan, di luar wilayah): klik footer "Tentang prototipe" (`/privasi#prototipe`) tidak menggulir ke bagian itu karena `useFocusHeadingOnNavigate` di RootLayout memfokus h1 dan tidak membaca hash; muatan langsung dengan hash tetap menggulir dengan benar.
