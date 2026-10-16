# Keputusan A1a: skema DB inti, harness tes, klien absensi

Tanggal: 2026-10-17. Wilayah: `backend/migrations/**` (00001 tidak diubah), `backend/internal/testutil/**`, `backend/internal/absensiclient/**`.

## Migrasi (goose, dijalankan sebagai eventbem_owner)

| Berkas | Isi |
|---|---|
| 00002_platform.sql | DDL platform persis kontrak: audit_head (+ baris awal 1, 0, 32 byte nol), audit_log (+4 indeks, trigger, REVOKE), audit_checkpoints, outbox (+indeks parsial), processed_messages, inbound_webhooks, email_log |
| 00010_identity.sql | organizations, users, org_members, identities, refresh_tokens, auth_codes (code_mac + code_enc), privacy_notices, consents |
| 00020_events_registrations.sql | events (UNIQUE(id, org_id)), registrations (unik parsial aktif) |
| 00030_payments_ledger.sql | payments (unik parsial attempt aktif), FK registrations.confirmed_payment_id, payment_callbacks, refunds, ledger_entries (append-only) |
| 00040_tickets.sql | tickets (short_code Crockford 8, code Crockford 32) |
| 00050_attendance_certificates.sql | attendances, attendance_rejections, certificates, certificate_files, certificate_counters |
| 00060_views.sql | VIEW v_registration_lifecycle |

Default yang saya ambil:
- Satu fungsi `reject_append_only_mutation()` (00002) dipakai trigger audit_log dan juga ledger_entries (row BEFORE UPDATE OR DELETE + statement BEFORE TRUNCATE). Error code P0001.
- REVOKE UPDATE, DELETE, TRUNCATE hanya pada audit_log dan ledger_entries (sesuai tugas). `consents` append-only lewat konvensi (penarikan = baris baru `granted=false`), tidak di-REVOKE agar sweeper akun belum terverifikasi bisa menghapus user (FK CASCADE).
- `users`: tambahan `failed_login_count`, `failed_login_window_start` untuk throttle login 10/15 mnt. `created_via` IN (password, google, seed, admin).
- `refresh_tokens`: `revoked_at timestamptz` (bukan boolean), `expires_at`, `hash bytea UNIQUE` (sha256).
- `auth_codes`: tambahan `sent_at`; `code_enc` NULL setelah email terkirim.
- `organizations.short_code` `^[A-Z0-9]{2,12}$` (awalan nomor seri sertifikat), `slug` citext.
- `events.status` IN (draft, published, cancelled, closed); jendela daftar `registration_opens_at/closes_at` (NULL = bebas); `close_grace interval DEFAULT '2 hours'`.
- `registrations` membawa `org_id` dengan FK komposit (event_id, org_id) ke events(id, org_id): data lintas org tidak bisa tercampur. Unik parsial (event_id, user_id) WHERE status IN (pending_payment, confirmed).
- `payments`: `merchant_ref` CHECK `^EBH-[0-9a-f]{32}$`; unik parsial (registration_id, idempotency_key); `next_check_at` + `needs_review` untuk sweeper; instruksi bayar (pay_code, checkout_url, qr_string, qr_url, instructions) tanpa data pelanggan.
- `payment_callbacks.outcome`: processed | duplicate | stale | orphan | rejected | error (teks bebas). `body_sha256` hex.
- `refunds.reason` IN (event_cancelled, late_payment_full, duplicate_payment, provider_refund, manual); status pending|completed.
- `ledger_entries`: direction in|out, kind sesuai §5, `source_type` teks bebas (payment, refund, manual, reversal, ...).
- `tickets.code` nullable (dikosongkan saat erase); `pass_registered_at` menandai outbox `pass.registered` sudah dikirim sekali; indeks parsial tiket tertinggal (absensi_synced_version < version).
- `attendances.source` IN (absensi, panel); `entry_method` IN (qr, short_code, manual, panel); `external_scan_id` UNIQUE nullable.
- `certificate_files` PK (certificate_id, version), reason_code wajib bila version > 1; `certificates.recipient_name` nullable (erase).
- View `stage`: refunded/expired/cancelled lebih dulu, lalu certified (sertifikat tidak dicabut) > attended > pass_synced > ticket_issued > paid (confirmed, termasuk gratis) > pending_payment. Payment yang ditampilkan: confirmed_payment_id, bila tidak ada attempt terbaru.

## testutil (build tag integration)
- `testutil.StartPostgres(t) (*pgxpool.Pool, ownerDSN string)` dan `testutil.Start(t) *Postgres` (App, AppDSN, OwnerDSN, SuperDSN); `MigrateUp`, `MigrateDownAll`, `Conn`; `PgCode(err)` + konstanta SQLSTATE (tanpa build tag).
- Image dipin dengan digest yang sama dengan compose (`postgres:18.6-alpine3.24@sha256:77f5...`): image lokal hanya bertag `postgres:18-alpine`, referensi tag saja akan memicu unduhan.
- Ryuk dimatikan secara default (`TESTCONTAINERS_RYUK_DISABLED=true` bila belum diset) karena image ryuk tidak ada lokal; pembersihan lewat t.Cleanup.
- Password kontainer tes adalah konstanta khusus tes, bukan rahasia deploy.

## absensiclient
- `New(baseURL, apiKey string, opts ...Option) (*Client, error)`; opsi `WithHTTPClient`, `WithUserAgent`, `WithHeaderFunc(func(ctx, http.Header))` untuk meneruskan X-Request-Id/X-Correlation-Id dari reqctx (A1b).
- Operasi: PutPass, GetPass, ListPasses, CheckinPass (tambahan, SHOULD check-in manual), CreateDevice, ListDevices, DeleteDevice, RecentScans, ListDeliveries, RetryDelivery, Status.
- Galat: `*APIError` (problem+json, `errors.Is` ke ErrNotFound/ErrUnauthorized/ErrInvalid/ErrConflict/ErrRateLimited/ErrServer), `*TransportError` (Timeout()), `*DecodeError`; `IsRetryable(err)` = transport/429/5xx/decode, bukan context.Canceled.
- Timeout 10 dtk, User-Agent `eventbemhim-core/1 absensiclient`, body respons dibatasi 1 MiB, API key tidak pernah masuk pesan galat.
