-- +goose Up
-- Stripe's sandbox is its own test mode, so a collector there has a second set
-- of keys. The public keys are what the app's card form needs.
ALTER TABLE collectors
    ADD COLUMN public_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN sandbox_client_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN sandbox_public_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN sandbox_secrets JSONB; -- encrypted

-- A Stripe seller signs up first, and can sell some time after. What they can
-- be paid with depends on their own account.
ALTER TABLE seller_connections
    ADD COLUMN ready BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN methods TEXT[] NOT NULL DEFAULT '{pix,card}';

-- The account made for a seller who is signing up.
ALTER TABLE oauth_states ADD COLUMN provider_account TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE oauth_states DROP COLUMN provider_account;
ALTER TABLE seller_connections DROP COLUMN methods, DROP COLUMN ready;
ALTER TABLE collectors
    DROP COLUMN sandbox_secrets,
    DROP COLUMN sandbox_public_key,
    DROP COLUMN sandbox_client_id,
    DROP COLUMN public_key;
