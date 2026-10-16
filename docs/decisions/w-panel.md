# Keputusan agen w-panel: UI panel panitia terhubung API nyata (2026-10-17)

Wilayah: `web/src/pages/panel/**`, `web/src/features/panel/**`, `web/src/copy/panel.ts`, berkas ini. Tanpa commit, tanpa docker, `graphify update` tidak dijalankan.

## Pemasangan rute
- `web/src/pages/panel/routes.tsx` mengekspor `panelRoutes: RouteObject[]` **relatif terhadap `/panel`**: indeks = pemilih org, `:orgId` = `PanelLayout` dengan anak `panelOrgRoutes` (ringkasan, `events`, `events/:eventId` + `peserta|gerbang|kehadiran`, `peserta/:userId` (360), `dana`, `refund`, `audit`). Semua halaman `React.lazy` sehingga mengimpor routes.tsx tidak membesarkan bundle awal.
- Agen w-admin-core sudah memasangnya di `router.tsx` lewat `useRoutes(panelRoutes)` di rute `panel/*` (cocok dengan desain ini). Alternatif setara: `{ path: "panel", children: panelRoutes }` atau `PanelApp.tsx` (default export, `useRoutes`).
- Guard: tamu dialihkan ke `/login?next=` (pola sama dengan `/app`). Satu keanggotaan (non-admin) langsung diarahkan ke `/panel/:orgId`.

## Klien API
- Klien bersama `web/src/api` tidak diubah. `features/panel/api.ts` = fetch terketik lokal di atas `authFetch` (Bearer + refresh) + `ApiError`, `downloadWithAuth` untuk CSV. Tipe di `features/panel/types.ts` ditulis dari handler Go, lalu dicek ke stack 127.0.0.1:3017 (login panitia BEM demo lewat skrip yang membaca .env tanpa mencetak): semua bentuk respons cocok.
- Selisih OpenAPI vs backend (alasan memakai fetch lokal):
  - `GET /orgs/{org}/events/{id}/close` (info tutup) ada di backend, tidak ada di schema.
  - `POST /orgs/{org}/ledger/sponsor|expense` dan `/ledger/{entry}/reverse` ada di backend, tidak ada di schema.
  - Refund: backend `POST /refunds/{id}/mark-completed`, schema `/refunds/{id}/complete`.
  - `POST /orgs/{org}/stream/ticket` (SSE org) tidak ada di schema.
  - `POST /gates/resync` ada di schema tetapi **tidak ada di backend**: tombol "Sinkronkan ulang gerbang" tidak ditampilkan.
- Kunci query `["panel", orgId, ...]`; mutasi menginvalidasi daftar/dashboard terkait.

## Perilaku per halaman (default yang diambil)
- Dashboard: 6 KPI (event aktif, pendaftar, lunas, hadir, sertifikat, saldo bersih = `revenue_net_idr` buku kas, label "Saldo bersih" karena nilainya net ledger, bukan pemasukan tiket murni). Funnel kumulatif 5 tahap = bar CSS + persen tertulis + tabel "Lihat data" (tanpa recharts agar chunk kecil); nilai dipaksa tidak naik dari tahap sebelumnya. "Perlu tindakan" dari `stuck` (hanya yang > 0).
- Penghitung hadir: polling `attendance-summary` tiap 15 dtk (jalur utama; 30 dtk saat SSE tersambung) + SSE org (tiket sekali pakai, `EventSource`, event `invalidate` memicu refetch, backoff maks 5 kali). Teks "Langsung" / `live.off` sesuai MICROCOPY. Event yang dipantau = event terbit terdekat, bisa dipilih.
- Event: daftar + filter status, buat = draf (POST), ubah (PATCH + `version`, 409 VERSION_CONFLICT ditampilkan), terbitkan (PATCH status published), batalkan hanya bila 0 peserta lunas (dibaca dari `attendance-summary.confirmed`; backend tetap menjaga dengan EVENT_HAS_CONFIRMED). Slug otomatis dari judul sampai disunting. Waktu datetime-local = WIB, dikirim `+07:00`, `timezone: Asia/Jakarta`.
- Tutup event: GET info saat dialog dibuka, dialog informatif tidak memblokir (N hadir, M tidak hadir, K nama, tiket belum tersinkron, jadwal tutup otomatis, tombol pratinjau), lalu POST close. `messages` dari backend tidak dirender karena mengulang angka yang sama.
- Sertifikat: pratinjau PDF (POST preview) ditampilkan di iframe blob + tautan unduh; nama contoh opsional.
- Peserta: email selalu dimasking dari backend, filter status (server), cari nama/email (server `q`), muat lebih banyak (cursor), tautan "Lihat 360".
- View 360: kartu status per pendaftaran (registrasi, pembayaran terbaru, tiket, kehadiran, sertifikat) + timeline audit dengan badge `source_system` serta request_id/correlation_id. `refetchOnWindowFocus: false` karena setiap pembukaan diaudit backend. Tombol "Cek sinkron mitra" (SHOULD) tidak dibuat: belum ada endpoint.
- Gerbang & perangkat: tambah perangkat hanya untuk event terbit; hasil = QR (`enroll_url` dari backend, `/absensi/pasang#t=`), kode 8 karakter, tautan + tombol salin, masa berlaku; token hanya hidup di state dialog (tidak disimpan). Cabut lewat ConfirmDialog destruktif. Widget "Pemindaian terbaru, sumber: Absensi" polling 10 dtk lewat core.
- Kehadiran: penghitung langsung + ringkasan + cara masuk + check-in manual (pilih peserta lunas yang belum hadir, alasan 5 sampai 200 karakter) hanya saat event terbit.
- Dana & sponsor: ringkasan masuk/keluar/net, filter event, tabel buku kas (pembalik ditandai), tambah sponsor/pengeluaran, ekspor CSV (fetch + blob). Label "Data contoh" ditampilkan di judul halaman (dashboard dan dana) bila `me.is_demo` (akun seed); tidak diulang di tiap kartu agar tidak bising.
- Refund: tab menunggu/selesai, "Tandai sudah dikembalikan" dengan catatan wajib + metode opsional.
- Audit org: filter aksi/sumber/event, paginasi `before_seq`, badge sumber, rincian JSON lipat. IP tidak ditampilkan (backend memang tidak mengirim untuk org).
- Salinan panel di `web/src/copy/panel.ts` (`pt()`), diturunkan dari MICROCOPY §16 + tambahan panel; `copy/id.ts` tidak diubah. `formatDateTime` sudah memuat "WIB", jadi salinan `{waktu}` tidak menambah WIB lagi.

## Verifikasi (05:55 sampai 06:20 WIB)
- `npx vitest run src/features/panel src/pages/panel`: 2 berkas, 16 tes lolos (diulang 4 kali, stabil setelah modul lazy dipanaskan di `beforeAll`): format (funnel, label, slug, aturan batal), guard tamu, pemilih org, dashboard KPI + funnel + penghitung hadir, gerbang (QR + kode + tautan + scan feed), tutup event (GET info, dialog, POST), batal nonaktif bila ada peserta lunas, view 360 (badge sumber, request/correlation id), refund catatan wajib, peserta (email masking, filter status ke API, tautan 360), dana (tambah sponsor ke `/ledger/sponsor`, Data contoh, Ekspor CSV).
- `npx vitest run` (seluruh web): 8 berkas, 107 tes lolos. `npm run build` lolos; `npx biome check` bersih untuk wilayah panel.
- Lain-lain: buku kas dimuat per 50 entri (muat lebih banyak lewat `next_before`); nama org di kerangka diambil dari keanggotaan, admin tanpa keanggotaan memakai `/admin/orgs`.
- Cek manual: `vite` dev (port 5291, proxy ke 3017) + Playwright channel chrome, login panitia BEM demo: dashboard (SSE "Langsung" tersambung), event, peserta, gerbang, kehadiran, dana, refund, audit, dialog tutup event tampil tanpa scroll horizontal di 1280 px dan 390 px. Konsol hanya 401 refresh awal sebelum login (wajar). Tidak ada data yang dibuat/diubah di stack (POST hanya uji validasi 422/404).
