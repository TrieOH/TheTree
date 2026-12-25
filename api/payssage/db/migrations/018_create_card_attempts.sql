-- +goose Up
-- Who tried a card, as fingerprints that can't be read back, to stop someone
-- trying many stolen ones. Deleted after a day.
CREATE TABLE card_attempts (
    intent_id   UUID NOT NULL REFERENCES intents(id) ON DELETE CASCADE,
    fingerprint BYTEA NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (intent_id, fingerprint)
);
CREATE INDEX idx_card_attempts_fingerprint ON card_attempts (fingerprint);
CREATE INDEX idx_card_attempts_created_at ON card_attempts (created_at);

-- +goose Down
DROP TABLE card_attempts;
