-- +goose Up
-- Lists are read a page at a time, the newest first, by ID: they sort by time.
CREATE INDEX idx_intents_wallet_page ON intents (wallet_id, id DESC);
DROP INDEX idx_intents_wallet_id;
CREATE INDEX idx_webhook_events_wallet_page ON webhook_events (wallet_id, id DESC);
DROP INDEX idx_webhook_events_wallet_id;
CREATE INDEX idx_webhook_deliveries_endpoint_page ON webhook_deliveries (endpoint_id, id DESC);
DROP INDEX idx_webhook_deliveries_endpoint_id;

-- +goose Down
CREATE INDEX idx_webhook_deliveries_endpoint_id ON webhook_deliveries (endpoint_id);
DROP INDEX idx_webhook_deliveries_endpoint_page;
CREATE INDEX idx_webhook_events_wallet_id ON webhook_events (wallet_id);
DROP INDEX idx_webhook_events_wallet_page;
CREATE INDEX idx_intents_wallet_id ON intents (wallet_id);
DROP INDEX idx_intents_wallet_page;
