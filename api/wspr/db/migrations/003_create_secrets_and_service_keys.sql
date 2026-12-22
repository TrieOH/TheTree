-- +goose Up
-- root_key_id names the root key that encrypted the row.
CREATE TABLE secrets (
    environment_id UUID NOT NULL REFERENCES environments (id),
    name TEXT NOT NULL,
    root_key_id TEXT NOT NULL,
    ciphertext BYTEA NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (environment_id, name)
);

-- A revoked key's row stays, so it can never come back.
CREATE TABLE service_keys (
    id UUID PRIMARY KEY,
    environment_id UUID NOT NULL REFERENCES environments (id),
    name TEXT NOT NULL,
    lookup_hash BYTEA NOT NULL,
    root_key_id TEXT NOT NULL,
    bundle_key BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX service_keys_lookup_hash_idx ON service_keys (lookup_hash);
CREATE INDEX service_keys_environment_id_idx ON service_keys (environment_id);

-- +goose Down
DROP TABLE service_keys;
DROP TABLE secrets;
