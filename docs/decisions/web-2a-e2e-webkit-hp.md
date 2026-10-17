# Keputusan agen web-2a e2e-webkit-hp: WebKit, HP, dan verifikasi gabungan (BL-83, 2026-10-17)

Wilayah: `web/playwright.config.ts` dan `web/e2e/**` (berkas baru `web/e2e/support/axe.ts`). Tidak ada berkas aplikasi yang diubah karena tidak ditemukan regresi.

## Project Playwright baru

| Project | Perangkat | Mesin | Viewport |
|---|---|---|---|
| `webkit` | Desktop Safari | WebKit 27.2 (Playwright v2370) | 1280x720 |
| `iphone-13` | iPhone 13 (isMobile, hasTouch, DPR 3) | WebKit | 390x664 |
| `pixel-5` | Pixel 5 (isMobile, hasTouch, DPR 2,75) | Chrome stabil (Chromium bawaan bila Chrome tidak ada) | 393x727 |

1. **Cakupan sesuai BL-83.** Ketiga project menjalankan tiga spesifikasi:
   - `public.spec.ts`: 6 tes.
   - `a11y.spec.ts`: 8 tes. Axe berjalan di viewport project, jadi di project HP axe memeriksa tampilan HP.
   - Alur peserta di `flows.spec.ts`: daftar, persetujuan PDP, BRIVA sandbox nyata, tripaysim PAID, tiket dan QR, lalu pass siap pindai.
2. **Alur panitia tetap desktop Chrome saja.** Tesnya diberi tag `@panitia` dan project baru menyaringnya lewat `grepInvert`. Alasannya:
   - BL-83 hanya meminta alur publik, daftar, bayar, dan tiket.
   - Alur panitia memutasi data lebih banyak: perangkat gerbang, tutup event, dan sertifikat.
   - Pemindai adalah UI milik absensi.
3. **Hanya jalan bila dipilih lewat `--project`.** Run bawaan (`npx playwright test`) tetap chrome + report-shots seperti sebelumnya. Dengan begitu run bawaan tidak menambah transaksi sandbox dan tidak mewajibkan WebKit terpasang (mis. di CI). Perintah lengkapnya:
   ```
   cd web && npx playwright test --project=chrome --project=webkit --project=iphone-13 --project=pixel-5
   ```
4. **Opsi peluncuran kamera palsu** (`--use-fake-*`) hanya dipasang untuk pixel-5 (Chromium). WebKit tidak memakainya. Sudah dicek bahwa WebKit menerima izin `camera`, jadi `newProjectContext` tidak diubah.

## Tambahan pada tes

- **`support/axe.ts`.** Helper axe dipindah ke sini supaya dipakai bersama `a11y.spec.ts` dan `flows.spec.ts`.
  - Lampiran `axe-<layar>.json` kini mencatat viewport, dan aturan `incomplete` beserta target dan alasannya untuk tinjauan manual.
  - Ada cek reflow baru: halaman gagal bila bergulir horizontal (`scrollWidth > clientWidth`), sesuai WCAG 1.4.10 dan MASTER §15.
- **Flows peserta.** Axe dijalankan di halaman bayar (menunggu pembayaran, nomor VA, instruksi) dan halaman tiket. Keduanya termasuk layar kunci MASTER §13 yang sebelumnya belum diperiksa axe. Axe berjalan setelah `shot()`, jadi PNG report-shots tidak berubah.
- **a11y: menu HP terbuka.** Hanya jalan di project HP; di desktop dilewati dengan alasan tertulis karena menu `details` hanya ada di bawah md. Tes ini menjalankan axe saat menu terbuka, lalu memastikan Escape menutup menu, `aria-expanded` kembali `false`, dan fokus kembali ke tombol menu.
- **Halaman hasil agen rute (verifikasi gabungan).**
  - a11y `/syarat` dan `/kebijakan-refund`.
  - public: tautan footer "Syarat & Ketentuan" dan "Kebijakan Refund", h1, dan judul dokumen. Tes hanya memakai judul, bukan isi DRAF yang masih akan diganti (BL-23).

## Hasil (stack lokal :3017, image web dibangun ulang dari source gabungan)

- **Langkah 1** di `web/`, semuanya lulus:
  - `npx tsc -b --noEmit`: 0 galat. `npx tsc -p e2e/tsconfig.json` juga 0 galat.
  - `npx vitest run`: 15 berkas, 168 tes lulus.
  - `npm run build`: lulus.
  - `npx biome check .`: 137 berkas bersih, termasuk e2e. Semua langkah ini diulang di akhir dan hasilnya sama.
  - `npm run check:bundle`: JS awal 183,45 KiB gzip dengan anggaran 202 KiB, hasil OK. Rinciannya vendor 146,78 KiB, index 36,32 KiB, dan runtime 0,36 KiB. CSS 12,59 KiB gzip (hanya info).
- **Run final** (`artifacts/playwright.json`): 61 tes, 59 lulus, 2 dilewati, 0 gagal, 0 flaky.

  | Project | Tes | Hasil |
  |---|---|---|
  | chrome | 16 | 15 lulus, 1 dilewati (menu HP); termasuk alur panitia |
  | webkit | 15 | 14 lulus, 1 dilewati (menu HP) |
  | iphone-13 | 15 | 15 lulus |
  | pixel-5 | 15 | 15 lulus |

- **Stabilitas:** public dan a11y dijalankan dengan `--repeat-each=2` di tiga project baru: 82 lulus, 0 gagal.
- **Axe:** 42 pemeriksaan layar (chrome 10, webkit 10, iphone-13 11, pixel-5 11). Hasilnya 0 pelanggaran untuk dampak apa pun dan 0 gulir horizontal. Ada empat item "incomplete" color-contrast. Semuanya sudah ditinjau manual dan aman:
  - **webkit, beranda:** teks waktu dan tempat pada tiket mini hiasan di hero. Warnanya meta di atas kartu putih (10,05:1); tumpang tindih terjadi karena tumpukan tiket sengaja dibuat miring.
  - **iphone-13, menu HP:** h1 tertutup menu mengambang yang sedang terbuka, dan itu memang perilaku yang diharapkan.
  - **iphone-13 dan pixel-5, tiket:** h2 judul event di kartu tiket putih yang menumpang pita teal (overlap lg sesuai desain). Warnanya ink di atas putih (15,28:1). Target h2 sudah dicek pada run iphone-13 tambahan. Di pixel-5 polanya sama (satu node di layar yang sama), tetapi targetnya tidak dicek ulang agar tidak menambah transaksi sandbox.
- **Kegagalan khas WebKit:** tidak ada, jadi tidak ada tes yang dilewati khusus WebKit.
- **Pemindaian rahasia:**
  - Cakupan: `artifacts/`, `web/test-results/`, `web/e2e/`, `web/playwright.config.ts`, dan log run di scratchpad. Nilai yang dicari adalah 23 kunci rahasia dari `.env`, termasuk potongan nilai majemuk dan body lampiran base64 di laporan JSON, ditambah pola JWT dan Bearer.
  - Hasil: 0 temuan.
  - Kontrol positif (sandi demo dan kunci privat Tripay yang sengaja ditanam di berkas sementara) terdeteksi, lalu berkasnya dihapus.

## Tidak dijalankan

- **report-shots:** sesuai instruksi. Gambar laporan dirender ulang oleh orkestrator.
- **chromium:** project ini hanya cadangan bila Chrome stabil tidak terpasang, dan mesinnya sama dengan `chrome`. Alasan tidak dijalankan:
  - Binari Chromium Playwright v1248 belum terpasang, sedangkan tugas hanya mengizinkan memasang WebKit.
  - Menjalankannya akan menggandakan alur yang memutasi data.

## Catatan lingkungan dan data

- **Pemasangan WebKit.** `npx playwright install webkit` memasang WebKit 27.2 (build `mac-26-arm64`; mesin ini macOS 27.0.1).
  - Perintah itu juga otomatis menghapus `chromium-1228` dan `chromium_headless_shell-1228` dari cache `~/Library/Caches/ms-playwright`. Ini GC bawaan Playwright, karena keduanya tidak dirujuk instalasi Playwright mana pun.
  - Browser yang dirujuk proyek lain (`zet-web`) dan cache npx tetap ada.
  - Agar GC tidak terjadi lagi, pakai `PLAYWRIGHT_SKIP_BROWSER_GC=1`.
- **Data hasil run.** Setiap run alur membuat klon Event A yang ditutup di `afterAll`, serta satu transaksi sandbox Tripay.
  - Sesi ini membuat 13 klon `e2e-ui-*`: chrome 3, webkit 3, iphone13 4, pixel5 3.
  - Jumlah transaksi sandbox juga 13. Alur panitia chrome menerbitkan 3 sertifikat untuk `peserta@example.com`.
  - Email ke alamat itu tidak dikirim lewat SMTP karena alamatnya di luar allowlist.

## Untuk orkestrator

- **MASTER §13.**
  - Daftar layar axe kini mencakup halaman bayar, tiket, `/syarat`, `/kebijakan-refund`, dan menu HP. Axe berjalan di project chrome, webkit, iphone-13, dan pixel-5.
  - Ganti catatan "Run Playwright arah B: 20 dari 20" dengan hasil di atas.
- **`docs/decisions/e2e-playwright.md`** (milik agen lain): perlu menambah perintah run lintas project dan tag `@panitia`.
- **Tindak lanjut BL-82 dari agen rute masih terbuka** (tidak dikerjakan di sini): RegisterDialog belum di-lazy-load, dan anggaran bundle belum diturunkan.
