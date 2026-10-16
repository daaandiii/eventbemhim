-- 00001_init: fondasi hak akses least privilege (docs/PLAN.md §8.3).
-- Dijalankan sebagai eventbem_owner (pemilik DB, NOSUPERUSER) oleh service migrate.
-- Role eventbem_owner dan eventbem_app dibuat lebih dulu oleh deploy/db-init.sh.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

GRANT USAGE ON SCHEMA public TO eventbem_app;

ALTER DEFAULT PRIVILEGES FOR ROLE eventbem_owner IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO eventbem_app;

ALTER DEFAULT PRIVILEGES FOR ROLE eventbem_owner IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO eventbem_app;

-- +goose Down
ALTER DEFAULT PRIVILEGES FOR ROLE eventbem_owner IN SCHEMA public
    REVOKE USAGE, SELECT ON SEQUENCES FROM eventbem_app;

ALTER DEFAULT PRIVILEGES FOR ROLE eventbem_owner IN SCHEMA public
    REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM eventbem_app;

REVOKE USAGE ON SCHEMA public FROM eventbem_app;
-- citext sengaja tidak di-drop: tabel milestone berikutnya bergantung padanya.
