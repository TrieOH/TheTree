-- +goose Up
-- The websites an app has: where its sessions can be used from.
ALTER TABLE app_keys ADD COLUMN sites TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE app_keys DROP COLUMN sites;
