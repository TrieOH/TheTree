-- +goose Up
-- Domains were stored as URLs and held by a plain UNIQUE even when nobody
-- had verified them. Start over: every project re-registers its domain as a
-- bare hostname and proves it through DNS.
UPDATE projects SET domain = NULL, domain_verified_at = NULL;

ALTER TABLE projects DROP CONSTRAINT uniq_verified_domain;

ALTER TABLE projects
    -- the value the project puts in its _identityx-challenge TXT record;
    -- public once published, so stored as is
    ADD COLUMN domain_token TEXT,
    ADD COLUMN domain_checked_at TIMESTAMPTZ,
    -- set while a verified domain fails its re-checks: the grace period's start
    ADD COLUMN domain_check_failed_at TIMESTAMPTZ,
    ADD CONSTRAINT chk_project_domain_token CHECK ((domain IS NULL) = (domain_token IS NULL));

-- Many projects may register a hostname; only one may hold it verified.
CREATE UNIQUE INDEX uniq_verified_domain ON projects (domain)
    WHERE domain_verified_at IS NOT NULL AND deleted_at IS NULL;

CREATE INDEX idx_projects_domain_verified_at ON projects (domain_verified_at)
    WHERE domain_verified_at IS NOT NULL;

DROP INDEX IF EXISTS idx_domain_project_domain_challenges;
DROP INDEX IF EXISTS idx_project_domain_challenges;
DROP TABLE IF EXISTS project_domain_challenges;

-- +goose Down
CREATE TABLE project_domain_challenges(
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES projects(id)
        ON DELETE CASCADE,
    domain TEXT NOT NULL,
    token TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ,
    verified_at TIMESTAMPTZ
);
CREATE INDEX idx_project_domain_challenges ON project_domain_challenges(project_id);
CREATE INDEX idx_domain_project_domain_challenges ON project_domain_challenges(domain);

DROP INDEX IF EXISTS idx_projects_domain_verified_at;
DROP INDEX IF EXISTS uniq_verified_domain;

ALTER TABLE projects
    DROP CONSTRAINT chk_project_domain_token,
    DROP COLUMN domain_check_failed_at,
    DROP COLUMN domain_checked_at,
    DROP COLUMN domain_token;

UPDATE projects SET domain = NULL, domain_verified_at = NULL;
ALTER TABLE projects ADD CONSTRAINT uniq_verified_domain UNIQUE (domain);
