# seed-dod: data demo lengkap, demo-reset, Makefile, verify-dod (PLAN §10.7, §13, §10.5)

Agen: seed-dod. Tanggal: 2026-10-17. Wilayah: `backend/cmd/seed/**`, `Makefile`,
`scripts/verify-dod.sh`, `scripts/e2e/**`, `scripts/demo/**`.

## Seed (`backend/cmd/seed`)

- **Jalur data.** Campuran domain service dan SQL konsisten dalam satu tx app-role:
  - `ticketing.Issue` untuk tiket Event A (outbox `ticket.issued`, worker menyinkronkan pass ke Absensi lewat jalur nyata; terverifikasi 95/95 pass tersinkron di stack);
  - `ledger.Insert` untuk semua entri ledger; `certificate.Issue` (nomor seri, PDF, outbox) untuk sertifikat Event D, dipanggil sesudah commit dengan jam tetap = `closed_at + 15 menit`;
  - registrasi, pembayaran, consent, dan kehadiran lewat SQL yang meniru `registration.go` dan `webhooks/absensi.go`.
- **Kehadiran tidak lewat API scan.** PLAN §10.7 meminta kehadiran Event A masuk lewat API scan dengan device seed. Default yang diambil: baris `attendances` (source `absensi`, `external_scan_id = seed-<ticket>`), tiket `used`, dan audit, persis seperti efek webhook mitra. Alasan: seed tidak berada di jaringan partner dan tidak punya kredensial device.
- **Pembayaran.** Provider `seed`, `simulated = true`, fee 0. Sweeper Tripay sudah melewati `provider = 'seed'`, jadi Tripay tidak pernah dihubungi. Skema mewajibkan `merchant_ref ~ '^EBH-[0-9a-f]{32}$'`, sehingga format `SEED-…` dari PLAN tidak bisa dipakai. Penanda seed ada di `provider` dan `provider_ref = SEED…`.
- **Angka Event A** (BEM, Rp25.000, mulai now-1 jam, selesai now + `DEMO_EVENT_HOURS` dengan default 8, kapasitas 150):
  - 120 registrasi oleh `peserta001..120@example.com`: 95 lunas, 87 hadir (sebaran merata), 10 menunggu, 15 kedaluwarsa;
  - registrasi "menunggu" punya attempt UNPAID (provider seed) yang kedaluwarsa menjelang akhir event, dengan hold = expires + 15 menit seperti `extendHold`. Statusnya stabil selama event berlangsung;
  - catatan: sweeper tidak pernah memeriksa provider `seed`, jadi setelah event selesai kesepuluh registrasi itu tetap "menunggu" dengan hold lewat (stuck `payment_hold_lapsed`). `make demo-reset` menyegarkannya;
  - ledger: 95 `ticket_income`, 2 sponsor, 3 pengeluaran, dan 1 pembalikan pengeluaran banner. Saldo bersih Rp3.175.000.
- **Event D** (HIMA, 14 hari lalu, status `closed`): 30 registrasi gratis, 26 hadir, 26 sertifikat. `peserta@example.com` termasuk dan memiliki sertifikat. Tiket Event D ditulis langsung sebagai sudah tersinkron, tanpa outbox, agar worker tidak mengirim pass event lampau.
- **Event B/C** tidak berubah. C tetap kapasitas 2 dan tanpa registrasi (sisa 2 kursi).
- **Kondisi khusus**
  - *1 tiket belum tersinkron:* tiket Event B milik `peserta2@example.com` dibuat dengan `absensi_synced_version = 0` dan `last_sync_error`. Sweeper worker (setiap 45 dtk, setelah 30 dtk) menyembuhkannya dalam sekitar 75 dtk. Kondisi ini sengaja sementara agar demo "macet lalu pulih" bisa ditunjukkan.
  - *1 pesan DLQ:* baris outbox racun dengan id tetap, `ticket.revoked` dan `ticket_id` bukan UUID. Consumer absensi-sync menolaknya permanen sehingga pesan masuk `eventbem.absensi-sync.dlq` (terverifikasi: 1).
  - *1 device:* gerbang Event A dibuat lewat API oleh `scripts/demo/post-seed.sh` sebagai panitia BEM, karena seed tidak punya akses ke Absensi.
- **Idempotensi.** Setiap blok dilewati bila event sudah berisi registrasi pengguna `created_via = 'seed'`. Ledger diamankan oleh kunci `(kind, source_type, source_id)`, outbox DLQ oleh id tetap, dan sertifikat oleh `certificate.Issue` yang idempoten. Event yang sudah ada tidak digeser jadwalnya; jadwal segar diperoleh lewat `make demo-reset`.
- **SEC-SEED-ADMIN dipertahankan.** Peserta massal di-upsert hanya bila `created_via = 'seed'`; akun lain dilewati. Peserta massal tanpa sandi, sehingga tidak bisa login.
- **Email.** Semua alamat seed `@example.com`, yang selalu di-suppress mailer (`email_log` status `suppressed`). Tidak ada email nyata.
- **Audit.** `source_system = seed` untuk org, user, registrasi, pembayaran, ledger, kehadiran, tiket Event D, dan sampel DLQ. Tiket Event A memakai audit `worker:ticketing` dari domain service. Rantai audit tetap valid (e2e: `audit chain valid`).
- **Env baru (opsional).** `DEMO_EVENT_HOURS` (1..72) dan `PUBLIC_BASE_URL` untuk URL verifikasi di PDF sertifikat; fallback `http://127.0.0.1:3017`. Compose belum meneruskan keduanya, jadi skrip demo memakai `run -e`.

## demo-reset (`scripts/demo/reset.sh`, `make demo-reset DEMO_MODE=true CONFIRM=1`)

- **Gerbang pengaman.** `DEMO_MODE=true` dan `CONFIRM=1`. Nama project dicek tiga cara: `COMPOSE_PROJECT_NAME`, `name:` di compose, dan project kontainer aktif harus `eventbemhim`. `DRY_RUN=1` hanya mencetak langkah.
- **Urutan langkah**
  1. stop api, worker, absensi;
  2. purge semua antrean vhost `eventbem` kecuali `amq.gen-*`. Antrean utama tidak berawalan `eventbem.`, dan pesan basi merujuk id DB lama, sehingga semuanya dikosongkan;
  3. `DROP DATABASE … WITH (FORCE)` lewat psql superuser di kontainer DB. Volume tidak dihapus. DB `absensi` dibuat ulang dengan owner `absensi`, lalu dialihkan ke `absensi_owner` oleh absensi-db-init; DB `eventbem` dibuat oleh db-init;
  4. one-shot db-init, absensi-db-init, migrate (`up --no-deps --no-build --force-recreate --exit-code-from`);
  5. seed;
  6. start absensi, api, worker; tunggu healthy dan pesan DLQ;
  7. `post-seed.sh`: gerbang Event A dan self-check angka eksak.
- **Belum dijalankan sungguhan.** Reset tidak dijalankan pada stack bersama karena destruktif. Yang diuji: dry-run, `bash -n`, serta akses psql superuser via socket di kedua kontainer DB (SELECT saja).

## Makefile

- **Nama artefak mengikuti kontrak `docs/tools/metrics.mjs` (§10.5):** `go-test-*.json`, `cover-*.out`, `vitest*.json`, `playwright*.json`, `e2e-*.log`. Nama yang memuat `integration` dihitung sebagai uji integrasi. Sudah diuji: metrics.mjs (dengan `--out` ke scratchpad, berkas laporan tidak ditimpa) membaca go 222/222, cakupan 27,1%, web 106/106, e2e 20/20.
- `test`: `go test -json -coverprofile` kedua modul ke `artifacts/go-test-{backend,absensi}.json` dan `cover-*.out`; vitest ke `artifacts/vitest.json`; lalu `test-summary`. Semua suite tetap dijalankan, dan target gagal di akhir bila ada yang merah.
- `test-integration` (baru): `-tags integration` lewat `heavy.sh`, keluaran ke `go-test-integration-*.json` dan `cover-integration-*.out`.
- `e2e`: vertical-slice (log `e2e-vertical-slice.log` dan ringkasan JSON) ditambah Playwright (`playwright.json`) bila `web/playwright.config.*` ada.
- `ci`: target lama ditambah cek `gofmt -l` dan `npm run lint`.
- Target baru: `demo-reset`, `demo-seed`, `demo-accounts`, `demo-check`, `report-metrics`. `laporan` dan `slides` kini memanggil npm script docs/tools. Target lain tidak berubah. Regex `help` sekarang memuat angka sehingga `e2e` ikut tampil.

## verify-dod.sh (D1..D7)

- D1 dan D2 tidak diubah.
- **D3a.** Menjalankan vertical-slice; memeriksa semua templat mailer (kecuali `mailtest`) pernah tercatat di `email_log`; memeriksa Mailpit bila compose tes aktif.
- **D3b.** Memeriksa ada payment `tripay` non-simulated dengan `provider_ref`, ada `email_log` `mailtest` terkirim (≤2), dan `/auth/google/login` mengalihkan ke accounts.google.com. Item yang belum terpenuhi dilaporkan `BLOCKED-EXTERNAL` beserta bukti.
- **D4.** `make test` (JSON), hasil e2e, CI (`gh run list` main; bila tidak hijau, `DOD_RUN_CI=1` menjalankan `make ci`), dan kesegaran `metrics.json` (24 jam).
- **D5.** gitleaks atas riwayat git (laporan disensor ke artifacts), grep PII dari `.agent/pii-patterns.txt` pada berkas terlacak dan diff yang belum di-commit (hanya jumlah dan nama berkas), lalu `TestSecurity_*` (termasuk tag integration lewat `heavy.sh`, keluaran `go-test-integration-security-*.json` sehingga ikut terbaca metrics.mjs).
- **D6.** Berkas ops/README/RUBRIK; PDF ≤5 MB; PPTX ≤15 slide, tanpa slide tersembunyi, ≤15 MB; setiap `.drawio` punya PNG; `check:report`, `check:claims`, `check:refs` (bila berkas skripnya ada).
- **D7.** Author commit = `git config user.email`, tanpa trailer atribusi, `main` sudah terdorong, dan MORNING_REPORT memuat semua bagian wajib.
- **Opsi.** `DOD_FAST=1` (tanpa suite berat), `DOD_SKIP=D3a,…`. Kode keluar 0, 1 (FAIL), atau 3 (SKIP). Tabel juga ditulis ke `artifacts/dod.json`.

## Verifikasi

- `go test ./cmd/seed/` hijau.
- Integrasi (`heavy.sh go test -tags integration -run TestSeed`) hijau: angka persis, idempoten, dan uji SEC-SEED-ADMIN tetap lulus.
- Seed baru dijalankan dua kali terhadap stack (binari linux di-mount ke `/app/seed`, image bersama tidak di-rebuild). `post-seed.sh` PASS semua: Event A 95/87, saldo ledger 3.175.000, device 1, sertifikat HIMA 26, sisa kursi C 2, DLQ 1.
- vertical-slice tetap 20/20 sesudah seed baru.
