-- 00081_login_throttle: throttle login per (akun, IP) dan metode masuk sesi (BL-79).
-- login_throttle menjadi batas utama gagal login (10 per 15 menit per pasangan akun
-- dan jaringan), sehingga penyerang dari jaringan lain tidak lagi bisa mengunci akun
-- panitia; users.failed_login_* tetap dipakai sebagai rem global yang lebih longgar.
-- refresh_tokens.auth_method mencatat metode masuk family (password|google) untuk
-- ADMIN_REQUIRE_GOOGLE; NULL = family yang dibuat sebelum migrasi ini (bukan Google).
-- Aman untuk DB produksi berisi data: tabel baru, kolom nullable tanpa default (tanpa
-- rewrite), CHECK NOT VALID lalu VALIDATE (tanpa kunci eksklusif panjang), lock_timeout.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE login_throttle (
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- HMAC-SHA256 (kunci turunan AUTH_CODE_KEY) atas prefix IP klien /24 atau /48;
    -- alamat IP tidak disimpan.
    ip_key       bytea       NOT NULL CHECK (length(ip_key) = 32),
    failures     int         NOT NULL CHECK (failures >= 0),
    window_start timestamptz NOT NULL,
    PRIMARY KEY (user_id, ip_key)
);

-- Pembersihan job auth_cleanup (window_start < now - 24 jam).
CREATE INDEX login_throttle_window_idx ON login_throttle (window_start);

ALTER TABLE refresh_tokens ADD COLUMN auth_method text;
ALTER TABLE refresh_tokens ADD CONSTRAINT refresh_tokens_auth_method_check
    CHECK (auth_method IS NULL OR auth_method IN ('password', 'google')) NOT VALID;
ALTER TABLE refresh_tokens VALIDATE CONSTRAINT refresh_tokens_auth_method_check;

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE refresh_tokens DROP CONSTRAINT IF EXISTS refresh_tokens_auth_method_check;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS auth_method;
DROP TABLE IF EXISTS login_throttle;
