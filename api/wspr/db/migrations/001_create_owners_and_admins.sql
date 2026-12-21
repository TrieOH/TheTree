-- +goose Up
-- Users and, later, organizations. One table, so a handle is unique across both.
CREATE TABLE owners (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    handle TEXT NOT NULL CONSTRAINT owners_handle_key UNIQUE,
    kind TEXT NOT NULL CONSTRAINT owners_kind_check CHECK (kind IN ('user', 'org')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- At most one row: singleton can only be true, and only once.
CREATE TABLE admins (
    owner_id UUID PRIMARY KEY REFERENCES owners (id),
    singleton BOOLEAN NOT NULL DEFAULT true
        CONSTRAINT admins_singleton_key UNIQUE
        CONSTRAINT admins_singleton_check CHECK (singleton),
    email TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE admin_sessions (
    token_hash BYTEA PRIMARY KEY,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE admin_sessions;
DROP TABLE admins;
DROP TABLE owners;
