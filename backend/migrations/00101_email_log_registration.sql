-- 00101_email_log_registration: email_log terhubung ke pendaftaran (BL-41) agar meja bantuan bisa
-- menjawab "email tiket saya tidak masuk" dari view 360, plus indeks parsial email tertunda untuk
-- tahap monitor email_problem.
-- registration_id sengaja tanpa FK: email_log adalah catatan operasional (retensi 90 hari) dan FK
-- akan mengunci tabel registrations yang sibuk saat migrasi. Baris lama tetap NULL; view 360
-- mencocokkannya lewat dedupe_key (tiket, sertifikat, pembayaran kedaluwarsa).
-- Aman untuk DB produksi berisi data: kolom nullable tanpa default (hanya katalog), indeks parsial
-- kecil, lock_timeout mencegah antre lama di belakang transaksi lain (migrasi gagal = aman diulang).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE email_log ADD COLUMN IF NOT EXISTS registration_id uuid;

-- Status email per pendaftaran (GET /orgs/{orgId}/registrations/{registrationId}/emails).
CREATE INDEX IF NOT EXISTS email_log_registration_idx ON email_log (registration_id, created_at)
    WHERE registration_id IS NOT NULL;
-- Monitor dan panel alur: email yang masih tertunda (kuota, batas total kiriman).
CREATE INDEX IF NOT EXISTS email_log_deferred_idx ON email_log (created_at) WHERE status = 'deferred';

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP INDEX IF EXISTS email_log_deferred_idx;
DROP INDEX IF EXISTS email_log_registration_idx;
ALTER TABLE email_log DROP COLUMN IF EXISTS registration_id;
