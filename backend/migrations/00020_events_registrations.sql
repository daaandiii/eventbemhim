-- 00020_events_registrations: event milik org dan pendaftaran dengan hold kursi (docs/PLAN.md §4b, §5).

-- +goose Up
CREATE TABLE events (
    id                     uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                 uuid        NOT NULL REFERENCES organizations (id) ON DELETE RESTRICT,
    title                  text        NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description            text        NOT NULL DEFAULT '',
    venue                  text        NOT NULL DEFAULT '',
    status                 text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'cancelled', 'closed')),
    starts_at              timestamptz NOT NULL,
    ends_at                timestamptz NOT NULL,
    timezone               text        NOT NULL DEFAULT 'Asia/Jakarta',
    registration_opens_at  timestamptz,
    registration_closes_at timestamptz,
    capacity               int         NOT NULL CHECK (capacity > 0),
    price_idr              bigint      NOT NULL DEFAULT 0 CHECK (price_idr >= 0),
    close_grace            interval    NOT NULL DEFAULT '2 hours',
    cert_title             text,
    cert_signatories       jsonb       NOT NULL DEFAULT '[]',
    requires_npm           boolean     NOT NULL DEFAULT false,
    allow_minors           boolean     NOT NULL DEFAULT false,
    version                int         NOT NULL DEFAULT 1 CHECK (version > 0),
    poster                 text,
    published_at           timestamptz,
    closed_at              timestamptz,
    cancelled_at           timestamptz,
    created_by             uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, org_id),
    CHECK (ends_at > starts_at),
    CHECK (registration_closes_at IS NULL OR registration_opens_at IS NULL OR registration_closes_at > registration_opens_at)
);

CREATE INDEX events_org_starts_idx ON events (org_id, starts_at DESC);
CREATE INDEX events_status_starts_idx ON events (status, starts_at);

CREATE TABLE registrations (
    id                   uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id             uuid        NOT NULL,
    org_id               uuid        NOT NULL,
    user_id              uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    status               text        NOT NULL DEFAULT 'pending_payment'
        CHECK (status IN ('pending_payment', 'confirmed', 'expired', 'cancelled', 'refunded')),
    hold_until           timestamptz,
    -- FK ke payments ditambahkan di 00030 (tabel payments belum ada).
    confirmed_payment_id uuid,
    amount_idr           bigint      NOT NULL DEFAULT 0 CHECK (amount_idr >= 0),
    certificate_name     text,
    cancel_reason        text,
    confirmed_at         timestamptz,
    expired_at           timestamptz,
    cancelled_at         timestamptz,
    refunded_at          timestamptz,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (event_id, org_id) REFERENCES events (id, org_id) ON DELETE RESTRICT
);

-- Satu pendaftaran aktif per (event, user); kursi terpakai = pending_payment ∪ confirmed.
CREATE UNIQUE INDEX registrations_active_uq ON registrations (event_id, user_id)
    WHERE status IN ('pending_payment', 'confirmed');
CREATE INDEX registrations_event_status_idx ON registrations (event_id, status);
CREATE INDEX registrations_org_created_idx ON registrations (org_id, created_at DESC);
CREATE INDEX registrations_user_created_idx ON registrations (user_id, created_at DESC);
CREATE INDEX registrations_hold_idx ON registrations (hold_until) WHERE status = 'pending_payment';

-- +goose Down
DROP TABLE registrations;
DROP TABLE events;
