-- 00094_terms_consent: persetujuan Syarat & Ketentuan saat checkout (BL-45). Baris consents
-- purpose 'terms' menyimpan versi S&K di document_version dan pendaftaran terkait di
-- registration_id (sekali per pendaftaran dan versi; dijaga kunci baris registrasi di aplikasi).
-- notice_version tetap versi pemberitahuan privasi yang berlaku saat itu (kolom wajib ber-FK).
-- Aman untuk DB produksi berisi data: kolom nullable tanpa default (hanya katalog), CHECK baru
-- lolos untuk baris lama (document_version NULL, belum ada purpose 'terms'), lock_timeout
-- mencegah antre lama.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE consents ADD COLUMN document_version text
    CHECK (document_version IS NULL OR document_version ~ '^[0-9A-Za-z.\-]{1,32}$');
ALTER TABLE consents ADD COLUMN registration_id uuid;
ALTER TABLE consents ADD CONSTRAINT consents_terms_version_check
    CHECK (purpose <> 'terms' OR document_version IS NOT NULL);

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE consents DROP CONSTRAINT IF EXISTS consents_terms_version_check;
ALTER TABLE consents DROP COLUMN IF EXISTS registration_id;
ALTER TABLE consents DROP COLUMN IF EXISTS document_version;
