-- 00100_email_deferred: status email_log 'deferred' untuk email yang ditunda karena kuota
-- (MAIL_GLOBAL_PER_HOUR, MAIL_SMTP_MAX_SENDS) alih-alih dibuang permanen (BL-16), plus indeks
-- parsial untuk hitungan kuota per jam dan throttle per penerima (BL-28).
-- Aman untuk DB produksi berisi data: CHECK baru adalah superset status lama (validasi tanpa
-- mengubah baris), indeks parsial kecil, lock_timeout mencegah antre lama di belakang tx lain.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE email_log DROP CONSTRAINT IF EXISTS email_log_status_check;
ALTER TABLE email_log ADD CONSTRAINT email_log_status_check
    CHECK (status IN ('queued', 'sent', 'failed', 'suppressed', 'deferred')) NOT VALID;
ALTER TABLE email_log VALIDATE CONSTRAINT email_log_status_check;

-- Kuota global: count(*) WHERE status = 'sent' AND sent_at > now() - 1 jam.
CREATE INDEX IF NOT EXISTS email_log_sent_at_idx ON email_log (sent_at) WHERE status = 'sent';
-- Throttle per penerima per kelas: to_hash + template + sent_at 24 jam terakhir.
CREATE INDEX IF NOT EXISTS email_log_to_hash_sent_idx ON email_log (to_hash, sent_at) WHERE status = 'sent';

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP INDEX IF EXISTS email_log_to_hash_sent_idx;
DROP INDEX IF EXISTS email_log_sent_at_idx;
-- Email yang masih tertunda kembali ke 'queued' (boleh dikirim ulang oleh dedupe lama).
UPDATE email_log SET status = 'queued' WHERE status = 'deferred';
ALTER TABLE email_log DROP CONSTRAINT IF EXISTS email_log_status_check;
ALTER TABLE email_log ADD CONSTRAINT email_log_status_check
    CHECK (status IN ('queued', 'sent', 'failed', 'suppressed'));
