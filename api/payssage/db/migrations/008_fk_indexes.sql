-- +goose Up
-- Indexes for unindexed foreign-key columns and the webhook redrive sweep.

CREATE INDEX idx_webhook_events_wallet_id ON webhook_events (wallet_id);
CREATE INDEX idx_oauth_states_wallet_id ON oauth_states (wallet_id) WHERE wallet_id IS NOT NULL;
CREATE INDEX idx_oauth_states_organization_id ON oauth_states (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_webhook_deliveries_unsent ON webhook_deliveries (created_at) WHERE status = 'pending' AND attempts = 0;

-- +goose Down
DROP INDEX IF EXISTS idx_webhook_deliveries_unsent;
DROP INDEX IF EXISTS idx_oauth_states_organization_id;
DROP INDEX IF EXISTS idx_oauth_states_wallet_id;
DROP INDEX IF EXISTS idx_webhook_events_wallet_id;
