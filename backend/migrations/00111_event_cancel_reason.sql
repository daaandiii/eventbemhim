-- 00111_event_cancel_reason: alasan pembatalan event oleh panitia (BL-25, jalur D). Ditampilkan
-- kepada peserta (halaman event dan email pemberitahuan). Teks bebas panitia, jadi tidak pernah
-- masuk audit, outbox, maupun log. Event lama yang dibatalkan tanpa alasan tetap NULL.
-- Aman untuk DB produksi berisi data: kolom nullable tanpa default (hanya katalog, tanpa rewrite
-- tabel), CHECK lolos untuk baris lama yang seluruhnya NULL, lock_timeout mencegah antre lama.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE events
    ADD COLUMN cancel_reason text CHECK (cancel_reason IS NULL OR char_length(cancel_reason) BETWEEN 5 AND 500);

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE events DROP COLUMN IF EXISTS cancel_reason;
