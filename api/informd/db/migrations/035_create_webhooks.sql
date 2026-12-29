-- +goose Up
-- Where an app hears of what happens to the forms of an organization, a
-- namespace or a group. The secret that signs isn't kept: it's made from the
-- ID and secret_version.
CREATE TABLE webhooks (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    namespace_id    UUID REFERENCES namespaces(id) ON DELETE CASCADE,
    group_id        UUID REFERENCES groups(id) ON DELETE CASCADE,
    CONSTRAINT chk_webhooks_one_place CHECK (num_nonnulls(organization_id, namespace_id, group_id) = 1),
    name            VARCHAR(100) NOT NULL,
    url             TEXT NOT NULL,
    event_types     TEXT[] NOT NULL,
    paused          BOOLEAN NOT NULL DEFAULT false,
    secret_version  INT NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_webhooks_organization_id ON webhooks (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_webhooks_namespace_id ON webhooks (namespace_id) WHERE namespace_id IS NOT NULL;
CREATE INDEX idx_webhooks_group_id ON webhooks (group_id) WHERE group_id IS NOT NULL;

-- One event on its way to one webhook. body holds IDs, and never an answer.
CREATE TABLE webhook_deliveries (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    webhook_id        UUID NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    event_id          UUID NOT NULL,
    event_type        VARCHAR(32) NOT NULL,
    body              JSONB NOT NULL,
    status            VARCHAR(16) NOT NULL DEFAULT 'pending',
    CONSTRAINT chk_webhook_deliveries_status CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts          INT NOT NULL DEFAULT 0,
    last_attempted_at TIMESTAMPTZ,
    response_status   INT,
    response_body     TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_webhook_deliveries_webhook_id ON webhook_deliveries (webhook_id, id);
CREATE INDEX idx_webhook_deliveries_unsent ON webhook_deliveries (created_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE webhook_deliveries;
DROP TABLE webhooks;
