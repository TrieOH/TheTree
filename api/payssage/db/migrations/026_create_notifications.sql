-- +goose Up
-- What people should know, shown in the app and sent by email. actor_id is an
-- IdentityX actor. occasion keeps the same news from being told twice.
CREATE TABLE notifications (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    actor_id     UUID NOT NULL,
    kind         TEXT NOT NULL,
    reference_id UUID NOT NULL,
    details      JSONB NOT NULL,
    occasion     TEXT NOT NULL DEFAULT '',
    read_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uniq_notifications_occasion UNIQUE (actor_id, kind, reference_id, occasion)
);
CREATE INDEX idx_notifications_actor ON notifications (actor_id, id DESC);

-- How many people were emailed each month. The kit reserves against it before
-- every send (SMTP_MONTHLY_LIMIT).
CREATE TABLE email_monthly_sends (
    month DATE PRIMARY KEY,
    sent  INTEGER NOT NULL
);

-- Who hears about a wallet: only its owner, or its admins too.
ALTER TABLE wallets
    ADD COLUMN notify TEXT NOT NULL DEFAULT 'admins',
    ADD CONSTRAINT chk_wallets_notify CHECK (notify IN ('owner', 'admins'));

-- +goose Down
ALTER TABLE wallets DROP COLUMN notify;
DROP TABLE email_monthly_sends;
DROP TABLE notifications;
