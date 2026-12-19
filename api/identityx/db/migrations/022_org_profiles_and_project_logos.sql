-- +goose Up

-- 1. Scope profile schemas to 'actor' (default) or 'organization'.
ALTER TABLE project_profile_schemas
    ADD COLUMN scope TEXT NOT NULL DEFAULT 'actor';

ALTER TABLE project_profile_schemas
    ADD CONSTRAINT chk_project_profile_schemas_scope
    CHECK (scope IN ('actor', 'organization'));

DROP INDEX uniq_project_profile_schema_project_id;
CREATE UNIQUE INDEX uniq_project_profile_schema_scope_project
    ON project_profile_schemas (scope, project_id) NULLS NOT DISTINCT;

-- 2. Scope profile schema version history to 'actor' or 'organization'.
ALTER TABLE profile_schema_versions
    ADD COLUMN scope TEXT NOT NULL DEFAULT 'actor';

ALTER TABLE profile_schema_versions
    ADD CONSTRAINT chk_profile_schema_versions_scope
    CHECK (scope IN ('actor', 'organization'));

DROP INDEX uniq_profile_schema_version_platform;
ALTER TABLE profile_schema_versions
    DROP CONSTRAINT uniq_profile_schema_version_per_scope;

CREATE UNIQUE INDEX uniq_profile_schema_version_per_scope
    ON profile_schema_versions (scope, project_id, version) NULLS NOT DISTINCT;

-- 3. Add optional logo_url to projects.
ALTER TABLE projects
    ADD COLUMN logo_url TEXT;

-- +goose Down

ALTER TABLE projects
    DROP COLUMN IF EXISTS logo_url;

DROP INDEX IF EXISTS uniq_profile_schema_version_per_scope;
DELETE FROM profile_schema_versions WHERE scope != 'actor';
ALTER TABLE profile_schema_versions
    DROP CONSTRAINT IF EXISTS chk_profile_schema_versions_scope;
ALTER TABLE profile_schema_versions
    DROP COLUMN IF EXISTS scope;
ALTER TABLE profile_schema_versions
    ADD CONSTRAINT uniq_profile_schema_version_per_scope UNIQUE (project_id, version);
CREATE UNIQUE INDEX uniq_profile_schema_version_platform
    ON profile_schema_versions (project_id) WHERE project_id IS NULL;

DROP INDEX IF EXISTS uniq_project_profile_schema_scope_project;
DELETE FROM project_profile_schemas WHERE scope != 'actor';
ALTER TABLE project_profile_schemas
    DROP CONSTRAINT IF EXISTS chk_project_profile_schemas_scope;
ALTER TABLE project_profile_schemas
    DROP COLUMN IF EXISTS scope;
CREATE UNIQUE INDEX uniq_project_profile_schema_project_id
    ON project_profile_schemas (project_id) NULLS NOT DISTINCT;
