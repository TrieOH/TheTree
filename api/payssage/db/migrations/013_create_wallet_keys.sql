-- +goose Up
-- A key belongs to one wallet and to no person. Only its hash is stored. A
-- revoked key's row stays, so what it did can still be named.
CREATE TABLE wallet_keys (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    wallet_id    UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    prefix       TEXT NOT NULL,
    hash         BYTEA NOT NULL,
    can_refund   BOOLEAN NOT NULL DEFAULT false,
    created_by   UUID NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);
CREATE INDEX idx_wallet_keys_prefix ON wallet_keys (prefix);
CREATE INDEX idx_wallet_keys_wallet_id ON wallet_keys (wallet_id);

-- +goose Down
DROP TABLE wallet_keys;
