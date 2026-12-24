-- +goose Up
-- The audit log (ADR-0029). No foreign keys, on purpose: an entry outlives
-- the actor, project or organization it names. The action, outcome, actor
-- kind and target type have no CHECK: the spec declares them, and only
-- internal/audit writes here, so a new action needs no migration.
CREATE TABLE audit_log (
    id              UUID PRIMARY KEY, -- UUIDv7, minted with occurred_at: ids sort by time
    occurred_at     TIMESTAMPTZ NOT NULL,
    action          TEXT NOT NULL,
    important       BOOLEAN NOT NULL,
    outcome         TEXT NOT NULL,
    actor_kind      TEXT NOT NULL,
    actor_id        UUID,
    api_key_id      UUID,
    target_type     TEXT NOT NULL,
    target_id       UUID,
    project_id      UUID,
    organization_id UUID,
    ip              TEXT,
    user_agent      TEXT,
    before          JSONB,
    after           JSONB
);

CREATE INDEX idx_audit_log_project ON audit_log (project_id, id DESC) WHERE project_id IS NOT NULL;
CREATE INDEX idx_audit_log_organization ON audit_log (organization_id, id DESC) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_audit_log_actor ON audit_log (actor_id, id DESC) WHERE actor_id IS NOT NULL;
CREATE INDEX idx_audit_log_target ON audit_log (target_id, id DESC) WHERE target_id IS NOT NULL;
CREATE INDEX idx_audit_log_important ON audit_log (id DESC) WHERE important;
CREATE INDEX idx_audit_log_retention ON audit_log (important, occurred_at);

-- Append-only: only the retention job removes rows, and nothing changes one.
-- +goose StatementBegin
CREATE FUNCTION refuse_audit_log_update() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_log is append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_audit_log_append_only
    BEFORE UPDATE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION refuse_audit_log_update();

-- +goose Down
DROP TABLE IF EXISTS audit_log;
DROP FUNCTION IF EXISTS refuse_audit_log_update();
