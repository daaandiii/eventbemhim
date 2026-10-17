# Keputusan agen integ-g3: integrasi feature freeze (G3)

Agen: integ-g3. Tanggal: 2026-10-17 (06:47 sampai sekitar 07:20 WIB). Wilayah: integrasi lintas modul (boleh menyentuh berkas
mana pun untuk memperbaiki integrasi, boleh docker compose). Tanpa commit/push, tanpa `graphify update`.

## Yang dijalankan

1. Backend dan absensi: `gofmt -l`, `go build`, `go vet`, `go test ./...` hijau. Web: `npm run build` (tsc + vite), vitest
   109/109, Biome bersih.
2. `docker compose config -q` (juga dengan compose tes), `heavy.sh docker compose build`, `docker compose up -d --wait`,
   `docker compose --profile tools run --rm seed` (idempoten). Image api/worker dibangun ulang dua kali lagi setelah perbaikan
   backend di bawah. Stack dibiarkan berjalan.
3. `make e2e` (vertical-slice 20/20, Playwright 20/20 terhadap :3017 dengan image baru), `scripts/e2e/email-flows.sh`
   (baru, 16/16), `bash scripts/verify-dod.sh`.
4. Smoke UI Chrome headless (skrip di scratchpad, kredensial dari .env tanpa dicetak): `/`, `/events`, `/login`, `/privasi`,
   `/absensi/`, guard `/app` `/panel` `/admin`, lalu per peran peserta (`/app`), panitia BEM (`/panel/<org>`, events, dana),
   admin (`/admin/integrasi`, `/admin/audit`): 17/17 tanpa pelanggaran CSP dan tanpa galat konsol selain 401 refresh awal.
   Header CSP enforce ber-nonce terpasang di SPA, CSP ketat di `/api/` dan `/absensi/`. Followup sec-m9 W1 dicek manual:
   Dialog Radix (intip DLQ di `/admin/integrasi`, tanpa mutasi) terbuka di bawah CSP enforce, `<style>` runtime ber-nonce,
   scroll terkunci, nol pelanggaran CSP.

## Perbaikan integrasi

- **docker-compose.yml** (followup w-admin-core, seed-dod): build args web `VITE_PDP_CONTROLLER_NAME`,
  `VITE_PDP_CONTACT_EMAIL`, `VITE_CERT_OFFICIAL` dari `PDP_CONTROLLER_NAME`, `PDP_CONTACT_EMAIL`, `CERT_OFFICIAL`; env seed
  `DEMO_EVENT_HOURS` (default 8) dan `PUBLIC_BASE_URL` (kosong = fallback seed). Skrip demo yang meneruskan lewat `run -e`
  tetap berfungsi (nilai `-e` menimpa).
- **a11y detail event** (followup e2e-playwright): `web/src/pages/EventDetail.tsx` kini satu lapis `div` per grup `dt`/`dd`
  langsung di bawah `dl`; ikon `aria-hidden` dipindah ke kolom grid. Aturan axe `dlitem` lulus.
- **Email hapus akun selalu masuk DLQ (bug, PDP).** Produsen `internal/registration` menurunkan kunci `email_enc` dengan label
  `eventbemhim/user-erased-email`, konsumen `internal/notify` dengan `eventbemhim/erased-email`, sehingga setiap `user.erased`
  gagal permanen ("email_enc tidak bisa dibuka"). Label produsen disamakan dengan konsumen; konsumen tetap menerima label lama
  agar pesan lama di DLQ bisa di-requeue. Tes kontrak `TestErasedEmailContractWithNotify` (registration -> notify) dan kasus
  legacy di `TestErasedEmailRoundTrip`. Dua pesan DLQ hasil uji saya di-requeue lewat API admin dan terkirim (suppressed
  reserved_domain); DLQ kembali hanya berisi sampel demo `absensi-sync` (1).
- **Email pembayaran kedaluwarsa tidak pernah terkirim (bug).** Notify berbasis state (hanya bila registrasi sudah expired),
  tetapi `payment.expired` dari callback/cek status dikonsumsi saat registrasi masih `pending_payment`, dan
  `ExpireRegistrations` tidak mengemit apa pun. Kini sweeper mengemit ulang `payment.expired` untuk attempt EXPIRED terakhir
  saat meng-expire registrasi; dedupe notify (`payment_id:payment_expired`) mencegah email ganda. Tes integrasi baru
  `ExpiredCallbackThenHoldReemits`; asersi jalur batas keras disesuaikan (2 event: expireHard + sweeper).
- **View 360 panel menampilkan enum mentah** (temuan e2e-playwright): `Participant360.tsx` kini memakai label MICROCOPY §10
  untuk status pembayaran ("Lunas BRIVA", penanda "Simulasi" menggantikan "(sandbox)") dan label tiket baru di
  `copy/panel.ts` (`ticket.status.issued|used|void` = Terbit, Sudah dipakai, Dibatalkan; "{status}, versi {n}"). Label tiket
  belum ada di MICROCOPY.md, jadi dipilih yang selaras dengan kalimat hak hapus ("tiket yang belum dipakai dibatalkan").
  Asersi ditambahkan ke tes view 360.
- **Instruksi bayar hilang setelah muat ulang** (followup w-admin-core): read model `regview` kini memuat
  `payments.instructions` (selalu array) di `GET /me/registrations[/{id}]`, sesuai skema `Payment.instructions`. `method_name`
  tetap tidak ada (tidak disimpan di DB); web memakai fallback `method`. Tes `TestInstructionsJSON`.

## D3a dan alur email

- `scripts/e2e/email-flows.sh` (baru) memicu templat di luar irisan vertikal lewat API: verify, account_exists, reset,
  payment_expired (Tripay sandbox nyata + tripaysim EXPIRED + sweeper), certificate_reissued (sertifikat peserta demo di event
  `e2e-*`), erased (akun uji). Penerima selalu `example.com` (disuppress `reserved_domain`, tetap tercatat di `email_log`).
- Dua fixture DB yang ditandai di skrip: (1) verifikasi email akun uji `e2e.mail.*@example.com`, karena kode OTP hanya dikirim
  lewat email dan domain example.com disuppress; (2) `hold_until` registrasi uji dimajukan ke masa lalu agar sweeper berjalan
  tanpa menunggu hold habis. Event uji dibatalkan di akhir.
- `verify-dod.sh` D3a: menjalankan email-flows (mode non-fast) dan mengecualikan `google_linked` selain `mailtest`, karena
  butuh login Google live; PLAN §13 menyatakan butir yang butuh tindakan manusia (login Google live) masuk §14. Catatan D3a
  menyebut bila google_linked belum tercatat.
- `make e2e` ikut menjalankan email-flows. Log sengaja `artifacts/email-flows.log` (bukan `e2e-*.log`) agar angka e2e di
  `docs/laporan/metrics.json` (metrics.mjs) tidak berubah diam-diam saat freeze; keputusan memasukkannya ke metrik diserahkan
  ke pemilik laporan.

## Catatan

- Data uji yang tertulis ke DB demo: event `e2e-mail-*` (dibatalkan), akun uji yang sudah dihapus, sertifikat peserta demo di
  event `e2e-1792194694` naik versi (terbit ulang), plus event/registrasi e2e dari vertical-slice dan Playwright seperti biasa.
- Rute backend vs `paths` OpenAPI dibandingkan ulang: tidak ada rute kode yang hilang dari spesifikasi.
