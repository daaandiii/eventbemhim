# A2-events: event, pendaftaran, journey, 360, PDP (keputusan default)

Ditulis oleh agen A2-events. Wilayah: `backend/internal/events/**`, `backend/internal/registration/**`.
Sumber: docs/PLAN.md §4b, §4g, §6, §8.4; docs/spec/plan-delta.md; backend/api/openapi.yaml.

## Struktur paket

- `events` (rute publik + CRUD panitia), `events/seats` (kunci kursi, diekspor untuk payment).
- `registration` (rute peserta, panel, PDP), `registration/journey` (fungsi murni `Derive` + funnel),
  `registration/regview` (read model satu query: registrasi + event + attempt + tiket + hadir + sertifikat).

## API seats (untuk paket payment)

- `seats.Acquire(ctx, tx, eventID, now, opts...) (seats.Event, error)`: `events FOR UPDATE`, status published,
  jendela daftar, `COUNT(pending_payment ∪ confirmed) < capacity`. Galat: `ErrNotFound`, `ErrNotPublished`,
  `ErrNotOpen`, `ErrClosed`, `ErrFull`. `seats.IgnoreWindow()` melewati cek jendela (PAID terlambat).
- `seats.Lock` (kunci + hitung tanpa validasi) dan `seats.Check` (murni) juga diekspor.
- `tx` cukup memenuhi `QueryRow` (`*db.Tx` atau `pgx.Tx`). Urutan kunci baku tetap: registrations → payments → tickets → events.
- Jendela daftar default: `registration_closes_at`, atau `ends_at` bila kosong (event berlangsung masih bisa didaftari; seed Event A).

## Pendaftaran

- Idempoten: registrasi aktif (pending/confirmed) untuk (event, user) dikembalikan 200; baru 201. Cek ulang dilakukan
  setelah kunci event (serialisasi per event), plus fallback bila 23505.
- Daftar ulang setelah expired/cancelled = INSERT baris baru (bukan mengaktifkan baris lama) agar tiket lama (UNIQUE
  registration_id) dan riwayat audit tidak bentrok.
- Wajib `Principal.Verified` (403 EMAIL_NOT_VERIFIED). `privacy_notice_version` harus sama dengan versi `privacy_notices`
  terbaru yang efektif (422 NOTICE_OUTDATED / NOTICE_VERSION_UNKNOWN). Consent ditulis append-only (privacy_notice, dan
  promotion bila dicentang) dengan event_id.
- `adult_confirmed` wajib kecuali `allow_minors`; NPM wajib bila `requires_npm` (disimpan ke users.npm).
- Maks 2 pending_payment per user (409 TOO_MANY_PENDING), hanya untuk event berbayar.
- Gratis: langsung confirmed + outbox `ticket.requested{registration_id}` (correlation_id = registration_id), tanpa payment/ledger.
  Berbayar: pending_payment, `hold_until = now + 15 mnt`, `amount_idr` snapshot harga.
- Kunci baris user diambil sebelum kunci event (sejalan dengan erase dan callback, mencegah siklus deadlock).
- Batal peserta: pending tanpa attempt aktif, atau gratis confirmed sebelum mulai (tiket di-void, versi naik, outbox
  `registration.cancelled`). Selain itu 409.
- `certificate_name`: NFC, spasi dirapikan, tanpa karakter kontrol/format, 3 sampai 80 rune (sesuai tugas; OpenAPI menulis
  minLength 2). 409 bila sertifikat sudah ada atau event closed.

## Event panel

- Org-scoped: objek org lain 404. Param URL org memakai `{orgID}` (dibaca `authn.RequireOrgMember`).
- PATCH memakai versi optimistik (409 VERSION_CONFLICT). Transisi: draft→published, published→cancelled (hanya bila 0
  confirmed; pending ikut dibatalkan dengan cancel_reason event_cancelled). Event closed/cancelled tidak bisa diubah.
- Kapasitas tidak boleh di bawah kursi terpakai; harga terkunci bila sudah ada pendaftar aktif.
- Jadwal berubah: `tickets.version + 1` agar sweeper absensi-sync menyinkron ulang pass.
- Kolom `events.slug`/`events.summary` BELUM ada di skema: slug = id event (UUID) dan summary = null. Paket events mendeteksi
  kolom saat start (information_schema) dan otomatis memakainya bila migrasi ditambahkan (lihat followup).

## Journey, 360, dashboard

- `journey.Derive(reg, payment, ticket, attendance, cert, event, now)`; tes tabel 24 kasus. Pending yang hold-nya lewat tanpa
  attempt aktif diturunkan sebagai expired efektif (sweeper menyusul). absent = event closed atau lewat ends_at + close_grace.
- Funnel kumulatif: `journey.Reached` + `journey.Funnel` (tahap lanjut menyiratkan tahap sebelumnya).
- 360: read model DB core, hanya peserta event org itu (selain itu 404), email/NPM dimasking, timeline dari audit_log
  (subject + org/event/registrasi), setiap pembukaan diaudit `participant360.viewed` (tidak tampil di feed peserta).
- `/me/activity`: audit milik user difilter prefix registration/consent/payment/ticket/pass/attendance/certificate/user;
  cursor = seq audit. source_system dipetakan ke enum UI (panel/seed/google-oidc → core, worker:*/smtp → worker).

## PDP

- `/me/export`: JSON (user, consents, registrations, payments, certificates, seluruh riwayat audit subjek), attachment, no-store; diaudit.
- `/me/erase`: `confirm = "HAPUS"`; re-auth = kata sandi benar ATAU login baru < 5 mnt (keluarga refresh token pertama kali
  dibuat atau identities.last_login_at dalam 5 mnt). Gagal re-auth diaudit standalone `user.erase_reauth_failed` (422).
  Ditolak 409 bila masih ada attempt CREATING/UNPAID. Dalam satu tx: pending dibatalkan (user_erased), certificate_name NULL,
  tiket code NULL + void + versi naik, certificate_files dihapus, certificates.recipient_name NULL + erased_at, refresh_tokens/
  identities/auth_codes dihapus, users dianonimkan (email `erased-<id>@erased.invalid`, token_version + 1), outbox
  `user.erased{user_id, email_enc}`, audit `user.erased`. Ledger/audit tidak disentuh. Cookie refresh dihapus.
- `email_enc` = base64url(AES-GCM(DeriveKey(AUTH_CODE_KEY, "eventbemhim/user-erased-email"), email, AAD = user_id)).
  Worker notify mendekripsi dengan `registration.OpenErasedEmail(authCodeKey, userID, enc)`. AUTH_CODE_KEY dibaca dari env
  (platform.Config belum punya field); bila kosong, email_enc dihilangkan dan dicatat warning.

## Lain-lain

- Tidak ada dependensi baru. `golang.org/x/text/unicode/norm` (NFC) sudah ada di go.mod (indirect) dan go.sum.
- `time/tzdata` di-embed di paket events agar validasi timezone tidak bergantung pada image.
- Pagination: registrasi/peserta memakai keyset (created_at, id); daftar event memakai cursor offset opaque.
- Kode tiket hanya keluar dari GET /tickets/{id}/qr (pemilik saja, no-store) dan tidak pernah di-log.
