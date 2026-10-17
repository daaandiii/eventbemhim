-- 00090_refund_reason_note: catatan alasan saat refund dibuat (payment.CreatePendingRefund).
-- refunds.note tetap catatan saat panitia menandai refund selesai. Kolom nullable tanpa
-- default: tidak menulis ulang tabel; CHECK hanya memeriksa baris lama yang semuanya NULL.

-- +goose Up
ALTER TABLE refunds
    ADD COLUMN reason_note text CHECK (reason_note IS NULL OR char_length(reason_note) <= 500);

-- +goose Down
ALTER TABLE refunds
    DROP COLUMN IF EXISTS reason_note;
