-- 00095_payment_review: antrean "pembayaran perlu ditinjau" dan laporan rekonsiliasi harian Tripay (BL-58).
-- payments: waktu ditandai, jumlah cek ulang, dan keputusan tinjauan (penyelesaian, waktu, pemutus,
-- catatan). review_note adalah teks bebas panitia: tidak pernah masuk audit, outbox, maupun log.
-- payment_reconciliations: laporan selisih merchant/transactions terhadap payments (tanpa data pribadi;
-- hanya id, merchant_ref, reference, status, dan nominal).
-- Aman untuk DB produksi berisi data: kolom baru nullable tanpa default atau default konstan (hanya
-- katalog, tanpa rewrite tabel), CHECK baru dipasang NOT VALID (baris lama seluruhnya NULL), indeks
-- parsial kecil, backfill hanya menyentuh baris needs_review yang sedikit, dan lock_timeout mencegah
-- antre lama di belakang transaksi lain (migrasi gagal = aman diulang).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE payments
    ADD COLUMN review_flagged_at  timestamptz,
    ADD COLUMN review_checks      integer NOT NULL DEFAULT 0,
    ADD COLUMN review_resolution  text,
    ADD COLUMN review_resolved_at timestamptz,
    ADD COLUMN review_resolved_by uuid,
    ADD COLUMN review_note        text;

ALTER TABLE payments ADD CONSTRAINT payments_review_resolution_check
    CHECK (review_resolution IS NULL
        OR review_resolution IN ('accepted', 'refund', 'dismissed', 'provider_paid', 'provider_expired')) NOT VALID;
ALTER TABLE payments ADD CONSTRAINT payments_review_note_check
    CHECK (review_note IS NULL OR char_length(review_note) <= 500) NOT VALID;
ALTER TABLE payments ADD CONSTRAINT payments_review_checks_check
    CHECK (review_checks >= 0) NOT VALID;

-- Antrean terbuka per org (urut waktu ditandai) dan riwayat keputusan.
CREATE INDEX IF NOT EXISTS payments_review_open_idx ON payments (org_id, review_flagged_at DESC) WHERE needs_review;
CREATE INDEX IF NOT EXISTS payments_review_resolved_idx ON payments (org_id, review_resolved_at DESC)
    WHERE review_resolved_at IS NOT NULL;

-- Tanda lama: waktu ditandai diperkirakan dari updated_at. EXPIRED tanpa kepastian status akhir
-- yang masih di dalam jendela 72 jam dijadwalkan cek ulang oleh sweeper.
UPDATE payments SET review_flagged_at = updated_at WHERE needs_review AND review_flagged_at IS NULL;
UPDATE payments SET next_check_at = now()
WHERE needs_review AND status = 'EXPIRED' AND next_check_at IS NULL
  AND review_reason IN ('provider_unreachable', 'unpaid_after_hard_limit')
  AND COALESCE(expires_at, created_at) > now() - interval '72 hours';

CREATE TABLE payment_reconciliations (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    source       text        NOT NULL CHECK (source IN ('schedule', 'manual')),
    -- Admin pemicu putaran manual; sengaja tanpa FK, sama seperti aktor audit.
    requested_by uuid,
    payment_mode text        NOT NULL CHECK (payment_mode IN ('sandbox', 'production')),
    status       text        NOT NULL CHECK (status IN ('ok', 'differences', 'partial', 'failed')),
    window_from  timestamptz NOT NULL,
    window_to    timestamptz NOT NULL,
    summary      jsonb       NOT NULL DEFAULT '{}',
    items        jsonb       NOT NULL DEFAULT '[]',
    error        text        CHECK (error IS NULL OR char_length(error) <= 500),
    started_at   timestamptz NOT NULL,
    finished_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (window_to >= window_from),
    CHECK (finished_at >= started_at)
);

CREATE INDEX payment_reconciliations_started_idx ON payment_reconciliations (started_at DESC);
CREATE INDEX payment_reconciliations_source_idx ON payment_reconciliations (source, started_at DESC);

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP TABLE IF EXISTS payment_reconciliations;
DROP INDEX IF EXISTS payments_review_resolved_idx;
DROP INDEX IF EXISTS payments_review_open_idx;
ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_review_checks_check;
ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_review_note_check;
ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_review_resolution_check;
ALTER TABLE payments
    DROP COLUMN IF EXISTS review_note,
    DROP COLUMN IF EXISTS review_resolved_by,
    DROP COLUMN IF EXISTS review_resolved_at,
    DROP COLUMN IF EXISTS review_resolution,
    DROP COLUMN IF EXISTS review_checks,
    DROP COLUMN IF EXISTS review_flagged_at;
