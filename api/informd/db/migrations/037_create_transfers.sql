-- +goose Up
-- An offer to hand something over. Nothing changes until it's accepted. The
-- first four say what, and the to_ ones who gets it.
CREATE TABLE transfers (
    id                 UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id    UUID REFERENCES organizations(id) ON DELETE CASCADE,
    namespace_id       UUID REFERENCES namespaces(id) ON DELETE CASCADE,
    group_id           UUID REFERENCES groups(id) ON DELETE CASCADE,
    form_id            UUID REFERENCES forms(id) ON DELETE CASCADE,
    CONSTRAINT chk_transfers_one_thing CHECK (num_nonnulls(organization_id, namespace_id, group_id, form_id) = 1),
    to_email           VARCHAR(254),
    to_organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    to_namespace_id    UUID REFERENCES namespaces(id) ON DELETE CASCADE,
    to_group_id        UUID REFERENCES groups(id) ON DELETE CASCADE,
    CONSTRAINT chk_transfers_one_receiver CHECK (num_nonnulls(to_email, to_organization_id, to_namespace_id, to_group_id) = 1),
    offered_by         UUID NOT NULL,
    status             VARCHAR(16) NOT NULL DEFAULT 'pending',
    CONSTRAINT chk_transfers_status CHECK (status IN ('pending', 'accepted', 'declined', 'cancelled', 'expired')),
    expires_at         TIMESTAMPTZ NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    answered_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uniq_transfers_pending ON transfers (organization_id, namespace_id, group_id, form_id) NULLS NOT DISTINCT WHERE status = 'pending';
CREATE INDEX idx_transfers_offered_by ON transfers (offered_by, created_at);
CREATE INDEX idx_transfers_to_email ON transfers (to_email) WHERE status = 'pending';
CREATE INDEX idx_transfers_namespace_id ON transfers (namespace_id) WHERE namespace_id IS NOT NULL;
CREATE INDEX idx_transfers_group_id ON transfers (group_id) WHERE group_id IS NOT NULL;
CREATE INDEX idx_transfers_form_id ON transfers (form_id) WHERE form_id IS NOT NULL;
CREATE INDEX idx_transfers_to_organization_id ON transfers (to_organization_id) WHERE to_organization_id IS NOT NULL;
CREATE INDEX idx_transfers_to_namespace_id ON transfers (to_namespace_id) WHERE to_namespace_id IS NOT NULL;
CREATE INDEX idx_transfers_to_group_id ON transfers (to_group_id) WHERE to_group_id IS NOT NULL;

-- +goose Down
DROP TABLE transfers;
