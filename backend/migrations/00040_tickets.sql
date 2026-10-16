-- 00040_tickets: tiket berversi yang disinkronkan ke pass mitra absensi (docs/PLAN.md §4c).

-- +goose Up
CREATE TABLE tickets (
    id                     uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    registration_id        uuid        NOT NULL UNIQUE REFERENCES registrations (id) ON DELETE RESTRICT,
    event_id               uuid        NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    org_id                 uuid        NOT NULL REFERENCES organizations (id) ON DELETE RESTRICT,
    user_id                uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    -- Isi QR: 20 byte acak = 32 karakter Crockford base32. Tidak pernah di-log; NULL setelah erase.
    code                   text        UNIQUE CHECK (code ~ '^[0-9A-HJKMNP-TV-Z]{32}$'),
    short_code             char(8)     NOT NULL UNIQUE CHECK (short_code ~ '^[0-9A-HJKMNP-TV-Z]{8}$'),
    status                 text        NOT NULL DEFAULT 'issued' CHECK (status IN ('issued', 'used', 'void')),
    -- Naik saat terbit, void, erase, atau jadwal event berubah. Siap dipindai bila absensi_synced_version >= version.
    version                int         NOT NULL DEFAULT 1 CHECK (version > 0),
    absensi_synced_version int         NOT NULL DEFAULT 0 CHECK (absensi_synced_version >= 0),
    -- Diisi sekali pada sinkron pertama (outbox pass.registered dikirim sekali).
    pass_registered_at     timestamptz,
    last_sync_attempt_at   timestamptz,
    last_sync_error        text,
    issued_at              timestamptz NOT NULL DEFAULT now(),
    used_at                timestamptz,
    voided_at              timestamptz,
    void_reason            text,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX tickets_event_status_idx ON tickets (event_id, status);
CREATE INDEX tickets_user_idx ON tickets (user_id);
-- Sweeper absensi-sync: tiket yang tertinggal.
CREATE INDEX tickets_unsynced_idx ON tickets (updated_at) WHERE absensi_synced_version < version;

-- +goose Down
DROP TABLE tickets;
