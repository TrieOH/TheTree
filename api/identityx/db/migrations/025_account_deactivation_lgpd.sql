-- +goose Up
ALTER TABLE actors ADD COLUMN deactivated_at TIMESTAMPTZ;
CREATE INDEX idx_actors_deactivated_at ON actors (deactivated_at) WHERE deactivated_at IS NOT NULL;

ALTER TABLE projects ADD COLUMN deactivated_at TIMESTAMPTZ;
CREATE INDEX idx_projects_deactivated_at ON projects (deactivated_at) WHERE deactivated_at IS NOT NULL;

-- Allow historical soft-deleted organizations and projects to survive LGPD
-- hard-deletion of their former owner while enforcing that every active row
-- always has a non-null owner.
ALTER TABLE organizations ALTER COLUMN owner_id DROP NOT NULL;
ALTER TABLE organizations DROP CONSTRAINT organizations_owner_id_fkey;
ALTER TABLE organizations ADD CONSTRAINT organizations_owner_id_fkey
    FOREIGN KEY (owner_id) REFERENCES actors(id) ON DELETE SET NULL;
ALTER TABLE organizations ADD CONSTRAINT chk_organizations_active_owner
    CHECK (deleted_at IS NOT NULL OR owner_id IS NOT NULL);

ALTER TABLE projects ALTER COLUMN owner_id DROP NOT NULL;
ALTER TABLE projects DROP CONSTRAINT projects_owner_id_fkey;
ALTER TABLE projects ADD CONSTRAINT projects_owner_id_fkey
    FOREIGN KEY (owner_id) REFERENCES actors(id) ON DELETE SET NULL;
ALTER TABLE projects ADD CONSTRAINT chk_projects_active_owner
    CHECK (deleted_at IS NOT NULL OR owner_id IS NOT NULL);

-- Allow API keys created by a later-purged human actor to survive without
-- blocking DELETE FROM actors during LGPD purge.
ALTER TABLE api_keys ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE api_keys DROP CONSTRAINT api_keys_created_by_fkey;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES actors(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE api_keys DROP CONSTRAINT api_keys_created_by_fkey;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES actors(id);
ALTER TABLE api_keys ALTER COLUMN created_by SET NOT NULL;

ALTER TABLE projects DROP CONSTRAINT chk_projects_active_owner;
ALTER TABLE projects DROP CONSTRAINT projects_owner_id_fkey;
ALTER TABLE projects ADD CONSTRAINT projects_owner_id_fkey
    FOREIGN KEY (owner_id) REFERENCES actors(id) ON DELETE RESTRICT;
ALTER TABLE projects ALTER COLUMN owner_id SET NOT NULL;

ALTER TABLE organizations DROP CONSTRAINT chk_organizations_active_owner;
ALTER TABLE organizations DROP CONSTRAINT organizations_owner_id_fkey;
ALTER TABLE organizations ADD CONSTRAINT organizations_owner_id_fkey
    FOREIGN KEY (owner_id) REFERENCES actors(id) ON DELETE RESTRICT;
ALTER TABLE organizations ALTER COLUMN owner_id SET NOT NULL;

DROP INDEX IF EXISTS idx_projects_deactivated_at;
ALTER TABLE projects DROP COLUMN deactivated_at;

DROP INDEX IF EXISTS idx_actors_deactivated_at;
ALTER TABLE actors DROP COLUMN deactivated_at;
