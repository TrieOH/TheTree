-- +goose Up
-- Accounts that were closed in IdentityX, by their actor ID. Their own wallets
-- are deleted with the same date, so both come back or disappear together.
CREATE TABLE closed_accounts (
    actor_id  UUID PRIMARY KEY,
    closed_at TIMESTAMPTZ NOT NULL
);

-- When IdentityX was last asked if an owner still has their account.
CREATE TABLE account_checks (
    actor_id   UUID PRIMARY KEY,
    checked_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE account_checks;
DROP TABLE closed_accounts;
