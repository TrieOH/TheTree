-- +goose Up
ALTER TABLE org_members DROP CONSTRAINT chk_org_members_role;
ALTER TABLE org_members ADD CONSTRAINT chk_org_members_role CHECK (role IN ('owner', 'admin', 'finance', 'member'));

-- People join by invitation. It is for whoever has the email address, with an
-- account or not yet.
CREATE TABLE invitations (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    email           TEXT NOT NULL, -- lower case
    role            TEXT NOT NULL,
    invited_by      UUID NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending',
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    responded_at    TIMESTAMPTZ,
    CONSTRAINT chk_invitations_role CHECK (role IN ('admin', 'finance', 'member')),
    CONSTRAINT chk_invitations_status CHECK (status IN ('pending', 'accepted', 'declined', 'revoked', 'expired'))
);
CREATE UNIQUE INDEX uniq_invitations_pending ON invitations (organization_id, email) WHERE status = 'pending';
CREATE INDEX idx_invitations_email ON invitations (email) WHERE status = 'pending';

-- What someone offered to hand over. Nothing moves until the other accepts.
CREATE TABLE transfers (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    to_actor_id     UUID NOT NULL,
    offered_by      UUID NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending',
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    responded_at    TIMESTAMPTZ,
    CONSTRAINT chk_transfers_status CHECK (status IN ('pending', 'accepted', 'declined', 'cancelled', 'expired'))
);
CREATE UNIQUE INDEX uniq_transfers_pending_organization ON transfers (organization_id) WHERE status = 'pending';
CREATE INDEX idx_transfers_to_actor ON transfers (to_actor_id) WHERE status = 'pending';

-- +goose Down
DROP TABLE transfers;
DROP TABLE invitations;
UPDATE org_members SET role = 'member' WHERE role = 'finance';
ALTER TABLE org_members DROP CONSTRAINT chk_org_members_role;
ALTER TABLE org_members ADD CONSTRAINT chk_org_members_role CHECK (role IN ('owner', 'admin', 'member'));
