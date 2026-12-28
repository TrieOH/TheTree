-- +goose Up
-- Deleting turns something off, with all that is inside of it. Whatever was
-- turned off together has the same time, so restoring brings only that back.
-- After 30 days a job erases it.
ALTER TABLE organizations ADD COLUMN deleted_at TIMESTAMPTZ;
ALTER TABLE namespaces ADD COLUMN deleted_at TIMESTAMPTZ;
ALTER TABLE groups ADD COLUMN deleted_at TIMESTAMPTZ;
ALTER TABLE forms ADD COLUMN deleted_at TIMESTAMPTZ;
CREATE INDEX idx_organizations_deleted_at ON organizations (deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_namespaces_deleted_at ON namespaces (deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_groups_deleted_at ON groups (deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_forms_deleted_at ON forms (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
ALTER TABLE forms DROP COLUMN deleted_at;
ALTER TABLE groups DROP COLUMN deleted_at;
ALTER TABLE namespaces DROP COLUMN deleted_at;
ALTER TABLE organizations DROP COLUMN deleted_at;
