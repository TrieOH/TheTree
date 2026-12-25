-- +goose Up
-- Allow platform-scoped Terms of Service (project_id IS NULL) alongside
-- per-project Terms of Service. Both unique constraints use NULLS NOT DISTINCT
-- so there is at most one platform ToS row and at most one acceptance per
-- (actor, platform, version).

ALTER TABLE terms_of_service
    ALTER COLUMN project_id DROP NOT NULL;

ALTER TABLE terms_of_service
    DROP CONSTRAINT uniq_terms_of_service_per_project;

CREATE UNIQUE INDEX uniq_terms_of_service_per_project
    ON terms_of_service (project_id) NULLS NOT DISTINCT;

ALTER TABLE tos_acceptances
    ALTER COLUMN project_id DROP NOT NULL;

ALTER TABLE tos_acceptances
    DROP CONSTRAINT uniq_tos_acceptance_per_actor_version;

CREATE UNIQUE INDEX uniq_tos_acceptance_per_actor_version
    ON tos_acceptances (actor_id, project_id, tos_version) NULLS NOT DISTINCT;

-- +goose Down
DROP INDEX IF EXISTS uniq_tos_acceptance_per_actor_version;
DELETE FROM tos_acceptances WHERE project_id IS NULL;
ALTER TABLE tos_acceptances
    ALTER COLUMN project_id SET NOT NULL;
ALTER TABLE tos_acceptances
    ADD CONSTRAINT uniq_tos_acceptance_per_actor_version UNIQUE (actor_id, project_id, tos_version);

DROP INDEX IF EXISTS uniq_terms_of_service_per_project;
DELETE FROM terms_of_service WHERE project_id IS NULL;
ALTER TABLE terms_of_service
    ALTER COLUMN project_id SET NOT NULL;
ALTER TABLE terms_of_service
    ADD CONSTRAINT uniq_terms_of_service_per_project UNIQUE (project_id);
