# Keputusan M1-a: sistem desain (docs/design/**)

Tanggal: 2026-10-17, 04:24 sampai 04:40 WIB. Penulis: agen workflow M1-a.

## Keluaran
- `docs/design/MASTER.md`: arah visual, token warna + kontras, tipografi, spasi, radius, bayangan, gerak, ikon, komponen, layout, palet scanner, antislop, a11y, potongan CSS Tailwind v4/shadcn.
- `docs/design/MICROCOPY.md`: salinan UI Bahasa Indonesia (kunci untuk `web/src/copy/id.ts`), termasuk journey, CTA, scan, PDP, sandbox, galat, 8 email (+ varian terbit ulang).

## Verifikasi
- Kontras dihitung skrip luminans WCAG 2.2 (63 pasangan) dan dicek silang 6 pasangan dengan `antislop-contrast check_contrast` (hasil identik).
- Gagal yang ditemukan dan mitigasinya: `--chart-1 #6FB9C3` 2,19:1 di card (wajib garis tepi chart-3 + label langsung, dipakai terakhir); scanner VALID 2,87:1 dan DITOLAK 2,56:1 terhadap chrome (panel hasil menutupi seluruh viewport, makna dibawa ikon + teks 6,50/7,28:1).
- Grep: 0 em-dash di kedua berkas; titik tengah tidak dipakai secara literal.

## Default yang saya ambil (tanpa bertanya)
1. Token turunan baru (semua terverifikasi): primary-hover `#08525D`, primary-strong `#07464F`, accent `#E3F0F1`, info-subtle `#E6F2F3`, destructive-hover `#921C13`, destructive-subtle `#FDECEA`, warning-strong `#5C3800` (teks banner sandbox), scanner surface `#15232A`, text `#F2F6F6`, muted `#A7B6B9`, MENUNGGU SINYAL `#3E5468`, netral `#33464B`, ring `#7FD3DF`.
2. Font mono Atkinson hanya di chunk tiket/VA; ID teknis panel memakai `ui-monospace` sistem (token `--font-mono`), Atkinson Mono lewat token `--font-code`.
3. Tombol Google berlabel "Lanjutkan dengan Google" (berlaku untuk masuk dan buat akun, menghindari bentrok istilah "Masuk"/"Login").
4. Judul hasil scanner ditulis sentence case di DOM dan dikapitalkan lewat CSS (dibaca wajar oleh pembaca layar; bukan eyebrow).
5. Kode `cancelled.reason` yang diasumsikan: `participant`, `event_cancelled`, lainnya = fallback generik. Agen backend menyelaraskan nama kode; salinan fallback sudah ada.
6. Panjang minimal kata sandi ditulis sebagai variabel `{min}` (backend menentukan; saran 10).
7. Email "tiket siap" memuat kode tiket pendek agar peserta tetap bisa masuk gerbang saat sinyal buruk (kode hanya dikirim ke email terverifikasi pemilik).
8. Subjek email OTP tidak memuat kode (kode tidak tampil di layar kunci).
9. Varian journey tambahan: "Pilih metode pembayaran" (pending tanpa attempt) dan "Pembayaran masuk setelah kuota penuh" (expired + refund late_payment_full).
10. `document.title` memakai pola "{judul} | {APP_NAME}"; pipa hanya di judul tab.

## Skill
- Dipakai: `antislop:antislop-ui` (aturan di MASTER §12 dan checklist §15), tool `antislop-contrast`.
- Tidak dijalankan karena anggaran waktu (soft deadline 04:45): ui-ux-pro-max design-system, taste-skill, frontend-design, design:design-system, design:ux-copy. Default diambil dari PLAN §7 dan plan-delta §7. Disarankan dijalankan saat review UI M1-b (design:accessibility-review, design:design-critique).
