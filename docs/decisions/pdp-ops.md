# pdp-ops: dokumen PDP, operasional, README, lisensi (keputusan default)

Ditulis oleh agen pdp-ops. Wilayah: `docs/pdp/**`, `docs/ops/**` (kecuali `watchdog.md`), `README.md`, `THIRD_PARTY_NOTICES.md`. Sumber: PLAN.md §8.4, §9, §14; docs/spec/verified-facts.md (pasal UU PDP); docs/decisions/*.md; kode di `backend/`, `absensi/`, `web/` (dibaca, tidak diubah); probe GET ke stack 127.0.0.1:3017 (admin health, queues, flows, audit verify).

## Prinsip

- Semua klaim di dokumen diturunkan dari kode yang berjalan, dengan path dan nama tes sebagai bukti. Yang belum ada ditulis "Belum"/"Sebagian", bukan diklaim. Dokumen tidak mengklaim "patuh UU PDP".
- Pasal hanya dari UU 27/2022 (daftar pasal kunci di verified-facts.md). PP 33/2026 disebut tanpa nomor pasal karena belum ada di JDIH resmi. Nomor huruf ayat Pasal 34 tidak dikutip (cukup "antara lain pencocokan atau penggabungan sekelompok data").
- Tanpa nama orang, NPM, email asli, atau nilai rahasia. Admin dirujuk sebagai "email pertama di `ADMIN_EMAILS`"; pengendali sebagai `PDP_CONTROLLER_NAME`/`PDP_CONTACT_EMAIL`.
- Tanpa em-dash dan tanpa pemisah titik tengah di semua berkas milik agen ini.

## Keputusan

1. **Urutan hapus akun** didokumentasikan apa adanya: core menganonimkan + outbox `user.erased` dalam satu transaksi, tombstone pass mitra menyusul asinkron. Ini berbeda dari PLAN §8.4 ("mitra lebih dulu"); dijelaskan sebagai keputusan sadar di COMPLIANCE_MATRIX catatan 1, dengan mitigasi `TICKET_VOID` di webhook core.
2. **`make demo-reset`** awalnya placeholder; selama tugas ini berjalan Makefile diperbarui pemiliknya (`scripts/demo/reset.sh`, lihat `seed-dod.md`). Runbook mendeskripsikan tujuh langkah skrip nyata, `DRY_RUN=1` (diverifikasi: variabel baris perintah make sampai ke lingkungan resep), guard `DEMO_MODE=true CONFIRM=1` + cek nama project, dan jalan terakhir `down -v` → `up -d --build` → `make demo-seed`.
3. **`make demo-accounts`, `demo-seed`, `demo-check`, `report-metrics`** kini ada di Makefile; README dan runbook memakai target nyata itu. Tabel akun dan event di README mengikuti seed terbaru (Event D selesai dengan sertifikat, peserta massal `peserta001..120` tanpa sandi, tiket Event B `peserta2` sengaja belum tersinkron).
4. **`DEMO_MODE`** di `.env` ternyata hanya diparse (`platform.Config.DemoMode`) dan tidak dipakai di mana pun. deploy.md mengoreksi klaim lama ("mengaktifkan seed dan demo-reset").
5. **zxing-wasm** berlisensi MIT (bukan Apache-2.0 seperti tertulis di tugas); yang Apache-2.0 adalah zxing-cpp yang dikompilasi di dalam wasm. THIRD_PARTY_NOTICES mencantumkan keduanya sesuai `absensi/web/static/vendor/NOTICE.txt` dan berkas LICENSE.
6. **THIRD_PARTY_NOTICES** memuat modul Go yang benar-benar ditautkan ke biner produksi (`go list -deps` atas `cmd/{api,worker,seed,tripaysim}` dan `absensi/cmd/absensi`, `GOPROXY=off`), lisensi dari berkas LICENSE di module cache, dan NOTICE Apache-2.0 (go-oidc, prometheus) disalin verbatim. Dependensi transitif npm tidak dienumerasi (rujukan ke package-lock + perintah license-checker).
7. **Lisensi proyek**: repo belum punya LICENSE. README menyatakan hal itu apa adanya (hak cipta pada penulis); memilih lisensi adalah keputusan tim (followup).
8. **Retensi**: angka yang ditegakkan kode (7 hari akun belum terverifikasi, OTP 10 menit + hapus 1 hari, refresh 14 hari, outbox 7 hari, log Docker 10 MB x 3, backup 14 hari) dicatat sebagai fakta. Yang belum ada mekanismenya (akun tidak aktif, `email_log`, `processed_messages`, `inbound_webhooks`, `scans`/`webhook_deliveries` mitra) diberi usulan angka dan ditandai "Belum".
9. **Restore backup menghidupkan lagi akun yang sudah dihapus**: runbook dan deploy.md menambah langkah mengulang penghapusan dari audit `user.erased` setelah restore.
10. **Rotasi kunci multi-nilai**: entri tanpa kid diberi kid `k<posisi>` oleh parser (`audit.ParseKeys`, `authn.ParseSigningKeys`), jadi runbook mewajibkan kid eksplisit saat menambah kunci di depan (`k2:<baru>,k1:<lama>`). Untuk kunci JWT yang bocor, kunci lama dihapus seketika; pengguna sah tidak terputus karena refresh token bukan JWT.
11. **Lembaga PDP belum terbentuk**: templat surat ke lembaga tetap disediakan dan diarsipkan; penerima ditentukan pengendali.
12. **pdp_incidents, dsr_requests, me/restrict** (SHOULD) belum ada; dipenuhi lewat prosedur manual (log insiden di pdp-incident.md, permintaan lewat kontak PDP).
13. Panel admin dan panel panitia di SPA masih placeholder saat dokumen ditulis; runbook memberi jalur API dengan token admin (sandi diketik lewat `read -s`, tidak pernah dari `.env`).
14. manual-steps.md menambah butir 12 (PDP sebelum peserta nyata) di luar §14, ditandai jelas sebagai tambahan.

## Verifikasi

- Pemeriksaan dokumen (skrip di scratchpad, tidak di repo): semua tautan relatif di berkas milik agen ini resolve; tidak ada em-dash atau titik tengah; tidak ada kecocokan pola PII `.agent/pii-patterns.txt`; gitleaks bersih; semua target `make` yang dirujuk ada kecuali `demo-accounts` (followup).
- Probe stack: `/gw-healthz` 200, `/api/healthz` 200, `/metrics` 404, `/privasi` 200, `/absensi/api/v1/status` 404 lewat gateway (diblok, sehingga tidak dipakai sebagai cek publik); admin `system/health`, `queues`, `integrations/flows`, `audit/verify` 200 dengan struktur seperti di runbook. Tidak ada GET `/me/export` ke akun demo agar feed aktivitas demo tidak tercemar.
