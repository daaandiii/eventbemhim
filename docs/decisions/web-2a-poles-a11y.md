# Keputusan agen web-2a poles-a11y (2026-10-17)

Wilayah: `web/src/components/**` (RootLayout, JourneyStepper, tes), `web/src/pages/panel/EventLayout.tsx`, `web/src/pages/panel/Dashboard.tsx`, fungsi `LiveAttendance` di `web/src/features/panel/components.tsx`, entri baru di `web/src/copy/id.ts`, tes baru `web/src/components/layout.test.tsx` dan `web/src/pages/panel/a11y.test.tsx`. Selector e2e tidak perlu diubah (tidak ada label lama yang dipakai di `web/e2e`).

## 1. Nav tab event

- `aria-label` nav tab di EventLayout kini "Bagian event" (`nav.panel.eventSections`, kelompok `nav.panel.*` di id.ts), tidak lagi sama dengan tab pertama "Ringkasan".

## 2. Penghitung hadir live

- `aria-live` dilepas dari baris status. Wilayah live baru: `<p class="sr-only" aria-live="polite" aria-atomic="true">` yang isinya hanya diganti saat angka hadir berubah (hook `useAttendanceAnnouncement`). Refetch dengan angka sama (jam baru), perubahan peserta lunas saja, dan status koneksi tidak diumumkan. Baris status koneksi dan "Diperbarui {jam} WIB" tetap terlihat, di luar wilayah live.
- Batas MASTER §9.6 "maksimal sekali per 30 detik" ditegakkan: perubahan di dalam jeda digabung lalu diumumkan dengan angka terbaru saat jeda habis; kembali ke angka yang sudah diumumkan tidak diumumkan ulang; angka awal tidak diumumkan (sudah terbaca bersama halaman). Ganti event di dasbor me-remount komponen, jadi tidak diumumkan.
- Teks: `live.announce` "Hadir sekarang: {n} dari {total} peserta lunas." (id.ts §16).
- Pengumuman koneksi terputus/tersambung sengaja hilang (tugas: hanya angka hadir); keadaannya tetap terlihat lewat ikon dan teks.

## 3. Menu HP di header

- Tetap `details`/`summary`: berfungsi tanpa JS dan tes admin memakai `summary.closest("details")`.
- `aria-expanded` di summary disinkronkan lewat `onToggle`. Biome `useAriaPropsSupportedByRole` di-suppress dengan alasan tertulis: ARIA in HTML mengizinkan atribut peran button pada summary milik details, axe memetakannya ke button (0 pelanggaran).
- Escape menutup dan mengembalikan fokus ke tombol menu. Memilih item juga menutup dan memfokus tombol menu; bila rute berganti, `useFocusHeadingOnNavigate` lalu memindah fokus ke h1 halaman baru (aturan PLAN §7 dipertahankan; memaksa fokus ke tombol menu setelah pindah rute akan melawan fokus h1). Pindah rute dengan cara lain (tombol kembali, tautan lain) menutup tanpa merebut fokus.
- Tambahan: ketuk di luar menu dan Tab keluar dari menu juga menutup, agar menu mengambang tidak menutupi elemen yang sedang difokus (WCAG 2.4.11). `relatedTarget` null (klik area tak terfokus di Safari) sengaja diabaikan supaya ketukan item tidak menutup menu sebelum klik terjadi.

## 4. Kartu Hadir sekarang di dasbor

- Baris funnel + Hadir sekarang memakai `items-start`, sama dengan baris Perlu tindakan + Event terdekat di bawahnya; kartu setinggi isinya. Tidak menambah isi baru agar tetap sesuai spesifikasi kartu §9.6. Di 390 px (satu kolom) tidak berubah.

## 5. JourneyStepper

- Orientasi kini dari container query di wadah stepper (`@container`, horizontal mulai 17,5rem = 280 px, setara layar sekitar 352 px dengan gutter dan padding kartu), menggantikan media query layar `min-[360px]`. Di 17,5rem tiap kolom (5 langkah) sudah muat label terpanjang "Sertifikat" 12 px extrabold. Ambang dalam rem sehingga ikut membesar saat teks diperbesar (root 125%: vertikal sampai sekitar 480 px).
- Label `whitespace-nowrap break-normal` (tanpa `break-words`): tidak pernah dipecah di tengah kata. Ukuran 13 px saat vertikal, 12 px saat horizontal sempit (wadah 17,5 sampai 20rem, layar sekitar 352 sampai 390 px), 13 px mulai wadah 20rem (kolom 64 px, "Sertifikat" 13 px = 59 px). Hasilnya sama dengan ukuran lama di kartu journey HP 390 px dan kolom tiket 24rem di desktop.
- Sapuan 300 sampai 1280 px, tiga keadaan journey (berbayar Bayar aktif, berbayar Sertifikat aktif, gratis), teks normal, text-spacing WCAG 1.4.12, root 125%: tidak ada label terpecah, keluar kartu, atau gulir horizontal. Teks normal: label selalu muat kolomnya. Text-spacing: label melewati kolom paling banyak 13 px tanpa bertabrakan.
- Catatan: dengan kode 647a974 kasus "Sertifikat terpotong di 320 px" tidak tereproduksi di harness (pada 320 px stepper sudah vertikal). Penyebab potensialnya (`break-words` pada kolom sempit) dihapus.

## 6. EventCard

- Diverifikasi, tanpa perubahan kode. Diuji di 320, 390, 1024, 1279 (grid 3 kolom disimulasikan dengan CSS karena grid asli `xl:grid-cols-3`, jadi 1024 sampai 1279 sebenarnya 2 kolom) dan 1280, termasuk harga panjang Rp1.500.000 dan Rp12.500.000: harga tidak tertimpa tombol dan tidak meluap; `flex-wrap` menurunkan tombol ke baris baru saat sempit.

## 7. Footer

- Tautan "Syarat & Ketentuan" (`/syarat`) dan "Kebijakan Refund" (`/kebijakan-refund`) tepat setelah Privasi, memakai `Link` router yang sama; kunci `footer.terms` dan `footer.refundPolicy`. Label mengikuti tugas.
- Logo dan tautan baru sebaris mulai lg (sebelumnya sm): dengan empat tautan, di 640 sampai 1023 px tautan kini satu baris di bawah logo, tidak menumpuk rata kanan dan tagline tidak terlipat.

## 8. Tambahan kecil: header

- `flex-wrap` di baris header dan `ml-auto` di nav. Dengan teks bawaan tetap satu baris (tinggi header sama di 300 sampai 1024 px). Saat teks atau jarak huruf diperbesar, nav turun ke baris kedua; sebelumnya header meluber sampai 45 px dan memaksa gulir horizontal.

## Verifikasi

- `npx vitest run`: 15 berkas, 168 tes lulus. `npm run build` lulus. `npx biome check` wilayah bersih.
- Harness Playwright di scratchpad (Vite + MSW, tanpa proxy ke 3017) di 320, 390, 1280 (ditambah 360, 375, 1024): axe (wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa) 0 pelanggaran di dasbor, ringkasan dan kehadiran event, /events, beranda, /app, pendaftaran, tiket, privasi, dan menu HP terbuka. Cek perilaku menu, label nav, footer, dan wilayah live (jam Playwright) 13 dari 13 lulus.

## Untuk orkestrator

- MICROCOPY.md: tambah `nav.panel.eventSections`, `footer.terms`, `footer.refundPolicy`, `live.announce`.
- MASTER.md: §13 "Celah yang diketahui" tiga butir selesai; §9.5 "Horizontal mulai lebar 360px" menjadi horizontal bila wadah stepper minimal 17,5rem, label tidak dipecah; §10 kerangka global: daftar tautan footer dan perilaku menu details.
- Temuan axe best-practice (bukan WCAG, sudah ada sebelumnya, di luar tugas ini): `region` untuk SandboxBanner dan wadah Toaster di luar landmark; `heading-order` di /events (h1 langsung ke h3 kartu), sebaiknya `Events.tsx` memberi `headingLevel="h2"` ke EventCard.
- Label footer "Syarat & Ketentuan" mengikuti tugas, sedangkan h1 halaman agen rute "Syarat dan Ketentuan". Bila ingin disamakan cukup ubah nilai `footer.terms` di id.ts (tes `layout.test.tsx` ikut diubah).
- Tidak diubah (dicatat juga oleh agen rute): klik "Tentang prototipe" (`/privasi#prototipe`) dari halaman lain mendarat di atas halaman karena `useFocusHeadingOnNavigate` (RootLayout) dan `FocusHeadingOnReveal` (router.tsx, milik agen rute) sama-sama memfokus h1 tanpa membaca hash. Perbaikannya perlu menyentuh keduanya sekaligus: bila `location.hash` menunjuk elemen yang ada, fokus dan gulir ke elemen itu, bukan ke h1.
