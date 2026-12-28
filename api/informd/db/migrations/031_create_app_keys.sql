-- +goose Up
-- What an app uses to reach one organization, namespace or group. It belongs
-- to the place and to no person. Only its hash is stored. A revoked key's row
-- stays, so what it did can still be named.
CREATE TABLE app_keys (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    namespace_id    UUID REFERENCES namespaces(id) ON DELETE CASCADE,
    group_id        UUID REFERENCES groups(id) ON DELETE CASCADE,
    CONSTRAINT chk_app_keys_one_place CHECK (num_nonnulls(organization_id, namespace_id, group_id) = 1),
    name            VARCHAR(100) NOT NULL,
    prefix          TEXT NOT NULL,
    hash            BYTEA NOT NULL,
    created_by      UUID NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at    TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ
);
CREATE INDEX idx_app_keys_prefix ON app_keys (prefix);
CREATE INDEX idx_app_keys_organization_id ON app_keys (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_app_keys_namespace_id ON app_keys (namespace_id) WHERE namespace_id IS NOT NULL;
CREATE INDEX idx_app_keys_group_id ON app_keys (group_id) WHERE group_id IS NOT NULL;

ALTER TABLE audit_log
    ADD COLUMN key_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN claimed_user TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE audit_log
    DROP COLUMN key_name,
    DROP COLUMN claimed_user;
DROP TABLE app_keys;
