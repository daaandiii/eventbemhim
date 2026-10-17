# Keputusan agen e2e-playwright: tes e2e UI, a11y, report-shots (PLAN §7, §10.1 M7, §10.5)

Agen: e2e-playwright. Tanggal: 2026-10-17. Wilayah: `web/e2e/**`, `web/playwright.config.ts`.
Keluaran yang diminta tugas: `docs/laporan/img/e2e-0N-*.png` (6 berkas) dan `artifacts/playwright.json`. Tanpa commit.

## Berkas

- `web/playwright.config.ts`: project `chrome` (channel chrome), `chromium` (cadangan), `report-shots`; reporter `list` + `json` ke `../artifacts/playwright.json`.
- `web/e2e/flows.spec.ts` (serial): alur peserta dan alur panitia.
- `web/e2e/public.spec.ts`: 5 tes halaman publik dan privasi.
- `web/e2e/a11y.spec.ts`: axe di 6 layar kunci.
- `web/e2e/support/`: `env.ts` (baca `.env` internal, akun demo), `api.ts` (fixture API), `tripaysim.ts`, `ui.ts` (login, screenshot, konteks kedua).
- `web/e2e/package.json`, `.npmrc`, `package-lock.json`: `@axe-core/playwright` 4.13.0. `web/e2e/tsconfig.json`: `npx tsc -p e2e/tsconfig.json`.

## Cara menjalankan

```
cd web/e2e && npm ci            # sekali, memasang axe
cd web && npx playwright test   # chrome (atau chromium) + report-shots, JSON ke artifacts/
cd web && npx playwright test --project=chrome        # alur, publik, a11y
cd web && npx playwright test --project=report-shots  # alur + beranda, tulis 6 PNG
```

Env: `E2E_BASE_URL` (default `http://127.0.0.1:3017`), `E2E_API_URL` (default sama), `E2E_BROWSER=chrome|chromium`, `E2E_SHOTS=0`, `E2E_WORKERS` (default 2), `E2E_TRIPAYSIM=docker`, `E2E_PESERTA_EMAIL`, `E2E_PANITIA_EMAIL`, `E2E_ORG_SLUG`.

## Keputusan

1. **Axe di paket terpisah `web/e2e`.** `web/package.json` di luar wilayah. Versi 4.13.0 (rilis 11 Agustus 2026) dipilih, bukan 4.14.0 yang baru rilis 15 Oktober. `legacy-peer-deps` membuat `playwright-core` tetap diambil dari `web/node_modules` (1.64.1); axe tidak memuat playwright-core saat runtime. `web/.dockerignore` deny-by-default, jadi `web/e2e` tidak masuk konteks build.
2. **Pemilihan project.**
   - Tanpa `--project`, yang jalan hanya satu project browser (chrome bila Chrome terpasang, selain itu chromium) ditambah report-shots. Alasannya, alur memutasi data (klon event, transaksi sandbox) sehingga tidak boleh jalan dobel.
   - Dengan `--project=X`, hanya project itu yang jalan.
   - Keputusan ini disimpan di env `E2E_EXPLICIT_PROJECT` supaya proses worker melihat hal yang sama.
   - Chromium cadangan butuh `npx playwright install chromium`, karena revisi 1248 belum terpasang di mesin ini.
3. **report-shots.**
   - Isinya alur yang sama ditambah beranda. Pengaturan: viewport 1280x800, DPR 2, `id-ID`, `Asia/Jakarta`. `shot()` hanya menulis berkas bila `metadata.shots` aktif.
   - Ada 6 nama tetap berawalan `e2e-` supaya tidak bentrok dengan gambar lain:
     - `01-beranda`;
     - `02-checkout-event`: judul event, stepper, dan kartu bayar BRIVA berisi VA serta instruksi Tripay sandbox;
     - `03-tiket-qr`;
     - `04-panel-dashboard`;
     - `05-view-360`;
     - `06-scanner-valid`.
4. **Event berbayar.**
   - Setiap run membuat klon Event A lewat API panitia (fixture, pola sama dengan `vertical-slice.sh`). Judulnya "Seminar Integrasi Sistem HH.MM.SS" dalam jam WIB; project selain report-shots diberi label project.
   - Event A hasil seed tidak dimutasi. Tes publik dan a11y hanya membaca `seminar-nasional-bem`.
5. **Alur peserta sepenuhnya lewat UI.**
   - Urutannya: login, detail event, "Daftar event", dialog persetujuan (dua centang wajib), kanal BRIVA, konfirmasi, lalu kode bayar.
   - `reference` Tripay diambil dari respons POST payments (`waitForResponse`), karena UI hanya menampilkan `merchant_ref`.
   - Tes menegaskan `simulated=false`, artinya transaksi sandbox nyata.
6. **tripaysim.** Perintahnya `cd backend && go run ./cmd/tripaysim -url <API>/api/v1/payments/callback/tripay -reference REF -fetch -scenario paid`. Kunci Tripay dibaca dari `.env` ke env proses anak tanpa dicetak, dan keluarannya dimasking. Dengan `E2E_TRIPAYSIM=docker`, yang dipakai adalah `docker compose --profile tools run --rm -T tripaysim`.
7. **Gerbang.**
   - VALID diuji di konteks browser kedua (perangkat 1).
   - DUPLIKAT diuji di perangkat 2 (konteks ketiga). Perangkat yang sama dalam 30 detik memberi `ALREADY_RECORDED`, dan UI juga menahan kode yang sama selama 10 detik.
   - Layar VALID tertutup sendiri setelah 1,5 detik. Karena itu tes menunggu dengan `locator.waitFor` (polling rAF), lalu langsung mengambil screenshot.
8. **Kode tiket** dibaca dari UI (teks di bawah QR) lalu dinormalisasi. Sebelum scan, `ready_to_scan` dipastikan lewat API.
9. **Batas 2 pendaftaran menunggu bayar per pengguna (`MaxPendingUser`).**
   - `beforeAll` membereskan sisa run gagal yang memenuhi salah satu syarat: slug `e2e-ui-<tag>-` milik project sendiri, atau slug `e2e-ui-` lain yang berumur lebih dari 15 menit.
   - Pendaftaran tanpa kode bayar aktif dibatalkan. Yang punya kode aktif dilunasi lewat tripaysim.
   - `afterAll` menutup event klon bila masih `published`.
10. **Artefak bebas rahasia.**
    - Trace dan video dimatikan agar isian sandi tidak tersimpan. Screenshot hanya diambil saat tes gagal.
    - Skrip pemeriksa memastikan `artifacts/playwright.json`, `web/test-results`, dan `web/e2e` tidak memuat `DEMO_PASSWORD` maupun kunci Tripay. Hasilnya 0 temuan.
11. **a11y.**
    - Tag yang dipakai: `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`, `wcag22aa`. Tes gagal bila ada pelanggaran berdampak serious atau critical.
    - Ringkasan per layar dilampirkan sebagai `axe-<layar>.json`.
    - `networkidle` tidak dipakai karena panel memakai SSE.
12. **Basis URL untuk verifikasi.**
    - Image web di stack (dibuat 04:43) lebih tua dari hasil w-panel dan w-admin-core, sehingga `:3017` masih menyajikan UI kerangka lama.
    - Verifikasi memakai build source terkini: `vite build` ke scratchpad, lalu `vite preview` di :4317. `vite preview` meneruskan `/api` dan `/absensi` ke `:3017`.
    - Variabel yang dipakai: `E2E_BASE_URL=http://127.0.0.1:4317 E2E_API_URL=http://127.0.0.1:3017`. `artifacts/playwright.json` berasal dari run ini.

## Hasil

### Run utama (06:40 WIB, UI terkini lewat preview, API dan Absensi dari stack `:3017`)

Dari 20 tes, 17 lulus dan 3 gagal.

| Project | Tes | Hasil |
|---|---|---|
| chrome | public: beranda, detail event (anonim), privasi, verify kode salah, 404 + guard /app | 5/5 lulus |
| chrome | a11y: beranda, login, /app, panel dashboard, scanner | lulus |
| chrome | a11y detail event | GAGAL: `dlitem` serious |
| chrome | flows peserta (login, daftar, BRIVA nyata, tripaysim PAID, tiket + QR) | lulus |
| chrome | flows panitia (KPI, peserta, 360, perangkat, VALID, DUPLIKAT, tutup, sertifikat terbit) | GAGAL di langkah terakhir `/verify` |
| report-shots | public 5 + flows peserta | lulus, 6 PNG ditulis |
| report-shots | flows panitia | GAGAL di langkah terakhir `/verify` |

**Penyebab kegagalan (keduanya di luar wilayah ini):**
- **a11y detail event.** `web/src/pages/EventDetail.tsx` membungkus `dt`/`dd` dalam dua lapis `div` di bawah `dl`. axe melaporkan aturan `dlitem` (dampak serious) pada 8 node.
- **`/verify`.**
  - Image api (05:48) belum memuat `recipient_name`, `event_title`, dan `event_date`, yang baru ditambahkan api-gaps pukul 06:15. Akibatnya kartu verifikasi menampilkan nama dan event kosong, serta "undefined, NaN undefined NaN".
  - Source backend sudah benar (`certificate/http.go`, sesuai OpenAPI `CertificateVerification`). Tes ini akan lulus setelah image api dibangun ulang.

### Run pembanding terhadap `:3017` apa adanya (`--project=chrome`, image web lama)

Hasilnya 3 lulus (a11y beranda, login, scanner), 9 gagal, dan 1 tidak jalan. Semua kegagalan terjadi karena UI kerangka lama tidak punya label form login, judul halaman, dan halaman lain yang dipakai tes. Tes perlu dijalankan ulang setelah image web dan api dibangun ulang.

## Temuan untuk pemilik wilayah lain

- **Panel 360** (`Participant360.tsx`) menampilkan enum mentah, misalnya "issued, v1", "used, v1", dan "PAID BRIVA". Seharusnya memakai label MICROCOPY.
