-- 00050_attendance_certificates: kehadiran dari webhook mitra/panel dan sertifikat berversi (docs/PLAN.md §4e, §4f).

-- +goose Up
CREATE TABLE attendances (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id        uuid        NOT NULL UNIQUE REFERENCES tickets (id) ON DELETE RESTRICT,
    registration_id  uuid        NOT NULL REFERENCES registrations (id) ON DELETE RESTRICT,
    event_id         uuid        NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    org_id           uuid        NOT NULL REFERENCES organizations (id) ON DELETE RESTRICT,
    -- ID scan di mitra; NULL untuk check-in manual dari panel.
    external_scan_id text        UNIQUE,
    source           text        NOT NULL CHECK (source IN ('absensi', 'panel')),
    entry_method     text        NOT NULL CHECK (entry_method IN ('qr', 'short_code', 'manual', 'panel')),
    recorded_by      uuid        REFERENCES users (id) ON DELETE RESTRICT,
    scanned_at       timestamptz NOT NULL,
    received_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX attendances_event_scanned_idx ON attendances (event_id, scanned_at);
CREATE INDEX attendances_registration_idx ON attendances (registration_id);

CREATE TABLE attendance_rejections (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    source           text        NOT NULL DEFAULT 'absensi',
    webhook_id       text,
    external_scan_id text,
    -- ticket_ref mentah dari mitra (bisa tidak dikenal).
    ticket_ref       text,
    ticket_id        uuid        REFERENCES tickets (id) ON DELETE RESTRICT,
    event_id         uuid        REFERENCES events (id) ON DELETE RESTRICT,
    org_id           uuid        REFERENCES organizations (id) ON DELETE RESTRICT,
    reason           text        NOT NULL,
    detail           jsonb       NOT NULL DEFAULT '{}',
    scanned_at       timestamptz,
    received_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX attendance_rejections_event_idx ON attendance_rejections (event_id, received_at DESC);

CREATE TABLE certificates (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    registration_id uuid        NOT NULL UNIQUE REFERENCES registrations (id) ON DELETE RESTRICT,
    event_id        uuid        NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    org_id          uuid        NOT NULL REFERENCES organizations (id) ON DELETE RESTRICT,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    serial          text        NOT NULL UNIQUE,
    verify_code     text        NOT NULL UNIQUE,
    -- NULL setelah erase (/verify menampilkan "tidak tersedia").
    recipient_name  text,
    current_version int         NOT NULL DEFAULT 1 CHECK (current_version > 0),
    issued_at       timestamptz NOT NULL DEFAULT now(),
    revoked_at      timestamptz,
    revoked_reason  text,
    erased_at       timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX certificates_event_idx ON certificates (event_id);
CREATE INDEX certificates_user_idx ON certificates (user_id);

CREATE TABLE certificate_files (
    certificate_id uuid        NOT NULL REFERENCES certificates (id) ON DELETE CASCADE,
    version        int         NOT NULL CHECK (version > 0),
    -- bytea hanya untuk versi terbaru; versi lama di-NULL-kan.
    pdf            bytea,
    sha256         text        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    size_bytes     int,
    reason_code    text,
    created_by     uuid        REFERENCES users (id) ON DELETE RESTRICT,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (certificate_id, version),
    CHECK (version = 1 OR reason_code IS NOT NULL)
);

CREATE TABLE certificate_counters (
    org_id   uuid NOT NULL REFERENCES organizations (id) ON DELETE RESTRICT,
    year     int  NOT NULL CHECK (year BETWEEN 2000 AND 9999),
    last_seq int  NOT NULL DEFAULT 0 CHECK (last_seq >= 0),
    PRIMARY KEY (org_id, year)
);

-- +goose Down
DROP TABLE certificate_counters;
DROP TABLE certificate_files;
DROP TABLE certificates;
DROP TABLE attendance_rejections;
DROP TABLE attendances;
