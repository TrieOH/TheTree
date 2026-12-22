-- +goose Up
-- Project verification and the limit on unverified projects (ADR-0034).

-- 1. What a project fills in to be verified. Changing the support email
-- clears its confirmation. The contact is public with the privacy policy.
ALTER TABLE projects
    ADD COLUMN support_email_confirmed_at TIMESTAMPTZ,
    ADD COLUMN data_protection_name TEXT,
    ADD COLUMN data_protection_email TEXT,
    ADD CONSTRAINT chk_projects_support_email_confirmed CHECK (
        support_email_confirmed_at IS NULL OR support_email IS NOT NULL),
    ADD CONSTRAINT chk_projects_data_protection_contact CHECK (
        (data_protection_name IS NULL) = (data_protection_email IS NULL));

ALTER TABLE action_tokens
    DROP CONSTRAINT chk_action_tokens_purpose,
    ADD CONSTRAINT chk_action_tokens_purpose CHECK (
        purpose IN ('email_verify', 'password_reset', 'support_email_confirm'));

-- 2. What each active project has of what verification asks for. The states
-- of the agreement that count are accepted, migrated and exempt, as
-- GET /projects/{id}/agreement shows them.
CREATE VIEW project_requirements AS
SELECT p.id AS project_id,
       pa.owner_id,
       (p.domain_verified_at IS NOT NULL)::boolean AS verified_domain,
       EXISTS (SELECT 1 FROM legal_documents d
               WHERE d.project_id = p.id AND d.kind = 'terms' AND d.withdrawn_at IS NULL) AS terms,
       EXISTS (SELECT 1 FROM legal_documents d
               WHERE d.project_id = p.id AND d.kind = 'privacy_policy' AND d.withdrawn_at IS NULL) AS privacy_policy,
       EXISTS (SELECT 1 FROM project_legal_identities i WHERE i.project_id = p.id) AS legal_identity,
       (p.support_email_confirmed_at IS NOT NULL)::boolean AS support_email,
       (p.data_protection_email IS NOT NULL)::boolean AS data_protection_contact,
       (pa.exempt OR (
           NOT EXISTS (SELECT 1 FROM legal_documents d
                       WHERE d.kind = 'project_agreement' AND d.withdrawn_at IS NULL AND d.major > pa.accepted_major)
           AND (pa.migrated OR EXISTS (
               SELECT 1 FROM legal_documents d
               WHERE d.kind = 'project_agreement' AND d.withdrawn_at IS NULL AND d.major <= pa.signed_major))
       ))::boolean AS agreement
FROM projects p
JOIN project_agreements pa ON pa.project_id = p.id;

CREATE VIEW verified_projects AS
SELECT project_id
FROM project_requirements
WHERE verified_domain AND terms AND privacy_policy AND legal_identity
  AND support_email AND data_protection_contact AND agreement;

-- 3. What verification can't be computed from: how a project stood when it
-- was last looked at, its grace, and what its owner was told. A project
-- without a row was never verified and has no grace.
CREATE TABLE project_verifications (
    project_id        UUID PRIMARY KEY REFERENCES projects (id) ON DELETE CASCADE,
    verified          BOOLEAN NOT NULL DEFAULT FALSE,
    verified_since    TIMESTAMPTZ,
    grace_reason      TEXT
        CONSTRAINT chk_project_verifications_grace_reason CHECK (grace_reason IN ('existing_project', 'requirement_lost')),
    -- Kept once the project is verified: losing it again soon goes on with
    -- the same grace.
    grace_ends_at     TIMESTAMPTZ,
    grace_told_at     TIMESTAMPTZ,
    grace_reminded_at TIMESTAMPTZ,
    -- When the last grace for a lost requirement began.
    lapsed_at         TIMESTAMPTZ,
    limit_warned_at   TIMESTAMPTZ,
    CONSTRAINT chk_project_verifications_grace CHECK ((grace_reason IS NULL) = (grace_ends_at IS NULL))
);

-- The projects that were here before the limit get 60 days, paused ones too.
INSERT INTO project_verifications (project_id, grace_reason, grace_ends_at)
SELECT id, 'existing_project', NOW() + INTERVAL '60 days'
FROM projects
WHERE deleted_at IS NULL;

-- 4. The directory says who is verified. A grace doesn't show.
CREATE OR REPLACE VIEW listed_projects AS
SELECT p.id,
       p.name,
       p.description,
       p.logo_url,
       CASE WHEN p.domain_verified_at IS NOT NULL THEN p.domain END AS verified_domain,
       EXISTS (SELECT 1 FROM verified_projects v WHERE v.project_id = p.id) AS verified
FROM projects p
WHERE p.deleted_at IS NULL
  AND p.deactivated_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = p.id);

-- +goose Down
DROP VIEW IF EXISTS listed_projects;
CREATE VIEW listed_projects AS
SELECT p.id,
       p.name,
       p.description,
       p.logo_url,
       CASE WHEN p.domain_verified_at IS NOT NULL THEN p.domain END AS verified_domain
FROM projects p
WHERE p.deleted_at IS NULL
  AND p.deactivated_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = p.id);
DROP TABLE IF EXISTS project_verifications;
DROP VIEW IF EXISTS verified_projects;
DROP VIEW IF EXISTS project_requirements;
DELETE FROM action_tokens WHERE purpose = 'support_email_confirm';
ALTER TABLE action_tokens
    DROP CONSTRAINT chk_action_tokens_purpose,
    ADD CONSTRAINT chk_action_tokens_purpose CHECK (purpose IN ('email_verify', 'password_reset'));
ALTER TABLE projects
    DROP CONSTRAINT IF EXISTS chk_projects_data_protection_contact,
    DROP CONSTRAINT IF EXISTS chk_projects_support_email_confirmed,
    DROP COLUMN IF EXISTS data_protection_email,
    DROP COLUMN IF EXISTS data_protection_name,
    DROP COLUMN IF EXISTS support_email_confirmed_at;
