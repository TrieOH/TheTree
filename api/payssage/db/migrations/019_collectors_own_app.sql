-- +goose Up
-- A collector is now the client's own app at a provider. The old ones were
-- logins to our app, which no payment could use, so they go.
ALTER TABLE wallets DROP COLUMN collector_id;
DELETE FROM collectors;
DROP INDEX uniq_collectors_org_active;
DROP INDEX uniq_collectors_personal_active;
ALTER TABLE collectors
    DROP COLUMN owner_id,
    DROP COLUMN organization_id,
    DROP COLUMN provider_user_id,
    DROP COLUMN credentials,
    DROP COLUMN revoked_at,
    ADD COLUMN wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    ADD COLUMN name TEXT NOT NULL,
    ADD COLUMN client_id TEXT NOT NULL,
    ADD COLUMN secrets JSONB NOT NULL, -- encrypted
    ADD COLUMN enabled BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX idx_collectors_wallet_id ON collectors (wallet_id);
-- A wallet has a list of collectors. That only one is on is this one rule, so
-- lifting it later changes no data.
CREATE UNIQUE INDEX uniq_collectors_enabled ON collectors (wallet_id) WHERE enabled;
CREATE UNIQUE INDEX uniq_collectors_app ON collectors (wallet_id, provider, client_id);

-- A seller connects to one app. With another app they connect again, and the
-- first connection stays for the payments made through it.
ALTER TABLE seller_connections
    ADD COLUMN collector_id UUID REFERENCES collectors(id) ON DELETE CASCADE,
    DROP CONSTRAINT seller_connections_pkey;
CREATE UNIQUE INDEX uniq_seller_connections_app ON seller_connections (seller_id, sandbox, collector_id) NULLS NOT DISTINCT;
DROP INDEX uniq_sellers_active;
CREATE UNIQUE INDEX uniq_sellers_active
    ON seller_connections (wallet_id, sandbox, collector_id, provider_user_id) NULLS NOT DISTINCT
    WHERE revoked_at IS NULL;
ALTER TABLE oauth_states ADD COLUMN collector_id UUID REFERENCES collectors(id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE oauth_states DROP COLUMN collector_id;
DROP INDEX uniq_sellers_active;
DROP INDEX uniq_seller_connections_app;
DELETE FROM seller_connections c USING seller_connections newer
WHERE newer.seller_id = c.seller_id AND newer.sandbox = c.sandbox AND newer.created_at > c.created_at;
ALTER TABLE seller_connections DROP COLUMN collector_id, ADD PRIMARY KEY (seller_id, sandbox);
CREATE UNIQUE INDEX uniq_sellers_active ON seller_connections (wallet_id, sandbox, provider_user_id) WHERE revoked_at IS NULL;
DELETE FROM collectors;
ALTER TABLE collectors
    DROP COLUMN enabled, DROP COLUMN secrets, DROP COLUMN client_id, DROP COLUMN name, DROP COLUMN wallet_id,
    ADD COLUMN owner_id UUID NOT NULL,
    ADD COLUMN organization_id UUID REFERENCES organizations(id) ON DELETE SET NULL,
    ADD COLUMN provider_user_id TEXT NOT NULL,
    ADD COLUMN credentials JSONB NOT NULL,
    ADD COLUMN revoked_at TIMESTAMPTZ;
CREATE UNIQUE INDEX uniq_collectors_org_active ON collectors (organization_id, provider, provider_user_id) WHERE revoked_at IS NULL AND organization_id IS NOT NULL;
CREATE UNIQUE INDEX uniq_collectors_personal_active ON collectors (owner_id, provider, provider_user_id) WHERE revoked_at IS NULL AND organization_id IS NULL;
ALTER TABLE wallets ADD COLUMN collector_id UUID REFERENCES collectors(id) ON DELETE SET NULL;
