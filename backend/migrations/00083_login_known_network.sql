-- 00083_login_known_network: jaringan yang pernah berhasil masuk (BL-79, temuan review).
-- Rem global per akun (50 gagal per 15 menit dari semua jaringan) dapat dicapai
-- penyerang dengan beberapa jaringan saja dan mengunci pemilik akun. Baris
-- login_throttle untuk (akun, jaringan) yang pernah berhasil masuk kini dipertahankan
-- dengan last_success_at; jaringan itu dikecualikan dari rem global selama 30 hari
-- (batas per pasangan akun dan jaringan tetap berlaku).
-- Aman untuk DB produksi berisi data: kolom nullable tanpa default (tanpa rewrite).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE login_throttle ADD COLUMN last_success_at timestamptz;

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE login_throttle DROP COLUMN IF EXISTS last_success_at;
