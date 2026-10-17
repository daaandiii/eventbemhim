-- 00112_event_posters: poster event (BL-51, jalur D). Yang disimpan SELALU hasil enkode ulang paket
-- events/poster (JPEG/PNG tanpa metadata, sisi terpanjang maks 2048 px), tidak pernah berkas asli
-- unggahan. og_data = rendisi JPEG pratinjau tautan (og:image, maks 1200 px). Satu baris per event
-- (UNIQUE event_id): unggah ulang menghapus baris lama dan menulis baris ber-id baru, sehingga isi
-- URL publik /api/v1/posters/{id} tidak pernah berubah (aman di-cache lama). Kolom lama events.poster
-- (00020) tetap tidak dipakai.
-- Aman untuk DB produksi berisi data: hanya tabel baru tanpa ALTER tabel lama; FK ke events hanya
-- mengambil kunci singkat dan lock_timeout mencegah antre lama.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE event_posters (
    id           uuid        PRIMARY KEY,
    event_id     uuid        NOT NULL UNIQUE,
    org_id       uuid        NOT NULL,
    content_type text        NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png')),
    width        int         NOT NULL CHECK (width BETWEEN 1 AND 8192),
    height       int         NOT NULL CHECK (height BETWEEN 1 AND 8192),
    size_bytes   int         NOT NULL CHECK (size_bytes BETWEEN 1 AND 16777216),
    sha256       text        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    data         bytea       NOT NULL CHECK (octet_length(data) = size_bytes),
    og_width     int         NOT NULL CHECK (og_width BETWEEN 1 AND 2048),
    og_height    int         NOT NULL CHECK (og_height BETWEEN 1 AND 2048),
    og_data      bytea       NOT NULL CHECK (octet_length(og_data) BETWEEN 1 AND 4194304),
    -- Pengunggah (panitia); sengaja tanpa FK, sama seperti aktor audit.
    created_by   uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (event_id, org_id) REFERENCES events (id, org_id) ON DELETE CASCADE
);

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP TABLE IF EXISTS event_posters;
