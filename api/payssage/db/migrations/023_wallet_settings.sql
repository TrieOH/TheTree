-- +goose Up
-- What an owner can set on a wallet. Existing wallets keep working as they do.
ALTER TABLE wallets
    ADD COLUMN refunds_allowed BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN card_attempt_limit INT NOT NULL DEFAULT 5,
    ADD CONSTRAINT chk_wallets_card_attempt_limit CHECK (card_attempt_limit BETWEEN 1 AND 15);

-- +goose Down
ALTER TABLE wallets DROP COLUMN card_attempt_limit, DROP COLUMN refunds_allowed;
