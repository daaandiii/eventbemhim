-- 00091_refund_decision: keputusan panitia atas pengecualian refund (BL-45, kebijakan 17-10).
-- Tiket tidak dapat di-refund atas permintaan peserta; pengecualian (pembayaran ganda, bayar
-- terlambat saat kuota penuh, event dibatalkan) diputuskan panitia: dikembalikan (completed,
-- dengan entri ledger pembalik) atau tidak dikembalikan (declined, alasan wajib di note, tanpa
-- entri ledger). decided_at mencatat waktu keputusan apa pun; completed_at tetap khusus completed.
-- Aman untuk DB produksi berisi data: CHECK baru superset nilai lama, kolom baru nullable tanpa
-- default (hanya katalog), backfill hanya menyentuh baris completed di tabel refunds yang kecil,
-- dan lock_timeout mencegah antre lama di belakang transaksi lain (migrasi gagal = aman diulang).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE refunds DROP CONSTRAINT IF EXISTS refunds_status_check;
ALTER TABLE refunds ADD CONSTRAINT refunds_status_check
    CHECK (status IN ('pending', 'completed', 'declined'));

ALTER TABLE refunds ADD COLUMN decided_at timestamptz;
UPDATE refunds SET decided_at = completed_at WHERE status = 'completed' AND decided_at IS NULL;

-- "Tidak dikembalikan" wajib berwaktu dan beralasan (alasan disimpan di note).
ALTER TABLE refunds ADD CONSTRAINT refunds_declined_check
    CHECK (status <> 'declined' OR (decided_at IS NOT NULL AND note IS NOT NULL AND btrim(note) <> ''));

ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_refund_state_check;
ALTER TABLE payments ADD CONSTRAINT payments_refund_state_check
    CHECK (refund_state IN ('pending', 'completed', 'declined'));

-- +goose Down
SET LOCAL lock_timeout = '5s';

-- Status lama tidak mengenal declined: keputusan "tidak dikembalikan" kembali menjadi pending.
UPDATE payments SET refund_state = 'pending' WHERE refund_state = 'declined';
ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_refund_state_check;
ALTER TABLE payments ADD CONSTRAINT payments_refund_state_check
    CHECK (refund_state IN ('pending', 'completed'));

ALTER TABLE refunds DROP CONSTRAINT IF EXISTS refunds_declined_check;
UPDATE refunds SET status = 'pending' WHERE status = 'declined';
ALTER TABLE refunds DROP COLUMN IF EXISTS decided_at;
ALTER TABLE refunds DROP CONSTRAINT IF EXISTS refunds_status_check;
ALTER TABLE refunds ADD CONSTRAINT refunds_status_check
    CHECK (status IN ('pending', 'completed'));
