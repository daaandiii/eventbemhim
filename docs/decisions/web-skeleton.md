# Keputusan agen web-skeleton (M0, 2026-10-17)

Lingkup: `web/**` saja. Tidak ada docker build, tidak ada commit.

## Struktur & stack
- Proyek Vite ditulis manual (tanpa `create-vite`, supaya tidak ada versi template yang tak terkendali). Semua paket dipin persis sesuai PLAN §7; `@types/react` dan `@types/react-dom` = 19.3.0 (rilis 19.x terbaru di registry saat M0).
- Tidak menambah `@types/node`: `vite.config.ts` tidak ikut `tsc` (tsconfig hanya `include: ["src"]`), Vite mentranspilasinya sendiri. Bila M1 ingin config ikut dicek tipe, tambahkan `tsconfig.node.json` + `@types/node` dengan versi eksplisit.
- tsconfig tunggal, tanpa `baseUrl`, `paths` `@/*` -> `./src/*`, `types` ditulis eksplisit (`vite/client`; TS 6 default `types: []`). Alias runtime di `vite.config.ts` (`resolve.alias`).
- `build` = `tsc -p tsconfig.json && vite build` (typecheck wajib lolos sebelum bundle).
- Vitest tanpa globals: `src/test/setup.ts` memuat `@testing-library/jest-dom/vitest` dan memanggil `cleanup()` di `afterEach`.
- React Router data mode (`createBrowserRouter`/`createMemoryRouter` + `RouterProvider` dari `react-router`). Definisi rute di `src/router.tsx` dipakai bersama oleh app dan tes.
- `/panel` dimuat dengan `React.lazy` + `Suspense` (PLAN §7 performa). `/admin` belum ada di M0.
- `QueryClientProvider` sudah dipasang (staleTime 30 dtk, retry 1, tanpa refetch saat fokus). openapi-fetch, react-hook-form, zod, recharts, qrcode.react, msw, Playwright terpasang tetapi belum dipakai.
- shadcn (`npx shadcn@4.22.0 init`) dan ikon Phosphor TIDAK dijalankan di M0; token CSS sudah memakai nama variabel gaya shadcn (`--primary`, `--ring`, `--muted-foreground`, ...) + `@theme inline` agar init M1 tinggal menyesuaikan.

## Desain & salinan
- Token warna PLAN §7 sebagai CSS variables di `:root` (`src/index.css`), dipetakan ke utilitas Tailwind lewat `@theme inline` (mis. `bg-primary`, `text-muted-foreground`, `bg-warning-surface`). Tambahan turunan: `--primary-foreground` dan `--destructive-foreground` = `#FFFFFF` (kontras #0A6370 vs putih kira-kira 6,9:1). Palet scanner dan chart ramp ikut didefinisikan.
- Tanpa dark mode (`color-scheme: light`). Font: fallback `system-ui`; `--font-display` disiapkan untuk Bricolage Grotesque di M1.
- Banner "Prototipe tugas kuliah, pembayaran mode sandbox" dipasang di layout (tampil di semua halaman, termasuk beranda), dengan ikon + label, warna warning (#8A5300 di atas #FDF0D5, kontras kira-kira 5,6:1).
- Navigasi memakai label "Event" (bukan "Daftar event", karena istilah baku itu dipakai untuk aksi mendaftar).
- Judul tab: `"<Judul> | EventBEMHIM"`; beranda `EventBEMHIM`. Saat ganti rute fokus pindah ke `main h1` (h1 `tabIndex=-1`), tidak terjadi pada muatan pertama. Ada tautan "Lewati ke konten utama".
- Logo: `~/Downloads/unipi.png` disalin apa adanya ke `web/public/brand/unipi.png` (825x825, 177 KiB). Saran M1: buat varian kecil (mis. 96 px/WebP) untuk header/favicon.
- Teks /privasi hanya placeholder yang merujuk UU 27/2022, tanpa klaim kepatuhan.

## Docker & nginx
- `web/Dockerfile`: node:24.22.0-bookworm-slim (digest dipin) `npm ci` dengan cache mount `/root/.npm`, lalu nginx-unprivileged:1.30.6-alpine3.24 (digest dipin), LABEL vendor=eventbemhim, HEALTHCHECK `wget` ke `/healthz` (busybox tersedia di alpine).
- `web/nginx.conf` menggantikan `/etc/nginx/nginx.conf` secara utuh dan TIDAK meng-include `conf.d` (di compose `conf.d` berupa tmpfs kosong). pid + semua temp path di `/tmp`. `absolute_redirect off`.
- Rute: `/healthz` 200 `ok`; `/assets/` cache `max-age=31536000, immutable`, aset hilang 404; `/brand/` cache 1 hari; `index.html` dan fallback SPA `no-cache`; `try_files $uri /index.html`.
- Header keamanan lain (CSP, HSTS, dll.) diserahkan ke gateway; web hanya menambah `X-Content-Type-Options`.
- `.dockerignore` deny-by-default (allowlist: package*.json, index.html, vite.config.ts, tsconfig.json, nginx.conf, public, src).

## Biome
- Biome 2.5.15 menandai `linter.rules.recommended` sebagai deprecated; `biome migrate --write` mengubahnya menjadi `"preset": "recommended"`. `css.parser.tailwindDirectives: true` aktif. VCS Biome dimatikan (repo root di atas `web/`), pengecualian lewat `files.includes`.

## Hasil verifikasi (04:29 to 04:31 WIB)
- `npm install`: 217 paket, semua versi di lockfile sama persis dengan pin (dicek per paket). Tidak ada `react-router-dom`. Lockfile memuat binding Linux gnu (rolldown, @tailwindcss/oxide, lightningcss) x64 dan arm64, jadi `npm ci` di node bookworm-slim aman.
- `npm run build` (tsc + vite 8.3.4): lolos.
- `npx vitest run`: 1 berkas, 2 tes lolos (beranda: h1, banner, CTA, logo, document.title; 404).
- `npx biome check .`: bersih.
- Cek visual `vite preview` + Chrome (Playwright `--channel chrome`, browser bawaan Playwright 1.64.1 belum terunduh): beranda desktop 1280 px dan /panel mobile 390 px rapi, logo tampil, chunk Panel termuat.

### Ukuran bundle awal (vite build)
| Berkas | Ukuran | gzip |
|---|---|---|
| index.html | 1,16 kB | 0,52 kB |
| assets/index-*.css | 11,21 kB | 3,36 kB |
| assets/index-*.js (JS awal) | 344,26 kB | 108,06 kB |
| assets/Panel-*.js (lazy) | 0,22 kB | 0,19 kB |

JS awal rute publik 108 kB gzip, di bawah anggaran 250 KiB gzip (PLAN §7). Logo PNG 177 KiB tidak termasuk bundle (aset `public/`).

## Catatan untuk agen lain
- Integrasi/compose: image web listen 8080, `GET /healthz` 200, aman dengan `read_only` + tmpfs `/tmp` (tmpfs `/var/cache/nginx` dan `/etc/nginx/conf.d` juga aman karena tidak dipakai config). Docker build belum dijalankan (sesuai tugas).
- npm 11.17 lokal memberi peringatan `allow-scripts` hanya untuk `fsevents@2.3.3` (opsional, khusus macOS). Script tidak disetujui; tidak berpengaruh ke build/tes maupun build Linux. `nginx -t` belum dijalankan (tidak ada nginx lokal, docker dilarang untuk agen ini); integrasi sebaiknya memvalidasi saat docker build.
- `graphify update .` tidak dijalankan: `graphify-out/` tidak ada di repo ini dan agen ini hanya boleh menulis di `web/**` dan berkas keputusan ini.
