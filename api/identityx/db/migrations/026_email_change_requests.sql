-- +goose Up
CREATE TABLE email_change_requests (
    id               UUID PRIMARY KEY DEFAULT uuidv7(),
    actor_id         UUID NOT NULL REFERENCES actors(id) ON DELETE CASCADE,
    old_email        TEXT NOT NULL,
    new_email        TEXT NOT NULL,
    old_token_hash   TEXT NOT NULL,
    new_token_hash   TEXT NOT NULL,
    old_confirmed_at TIMESTAMPTZ,
    new_confirmed_at TIMESTAMPTZ,
    expires_at       TIMESTAMPTZ NOT NULL,
    completed_at     TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_email_change_distinct CHECK (LOWER(old_email) <> LOWER(new_email))
);
CREATE UNIQUE INDEX uniq_email_change_old_token ON email_change_requests (old_token_hash);
CREATE UNIQUE INDEX uniq_email_change_new_token ON email_change_requests (new_token_hash);
CREATE UNIQUE INDEX uniq_email_change_active_actor
    ON email_change_requests (actor_id) WHERE completed_at IS NULL;
CREATE INDEX idx_email_change_expires ON email_change_requests (expires_at);

-- +goose Down
DROP INDEX IF EXISTS idx_email_change_expires;
DROP INDEX IF EXISTS uniq_email_change_active_actor;
DROP INDEX IF EXISTS uniq_email_change_new_token;
DROP INDEX IF EXISTS uniq_email_change_old_token;
DROP TABLE IF EXISTS email_change_requests;
