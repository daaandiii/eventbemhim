# Keputusan agen C1: fondasi frontend + halaman publik/auth/peserta (2026-10-17)

Lingkup: `web/**` saja (plus berkas ini). Tanpa commit, tanpa docker.

## Setup
- `npx shadcn@4.22.0 init -t vite --base radix -p nova -y --no-monorepo --no-rtl --no-reinstall`. Tanpa `-p` CLI meminta preset secara interaktif, jadi dipakai preset default (Nova). Hasil init dirapikan:
  - Versi caret dari init dipin persis: `class-variance-authority` 0.7.1, `cn` 0.5.0 (pengganti clsx+tailwind-merge dari shadcn, dipakai `src/lib/utils.ts`), `radix-ui` 1.8.1, `tw-animate-css` 1.4.0.
  - Dihapus: `lucide-react` (ikon Phosphor), `@fontsource-variable/geist` (font proyek Fontsource sendiri), paket `shadcn` (hanya dipakai untuk `@import "shadcn/tailwind.css"`; isinya disalin ke `src/styles/shadcn.css` agar tidak menarik dependensi CLI yang berat). `components.json` dipertahankan (style radix-nova) untuk `shadcn add` berikutnya; `iconLibrary` masih "lucide", komponen baru wajib diganti ke Phosphor.
  - Token oklch bawaan diganti hex MASTER §14; blok/varian dark dihapus.
- Paket baru (versi eksplisit): `@phosphor-icons/react` 2.1.10 (nama `XxxIcon`, nama lama deprecated), `@fontsource/bricolage-grotesque` 5.3.0 (latin 700/800), `@fontsource/atkinson-hyperlegible-next` 5.3.0 (latin 400/700), `@fontsource/atkinson-hyperlegible-mono` 5.3.0 (latin 400, hanya diimpor di chunk tiket/pendaftaran).
- Preload hanya Atkinson Next 400: plugin kecil di `vite.config.ts` menyisipkan `<link rel=preload as=font>` ke berkas woff2 berhash saat build.
- Codegen: `npx -y -p typescript@5.9.3 -p openapi-typescript@7.13.0 openapi-typescript ../backend/api/openapi.yaml -o src/api/schema.d.ts` (dikecualikan dari Biome).
- MSW 3: opsi `onUnhandledRequest` diganti `onUnhandledFrame`. Worker dev disajikan plugin `msw/vite` mode `worker-only` dengan `apply: "serve"` (tidak ada `public/mockServiceWorker.js`, tidak ikut build). Aktifkan dengan `VITE_MSW=on npm run dev`. Login mock: `peserta.contoh@example.com` / `rahasia-contoh-123`, OTP mock `123456`.

## Arsitektur
- `src/api/client.ts`: openapi-fetch + `authFetch` (Bearer dari memori, 401 memicu refresh sekali lalu ulang), `unwrap` melempar `ApiError` (RFC 9457), `errorMessage` memetakan status ke MICROCOPY §19, `downloadWithAuth` (fetch + blob untuk PDF/JSON), `idempotencyKey`.
- `src/auth/store.ts`: access token hanya di memori; refresh single-flight (satu promise per tab + `navigator.locks` antartab + `BroadcastChannel("ebh-auth")` membagikan token baru, sehingga tab lain tidak merotasi refresh token dan memicu deteksi reuse). Refresh proaktif 60 dtk sebelum kedaluwarsa. Galat jaringan tidak mengeluarkan pengguna yang sudah masuk.
- `src/api/queries.ts`: hook TanStack Query. Detail pendaftaran polling sesuai §4g (5 dtk / 2 dtk / 15 dtk setelah 3 mnt, `staleTime 0`, `refetchOnWindowFocus: "always"`). Isi QR tiket `gcTime: 0`.
- `src/features/journey/journey.ts`: fungsi murni label journey (judul + bantuan + CTA), stepper (berbayar 5 langkah, gratis 4), CTA halaman event per keadaan (§4g/MICROCOPY §8), prioritas "Langkah berikutnya", interval polling. Dites tabel.
- `src/features/checkout/channels.ts`: kanal retail disembunyikan, urutan QRIS, VA, e-wallet, filter min/max.
- Salinan: `src/copy/id.ts` (kunci bertitik dari MICROCOPY, `t()` mengisi `{var}`), isi `/privasi` di `src/copy/privasi.ts`; `src/lib/idfmt.ts` (Rupiah, tanggal/jam WIB tanpa Intl karena UTC+7 tetap, relatif, kode 4-4, datetime-local ke `+07:00`).
- Rute: publik + auth di bundle awal; `/app/*` (per halaman), `/panel/*`, `/admin/*` lewat `React.lazy`. Fokus pindah ke `main h1` saat ganti rute (dicoba ulang beberapa frame untuk chunk lazy), `document.title` = "{judul} | EventBEMHIM".

## Default yang diambil (tanpa bertanya)
- Form tanpa react-hook-form/zod: validasi manual ringan agar bundle awal kecil; galat per field + ringkasan galat untuk form >3 field (register).
- Versi Pemberitahuan Privasi `1.0` tanggal `2026-10-17` (`src/config.ts`), dikirim sebagai `privacy_notice_version` di register dan pendaftaran event. Backend perlu menyimpan versi yang sama di `privacy_notices`.
- Nama pengendali/kontak PDP dari `VITE_PDP_CONTROLLER_NAME` / `VITE_PDP_CONTACT_EMAIL` (fallback "Kelompok 3 AIS UNIPI (operator prototipe)"; email kosong = kalimat kontak generik). Banner sandbox disembunyikan hanya bila `VITE_CERT_OFFICIAL=true`.
- Kontrak `/verify/{code}` hanya punya 200/404: sertifikat terhapus (hak hapus) dianggap "tidak tersedia" bila 410 atau `code` problem salah satu `CERTIFICATE_UNAVAILABLE|CERTIFICATE_ERASED|GONE|ERASED`; 404 lain = "tidak ditemukan".
- Kode problem yang dikenali UI: `INVALID_CREDENTIALS`, `LOGIN_LOCKED`, `EMAIL_UNVERIFIED` (atau 403 saat login, diarahkan ke /verifikasi-email), `OTP_WRONG|OTP_INVALID` (memakai `detail` server untuk sisa percobaan), `OTP_EXPIRED`, `OTP_TOO_MANY|TOO_MANY_ATTEMPTS`, `PAYMENT_CREATE_FAILED`; 429 memakai `retry_after_minutes` bila ada.
- Galat Google dari callback dibaca dari `?error=` di `/login` (`unverified`, `need_password`, `cancelled`/`access_denied`, lainnya = gagal umum).
- `return_to` Google dibatasi `/app|/panel|/events` (sesuai kontrak), `next` login juga boleh `/admin`.
- Event seed ditandai "Data contoh" bila slug berawalan `demo-` atau `is_demo` (EventSummary belum punya field `is_demo`).
- Nomor HP hanya ditanyakan (opsional) untuk e-wallet; kontrak kanal belum punya penanda "wajib HP".
- Pembatalan pendaftaran ditawarkan untuk `awaiting_payment` (tanpa kode bayar aktif) dan tiket gratis; selain itu tidak ditampilkan.

## Verifikasi (05:16 sampai 05:21 WIB)
- `npm run build` (tsc + vite): lolos. `npx vitest run`: 4 berkas, 68 tes lolos (idfmt, journey tabel label/stepper/CTA/polling, komponen inti: StatusBadge, Button loading, OTPInput, JourneyStepper, TicketCard QR, EventCard, KpiCard, SandboxBanner, deteksi in-app; halaman: beranda, 404, detail event tamu/kuota penuh, privasi + Cloudflare, verify valid/tidak tersedia, login sukses/gagal, in-app Google nonaktif, consent register, refresh single-flight, guard /app, checkout VA, tiket QR). `npx biome check .`: bersih.
- Cek visual `vite dev` + MSW + Chrome (Playwright channel chrome) 390 px dan 1280 px: tanpa scroll horizontal, fokus h1 dan judul tab benar di semua rute yang dicek.

### Ukuran bundle rute publik (gzip -9)
| Berkas | gzip |
|---|---|
| index.html | 0,6 KiB |
| CSS awal | 8,1 KiB |
| JS awal (`index-*.js`, 528 kB mentah) | 152,3 KiB |
| Total awal | kira-kira 161 KiB (target 250 KiB) |

Chunk lazy terbesar: qrcode/radix bersama 21 KiB gzip, Pendaftaran 4,6 KiB. Vite memberi peringatan chunk >500 kB mentah (bukan gzip); belum diubah.

## Catatan untuk agen lain
- Panel/admin: placeholder di `src/pages/Panel.tsx` dan `src/pages/Admin.tsx` (lazy, rute `panel/*`, `admin/*`). Komponen siap pakai: `KpiCard`, `DataTable`/`Table`, `StatusBadge`, `ConfirmDialog`, `toast`, `EmptyState/ErrorState/LoadingBlock`, `Alert`. Tambah kunci salinan §16/§17 ke `src/copy/id.ts`.
- `graphify update .` tidak dijalankan (graphify-out di luar wilayah agen ini).
