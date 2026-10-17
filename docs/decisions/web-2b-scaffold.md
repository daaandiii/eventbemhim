# Keputusan web fase 2b: scaffold

Tanggal: 2026-10-17. Jalur: scaffold (sebelum 7 jalur paralel).

1. `web/src/api/schema.d.ts` diregenerasi dari `eventbemhim-prod/backend/api/openapi.yaml`
   (openapi-typescript 7.13.0). 43 operasi baru, tidak ada yang dihapus.
2. Perbaikan tsc minimal tanpa ubah perilaku:
   - `features/checkout/channels.ts`: `group_key` kini enum di schema. `CheckoutChannel` memakai
     `Omit<PaymentChannel, "group_key"> & { group_key?: string | null }` agar nilai lama atau tak
     dikenal tetap diterima (toleran); `channelFee` menerima `CheckoutChannel`.
   - `pages/app/Profil.tsx`: `Consent.purpose` kini bisa `adult_confirmation`, sedangkan endpoint
     withdraw hanya menerima `privacy_notice | promotion`. Ditambah cast dengan komentar; daftar
     consents di Me tidak memuat adult_confirmation menurut kontrak. Jalur akun yang menata ulang.
3. Stub tab event (Sertifikat, Keuangan) memakai `Section` (h2), bukan h1: EventLayout sudah punya
   h1 (judul event), sama seperti tab Peserta/Gerbang. Stub halaman lain memakai h1
   (`AppPage` atau `PageHeader`).
4. Kunci salinan stub (judul + teks sementara) dan label nav/tab ditaruh di luar blok penanda
   (milik scaffold): `copy/panel.ts` (`nav.paymentReview`, `nav.settings`, `event.tab.certificates`,
   `event.tab.finance`, `orgSettings.*`, `paymentReview.*`, `receipt.*`, `eventCertificates.*`,
   `eventFinance.*`) dan `pages/app/copy.ts` (`receipt.*`, `consent.*`). Jalur pemilik halaman
   boleh mengganti teks stub ini. MICROCOPY.md belum diperbarui (di luar wilayah scaffold).
5. Urutan nav panel: Ringkasan, Event, Dana & sponsor, Pengembalian dana, Tinjauan pembayaran,
   Audit, Pengaturan. Ikon: ListChecks (tinjauan), GearSix (pengaturan).
6. Mock 2b: `web/src/mocks/2b/<kunci>.ts` (array kosong) digabung di `mocks/2b/index.ts` sebagai
   `handlers2b`, dipasang paling depan di `mocks/handlers.ts` (MSW memakai handler pertama yang
   cocok). Tipe `HttpHandler` diimpor type-only dari `msw` (tidak masuk bundle).
