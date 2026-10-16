-- 00070_event_slug: slug publik dan ringkasan event (permintaan A2-events, PLAN §4b).
-- Paket events mendeteksi kolom ini saat start (information_schema); slug NULL = URL memakai id.

-- +goose Up
ALTER TABLE events
    ADD COLUMN slug citext UNIQUE CHECK (slug ~ '^[a-z0-9-]{3,80}$'),
    ADD COLUMN summary text CHECK (summary IS NULL OR length(summary) <= 280);

-- +goose Down
ALTER TABLE events
    DROP COLUMN IF EXISTS summary,
    DROP COLUMN IF EXISTS slug;
