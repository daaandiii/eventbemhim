-- 00120_refunds_registration_idx: indeks refunds per registrasi untuk read model
-- regview (field Registration.refunds dan journey refund_pending/refund_completed).
-- Tabel refunds kecil (hanya kasus pengecualian), jadi kunci saat membangun
-- indeks hanya sesaat.

-- +goose Up
CREATE INDEX IF NOT EXISTS refunds_registration_idx ON refunds (registration_id, created_at);

-- +goose Down
DROP INDEX IF EXISTS refunds_registration_idx;
