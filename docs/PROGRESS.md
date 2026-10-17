# PROGRESS — Eventbemhim (sumber kebenaran status loop)

- **T0**: 2026-10-17 04:09:54 WIB (plan v2 disetujui)
- **H** (batas pagi): 2026-10-17 09:00 WIB. Setelah H loop tetap lanjut memoles selama `main` bisa didemokan.
- Dead-man switch kedaluwarsa: 12:00 WIB.

## Gate (jam absolut, tidak digeser)

| Gate | Jam (WIB) | Target | Status |
|---|---|---|---|
| G1 | 04:55 | M0 hijau + push | TERCAPAI 04:48 (2af938d) |
| G2 | 06:30 | Irisan vertikal API+CLI (daftar → bayar → tiket → scan → hadir → sertifikat → /verify, audit & ledger) | TERCAPAI 05:49 (vertical-slice 20/20, bd8f547); diverifikasi ulang 06:31: 20 PASS 0 FAIL |
| G3 | 07:30 | FEATURE FREEZE | TERCAPAI 07:30 (91e3993; make e2e 20+16+20, dod D1-D6 PASS) |
| G4 | 08:30 | M10b dokumen final dari kondisi nyata | TERCAPAI 07:40 (PDF 19 hlm 2,71 MB; PPTX 15 slide 830 dtk; check:report/format/claims/refs LULUS; e607521) |
| G5 | 08:50 | M11b + tag `demo-ready` | TERCAPAI 07:46 (make dod D1-D7 PASS 07:44; tag demo-ready @42fb0f9) |

## Sedang berjalan

- 22:00 — **SIAP DIKUMPULKAN.** Laporan `Tugas_Kelompok3.pdf` 19 hlm dan `.pptx` 15 slide, `check:report --final` LULUS; video demo 4:19 di https://youtu.be/qzKiBhh131Y; aplikasi produksi live (RBAC, data contoh 7 event). Sisa: tag `v1.0-pengumpulan` + Release, email ke dosen (user), presentasi Minggu 11-12.
- 18:08 — **Fase 1 backend + web 2b LIVE di domain** (`2e27f01`): merge prod-ready, e2e 4 browser hijau setelah demo-reset lokal, backup pra-deploy di server `~/eventbemhim-backups/pra-fase1-*`, `TRIPAY_CALLBACK_VERIFY=detail`, migrasi prod 00121, readyz ok. DEMO_MODE prod belum diubah (tunggu user). `identitas.local.json` dibuat (5 NPM; Tomi, Ihza, nama kelompok, tanggal belum). Berikutnya: BL-59 UI pengumuman, BL-12, BL-60, lalu render final laporan/slide/video dan pengumpulan.
- 17:08 — Dilanjutkan setelah limit. Backend fase 1 di-resume: task `wd9lfghej` (run `wf_0dec3044-2e6`). Web fase 2b diluncurkan paralel: task `wz6cf39aq`, run `wf_56df4761-b4c` (scaffold, 7 jalur, review dan perbaikan, integrasi; tanpa e2e sampai backend di-merge).
- 14:35 — **Jeda karena limit pemakaian.** Web fase 2a **live di domain** (`5588a22`, dicek di Chrome/iPhone WebKit/Pixel: semua rute 200, h1 benar, tanpa scroll horizontal). Backend fase 1 **dihentikan rapi** (task `w386t0v78`) dengan 26 agen selesai; worktree `../eventbemhim-prod` berisi 254 berkas berubah yang belum di-commit, jangan dibuang. Lanjutkan dengan `Workflow({scriptPath: '~/.claude/projects/-Users-dandi-dev-eventbemhim/c950121b-f365-445f-bcea-04f787588723/workflows/scripts/prod-ready-backend-wf_f7cfcbe5-293.js', resumeFromRunId: 'wf_0dec3044-2e6'})`. Hasil per agen: `.agent/backlog/phase1-results.json`. Web fase 2b (7 jalur: checkout, akun, publik, panel-event, panel-peserta, panel-keuangan, admin; didahului scaffold stub/anchor + regenerasi schema.d.ts dari worktree) **belum diluncurkan**. Catatan: peringatan CSP di Safari berasal dari iframe JS Detections Cloudflare (BL-35, langkah user), bukan dari aplikasi. Sebelum deploy backend baru, `TRIPAY_CALLBACK_VERIFY=detail` wajib di `.env` server, karena API menolak start tanpa itu.
- 14:05 — **Web fase 2a selesai** (`wf_fa4ba256-368`): poles a11y, grup Gerai ritel, `/syarat` + `/kebijakan-refund` (DRAF, BL-23 menunggu tinjauan user), favicon/robots/og, lazy-load halaman auth/dokumen, anggaran bundel 202 KiB (masuk CI), e2e chrome/webkit/iphone-13/pixel-5: 59 lulus, 2 dilewati, 0 gagal. Teks yang menjanjikan refund diselaraskan dengan kebijakan tanpa refund. Backend fase 1: 22 agen selesai, gelombang 3 + review masih berjalan.
- 12:45 — Redesain B selesai dan **live di domain** (`647a974`; Playwright 20/20, laporan 19 hlm, slide 15). Web fase 2a berjalan di repo utama: task `wss5t2svp`, run `wf_fa4ba256-368` (poles a11y, grup Gerai ritel, halaman S&K + Kebijakan Refund, meta/favicon/robots, bundel, e2e WebKit/HP). Backend fase 1 di worktree: task `w386t0v78`, run `wf_0dec3044-2e6` (dimulai ulang 11:58 setelah keputusan user: tanpa refund, SSL Flexible, rotasi oleh user, backup lokal).
- 11:50 — Run 11:40 gagal total karena limit mingguan (tanpa perubahan berkas). Diluncurkan ulang di **git worktree `../eventbemhim-prod` (branch `prod-ready`)** agar terisolasi dari uji tampilan: task `waqtvw9oz`, run `wf_f35ba538-388`. Redesain B dilanjutkan (resume, tinggal b-integrasi + b-dokumen): task `wy1knaudz`.
- 11:40 — **Siap produksi, fase 1 (backend/infra)** berjalan paralel: task `wiju80n0w`, run `wf_f7cfcbe5-293`, 8 jalur (A akun/pagar demo, B pembayaran, C email, D event/sertifikat, E1 peserta, E2 pemindai, F1 backup/deploy/CI, F2 observability) → review 2 lensa → perbaikan. Backlog: `.agent/backlog/prod-readiness.json` (87 butir). Fase 2 (bagian web + BL-84/85/86 + RBAC BL-60) menyusul setelah redesain B di-merge.
- 11:00 — Redesain tampilan B (Teal Berani) berjalan: task `wgr5ylqnd`, run `wf_cca32f3e-f34`.
- 07:50 — **G5 tercapai** (tag demo-ready). Penutupan: make dod final, demo-reset data demo, prosedur DONE.
- 07:43 — G4 tercapai 07:40; tes flaky DLQ diperbaiki (4995209); `make dod` penuh berjalan untuk G5 (log: artifacts/dod-g5.log).
- 07:30 — **G3 freeze** `91e3993`; mailtest 1 email terkirim (D3b); MORNING_REPORT lengkap (D7). Berikutnya: docs-final-g4 (G4 08:30), lalu M11b + tag demo-ready (G5 08:50).
- 06:01 — Workflow **Gelombang 2** berjalan: task `ws0tj33oy`, run `wf_a7ad61b5-04e` (Tahap 1: w-panel, w-admin-core, api-gaps, seed-dod, docs-m10, pdp-ops; Tahap 2: sec-m9, e2e-playwright; integ-g3; docs-final-g4). Script: `~/.claude/projects/-Users-dandi-dev-eventbemhim/c950121b-f365-445f-bcea-04f787588723/workflows/scripts/gelombang2-eventbemhim-wf_a7ad61b5-04e.js`.
- 05:57 — Commit `bd8f547`: backend lengkap + irisan vertikal G2 (20/20) + perbaikan SEC-SEED-ADMIN. **G2 tercapai 05:49.**
- 05:33 — Commit `87efe69` ter-push: absensi lengkap (B1+B2), web fondasi (C1), diagram + draf Bab I-III + slide outline (D1), perbaikan SEC-ABS-DB & SEC-ABS-IP (live terverifikasi). Gelombang 1 masih menunggu A2-payment/A2-attendance/A2-async lalu A3 integrasi.
- 04:55 — Workflow **Gelombang 1** berjalan: task `ww1htne60`, run `wf_08924d48-7b5` (A1 platform → A2 5 domain → A3 integrasi irisan vertikal G2; B absensi API+UI; C frontend fondasi; D diagram + Bab III). Script: `~/.claude/projects/-Users-dandi-dev-eventbemhim/c950121b-f365-445f-bcea-04f787588723/workflows/scripts/gelombang1-eventbemhim-wf_08924d48-7b5.js`. Antrean berikut: perbaikan SEC-ABS-DB, M7 panel/admin, M8, M9, M10b, M11.
- 04:48 — **M0 selesai & ter-push** (`2af938d`): D1+D2 PASS. G1 tercapai.
- (selesai) 04:24 — Workflow **M0 fondasi**: task `wr06j2hz3`, run `wf_ca81ce41-331` (8 agen paralel: backend, absensi, web, infra, openapi, docs, desain, laporan → integrasi compose). Script: `~/.claude/projects/-Users-dandi-dev-eventbemhim/c950121b-f365-445f-bcea-04f787588723/workflows/scripts/m0-fondasi-eventbemhim-wf_ca81ce41-331.js`. Berikutnya: verifikasi, commit/push, lalu luncurkan track A (M2), B (M5), C (M1-b/M7), D (M10a).
- Cron: watchdog `0a0502b5` (7,27,47 * * * *); gate G1 `7a80148f` 04:56, G2 `ba428edd` 06:31, G3 `4e6f27e8` 07:31, G4 `8ca127ab` 08:29, G5 `0690854c` 08:49.
- Dead-man switch: `com.eventbemhim.resume` aktif (tiap 30 mnt, kedaluwarsa 12:00).

## Koreksi tertunda (orkestrator, setelah tahap 1 Gelombang 2)

- [x] (06:30) Nama org kedua: "HIMA Teknik Informatika" -> **"HIMA Teknologi Informasi"** (keputusan user §2). Ubah di backend/cmd/seed/main.go (+ upsert org `SET name = EXCLUDED.name` untuk org buatan seed agar DB ikut terkoreksi), README.md, docs/ops/runbook.md, docs/pdp/ROPA.md, docs/decisions/a3-integrasi.md, lalu jalankan seed ulang.

## Milestone

- [x] M0a Gerbang pra-tidur — LULUS 04:24 (lihat DECISIONS.md)
- [x] M0 Fondasi (04:48)
- [x] M1 Desain
- [x] M2 Core (05:27)
- [x] M3 Payment (05:49, sandbox nyata)
- [x] M4 Async (05:49)
- [x] M5 Mitra absensi (05:33)
- [x] M6 Hadir → sertifikat (05:49)
- [x] M7 Frontend (07:19)
- [x] M8 Pengujian (07:19)
- [x] M9 Hardening (07:19)
- [x] M10a Draf dokumen / M10b Final (07:40)
- [x] M11a Freeze / M11b Final (07:46)

## SHOULD (§10.3) — status

| Item | Status |
|---|---|
| UI Integrasi/DLQ | DONE (admin /admin/integrasi) |
| Playwright penuh | DONE (20/20 + a11y) |
| CI hijau | DONE (CI main hijau) |
| Ganti metode bayar | DONE (attempt baru menggantikan attempt aktif: superseded_at) |
| Check-in manual | DONE (POST attendances/manual + UI kehadiran) |
| Refund UI lengkap | DONE (panel refund: tandai dikembalikan + catatan) |
| SSE | DONE (stream ticket + EventSource peserta & panel) |
| Reissue/pratinjau sertifikat | DONE (POST certificate/preview, certificates/{id}/reissue) |
| Unlink Google | DONE (POST /auth/google/unlink) |
| Video demo | DEFERRED — storyboard+naskah siap; rekaman setelah dokumen final bila waktu cukup |
| docs/pdp lengkap | DONE (ROPA, RETENSI, DPIA, PROSESOR, COMPLIANCE_MATRIX) |
| Impor CSV Google Form | DEFERRED — prioritas rendah, tidak dibutuhkan alur demo |

## Log

- 04:09 T0. 04:10–04:2x M0a: settings.local.json (deny-list, attribution kosong), .env dari transkrip asli (600 + backup), smoke test Tripay/SMTP/Google lulus, gitleaks + drawio terpasang, toolchain Go 1.27.2 + ffmpeg Playwright terunduh, materi dosen disalin ke ~/.eventbemhim/dosen.
