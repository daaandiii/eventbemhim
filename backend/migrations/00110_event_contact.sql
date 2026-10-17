-- 00110_event_contact: kontak panitia per event dengan cadangan per org (BL-29, jalur D).
-- Semua kolom nullable tanpa default: ADD COLUMN hanya mengubah katalog (tanpa rewrite tabel);
-- CHECK divalidasi terhadap baris lama yang seluruhnya NULL. Format dinormalkan paket events
-- (nomor WhatsApp E.164 +628…, tautan grup https://); CHECK di sini jaring kedua.
-- lock_timeout membuat migrasi gagal cepat (bisa diulang) alih-alih mengantrekan semua kueri
-- events/organizations di belakang ACCESS EXCLUSIVE bila ada transaksi panjang (mis. pg_dump).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE events
    ADD COLUMN contact_name     text CHECK (contact_name IS NULL OR char_length(contact_name) BETWEEN 2 AND 80),
    ADD COLUMN contact_whatsapp text CHECK (contact_whatsapp IS NULL OR contact_whatsapp ~ '^\+628[0-9]{8,11}$'),
    ADD COLUMN contact_email    text CHECK (contact_email IS NULL OR char_length(contact_email) BETWEEN 3 AND 254),
    ADD COLUMN group_link       text CHECK (group_link IS NULL OR (char_length(group_link) <= 300 AND group_link ~ '^https://'));

ALTER TABLE organizations
    ADD COLUMN contact_name     text CHECK (contact_name IS NULL OR char_length(contact_name) BETWEEN 2 AND 80),
    ADD COLUMN contact_whatsapp text CHECK (contact_whatsapp IS NULL OR contact_whatsapp ~ '^\+628[0-9]{8,11}$'),
    ADD COLUMN contact_email    text CHECK (contact_email IS NULL OR char_length(contact_email) BETWEEN 3 AND 254),
    ADD COLUMN group_link       text CHECK (group_link IS NULL OR (char_length(group_link) <= 300 AND group_link ~ '^https://'));

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE organizations
    DROP COLUMN IF EXISTS group_link,
    DROP COLUMN IF EXISTS contact_email,
    DROP COLUMN IF EXISTS contact_whatsapp,
    DROP COLUMN IF EXISTS contact_name;

ALTER TABLE events
    DROP COLUMN IF EXISTS group_link,
    DROP COLUMN IF EXISTS contact_email,
    DROP COLUMN IF EXISTS contact_whatsapp,
    DROP COLUMN IF EXISTS contact_name;
