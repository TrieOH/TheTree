-- +goose Up
-- Finds the provider messages that are due to be deleted.
CREATE INDEX idx_webhook_events_messages ON webhook_events (received_at)
    WHERE event_type LIKE 'payment.%' AND payload <> '{}'::jsonb;

-- +goose Down
DROP INDEX idx_webhook_events_messages;
