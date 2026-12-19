-- +goose Up
CREATE TABLE notifications (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    actor_id     UUID NOT NULL REFERENCES actors(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL,
    category     TEXT NOT NULL DEFAULT 'info',
    CONSTRAINT chk_notifications_category CHECK (category IN ('info', 'action', 'alert')),
    payload      JSONB NOT NULL DEFAULT '{}'::jsonb,
    reference_id UUID,
    read_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_actor_created ON notifications (actor_id, created_at DESC);
CREATE INDEX idx_notifications_actor_unread ON notifications (actor_id) WHERE read_at IS NULL;
CREATE INDEX idx_notifications_kind_ref ON notifications (kind, reference_id) WHERE reference_id IS NOT NULL;

CREATE TABLE invitations (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    target_kind     TEXT NOT NULL,
    CONSTRAINT chk_invitations_target_kind CHECK (target_kind IN ('organization', 'project')),
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    project_id      UUID REFERENCES projects(id) ON DELETE CASCADE,
    CONSTRAINT chk_invitations_target CHECK (
        (target_kind = 'organization' AND organization_id IS NOT NULL AND project_id IS NULL) OR
        (target_kind = 'project' AND project_id IS NOT NULL AND organization_id IS NULL)
    ),
    email           TEXT NOT NULL,
    role            TEXT NOT NULL,
    CONSTRAINT chk_invitations_role CHECK (role IN ('member', 'admin', 'owner')),
    invited_by      UUID NOT NULL REFERENCES actors(id) ON DELETE CASCADE,
    status          TEXT NOT NULL DEFAULT 'pending',
    CONSTRAINT chk_invitations_status CHECK (status IN ('pending', 'accepted', 'declined', 'expired', 'revoked')),
    token_hash      TEXT NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    responded_at    TIMESTAMPTZ,
    accepted_by     UUID REFERENCES actors(id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX uniq_invitations_pending_org_email
    ON invitations (organization_id, LOWER(email))
    WHERE status = 'pending' AND organization_id IS NOT NULL;
CREATE UNIQUE INDEX uniq_invitations_pending_project_email
    ON invitations (project_id, LOWER(email))
    WHERE status = 'pending' AND project_id IS NOT NULL;
CREATE UNIQUE INDEX uniq_invitations_token_hash ON invitations (token_hash);
CREATE INDEX idx_invitations_email_pending ON invitations (LOWER(email)) WHERE status = 'pending';
CREATE INDEX idx_invitations_expires_pending ON invitations (expires_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE IF EXISTS invitations;
DROP TABLE IF EXISTS notifications;
