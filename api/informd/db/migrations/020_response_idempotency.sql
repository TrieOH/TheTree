-- +goose Up
-- The same answers sent again are the same response.
ALTER TABLE responses ADD COLUMN idempotency_key VARCHAR(100);
CREATE UNIQUE INDEX uniq_responses_idempotency_key ON responses (form_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

-- +goose Down
ALTER TABLE responses DROP COLUMN idempotency_key;
