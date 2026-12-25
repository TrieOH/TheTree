-- +goose Up
-- A deleted wallet or organization is off at once, and erased 30 days later.
-- An organization's wallets are off while it is.
ALTER TABLE wallets ADD COLUMN deleted_at TIMESTAMPTZ;
CREATE INDEX idx_wallets_deleted ON wallets (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP INDEX idx_wallets_deleted;
ALTER TABLE wallets DROP COLUMN deleted_at;
