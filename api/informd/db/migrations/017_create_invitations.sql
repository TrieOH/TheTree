-- +goose Up
-- An offer to join a place, for whoever has the email address.
CREATE TABLE invitations (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    namespace_id    UUID REFERENCES namespaces(id) ON DELETE CASCADE,
    group_id        UUID REFERENCES groups(id) ON DELETE CASCADE,
    form_id         UUID REFERENCES forms(id) ON DELETE CASCADE,
    CONSTRAINT chk_invitations_one_place CHECK (num_nonnulls(organization_id, namespace_id, group_id, form_id) = 1),
    email           VARCHAR(254) NOT NULL,
    role            VARCHAR(16) NOT NULL,
    CONSTRAINT chk_invitations_role CHECK (role IN ('member', 'admin')),
    invited_by      UUID NOT NULL,
    status          VARCHAR(16) NOT NULL DEFAULT 'pending',
    CONSTRAINT chk_invitations_status CHECK (status IN ('pending', 'accepted', 'declined', 'revoked', 'expired')),
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    answered_at     TIMESTAMPTZ
);
CREATE UNIQUE INDEX uniq_invitations_pending ON invitations (email, organization_id, namespace_id, group_id, form_id) NULLS NOT DISTINCT WHERE status = 'pending';
CREATE INDEX idx_invitations_organization_id ON invitations (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_invitations_namespace_id ON invitations (namespace_id) WHERE namespace_id IS NOT NULL;
CREATE INDEX idx_invitations_group_id ON invitations (group_id) WHERE group_id IS NOT NULL;
CREATE INDEX idx_invitations_form_id ON invitations (form_id) WHERE form_id IS NOT NULL;
CREATE INDEX idx_invitations_invited_by ON invitations (invited_by, created_at);

-- One row per calendar month: how many recipients this service has mailed.
-- The kit's email module reserves against it before every send
-- (SMTP_MONTHLY_LIMIT).
CREATE TABLE email_monthly_sends (
    month date PRIMARY KEY,
    sent  integer NOT NULL
);

-- +goose Down
DROP TABLE email_monthly_sends;
DROP TABLE invitations;
