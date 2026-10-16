# PROGRESS — Eventbemhim (sumber kebenaran status loop)

- **T0**: 2026-10-17 04:09:54 WIB (plan v2 disetujui)
- **H** (batas pagi): 2026-10-17 09:00 WIB. Setelah H loop tetap lanjut memoles selama `main` bisa didemokan.
- Dead-man switch kedaluwarsa: 12:00 WIB.

## Gate (jam absolut, tidak digeser)

| Gate | Jam (WIB) | Target | Status |
|---|---|---|---|
| G1 | 04:55 | M0 hijau + push | menunggu |
| G2 | 06:30 | Irisan vertikal API+CLI (daftar → bayar → tiket → scan → hadir → sertifikat → /verify, audit & ledger) | menunggu |
| G3 | 07:30 | FEATURE FREEZE | menunggu |
| G4 | 08:30 | M10b dokumen final dari kondisi nyata | menunggu |
| G5 | 08:50 | M11b + tag `demo-ready` | menunggu |

## Sedang berjalan

- 04:2x — M0a gerbang pra-tidur (inline). Berikutnya: workflow M0 fondasi.

## Milestone

- [x] M0a Gerbang pra-tidur (lihat DECISIONS.md tabel smoke test)
- [ ] M0 Fondasi
- [ ] M1 Desain
- [ ] M2 Core
- [ ] M3 Payment
- [ ] M4 Async
- [ ] M5 Mitra absensi
- [ ] M6 Hadir → sertifikat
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
