-- +goose Up
-- When the payment must be done by, when it was, and when Payssage looks at
-- it again. check_at is null once there's nothing left to do.
ALTER TABLE intents
    ADD COLUMN expires_at TIMESTAMPTZ,
    ADD COLUMN paid_at TIMESTAMPTZ,
    ADD COLUMN check_at TIMESTAMPTZ;
CREATE INDEX idx_intents_check_at ON intents (check_at) WHERE check_at IS NOT NULL;

ALTER TABLE wallets
    ADD COLUMN default_deadline_minutes INT,
    ADD CONSTRAINT chk_wallets_default_deadline CHECK (default_deadline_minutes > 0);

-- +goose Down
ALTER TABLE wallets DROP COLUMN default_deadline_minutes;
DROP INDEX idx_intents_check_at;
ALTER TABLE intents
    DROP COLUMN check_at,
    DROP COLUMN paid_at,
    DROP COLUMN expires_at;
