-- +goose Up
-- How the payment is made, and what the app needs to show the buyer: the Pix
-- code, or the bank's page. Never anything about the buyer.
ALTER TABLE intents
    ADD COLUMN method TEXT,
    ADD COLUMN checkout JSONB,
    ADD CONSTRAINT chk_intents_method CHECK (method IN ('pix', 'card'));
UPDATE intents
SET method = CASE WHEN provider_data->>'payment_method_id' = 'pix' THEN 'pix' ELSE 'card' END
WHERE provider_data->>'payment_method_id' <> '';

-- +goose Down
ALTER TABLE intents DROP COLUMN checkout, DROP COLUMN method;
