-- +goose Up

-- Tighten verified domain lookup index to exclude soft-deleted projects
-- (uniq_verified_domain already filters WHERE domain_verified_at IS NOT NULL AND deleted_at IS NULL).
DROP INDEX IF EXISTS idx_projects_domain_verified_at;
CREATE INDEX idx_projects_domain_verified_at ON projects (domain_verified_at)
    WHERE domain_verified_at IS NOT NULL AND deleted_at IS NULL;

-- Partial index for active organization projects (guards org soft-delete and org project listing).
CREATE INDEX idx_projects_active_org_id ON projects (organization_id)
    WHERE organization_id IS NOT NULL AND deleted_at IS NULL;

-- +goose Down

DROP INDEX IF EXISTS idx_projects_active_org_id;

DROP INDEX IF EXISTS idx_projects_domain_verified_at;
CREATE INDEX idx_projects_domain_verified_at ON projects (domain_verified_at)
    WHERE domain_verified_at IS NOT NULL;
