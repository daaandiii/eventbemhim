# Keputusan integrator akhir web fase 2b

Tanggal: 17 Okt 2026. Wilayah: semua `web/**` untuk memperbaiki benturan antarjalur, plus bagian 22 di `docs/design/MICROCOPY.md`.

## Pemeriksaan awal

- `tsc`, `vitest`, `biome check .`, `npm run build`, dan `check:bundle` sudah hijau saat integrasi dimulai. Format `copy/id.ts` dan `copy/panel.ts` yang dilaporkan beberapa jalur sudah rapi.
- `grep STUB-2B web/src`: nol. Semua halaman stub scaffold (Kuitansi, Persetujuan, OrgSettings, PaymentReview, Receipt, EventCertificates, EventFinance) sudah berisi halaman nyata.
- Rute dan nav: semua item nav AppLayout, PanelLayout, EventLayout, AdminLayout, serta semua tautan literal dan template (`/app/...`, `/panel/...`, `/admin/...`, `/events/...`, `/kebijakan-refund`) cocok dengan rute di `router.tsx`, `pages/panel/routes.tsx`, dan `pages/admin/routes.tsx`.
- Kunci duplikat di satu berkas tidak ada (tsc akan menolaknya). Kunci yang sama di ruang nama berbeda (`t`, `pt`, `at`), misalnya `events.title` atau `kpi.income`, sudah ada sebelum 2b dan konteksnya memang berbeda. Dibiarkan.

## Perbaikan

1. **Salinan refund konsisten.** Panel `nav.refunds` dan `nav.panel.refunds` diubah menjadi "Kasus refund" agar sama dengan nav (`nav.panel.refundCases`). Tautan di dialog pembatalan event kini berbunyi "Buka Kasus refund". `status.refund.pending` "Menunggu dikembalikan" diubah menjadi "Menunggu keputusan panitia" karena teks lama menjanjikan dana kembali. `panel.attention.refunds` menjadi "{n} kasus refund menunggu keputusan". Tes `panel-event-2b.test.tsx` disesuaikan untuk nama tautan baru.
2. **Kunci stub scaffold dihapus.** `*.stub` di `copy/panel.ts` dan `pages/app/copy.ts` tidak dipakai lagi. Kunci `*.title` tetap karena dipakai halaman.
3. **Banner sandbox global.** Gerbang `config.certOfficial` di `RootLayout` dihapus. `SandboxBanner` sendiri sudah memeriksa `payment_mode` dari server, jadi mode produksi tidak menampilkan banner dan mode sandbox selalu menampilkannya. Komentar `config.ts` diperbarui; `certOfficial` dibiarkan sebagai penanda konfigurasi.
4. **Tiket.tsx memakai `useEvent`.** `useEvent(slug, { enabled, quiet })` ditambahkan di `api/queries.ts` (opsi bawaan tidak mengubah pemanggil lama). `TicketForRegistration` tidak lagi menyalin query `GET /events/{slug}`.
5. **Gerbang persetujuan di /panel (BL-80).** `RequireAuth` di `pages/panel/guard.tsx` (dipakai PanelLayout dan OrgPicker) kini mengalihkan akun dengan `privacy_consent_required` atau `adult_confirmation_required` ke `/app/persetujuan?return_to=<jalur panel>`. `needsConsent` dipindah ke `pages/auth/returnTo.ts` supaya chunk panel tidak menarik AppLayout; AppLayout mengekspornya ulang.
6. **e2e `flows.spec.ts`.** Langkah checkout kini mencentang S&K sebelum "Lanjutkan". Berkas ini hanya diubah dan diperiksa tipenya (`tsc` e2e), tidak dijalankan (Playwright dilarang untuk agen).
7. **MICROCOPY.md bagian 22.** Prinsip salinan refund, kunci lama yang teksnya diubah, kode galat baru, dan tabel semua kunci baru per blok 2b (dibangkitkan dari kode).

## Tes baru

`web/src/pages/integrasi-2b.test.tsx`: gerbang persetujuan /panel (dengan return_to, OrgPicker, tanpa bendera), banner sandbox global (sandbox tampil, produksi tidak), dan konsistensi salinan refund.

## Sisa (bukan wilayah web atau perlu backend)

- Email `mail.paymentExpired` (backend, MICROCOPY §20.6) masih berbunyi "dana dikembalikan bila kuota sudah penuh". Perlu diganti di template backend.
- CSP gateway untuk Turnstile (`challenges.cloudflare.com`) harus dibuka sebelum `TURNSTILE_SITE_KEY` diisi (web-2b-akun, Ops followups).
- Backend: `Registration.payment_under_review` atau `LatestForRegistration` yang mengutamakan attempt tertahan (BL-58), alasan keputusan pada `RegistrationRefund`, judul timeline `refund.declined` dan `consent.terms_accepted`, `checkTurnstile` di resend-verification.
- `journey.ts` belum mengenal `under_review`; web menyembunyikan kartu yang salah, tetapi backend sebaiknya mengirim journey yang tepat.
- Global `problemCodeCopy` untuk INVALID_METHOD dan sejenisnya masih ke salinan checkout peserta; panel keuangan memakai pemetaan lokal.
- Belum ada cek visual di peramban pada 320px dan belum diuji dengan pembaca layar; e2e perlu dijalankan orkestrator.
