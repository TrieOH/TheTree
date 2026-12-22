-- +goose Up
-- The project agreement, the details a project gives, ownership transfers
-- that wait for the new owner, and what the public directory lists
-- (ADR-0032).

-- 1. A third kind of legal document. It's always the platform's own.
ALTER TABLE legal_documents
    DROP CONSTRAINT chk_legal_documents_kind,
    ADD CONSTRAINT chk_legal_documents_kind CHECK (
        kind IN ('terms', 'privacy_policy')
        OR (kind = 'project_agreement' AND project_id IS NULL)
    );

ALTER TABLE legal_acceptances
    DROP CONSTRAINT chk_legal_acceptances_source,
    ADD CONSTRAINT chk_legal_acceptances_source CHECK (
        source IN ('sign_up', 'set_password', 'signed_in', 'project_creation', 'ownership_transfer')
    );

-- 2. What a project says about itself, and what its owner chose.
ALTER TABLE projects
    ADD COLUMN description TEXT NOT NULL DEFAULT ''
        CONSTRAINT chk_projects_description CHECK (char_length(description) <= 500),
    ADD COLUMN support_email TEXT,
    ADD COLUMN show_on_profile BOOLEAN NOT NULL DEFAULT FALSE,
    -- Set on the projects that were here before the agreement: they count as
    -- having accepted its first major, though nobody ticked anything. It's
    -- cleared when the project gets another owner.
    ADD COLUMN agreement_migrated_at TIMESTAMPTZ;

UPDATE projects SET agreement_migrated_at = NOW() WHERE deleted_at IS NULL;

-- Who answers for the project. It's a table of its own so that no query that
-- reads projects can carry it along.
CREATE TABLE project_legal_identities (
    project_id       UUID PRIMARY KEY REFERENCES projects (id) ON DELETE CASCADE,
    legal_name       TEXT NOT NULL,
    tax_id_type      TEXT NOT NULL
        CONSTRAINT chk_project_legal_identities_type CHECK (tax_id_type IN ('cpf', 'cnpj')),
    encrypted_tax_id TEXT NOT NULL, -- sealed with the master key (lib/crypto)
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. A project, or an organization that has projects, offered to a new owner
-- who hasn't answered yet. Until they accept, nothing about it changes.
CREATE TABLE ownership_transfers (
    id                 UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id         UUID REFERENCES projects (id) ON DELETE CASCADE,
    organization_id    UUID REFERENCES organizations (id) ON DELETE CASCADE,
    -- The organization a project moves to; NULL is the new owner's own account.
    to_organization_id UUID REFERENCES organizations (id) ON DELETE CASCADE,
    CONSTRAINT chk_ownership_transfers_subject CHECK (
        num_nonnulls(project_id, organization_id) = 1
        AND (to_organization_id IS NULL OR project_id IS NOT NULL)
    ),
    from_owner_id      UUID NOT NULL REFERENCES actors (id) ON DELETE CASCADE,
    to_owner_id        UUID NOT NULL REFERENCES actors (id) ON DELETE CASCADE,
    status             TEXT NOT NULL DEFAULT 'pending'
        CONSTRAINT chk_ownership_transfers_status CHECK (status IN ('pending', 'accepted', 'declined', 'cancelled', 'expired')),
    expires_at         TIMESTAMPTZ NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    responded_at       TIMESTAMPTZ
);
CREATE UNIQUE INDEX uniq_ownership_transfers_pending_project
    ON ownership_transfers (project_id) WHERE status = 'pending' AND project_id IS NOT NULL;
CREATE UNIQUE INDEX uniq_ownership_transfers_pending_organization
    ON ownership_transfers (organization_id) WHERE status = 'pending' AND organization_id IS NOT NULL;
CREATE INDEX idx_ownership_transfers_pending_owner ON ownership_transfers (to_owner_id) WHERE status = 'pending';
CREATE INDEX idx_ownership_transfers_from_owner ON ownership_transfers (from_owner_id);
CREATE INDEX idx_ownership_transfers_to_owner ON ownership_transfers (to_owner_id);
CREATE INDEX idx_ownership_transfers_project ON ownership_transfers (project_id) WHERE project_id IS NOT NULL;
CREATE INDEX idx_ownership_transfers_organization ON ownership_transfers (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_ownership_transfers_to_organization ON ownership_transfers (to_organization_id) WHERE to_organization_id IS NOT NULL;

-- 4. Where each active project's owner stands with the agreement. An
-- organization's project is its owner's. accepted_major is the newest major
-- that covers the project; signed_major leaves out what the migration gave.
CREATE VIEW project_agreements AS
SELECT po.project_id,
       po.owner_id,
       po.migrated,
       signed.major AS signed_major,
       GREATEST(signed.major, CASE WHEN po.migrated THEN 1 ELSE 0 END)::int AS accepted_major,
       -- Services, machines and super admins never need to accept.
       (a.type <> 'human' OR EXISTS (
           SELECT 1 FROM platform_roles r WHERE r.actor_id = po.owner_id AND r.role = 'super_admin'
       ))::boolean AS exempt
FROM (
    SELECT p.id AS project_id,
           COALESCE(o.owner_id, p.owner_id) AS owner_id,
           (p.agreement_migrated_at IS NOT NULL)::boolean AS migrated
    FROM projects p
    LEFT JOIN organizations o ON o.id = p.organization_id
    WHERE p.deleted_at IS NULL AND p.deactivated_at IS NULL
) po
JOIN actors a ON a.id = po.owner_id
CROSS JOIN LATERAL (
    SELECT COALESCE(MAX(ld.major), 0)::int AS major
    FROM legal_acceptances la
    JOIN legal_documents ld ON ld.id = la.document_id AND ld.kind = 'project_agreement'
    WHERE la.actor_id = po.owner_id AND la.disowned_at IS NULL
) signed;

-- A notice of the agreement goes to the owners it isn't accepted for, and
-- not to everybody on the platform.
CREATE OR REPLACE VIEW deliverable_legal_notices AS
SELECT r.document_id, r.purpose, r.actor_id, r.next_attempt_at
FROM legal_notice_recipients r
JOIN legal_documents ld ON ld.id = r.document_id AND ld.withdrawn_at IS NULL
JOIN active_humans h ON h.id = r.actor_id AND h.email IS NOT NULL
WHERE r.status = 'pending'
  AND (ld.kind <> 'project_agreement' OR EXISTS (
      SELECT 1 FROM project_agreements pa
      WHERE pa.owner_id = r.actor_id AND pa.accepted_major < ld.major))
  AND (r.purpose = 'announcement' OR (
      ld.effective_at > NOW()
      AND EXISTS (SELECT 1 FROM legal_signatories s WHERE s.id = r.actor_id)
      AND NOT EXISTS (
          SELECT 1 FROM accepted_legal_majors m
          WHERE m.actor_id = r.actor_id
            AND m.kind = ld.kind
            AND m.project_id IS NOT DISTINCT FROM ld.project_id
            AND m.major >= ld.major)));

-- 5. Everything the public may know of a project, and which projects it may
-- know of. The directory reads nothing else.
CREATE VIEW listed_projects AS
SELECT p.id,
       p.name,
       p.description,
       p.logo_url,
       CASE WHEN p.domain_verified_at IS NOT NULL THEN p.domain END AS verified_domain
FROM projects p
WHERE p.deleted_at IS NULL
  AND p.deactivated_at IS NULL;

-- +goose Down
DROP VIEW IF EXISTS listed_projects;
CREATE OR REPLACE VIEW deliverable_legal_notices AS
SELECT r.document_id, r.purpose, r.actor_id, r.next_attempt_at
FROM legal_notice_recipients r
JOIN legal_documents ld ON ld.id = r.document_id AND ld.withdrawn_at IS NULL
JOIN active_humans h ON h.id = r.actor_id AND h.email IS NOT NULL
WHERE r.status = 'pending'
  AND (r.purpose = 'announcement' OR (
      ld.effective_at > NOW()
      AND EXISTS (SELECT 1 FROM legal_signatories s WHERE s.id = r.actor_id)
      AND NOT EXISTS (
          SELECT 1 FROM accepted_legal_majors m
          WHERE m.actor_id = r.actor_id
            AND m.kind = ld.kind
            AND m.project_id IS NOT DISTINCT FROM ld.project_id
            AND m.major >= ld.major)));
DROP VIEW IF EXISTS project_agreements;
DROP TABLE IF EXISTS ownership_transfers;
DROP TABLE IF EXISTS project_legal_identities;
ALTER TABLE projects
    DROP COLUMN IF EXISTS agreement_migrated_at,
    DROP COLUMN IF EXISTS show_on_profile,
    DROP COLUMN IF EXISTS support_email,
    DROP COLUMN IF EXISTS description;

-- The older schema has no room for the agreement, so its versions and their
-- acceptances go, past the triggers that otherwise keep them.
ALTER TABLE legal_acceptances DISABLE TRIGGER trg_legal_acceptances_append_only;
ALTER TABLE legal_documents DISABLE TRIGGER trg_legal_documents_immutable;
DELETE FROM legal_notices WHERE document_id IN (SELECT id FROM legal_documents WHERE kind = 'project_agreement');
DELETE FROM legal_acceptances WHERE document_id IN (SELECT id FROM legal_documents WHERE kind = 'project_agreement');
DELETE FROM legal_documents WHERE kind = 'project_agreement';
ALTER TABLE legal_acceptances ENABLE TRIGGER trg_legal_acceptances_append_only;
ALTER TABLE legal_documents ENABLE TRIGGER trg_legal_documents_immutable;

ALTER TABLE legal_acceptances
    DROP CONSTRAINT chk_legal_acceptances_source,
    ADD CONSTRAINT chk_legal_acceptances_source CHECK (source IN ('sign_up', 'set_password', 'signed_in'));
ALTER TABLE legal_documents
    DROP CONSTRAINT chk_legal_documents_kind,
    ADD CONSTRAINT chk_legal_documents_kind CHECK (kind IN ('terms', 'privacy_policy'));
