# api-gaps: celah backend, mitra, dan sinkron OpenAPI (gelombang 2)

Ditulis oleh agen api-gaps. Wilayah: `backend/**` (kecuali `backend/cmd/seed/**`), `absensi/**`, kedua `openapi.yaml`,
`web/src/api/schema.d.ts` (hasil codegen saja).

## Inventaris rute vs PLAN §6

Skrip pembanding (rute `reg.Handle` vs `paths` OpenAPI) kini hanya menyisakan rute uji (`/uji-*`, `/orgs/{orgID}/ping` di
berkas `_test.go`). Sudah ada sebelumnya: `GET /orgs/{orgID}/dashboard` (KPI + funnel kumulatif), `attendances/manual`,
`GET/PATCH /me`, `POST /me/consents/{purpose}/withdraw`.

## Rute dan bidang baru

- `POST /orgs/{orgID}/events/{eventId}/gates/resync` (org-member): 202 `{queued}` = jumlah tiket event. PUT ulang berjalan di
  latar (goroutine, `context.WithoutCancel`, batas 5 menit) lewat `absensisync.ResyncEvent`; audit `gates.resync_requested`.
  Satu putaran per event (409 `RESYNC_IN_PROGRESS`), draf 409 `EVENT_NOT_ACTIVE`, tanpa klien absensi 503
  `ABSENSI_NOT_CONFIGURED`. Kegagalan per tiket dicatat absensisync dan diulang sweeper.
- `is_demo` di EventSummary/Event dan item `upcoming_events` dashboard: diturunkan dari `users.is_demo` pembuat event
  (`events.created_by`), tanpa migrasi dan tanpa mengubah seed. Konsekuensi: event yang dibuat akun demo lewat panel juga
  berlabel demo (wajar untuk lingkungan demo). Di OpenAPI opsional agar mock web tetap valid.
- PaymentChannel: respons `GET /payments/channels` kini memakai bentuk kontrak (`type`, `fee_flat_idr`, `fee_customer_idr`
  bila `amount` diisi, `minimum/maximum_amount_idr`, `icon_url` null, `expiry_minutes`) + `requires_phone` (OVO). Sebelumnya
  JSON mentah (`fee_flat`, `min_amount`) tidak cocok dengan web. `type=redirect` untuk DANA/SHOPEEPAY/OVO/LINKAJA.
- Payment (`POST registrations/{id}/payments`, `GET payments/{id}`, `POST payments/{id}/check`): ditambah bidang kontrak
  `amount_idr`, `fee_customer_idr`, `total_idr`, `provider_ref`, `superseded_at`, `updated_at`. Bidang lama (`reference`,
  `amount`, `fee_customer`, `total_amount`, `superseded`) tetap dikirim karena dipakai `scripts/e2e/vertical-slice.sh`;
  di OpenAPI ditandai `deprecated`.
- Sertifikat: `GET /me/certificates` menambah `registration_id`, `recipient_name`, `current_version`, `event{EventRef}`;
  `GET /verify/{code}` menambah `recipient_name`, `event_title`, `event_date` (nilai sama, tanpa data tambahan). Status
  `unavailable` (data dihapus) didokumentasikan.

## Perbaikan followup gelombang 1

- Pembatalan event: urutan kunci baku registrations → payments → tickets → events. Attempt aktif hanya dikunci untuk
  registrasi yang sudah dikunci (JOIN), jadi tidak ada siklus dengan callback PAID (lockReg → lockPayment → events).
- ticketing: `Issue` sudah mengunci registrasi FOR UPDATE dan melewati status selain `confirmed` (tidak diubah).
- notify `payment.expired`: email hanya bila attempt masih `EXPIRED`, registrasi masih `expired`, pemilik belum dihapus
  (`ShouldSendPaymentExpired`), sehingga PAID terlambat/refund tidak menerima email kedaluwarsa.
- absensi 429: `MANUAL_ENTRY_LOCKED` (input kode pendek), `RATE_LIMITED` (3 r/s perangkat), `ENROLL_LOCKED` (pemasangan).
  Pemindai (`isManualLocked` di core.js) hanya mengunci input manual untuk `MANUAL_ENTRY_LOCKED`; 429 lain diantrekan ulang
  sesuai Retry-After. Body tanpa kode dianggap kunci manual (kompatibel).
- Pesan BELUM_DIBUKA: "Tiket baru berlaku mulai 17/10 pukul 06.00 WIB."; KEDALUWARSA: "Masa berlaku tiket berakhir 17/10
  pukul 18.30 WIB. Arahkan ke meja panitia." (MICROCOPY + tanggal agar tidak ambigu lintas hari).
- Cache `immutable` untuk `/absensi/vendor/*` dan `/absensi/fonts/*` sudah ada (A3); diverifikasi, tidak diubah.

## OpenAPI

- Backend: path baru (close GET, resync 409/503, payments/{id}, ledger sponsor/expense/reverse, refunds
  `mark-completed` menggantikan `complete`, org stream ticket, `/ping`), respons `ServiceUnavailable`. Skema disesuaikan
  ke implementasi: LedgerEntry/LedgerPage (`amount`, `direction in|out`, `summary`, `next_before`), Refund, RefundComplete,
  CloseInfo, AuditEntry/AuditEntryList (`next_before_seq`), AuditVerifyResult, QueueInfo/QueueInfoList, SystemHealth,
  ComponentHealth, DlqMessage/DlqPeek, RequeueRequest/Result, IntegrationFlow(s), parameter audit (`before_seq`, filter).
- Absensi: kode 429 dan contoh pesan jendela.
- `redocly lint` 0 error 0 warning untuk keduanya. `schema.d.ts` diregenerasi; `tsc --noEmit` web (tanpa `src/tmpdebug`)
  bersih.

## Tes

- Unit: `go test ./...` backend dan absensi hijau; `node --test absensi/web/tests/core.test.mjs` 21/21.
- Integrasi (heavy.sh): attendance (resync), events (baru: is_demo + batal event dengan attempt aktif), certificate
  (baru: me/certificates kontrak; verify alias), payment, registration (dashboard), notify, absensi httpapi (kode 429)
  dan cmd/absensi hijau.
