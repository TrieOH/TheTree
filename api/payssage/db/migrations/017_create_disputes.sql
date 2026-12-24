-- +goose Up
-- A buyer asking their bank for the money back.
CREATE TABLE disputes (
    id                  UUID PRIMARY KEY DEFAULT uuidv7(),
    intent_id           UUID NOT NULL REFERENCES intents(id) ON DELETE CASCADE,
    provider_dispute_id TEXT NOT NULL,
    amount_cents        BIGINT NOT NULL,
    status              TEXT NOT NULL,
    reason              TEXT NOT NULL DEFAULT '',
    respond_by          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_disputes_status CHECK (status IN ('opened', 'won', 'lost')),
    CONSTRAINT uniq_disputes_provider_id UNIQUE (intent_id, provider_dispute_id)
);

ALTER TABLE intents DROP CONSTRAINT chk_intents_status;
ALTER TABLE intents ADD CONSTRAINT chk_intents_status CHECK (
    status IN ('pending', 'processing', 'in_review', 'succeeded', 'cancelled', 'failed', 'rejected', 'refunded', 'charged_back')
);

-- +goose Down
UPDATE intents SET status = 'refunded' WHERE status = 'charged_back';
ALTER TABLE intents DROP CONSTRAINT chk_intents_status;
ALTER TABLE intents ADD CONSTRAINT chk_intents_status CHECK (
    status IN ('pending', 'processing', 'in_review', 'succeeded', 'cancelled', 'failed', 'rejected', 'refunded')
);
DROP TABLE disputes;
