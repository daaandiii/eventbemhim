# Keputusan agen b-integrasi: penyatuan arah B "Teal Berani" (2026-10-17)

Wilayah: seluruh `web/` untuk perbaikan integrasi, `docker compose` service web, berkas ini. Tanpa commit, `graphify update` tidak dijalankan. Run ini melanjutkan percobaan b-integrasi sebelumnya yang terhenti (perbaikan `vite.config.ts`, `package.json`, `EventCard.tsx`, `EventDetail.tsx`, `RootLayout.tsx` dari percobaan itu sudah ada dan ikut diverifikasi).

## Keputusan
1. **`npm ci` tidak dijalankan.** `node_modules/.package-lock.json` sudah sama dengan `package-lock.json` (yang tidak terpasang hanya biner opsional platform lain). Font Atkinson sudah tidak ada di `package.json`, lock, maupun `src/`; preload font memakai `plus-jakarta-sans-latin-400-normal`.
2. **`KpiCard`: ikon dekoratif disembunyikan di kartu sempit.** Di grid 2 kolom pada lebar 320 sampai 360 px, ruang label hanya 56 px sehingga "Pendaftar", "Pemasukan", "Pengeluaran", dan "tersinkron" menabrak atau terpotong ikon 32 px. Baris label kini wadah `@container`; ikon tampil bila lebarnya minimal 8rem (`@min-[8rem]:inline-flex`), dan label diberi `wrap-break-word` sebagai pengaman. Di 390 px ke atas ikon tetap tampil. Teks, label, dan ARIA tidak berubah.
3. **`DataTable` versi kartu HP: token panjang dipecah.** Judul entri buku kas ("Pemasukan tiket EBH-...") membuat halaman Dana tergulir horizontal di 320 px (scrollWidth 347). Judul dan `dd` diberi `wrap-break-word`, kolom nilai `minmax(0,1fr)`.
4. **Gambar laporan `e2e-01-beranda` diambil ulang tersendiri.** Pada run penuh, beranda dipotret saat alur report-shots berjalan paralel sehingga hero memuat event klon "Seminar Integrasi Sistem HH.MM.SS". Setelah run penuh, `npx playwright test --project=report-shots e2e/public.spec.ts -g "beranda: judul" --reporter=list` dijalankan agar hero hanya berisi event seed. `--reporter=list` menjaga `artifacts/playwright.json` tetap berisi run penuh (20 tes).
5. **Cek tiket HP siap pindai lewat `vite dev` + MSW.** Data stack hanya punya tiket yang sudah dipakai (hasil e2e), dan mendaftar ke event seed akan memutasi data. Percobaan sebelumnya gagal login mock karena pengoptimal dependensi Vite memuat ulang halaman dan menghapus sesi MSW di memori; kini halaman dipanaskan dulu sebelum login.

## Temuan audit yang bukan cacat
- Elemen `path` di luar layar pada panel 390/320 px adalah ikon di bilah tab panel yang memang digulir horizontal (`overflow-x-auto`); teksnya terpotong benar oleh kontainer dan halaman tidak tergulir.
- Tautan judul "Event terdekat" setinggi 24 px memakai pola stretched link (`after:absolute after:inset-0` di `li` relatif), jadi area sentuhnya seluruh baris.
- Email tersamar di halaman 360 memang JetBrains Mono Medium (dicek lewat CDP).

## Hasil
- `tsc -b --noEmit`, `vitest run` (127 tes), `npm run build`, `biome check .`: hijau sebelum dan sesudah perbaikan.
- JS awal rute publik (script + modulepreload di index.html): 190,4 KiB gzip -9 dari build lokal, 192,7 KiB terkirim (gzip nginx). Target 250 KiB terpenuhi. CSS 12,4 KiB, HTML 0,6 KiB.
- Image web dibangun ulang dua kali lewat `scripts/agent/heavy.sh`, container healthy.
- Playwright chrome + report-shots: 20/20 lulus pada kedua run (termasuk axe 6 layar, 0 pelanggaran serious/critical). Enam PNG `docs/laporan/img/e2e-0N-*.png` diperbarui. Artefak dicek tanpa mencetak nilai: 0 kecocokan dengan nilai rahasia `.env`.
- Audit visual (overflow horizontal, teks meluap, teks bertabrakan, target sentuh) di 1280, 1024, 390, dan 320 px untuk publik, auth, peserta (stack dan MSW), panel, dan admin: 0 temuan nyata setelah perbaikan.

## Tindak lanjut untuk orkestrator
- Nav tab event di `EventLayout` ber-`aria-label` "Ringkasan", sama dengan nama tab pertamanya (dibiarkan karena aturan mempertahankan label ARIA); usul copy khusus, mis. "Bagian event".
- Catatan b-panel-admin soal wilayah `aria-live` LiveAttendance belum ditindaklanjuti.
- Kartu "Hadir sekarang" di dashboard 1280 px punya ruang kosong besar karena ikut tinggi kartu funnel (kosmetik).
- Menu `<details>` di header HP tidak tertutup dengan Escape (perilaku lama, bukan regresi).
- Jalankan `graphify update .` setelah commit.
