# Keputusan agen w-admin-core: UI admin, inti web, kabel ke API nyata (2026-10-17)

Lingkup: `web/**` kecuali area panel (`src/pages/panel/**`, `src/features/panel/**`, `src/copy/panel.ts`), `web/e2e/**`, `web/playwright.config.ts`, `web/src/api/schema.d.ts`. Tanpa commit, tanpa docker compose up/down/build, tanpa `graphify update`.

## Router (PLAN §7)
- `/panel/*`: `panelRoutes` dari `@/pages/panel/routes` (milik w-panel) dimuat lewat `React.lazy` dan dipasang dengan `useRoutes` di rute splat. `panelRoutes` relatif terhadap `/panel` (indeks = pemilih org, anak `:orgId` = panel org), jadi `/panel/:orgId/*` tercakup tanpa mengubah kontrak w-panel. Berkas panel sudah ada saat build, jadi tidak ada placeholder yang dibuat.
- `/admin/*`: `@/pages/admin/routes` (default export `AdminRoutes` = `useRoutes(adminRoutes)`) satu chunk lazy. Placeholder lama `src/pages/Panel.tsx` dan `src/pages/Admin.tsx` dihapus.

## Halaman admin (`src/pages/admin/`)
- `AdminLayout`: tamu dialihkan ke `/login?next=`; hanya `is_admin === true` (admin efektif: role + ADMIN_EMAILS) yang melihat menu. Role `admin` tanpa `is_admin` tetap ditolak (server juga 403).
- `/admin/pengguna`: cari (q), filter peran, "Muat lebih banyak" (cursor).
- `/admin/penyelenggara`: daftar org + tambah org (validasi sama dengan backend: slug, kode singkat). `/admin/penyelenggara/:orgId`: tambah panitia lewat email, keluarkan dengan AlertDialog.
- `/admin/integrasi` (§8.6): health per sistem (ok/degraded/down/disabled, latensi, detail), mode `MAIL_DELIVERY`, `TRIPAY_CALLBACK_VERIFY`, hak akses DB minimum; tabel antrean + DLQ (DLQ berisi pesan diurutkan ke atas); dialog intip DLQ (payload bermasking dari server, tidak mengubah DLQ); "Kirim ulang" per pesan dan "Kirim ulang semua" (limit 100) dengan konfirmasi; alur macet `/admin/integrations/flows` (-1 = tidak bisa dihitung) + email 24 jam per status.
- `/admin/audit`: verifikasi rantai MAC (`audit.ok` / `audit.broken`, titik periksa, entri terakhir) + penjelajah audit (filter aksi persis, jenis entitas, sumber; halaman `before_seq`). Nilai sumber diambil dari data nyata: core, panel, absensi, tripay, google-oidc, worker:*, seed.
- Bentuk respons admin diketik manual di `src/pages/admin/api.ts` dari kode backend (internal/admin, ops, auditapi), dipanggil lewat `requestJson` (Bearer + refresh 401) agar tidak bergantung pada `schema.d.ts` milik api-gaps. Semua bentuk dicek ulang terhadap API nyata (lihat Verifikasi).
- Tombol per baris memakai `aria-label` eksplisit ("Kelola panitia BEM UNIPI", "Lihat pesan eventbem.x.dlq") karena teks sr-only berawalan spasi digabung tanpa spasi oleh perhitungan nama aksesibel.

## Inti web
- Galat backend: `src/api/errors.ts` memetakan `code` problem+json (auth, payment, registration, tiket/sertifikat, admin/ops) ke kunci salinan; kode dengan detail spesifik (CODE_INVALID, UNLINK_NOT_ALLOWED, queues_unavailable, ...) memakai `detail` server. Urutan `errorMessage`: kode dikenal, detail server, pesan per status; 5xx tanpa kode selalu generik. Login kini mengenali `LOGIN_THROTTLED` dan `EMAIL_NOT_VERIFIED` (kode nyata backend).
- `/login?error=`: kode `google_state|google_failed|google_cancelled|google_email_unverified|google_link_requires_password|google_not_authoritative|google_other_account|account_unavailable` (dari `internal/auth/google.go`) + kode lama C1.
- Setelah callback Google: backend memasang cookie refresh lalu redirect penuh ke `return_to`; `bootstrapAuth()` di `main.tsx` langsung memanggil `POST /auth/refresh` (single-flight) dan mengisi sesi. Dites di `src/api/core.test.ts`.
- SSE (`src/api/sse.ts`): POST `/stream/ticket` lalu `EventSource(url)` (hanya path relatif `/api/v1/stream?` yang dipercaya), dengar `event: invalidate`, tutup saat galat dan minta tiket baru dengan backoff (tiket sekali pakai), maksimal 6 percobaan; polling tetap jalur utama. `useLiveInvalidation()` dipasang di `AppLayout` peserta; panel bisa memakai `useLiveInvalidation({ ticketPath: "/api/v1/orgs/{orgId}/stream/ticket", keysFor })`.
- Build produksi memakai API nyata: MSW hanya `vite dev` + `VITE_MSW=on` (cabang `import.meta.env.DEV`) dan tes (msw/node). Dicek: `dist/` tanpa `mockServiceWorker`/`setupWorker`/data mock.
- `web/Dockerfile`: `ARG`/`ENV` `VITE_PDP_CONTROLLER_NAME`, `VITE_PDP_CONTACT_EMAIL`, `VITE_CERT_OFFICIAL` (default `false`) sebelum `npm run build`.
- Salinan: MICROCOPY §10 (status panel/admin), §16, §17, toast dan empty state panel, salinan halaman admin, dan pesan kode galat ditambahkan ke `src/copy/id.ts`.
- Header di bawah `sm` dulu menyembunyikan Panel, Admin, dan Keluar tanpa pengganti. Ditambah menu ringkas `<details>` ("Menu lainnya") berisi tautan itu; padding nav HP dirapatkan agar satu baris di 390 px.

## Perbaikan dari uji terhadap API nyata
- Kanal checkout: stack berjalan masih mengirim `fee_flat/min_amount/max_amount` (bukan `fee_flat_idr/...`), sehingga biaya menjadi `RpNaN`. `channels.ts` kini menerima kedua bentuk.
- `/app/sertifikat` crash (`cert.event` tidak ada pada respons datar `event_title/event_starts_at`). `certificateEvent()` memakai `event` bila ada, kalau tidak bidang datar.
- Instruksi bayar dan nama kanal hanya ada di respons POST payments / payments/{id}/check, tidak di payment pada GET me/registrations/{id}. Disimpan per payment id di sessionStorage (`features/checkout/paymentExtras.ts`, try/catch) dan ditampilkan; tombol "Cek status" juga mengisinya.
- Langkah Tripay masih berisi HTML (`<b>BRIVA</b>`): dirender sebagai teks polos dengan tag dibuang (`plainStep`), tidak pernah sebagai HTML.

## Verifikasi (05:55 sampai 06:23 WIB)
- `npm run build` (tsc + vite): lolos. `npx vitest run`: 8 berkas, 109 tes lolos (termasuk 12 tes admin dan 14 tes inti: peta galat, galat Google, requestJson, refresh setelah callback, SSE dengan EventSource palsu, kanal lama, sertifikat datar, instruksi, langkah teks polos). `npx biome check .`: bersih.
- Ukuran JS awal rute publik (gzip -9, script + modulepreload di index.html): 180 KiB (index 127,5 + hooks 23,0 + client 16,2 + id 13,8), CSS 8,7 KiB, HTML 0,6 KiB. Target 250 KiB terpenuhi. Admin satu chunk lazy (routes, 13 KiB gzip). Semua halaman admin di 390 px tanpa scroll horizontal.
- Manual dengan Chrome (Playwright, build produksi di `vite preview` :4173 yang mem-proxy `/api` ke gateway 127.0.0.1:3017):
  - Admin: login, Integrasi (6 sistem sehat, MAIL_DELIVERY smtp, DLQ absensi-sync berisi 1 pesan, intip bermasking), verifikasi audit "Rantai audit utuh. 765 entri diperiksa.", daftar pengguna, panitia org. Requeue sengaja tidak dijalankan di stack bersama.
  - Peserta (peserta2@example.com): daftar `seminar-nasional-bem`, pilih BRI VA, dialog "Total bayar Rp29.250 ... berlaku sampai 08.11 WIB", nomor VA + instruksi tampil, journey polling "Menunggu pembayaran". Efek samping: satu kursi ditahan sampai kode bayar kedaluwarsa (08.11 WIB).
  - Tiket QR (workshop-git-hima) tampil di 390 px tanpa scroll horizontal; unduh sertifikat (fetch -> blob) dan "Unduh data saya" berhasil (peserta@example.com); SSE: POST tiket 201 lalu GET stream 200 `text/event-stream`.
  - Hapus akun tidak dijalankan pada akun demo (merusak data seed); kontrak `{confirm: "HAPUS", password}` dicek sama dengan `internal/registration/pdp.go`.

## Catatan
- Stack berjalan memakai image web lama; perubahan ini baru terlihat di :3017 setelah orkestrator membangun ulang image web.
- `graphify update .` tidak dijalankan (tugas orkestrator).
