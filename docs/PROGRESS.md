# PROGRESS — Eventbemhim (sumber kebenaran status loop)

- **T0**: 2026-10-17 04:09:54 WIB (plan v2 disetujui)
- **H** (batas pagi): 2026-10-17 09:00 WIB. Setelah H loop tetap lanjut memoles selama `main` bisa didemokan.
- Dead-man switch kedaluwarsa: 12:00 WIB.

## Gate (jam absolut, tidak digeser)

| Gate | Jam (WIB) | Target | Status |
|---|---|---|---|
| G1 | 04:55 | M0 hijau + push | TERCAPAI 04:48 (2af938d) |
| G2 | 06:30 | Irisan vertikal API+CLI (daftar → bayar → tiket → scan → hadir → sertifikat → /verify, audit & ledger) | TERCAPAI 05:49 (vertical-slice 20/20, bd8f547); diverifikasi ulang 06:31: 20 PASS 0 FAIL |
| G3 | 07:30 | FEATURE FREEZE | menunggu |
| G4 | 08:30 | M10b dokumen final dari kondisi nyata | menunggu |
| G5 | 08:50 | M11b + tag `demo-ready` | menunggu |

## Sedang berjalan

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
- [ ] M1 Desain
- [x] M2 Core (05:27)
- [x] M3 Payment (05:49, sandbox nyata)
- [x] M4 Async (05:49)
- [x] M5 Mitra absensi (05:33)
- [x] M6 Hadir → sertifikat (05:49)
- [ ] M7 Frontend
- [ ] M8 Pengujian
- [ ] M9 Hardening
- [ ] M10a Draf dokumen / M10b Final
- [ ] M11a Freeze / M11b Final

## SHOULD (§10.3) — status

| Item | Status |
|---|---|
| UI Integrasi/DLQ | belum |
| Playwright penuh | belum |
| CI hijau | belum |
| Ganti metode bayar | belum |
| Check-in manual | belum |
| Refund UI lengkap | belum |
| SSE | belum |
| Reissue/pratinjau sertifikat | belum |
| Unlink Google | belum |
| Video demo | belum |
| docs/pdp lengkap | belum |
| Impor CSV Google Form | belum |

## Log

- 04:09 T0. 04:10–04:2x M0a: settings.local.json (deny-list, attribution kosong), .env dari transkrip asli (600 + backup), smoke test Tripay/SMTP/Google lulus, gitleaks + drawio terpasang, toolchain Go 1.27.2 + ffmpeg Playwright terunduh, materi dosen disalin ke ~/.eventbemhim/dosen.
