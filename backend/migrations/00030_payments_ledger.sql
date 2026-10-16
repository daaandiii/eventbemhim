-- 00030_payments_ledger: attempt pembayaran Tripay, log callback, refund, ledger append-only (docs/PLAN.md §4a, §4b, §5).

-- +goose Up
CREATE TABLE payments (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    registration_id uuid        NOT NULL REFERENCES registrations (id) ON DELETE RESTRICT,
    event_id        uuid        NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    org_id          uuid        NOT NULL REFERENCES organizations (id) ON DELETE RESTRICT,
    provider        text        NOT NULL DEFAULT 'tripay',
    merchant_ref    text        NOT NULL UNIQUE CHECK (merchant_ref ~ '^EBH-[0-9a-f]{32}$'),
    provider_ref    text        UNIQUE,
    method          text        NOT NULL,
    status          text        NOT NULL DEFAULT 'CREATING'
        CHECK (status IN ('CREATING', 'UNPAID', 'PAID', 'EXPIRED', 'FAILED', 'CREATE_FAILED', 'REFUND')),
    amount          bigint      NOT NULL CHECK (amount >= 0),
    fee_merchant    bigint      CHECK (fee_merchant >= 0),
    fee_customer    bigint      CHECK (fee_customer >= 0),
    total_fee       bigint      CHECK (total_fee >= 0),
    total_amount    bigint      CHECK (total_amount >= 0),
    amount_received bigint,
    -- Instruksi bayar dari respons create (tanpa data pelanggan).
    pay_code        text,
    checkout_url    text,
    qr_string       text,
    qr_url          text,
    instructions    jsonb,
    idempotency_key text,
    expires_at      timestamptz,
    paid_at         timestamptz,
    superseded_at   timestamptz,
    refund_state    text        CHECK (refund_state IN ('pending', 'completed')),
    simulated       boolean     NOT NULL DEFAULT false,
    needs_review    boolean     NOT NULL DEFAULT false,
    review_reason   text,
    next_check_at   timestamptz,
    last_checked_at timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- Paling banyak satu attempt aktif per registrasi.
CREATE UNIQUE INDEX payments_active_attempt_uq ON payments (registration_id)
    WHERE status IN ('CREATING', 'UNPAID') AND superseded_at IS NULL;
CREATE UNIQUE INDEX payments_idempotency_uq ON payments (registration_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
CREATE INDEX payments_registration_created_idx ON payments (registration_id, created_at DESC);
CREATE INDEX payments_sweep_idx ON payments (next_check_at) WHERE status IN ('CREATING', 'UNPAID');
CREATE INDEX payments_org_created_idx ON payments (org_id, created_at DESC);
CREATE INDEX payments_event_idx ON payments (event_id);

ALTER TABLE registrations
    ADD CONSTRAINT registrations_confirmed_payment_fk
    FOREIGN KEY (confirmed_payment_id) REFERENCES payments (id) ON DELETE RESTRICT;

CREATE TABLE payment_callbacks (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    provider        text        NOT NULL DEFAULT 'tripay',
    callback_event  text,
    merchant_ref    text,
    provider_ref    text,
    payment_id      uuid        REFERENCES payments (id) ON DELETE RESTRICT,
    status          text,
    signature_valid boolean     NOT NULL,
    body_sha256     text        NOT NULL CHECK (body_sha256 ~ '^[0-9a-f]{64}$'),
    payload         jsonb       NOT NULL DEFAULT '{}',
    -- processed | duplicate | stale | orphan | rejected | error
    outcome         text,
    error           text,
    received_at     timestamptz NOT NULL DEFAULT now(),
    processed_at    timestamptz
);

CREATE INDEX payment_callbacks_merchant_ref_idx ON payment_callbacks (merchant_ref);
CREATE INDEX payment_callbacks_payment_idx ON payment_callbacks (payment_id, received_at);
CREATE INDEX payment_callbacks_received_idx ON payment_callbacks (received_at DESC);

CREATE TABLE refunds (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id      uuid        NOT NULL UNIQUE REFERENCES payments (id) ON DELETE RESTRICT,
    registration_id uuid        NOT NULL REFERENCES registrations (id) ON DELETE RESTRICT,
    event_id        uuid        NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    org_id          uuid        NOT NULL REFERENCES organizations (id) ON DELETE RESTRICT,
    amount          bigint      NOT NULL CHECK (amount > 0),
    reason          text        NOT NULL
        CHECK (reason IN ('event_cancelled', 'late_payment_full', 'duplicate_payment', 'provider_refund', 'manual')),
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed')),
    method          text,
    note            text,
    decided_by      uuid        REFERENCES users (id) ON DELETE RESTRICT,
    completed_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (status <> 'completed' OR completed_at IS NOT NULL)
);

CREATE INDEX refunds_org_status_idx ON refunds (org_id, status, created_at DESC);
CREATE INDEX refunds_event_idx ON refunds (event_id);

-- Ledger append-only: koreksi selalu lewat entri pembalik (reverses_entry_id), tidak pernah UPDATE/DELETE.
CREATE TABLE ledger_entries (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id            uuid        NOT NULL REFERENCES organizations (id) ON DELETE RESTRICT,
    event_id          uuid        REFERENCES events (id) ON DELETE RESTRICT,
    amount            bigint      NOT NULL CHECK (amount > 0),
    direction         text        NOT NULL CHECK (direction IN ('in', 'out')),
    kind              text        NOT NULL CHECK (kind IN ('ticket_income', 'fee', 'sponsor', 'expense', 'refund')),
    source_type       text        NOT NULL,
    source_id         text        NOT NULL,
    reverses_entry_id uuid        UNIQUE REFERENCES ledger_entries (id) ON DELETE RESTRICT,
    description       text        NOT NULL DEFAULT '',
    occurred_at       timestamptz NOT NULL DEFAULT now(),
    created_by        uuid        REFERENCES users (id) ON DELETE RESTRICT,
    created_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (kind, source_type, source_id),
    CHECK (reverses_entry_id IS NULL OR reverses_entry_id <> id)
);

CREATE INDEX ledger_entries_org_occurred_idx ON ledger_entries (org_id, occurred_at DESC);
CREATE INDEX ledger_entries_event_occurred_idx ON ledger_entries (event_id, occurred_at);
CREATE INDEX ledger_entries_source_idx ON ledger_entries (source_type, source_id);

CREATE TRIGGER ledger_entries_no_update_delete
    BEFORE UPDATE OR DELETE ON ledger_entries
    FOR EACH ROW EXECUTE FUNCTION reject_append_only_mutation();

CREATE TRIGGER ledger_entries_no_truncate
    BEFORE TRUNCATE ON ledger_entries
    FOR EACH STATEMENT EXECUTE FUNCTION reject_append_only_mutation();

REVOKE UPDATE, DELETE, TRUNCATE ON ledger_entries FROM eventbem_app;

-- +goose Down
DROP TABLE ledger_entries;
DROP TABLE refunds;
DROP TABLE payment_callbacks;
ALTER TABLE registrations DROP CONSTRAINT registrations_confirmed_payment_fk;
DROP TABLE payments;
