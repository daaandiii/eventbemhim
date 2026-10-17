-- 00102_email_sending: status email_log 'sending' (BL-74). Slot kirim dipesan dengan status
-- sending dan baru menjadi sent setelah server SMTP menerima pesan, sehingga email yang terputus
-- di tengah kirim (worker berhenti) tidak tercatat terkirim dan dikirim ulang. Kuota per jam dan
-- batas total menghitung sent + sending: indeks parsial lama (status = 'sent') diganti indeks yang
-- mencakup keduanya (kueri lama dengan status = 'sent' tetap bisa memakainya).
-- Aman untuk DB produksi berisi data: CHECK baru superset status lama (validasi tanpa mengubah
-- baris), indeks parsial kecil, lock_timeout mencegah antre lama di belakang tx lain.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE email_log DROP CONSTRAINT IF EXISTS email_log_status_check;
ALTER TABLE email_log ADD CONSTRAINT email_log_status_check
    CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'suppressed', 'deferred')) NOT VALID;
ALTER TABLE email_log VALIDATE CONSTRAINT email_log_status_check;

-- Kuota global dan MAIL_SMTP_MAX_SENDS: count(*) WHERE status IN ('sent', 'sending') [AND sent_at > ...].
CREATE INDEX IF NOT EXISTS email_log_slot_sent_at_idx ON email_log (sent_at) WHERE status IN ('sent', 'sending');
DROP INDEX IF EXISTS email_log_sent_at_idx;

-- +goose Down
SET LOCAL lock_timeout = '5s';

CREATE INDEX IF NOT EXISTS email_log_sent_at_idx ON email_log (sent_at) WHERE status = 'sent';
DROP INDEX IF EXISTS email_log_slot_sent_at_idx;
-- Baris yang masih sending menjadi failed (kode lama mengirim ulang bila pesannya masih beredar).
UPDATE email_log SET status = 'failed', sent_at = NULL WHERE status = 'sending';
ALTER TABLE email_log DROP CONSTRAINT IF EXISTS email_log_status_check;
ALTER TABLE email_log ADD CONSTRAINT email_log_status_check
    CHECK (status IN ('queued', 'sent', 'failed', 'suppressed', 'deferred'));
