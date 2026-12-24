-- +goose Up
-- The fee each payment was made with, and what the provider really paid us
-- and took back. fee_bps is null for the ones from before it was recorded,
-- and fee_received_cents until the provider says.
ALTER TABLE intents
    ADD COLUMN fee_bps INT,
    ADD COLUMN fee_cents BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN fee_received_cents BIGINT,
    ADD COLUMN fee_refunded_cents BIGINT NOT NULL DEFAULT 0;

UPDATE intents
SET fee_cents = fee.cents
FROM (
    SELECT i.id, round((d->>'amount')::numeric * 100)::bigint AS cents
    FROM intents i, jsonb_array_elements(i.provider_data->'fee_details') d
    WHERE jsonb_typeof(i.provider_data->'fee_details') = 'array' AND d->>'type' = 'application_fee'
) fee
WHERE intents.id = fee.id;

ALTER TABLE intents DROP CONSTRAINT chk_intents_status;
ALTER TABLE intents ADD CONSTRAINT chk_intents_status CHECK (
    status IN ('pending', 'processing', 'in_review', 'succeeded', 'cancelled', 'failed', 'rejected', 'refunded')
);
UPDATE intents SET status = 'in_review' WHERE status = 'pending' AND status_detail = 'pending_review';

-- +goose Down
UPDATE intents SET status = 'pending' WHERE status = 'in_review';
ALTER TABLE intents DROP CONSTRAINT chk_intents_status;
ALTER TABLE intents ADD CONSTRAINT chk_intents_status CHECK (
    status IN ('pending', 'processing', 'succeeded', 'cancelled', 'failed', 'rejected', 'refunded')
);
ALTER TABLE intents
    DROP COLUMN fee_refunded_cents,
    DROP COLUMN fee_received_cents,
    DROP COLUMN fee_cents,
    DROP COLUMN fee_bps;
