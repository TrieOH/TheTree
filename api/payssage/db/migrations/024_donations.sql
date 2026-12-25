-- +goose Up
ALTER TABLE wallets ADD COLUMN donations_allowed BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE intents ADD COLUMN donation BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE intents DROP COLUMN donation;
ALTER TABLE wallets DROP COLUMN donations_allowed;
