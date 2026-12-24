-- +goose Up
-- A paused seller takes no new payments. Old ones finish, and can be refunded.
ALTER TABLE sellers ADD COLUMN paused BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE sellers DROP COLUMN paused;
