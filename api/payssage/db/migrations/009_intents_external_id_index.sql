-- +goose Up
-- Checkout looks up the order's open intent before charging. Not unique: a
-- webhook must always be able to record a payment the provider really made.
CREATE INDEX idx_intents_wallet_external_id ON intents (wallet_id, external_id) WHERE external_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_intents_wallet_external_id;
