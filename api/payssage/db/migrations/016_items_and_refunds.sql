-- +goose Up
-- What was in the order. item_id is the app's own label.
CREATE TABLE intent_items (
    id               UUID PRIMARY KEY DEFAULT uuidv7(),
    intent_id        UUID NOT NULL REFERENCES intents(id) ON DELETE CASCADE,
    item_id          TEXT,
    name             TEXT NOT NULL,
    quantity         INT NOT NULL,
    unit_price_cents BIGINT NOT NULL,
    CONSTRAINT chk_intent_items_quantity CHECK (quantity > 0),
    CONSTRAINT chk_intent_items_unit_price CHECK (unit_price_cents >= 0)
);
CREATE INDEX idx_intent_items_intent_id ON intent_items (intent_id);

-- fee_cents is the part of our cut that went back with the refund.
CREATE TABLE refunds (
    id                 UUID PRIMARY KEY DEFAULT uuidv7(),
    intent_id          UUID NOT NULL REFERENCES intents(id) ON DELETE CASCADE,
    amount_cents       BIGINT NOT NULL,
    fee_cents          BIGINT NOT NULL DEFAULT 0,
    status             TEXT NOT NULL DEFAULT 'pending',
    reason             TEXT NOT NULL DEFAULT '',
    failure            TEXT NOT NULL DEFAULT '',
    requested_by_kind  TEXT NOT NULL,
    requested_by_id    TEXT NOT NULL DEFAULT '',
    idempotency_key    TEXT,
    provider_refund_id TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_refunds_amount CHECK (amount_cents > 0),
    CONSTRAINT chk_refunds_status CHECK (status IN ('pending', 'succeeded', 'failed'))
);
CREATE INDEX idx_refunds_intent_id ON refunds (intent_id);
CREATE UNIQUE INDEX uniq_refunds_idempotency_key ON refunds (intent_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
-- One at a time, so what the provider answers can only be about one refund.
CREATE UNIQUE INDEX uniq_refunds_pending ON refunds (intent_id) WHERE status = 'pending';

CREATE TABLE refund_items (
    refund_id UUID NOT NULL REFERENCES refunds(id) ON DELETE CASCADE,
    item_id   UUID NOT NULL REFERENCES intent_items(id) ON DELETE CASCADE,
    quantity  INT NOT NULL,
    PRIMARY KEY (refund_id, item_id),
    CONSTRAINT chk_refund_items_quantity CHECK (quantity > 0)
);

ALTER TABLE intents ADD COLUMN refunded_cents BIGINT NOT NULL DEFAULT 0;

-- Refunds were always full until now, so each refunded payment has one.
INSERT INTO refunds (intent_id, amount_cents, status, requested_by_kind, provider_refund_id, created_at, updated_at)
SELECT id, amount_cents, 'succeeded', 'unknown', provider_data->>'refund_id', updated_at, updated_at
FROM intents WHERE status = 'refunded';
UPDATE intents SET refunded_cents = amount_cents WHERE status = 'refunded';

-- +goose Down
ALTER TABLE intents DROP COLUMN refunded_cents;
DROP TABLE refund_items;
DROP TABLE refunds;
DROP TABLE intent_items;
