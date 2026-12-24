-- +goose Up
-- A seller has a real connection and a sandbox one, under the same ID.
CREATE TABLE seller_connections (
    seller_id        UUID NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    sandbox          BOOLEAN NOT NULL,
    wallet_id        UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    provider_user_id TEXT NOT NULL,
    credentials      JSONB NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at       TIMESTAMPTZ,
    PRIMARY KEY (seller_id, sandbox)
);
INSERT INTO seller_connections (seller_id, sandbox, wallet_id, provider_user_id, credentials, created_at, revoked_at)
SELECT id, false, wallet_id, provider_user_id, credentials, created_at, revoked_at FROM sellers;

DROP INDEX uniq_sellers_active;
CREATE UNIQUE INDEX uniq_sellers_active
    ON seller_connections (wallet_id, sandbox, provider_user_id)
    WHERE revoked_at IS NULL;
CREATE INDEX idx_seller_connections_provider_user_id ON seller_connections (provider_user_id);
ALTER TABLE sellers
    DROP COLUMN provider_user_id,
    DROP COLUMN credentials,
    DROP COLUMN revoked_at;

ALTER TABLE oauth_states
    ADD COLUMN sandbox BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN seller_id UUID REFERENCES sellers(id) ON DELETE CASCADE;

-- The switch did nothing until now: a sandbox wallet charged real cards. So
-- every payment made so far was real, and wallets keep charging for real
-- until someone switches them.
UPDATE intents SET sandbox = false;
UPDATE wallets SET sandbox = false;

-- What the fake MercadoPago remembers, one row per made-up seller.
CREATE TABLE sandbox_accounts (
    seller     BIGINT PRIMARY KEY,
    data       JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE sandbox_accounts;
ALTER TABLE oauth_states DROP COLUMN seller_id, DROP COLUMN sandbox;
ALTER TABLE sellers
    ADD COLUMN provider_user_id TEXT,
    ADD COLUMN credentials JSONB,
    ADD COLUMN revoked_at TIMESTAMPTZ;
UPDATE sellers SET provider_user_id = c.provider_user_id, credentials = c.credentials, revoked_at = c.revoked_at
FROM seller_connections c WHERE c.seller_id = sellers.id AND NOT c.sandbox;
UPDATE sellers SET provider_user_id = '', credentials = '{}', revoked_at = now() WHERE credentials IS NULL;
ALTER TABLE sellers ALTER COLUMN provider_user_id SET NOT NULL, ALTER COLUMN credentials SET NOT NULL;
DROP TABLE seller_connections;
CREATE UNIQUE INDEX uniq_sellers_active ON sellers (wallet_id, provider_user_id) WHERE revoked_at IS NULL;
