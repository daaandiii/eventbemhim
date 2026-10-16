-- Skema awal DB "absensi" (sistem mitra, kontainer absensi-db sendiri).
-- Sumber: docs/PLAN.md §5 "DB absensi", §4c (passes), §4d (devices, scans), §4e (webhook).
-- Catatan:
--   * Semua waktu timestamptz. Semua hash = sha256 mentah (bytea 32 byte).
--   * ID memakai DEFAULT gen_random_uuid() (PG13+) agar portabel; aplikasi
--     boleh mengisi UUIDv7 sendiri.
--   * result scan disimpan huruf kecil; API memetakannya ke huruf besar
--     (VALID, DUPLIKAT, ...).

-- +goose Up

-- Klien API (sistem core). Mitra hanya menyimpan hash API key.
-- webhook_secret disimpan apa adanya karena dibutuhkan untuk menandatangani
-- webhook (HMAC); webhook_secret_previous dipakai saat rotasi (dua tanda tangan).
CREATE TABLE clients (
    id                      uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name                    text        NOT NULL UNIQUE,
    api_key_hash            bytea       NOT NULL UNIQUE,
    webhook_url             text        NOT NULL,
    webhook_secret          text        NOT NULL,
    webhook_secret_previous text,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now(),
    revoked_at              timestamptz,
    CONSTRAINT clients_api_key_hash_len_chk CHECK (octet_length(api_key_hash) = 32),
    CONSTRAINT clients_webhook_url_chk CHECK (webhook_url ~ '^https?://')
);

-- Perangkat gerbang, terikat ke satu event. key_hash = sha256(token perangkat
-- 32 byte), NULL sampai perangkat menukar enroll token. DELETE di API = revoke.
CREATE TABLE devices (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_ref    text        NOT NULL,
    label        text        NOT NULL,
    key_hash     bytea       UNIQUE,
    valid_from   timestamptz NOT NULL,
    valid_until  timestamptz NOT NULL,
    enrolled_at  timestamptz,
    revoked_at   timestamptz,
    last_seen_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT devices_window_chk CHECK (valid_until > valid_from),
    CONSTRAINT devices_label_chk CHECK (char_length(label) BETWEEN 1 AND 80),
    CONSTRAINT devices_event_ref_chk CHECK (char_length(event_ref) BETWEEN 1 AND 128),
    CONSTRAINT devices_key_hash_len_chk CHECK (key_hash IS NULL OR octet_length(key_hash) = 32),
    CONSTRAINT devices_enrolled_chk CHECK ((key_hash IS NULL) = (enrolled_at IS NULL))
);
CREATE INDEX devices_event_ref_idx ON devices (event_ref);

-- Token pendaftaran perangkat: sekali pakai, TTL 15 menit (expires_at diisi
-- aplikasi). token_hash untuk tautan /absensi/pasang#t=..., code_hash untuk
-- kode 8 karakter yang diketik manual.
CREATE TABLE enroll_tokens (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id  uuid        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    token_hash bytea       NOT NULL UNIQUE,
    code_hash  bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT enroll_tokens_token_hash_len_chk CHECK (octet_length(token_hash) = 32),
    CONSTRAINT enroll_tokens_code_hash_len_chk CHECK (octet_length(code_hash) = 32)
);
CREATE INDEX enroll_tokens_device_id_idx ON enroll_tokens (device_id);

-- Pass tiket dari core (PUT /absensi/api/v1/passes/{ticket_ref}).
-- Mitra hanya menyimpan sha256(pass_code) dan short_code (Crockford base32).
-- Upsert hanya bila version lebih besar; revoked/erased = tombstone;
-- erased mengosongkan kode; used_at tidak pernah direset.
CREATE TABLE passes (
    ticket_ref     text        PRIMARY KEY,
    event_ref      text        NOT NULL,
    code_hash      bytea       UNIQUE,
    short_code     char(8)     UNIQUE,
    status         text        NOT NULL,
    version        bigint      NOT NULL,
    valid_from     timestamptz NOT NULL,
    valid_until    timestamptz NOT NULL,
    used_at        timestamptz,
    used_by_device uuid        REFERENCES devices (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT passes_status_chk CHECK (status IN ('active', 'used', 'revoked', 'erased')),
    CONSTRAINT passes_version_chk CHECK (version > 0),
    CONSTRAINT passes_window_chk CHECK (valid_until > valid_from),
    CONSTRAINT passes_ticket_ref_chk CHECK (char_length(ticket_ref) BETWEEN 1 AND 128),
    CONSTRAINT passes_event_ref_chk CHECK (char_length(event_ref) BETWEEN 1 AND 128),
    CONSTRAINT passes_code_hash_len_chk CHECK (code_hash IS NULL OR octet_length(code_hash) = 32),
    CONSTRAINT passes_short_code_fmt_chk CHECK (short_code IS NULL OR short_code ~ '^[0-9A-HJKMNP-TV-Z]{8}$'),
    CONSTRAINT passes_codes_chk CHECK (
        (status = 'erased' AND code_hash IS NULL AND short_code IS NULL)
        OR (status <> 'erased' AND code_hash IS NOT NULL AND short_code IS NOT NULL)
    ),
    CONSTRAINT passes_used_chk CHECK (status <> 'used' OR used_at IS NOT NULL)
);
CREATE INDEX passes_event_ref_idx ON passes (event_ref, ticket_ref);

-- Riwayat pemindaian. Idempoten per (device_id, client_scan_id).
-- pass_id NULL bila kode tidak dikenal/format salah.
-- Paling banyak satu scan 'valid' per pass (unik parsial).
CREATE TABLE scans (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id      uuid        NOT NULL REFERENCES devices (id),
    client_scan_id uuid        NOT NULL,
    pass_id        text        REFERENCES passes (ticket_ref),
    event_ref      text        NOT NULL,
    result         text        NOT NULL,
    reason         text,
    entry_method   text        NOT NULL,
    scanned_at     timestamptz NOT NULL,
    received_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT scans_device_client_scan_uq UNIQUE (device_id, client_scan_id),
    CONSTRAINT scans_result_chk CHECK (result IN (
        'valid', 'already_recorded', 'duplikat', 'salah_event', 'dicabut',
        'belum_dibuka', 'kedaluwarsa', 'tidak_dikenal', 'invalid_format'
    )),
    CONSTRAINT scans_entry_method_chk CHECK (entry_method IN ('camera', 'manual')),
    CONSTRAINT scans_valid_has_pass_chk CHECK (result <> 'valid' OR pass_id IS NOT NULL)
);
CREATE UNIQUE INDEX scans_pass_valid_uq ON scans (pass_id) WHERE result = 'valid';
CREATE INDEX scans_event_received_idx ON scans (event_ref, received_at DESC);
CREATE INDEX scans_pass_id_idx ON scans (pass_id) WHERE pass_id IS NOT NULL;

-- Antrean webhook keluar (Standard Webhooks) ke core: scan.accepted/scan.rejected.
-- webhook_id sama di setiap retry. Jadwal retry: 10 dtk, 30 dtk, 2 mnt, 10 mnt,
-- 30 mnt, 1 jam, lalu per jam sampai 24 jam, kemudian failed.
CREATE TABLE webhook_deliveries (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_id       text        NOT NULL UNIQUE,
    client_id        uuid        NOT NULL REFERENCES clients (id),
    scan_id          uuid        NOT NULL REFERENCES scans (id),
    event_type       text        NOT NULL,
    payload          jsonb       NOT NULL,
    status           text        NOT NULL DEFAULT 'pending',
    attempts         integer     NOT NULL DEFAULT 0,
    next_attempt_at  timestamptz NOT NULL DEFAULT now(),
    last_attempt_at  timestamptz,
    last_status_code integer,
    last_error       text,
    delivered_at     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT webhook_deliveries_scan_client_uq UNIQUE (scan_id, client_id),
    CONSTRAINT webhook_deliveries_event_type_chk CHECK (event_type IN ('scan.accepted', 'scan.rejected')),
    CONSTRAINT webhook_deliveries_status_chk CHECK (status IN ('pending', 'delivered', 'failed')),
    CONSTRAINT webhook_deliveries_attempts_chk CHECK (attempts >= 0),
    CONSTRAINT webhook_deliveries_delivered_chk CHECK ((status = 'delivered') = (delivered_at IS NOT NULL))
);
CREATE INDEX webhook_deliveries_due_idx ON webhook_deliveries (next_attempt_at) WHERE status = 'pending';
CREATE INDEX webhook_deliveries_status_idx ON webhook_deliveries (status, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS webhook_deliveries;
DROP TABLE IF EXISTS scans;
DROP TABLE IF EXISTS passes;
DROP TABLE IF EXISTS enroll_tokens;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS clients;
