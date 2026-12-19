-- +goose Up
-- Indexes for unindexed foreign-key and scope-lookup columns across IdentityX.

CREATE INDEX idx_actors_project_id ON actors (project_id) WHERE project_id IS NOT NULL;
CREATE INDEX idx_organizations_owner_id ON organizations (owner_id);
CREATE INDEX idx_projects_owner_id ON projects (owner_id);
CREATE INDEX idx_oauth_login_states_project_id ON oauth_login_states (project_id) WHERE project_id IS NOT NULL;
CREATE INDEX idx_api_keys_created_by ON api_keys (created_by);
CREATE INDEX idx_blacklist_entries_created_by_actor_id ON blacklist_entries (created_by_actor_id) WHERE created_by_actor_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_blacklist_entries_created_by_actor_id;
DROP INDEX IF EXISTS idx_api_keys_created_by;
DROP INDEX IF EXISTS idx_oauth_login_states_project_id;
DROP INDEX IF EXISTS idx_projects_owner_id;
DROP INDEX IF EXISTS idx_organizations_owner_id;
DROP INDEX IF EXISTS idx_actors_project_id;
