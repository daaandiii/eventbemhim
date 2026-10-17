-- 00093_ledger_payout: jenis ledger payout (setor ke bendahara, arah keluar; BL-49) dan
-- sumber dana payout: merchant (saldo Tripay) atau manual (uang tunai/transfer yang diterima
-- panitia). Ledger tetap append-only (trigger dan REVOKE dari 00030 tidak diubah).
-- Aman untuk DB produksi berisi data: CHECK baru superset nilai lama, kolom nullable tanpa
-- default (hanya katalog; CHECK baru lolos untuk baris lama yang seluruhnya NULL),
-- lock_timeout mencegah antre lama.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE ledger_entries DROP CONSTRAINT IF EXISTS ledger_entries_kind_check;
ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_kind_check
    CHECK (kind IN ('ticket_income', 'fee', 'sponsor', 'expense', 'refund', 'payout'));

ALTER TABLE ledger_entries ADD COLUMN funds_source text;
ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_funds_source_check
    CHECK (funds_source IS NULL OR funds_source IN ('merchant', 'manual'));
ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_payout_source_check
    CHECK (kind <> 'payout' OR funds_source IS NOT NULL);

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE ledger_entries DROP CONSTRAINT IF EXISTS ledger_entries_payout_source_check;
ALTER TABLE ledger_entries DROP CONSTRAINT IF EXISTS ledger_entries_funds_source_check;
ALTER TABLE ledger_entries DROP COLUMN IF EXISTS funds_source;
-- Entri payout yang sudah tercatat tidak bisa diubah (append-only), jadi CHECK lama dipasang
-- NOT VALID: baris lama dibiarkan, entri payout baru ditolak.
ALTER TABLE ledger_entries DROP CONSTRAINT IF EXISTS ledger_entries_kind_check;
ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_kind_check
    CHECK (kind IN ('ticket_income', 'fee', 'sponsor', 'expense', 'refund')) NOT VALID;
