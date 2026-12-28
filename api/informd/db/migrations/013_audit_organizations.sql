-- +goose Up
ALTER TABLE audit_log ADD COLUMN organization_id UUID;
CREATE INDEX idx_audit_log_organization ON audit_log (organization_id, id DESC) WHERE organization_id IS NOT NULL;

-- +goose Down
ALTER TABLE audit_log DROP COLUMN organization_id;
