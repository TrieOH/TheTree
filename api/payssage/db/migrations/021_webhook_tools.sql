-- +goose Up
-- No event types means all of them.
ALTER TABLE webhook_endpoints
    ADD COLUMN paused BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN event_types TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE webhook_endpoints DROP COLUMN event_types, DROP COLUMN paused;
