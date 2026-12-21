-- +goose Up
CREATE TABLE service_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    lookup_hash TEXT NOT NULL UNIQUE,
    encrypted_bundle_key BYTEA NOT NULL,
    bundle_key_nonce BYTEA NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_service_keys_env_active ON service_keys(environment_id) WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS service_keys;
