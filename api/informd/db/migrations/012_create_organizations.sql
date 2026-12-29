-- +goose Up
CREATE TABLE organizations (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    owner_id   UUID NOT NULL,
    name       VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_organizations_owner_id ON organizations (owner_id);

-- The owner has a row too.
CREATE TABLE organization_members (
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL,
    role            VARCHAR(32) NOT NULL,
    CONSTRAINT chk_valid_organization_member_role CHECK (role IN ('member', 'admin', 'owner')),
    joined_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, user_id)
);
CREATE INDEX idx_organization_members_user_id ON organization_members (user_id);

-- +goose Down
DROP TABLE organization_members;
DROP TABLE organizations;
