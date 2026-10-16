# MORNING REPORT — Eventbemhim

> Laporan bergulir: diperbarui setiap milestone/gate oleh orkestrator. Pembaruan terakhir: 2026-10-17 06:02 WIB.

## Status singkat

- **M0a gerbang pra-tidur: LULUS** (04:25). Semua smoke test wajib lulus; otomasi Word timeout sehingga PDF laporan dirender lewat Chrome (lihat DECISIONS.md).
- **M0 fondasi: SELESAI** 04:48 (D1 compose sehat + satu port, D2 rute publik/internal benar). Gelombang 1 (backend domain, mitra absensi, frontend, diagram) berjalan sejak 04:55.
- **Gelombang 1 SELESAI** 05:51: backend lengkap (auth+Google, event, pembayaran Tripay, RabbitMQ, kehadiran, sertifikat PDF), mitra absensi + UI pemindai, frontend publik/peserta, diagram & draf Bab I-III. Irisan vertikal API 20/20 PASS.
- Gelombang 2 berjalan sejak 06:01: panel panitia & admin UI, celah API, seed demo lengkap, make dod, keamanan (CSP enforce, tes OWASP), e2e Playwright, dokumen final.

## Gate

| Gate | Target | Status |
|---|---|---|
| G1 04:55 | M0 hijau + push | TERCAPAI 04:48 |
| G2 06:30 | irisan vertikal API+CLI | TERCAPAI 05:49 (20/20 langkah, Tripay sandbox nyata) |
| G3 07:30 | feature freeze | menunggu |
| G4 08:30 | dokumen final | menunggu |
| G5 08:50 | tag demo-ready | menunggu |

## Cara menjalankan (sementara)

```bash
cd ~/dev/eventbemhim
docker compose up -d --build     # hanya port 127.0.0.1:3017 yang terbuka
open http://localhost:3017
```

## Keputusan yang perlu Anda ambil

1. Konfigurasi domain/Cloudflare/nginx dan Google Console (docs/ops/manual-steps.md, setelah ditulis).
2. Isi identitas kelompok di `docs/laporan/identitas.local.json`, lalu `make laporan slides`.
3. Kosongkan `MAIL_SMTP_RECIPIENT_ALLOWLIST` dan `MAIL_SMTP_MAX_SENDS` di `.env` bila email sudah boleh dikirim ke semua peserta.
4. Rotasi kredensial (Tripay, Google secret, SMTP) sebelum URL dibagikan ke peserta nyata.

## BLOCKED / DEFERRED

- (belum ada)

## Beres-beres pagi

Lihat `docs/RESUME.md` (matikan dead-man switch, hapus deny `AskUserQuestion`/`EnterPlanMode`, `/goal clear` bila perlu).
