-- 00010_identity: organisasi, pengguna, identitas OIDC, sesi refresh, OTP, consent (docs/PLAN.md §5, §8.1, §8.4).

-- +goose Up
CREATE TABLE organizations (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    slug       citext      NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}$'),
    name       text        NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    -- short_code dipakai sebagai awalan nomor seri sertifikat (mis. BEM-2026-0001).
    short_code text        NOT NULL UNIQUE CHECK (short_code ~ '^[A-Z0-9]{2,12}$'),
    logo       text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id                        uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email                     citext      NOT NULL UNIQUE,
    full_name                 text        NOT NULL,
    npm                       text,
    role                      text        NOT NULL DEFAULT 'participant' CHECK (role IN ('participant', 'admin')),
    email_verified_at         timestamptz,
    password_hash             text,
    token_version             int         NOT NULL DEFAULT 0,
    created_via               text        NOT NULL DEFAULT 'password' CHECK (created_via IN ('password', 'google', 'seed', 'admin')),
    erased_at                 timestamptz,
    adult_confirmed_at        timestamptz,
    is_demo                   boolean     NOT NULL DEFAULT false,
    -- Throttle login per akun (10 gagal / 15 mnt, §8.1).
    failed_login_count        int         NOT NULL DEFAULT 0,
    failed_login_window_start timestamptz,
    created_at                timestamptz NOT NULL DEFAULT now(),
    updated_at                timestamptz NOT NULL DEFAULT now()
);

-- Sweeper akun belum terverifikasi (dihapus setelah 7 hari).
CREATE INDEX users_unverified_idx ON users (created_at) WHERE email_verified_at IS NULL AND erased_at IS NULL;

CREATE TABLE org_members (
    org_id   uuid        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id  uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    added_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    added_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, user_id)
);

CREATE INDEX org_members_user_idx ON org_members (user_id);

CREATE TABLE identities (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider      text        NOT NULL CHECK (provider IN ('google')),
    subject       text        NOT NULL,
    email         citext,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_login_at timestamptz,
    UNIQUE (provider, subject),
    UNIQUE (user_id, provider)
);

CREATE TABLE refresh_tokens (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    family      uuid        NOT NULL,
    -- sha256(token acak 32 byte); token mentah tidak pernah disimpan.
    hash        bytea       NOT NULL UNIQUE,
    replaced_by uuid        REFERENCES refresh_tokens (id) ON DELETE SET NULL,
    rotated_at  timestamptz,
    revoked_at  timestamptz,
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX refresh_tokens_user_idx ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (family);
CREATE INDEX refresh_tokens_expires_idx ON refresh_tokens (expires_at);

CREATE TABLE auth_codes (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text        NOT NULL CHECK (purpose IN ('verify', 'reset')),
    -- HMAC(AUTH_CODE_KEY, user|purpose|code) untuk verifikasi.
    code_mac   bytea       NOT NULL,
    -- AES-GCM (kunci turunan AUTH_CODE_KEY) hanya agar worker bisa mengirim email; dikosongkan setelah terkirim.
    code_enc   bytea,
    expires_at timestamptz NOT NULL,
    attempts   int         NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    used_at    timestamptz,
    sent_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX auth_codes_user_purpose_idx ON auth_codes (user_id, purpose, created_at DESC);
CREATE INDEX auth_codes_expires_idx ON auth_codes (expires_at);

CREATE TABLE privacy_notices (
    version      text        PRIMARY KEY CHECK (version ~ '^[0-9A-Za-z.\-]{1,32}$'),
    sha256       text        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    effective_at timestamptz NOT NULL DEFAULT now(),
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- consents append-only menurut konvensi: penarikan = baris baru granted=false (§8.4).
CREATE TABLE consents (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose        text        NOT NULL CHECK (purpose ~ '^[a-z][a-z_]{1,39}$'),
    granted        boolean     NOT NULL,
    notice_version text        NOT NULL REFERENCES privacy_notices (version) ON DELETE RESTRICT,
    event_id       uuid,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX consents_user_purpose_idx ON consents (user_id, purpose, created_at DESC);

-- +goose Down
DROP TABLE consents;
DROP TABLE privacy_notices;
DROP TABLE auth_codes;
DROP TABLE refresh_tokens;
DROP TABLE identities;
DROP TABLE org_members;
DROP TABLE users;
DROP TABLE organizations;
