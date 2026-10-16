-- 00002_platform: tabel platform lintas paket (audit berantai MAC, outbox, idempotensi, email).
-- DDL audit_* / outbox / processed_messages / inbound_webhooks / email_log mengikuti kontrak platform
-- (docs/PLAN.md §4h, §8.2, §8.3). Dijalankan sebagai eventbem_owner; hak app lewat default privileges 00001.

-- +goose Up
-- Penolak mutasi untuk tabel append-only (audit_log, ledger_entries). Pemilik tabel masih bisa
-- DISABLE TRIGGER; karena itu app juga dicabut hak UPDATE/DELETE/TRUNCATE-nya (§8.3).
-- +goose StatementBegin
CREATE FUNCTION reject_append_only_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'tabel % bersifat append-only: % ditolak', TG_TABLE_NAME, TG_OP;
END;
$$;
-- +goose StatementEnd

CREATE TABLE audit_head (
    id       smallint PRIMARY KEY CHECK (id = 1),
    seq      bigint   NOT NULL,
    last_mac bytea    NOT NULL
);

INSERT INTO audit_head (id, seq, last_mac) VALUES (1, 0, decode(repeat('00', 32), 'hex'));

CREATE TABLE audit_log (
    seq             bigint      PRIMARY KEY,
    ts              timestamptz NOT NULL,
    kid             text        NOT NULL,
    actor_type      text        NOT NULL,
    actor_id        text,
    source_system   text        NOT NULL,
    action          text        NOT NULL,
    entity_type     text,
    entity_id       text,
    subject_user_id uuid,
    org_id          uuid,
    event_id        uuid,
    request_id      text,
    correlation_id  text,
    ip_trunc        text,
    details_text    text        NOT NULL DEFAULT '{}',
    details         jsonb       GENERATED ALWAYS AS (details_text::jsonb) STORED,
    prev_mac        bytea       NOT NULL UNIQUE,
    mac             bytea       NOT NULL
);

CREATE INDEX audit_log_subject_seq_idx ON audit_log (subject_user_id, seq);
CREATE INDEX audit_log_org_seq_idx ON audit_log (org_id, seq);
CREATE INDEX audit_log_event_seq_idx ON audit_log (event_id, seq);
CREATE INDEX audit_log_entity_seq_idx ON audit_log (entity_type, entity_id, seq);

CREATE TRIGGER audit_log_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION reject_append_only_mutation();

CREATE TRIGGER audit_log_no_truncate
    BEFORE TRUNCATE ON audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION reject_append_only_mutation();

REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM eventbem_app;

CREATE TABLE audit_checkpoints (
    id         bigserial   PRIMARY KEY,
    seq        bigint      NOT NULL,
    mac        bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audit_checkpoints_seq_idx ON audit_checkpoints (seq);

CREATE TABLE outbox (
    id             uuid        PRIMARY KEY,
    event_type     text        NOT NULL,
    aggregate_type text,
    aggregate_id   text,
    correlation_id text,
    request_id     text,
    payload        jsonb       NOT NULL DEFAULT '{}',
    created_at     timestamptz NOT NULL DEFAULT now(),
    published_at   timestamptz,
    attempts       int         NOT NULL DEFAULT 0,
    last_error     text
);

CREATE INDEX outbox_unpublished_idx ON outbox (created_at) WHERE published_at IS NULL;

CREATE TABLE processed_messages (
    consumer     text        NOT NULL,
    message_id   text        NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (consumer, message_id)
);

CREATE TABLE inbound_webhooks (
    source      text        NOT NULL,
    webhook_id  text        NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (source, webhook_id)
);

CREATE TABLE email_log (
    id              uuid        PRIMARY KEY,
    dedupe_key      text        UNIQUE,
    template        text        NOT NULL,
    to_masked       text,
    to_hash         text,
    status          text        NOT NULL CHECK (status IN ('queued', 'sent', 'failed', 'suppressed')),
    suppress_reason text,
    error           text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    sent_at         timestamptz
);

CREATE INDEX email_log_created_idx ON email_log (created_at DESC);

-- +goose Down
DROP TABLE email_log;
DROP TABLE inbound_webhooks;
DROP TABLE processed_messages;
DROP TABLE outbox;
DROP TABLE audit_checkpoints;
DROP TABLE audit_log;
DROP TABLE audit_head;
DROP FUNCTION reject_append_only_mutation();
