-- +goose Up
-- Bans, warnings and reports (ADR-0033).

-- 1. A ban of a project, or of a person in one scope: project_id is the
-- project whose user it is, NULL for an account of IdentityX itself. The
-- account has no foreign key: the ban outlives it. A lifted ban stays, since
-- sessions from before it was lifted never come back.
CREATE TABLE bans (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    kind       TEXT NOT NULL
        CONSTRAINT chk_bans_kind CHECK (kind IN ('project', 'user')),
    project_id UUID REFERENCES projects (id) ON DELETE CASCADE,
    actor_id   UUID,
    CONSTRAINT chk_bans_target CHECK (
        CASE kind WHEN 'project' THEN project_id IS NOT NULL AND actor_id IS NULL
                  ELSE actor_id IS NOT NULL END
    ),
    reason     TEXT NOT NULL,
    banned_by  UUID NOT NULL,
    banned_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lifted_by  UUID,
    lifted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uniq_bans_active_project ON bans (project_id) WHERE kind = 'project' AND lifted_at IS NULL;
CREATE UNIQUE INDEX uniq_bans_active_user ON bans (actor_id) WHERE kind = 'user' AND lifted_at IS NULL;
CREATE INDEX idx_bans_project ON bans (project_id) WHERE project_id IS NOT NULL;
CREATE INDEX idx_bans_actor ON bans (actor_id) WHERE actor_id IS NOT NULL;
CREATE INDEX idx_bans_lifted ON bans (lifted_at) WHERE lifted_at IS NOT NULL;

-- Keyed hashes (internal/keyedhash) of the emails and linked sign-ins of a
-- banned person, so that they can't sign up again once the account is gone.
-- Lifting the ban deletes them.
CREATE TABLE ban_identities (
    ban_id UUID NOT NULL REFERENCES bans (id) ON DELETE CASCADE,
    hash   TEXT NOT NULL,
    PRIMARY KEY (ban_id, hash)
);
CREATE INDEX idx_ban_identities_hash ON ban_identities (hash);

-- Every ban that closes, or closed, a project: its own, and its owner's when
-- the project is a personal one. An organization's project only has its own.
CREATE VIEW project_blocks AS
SELECT b.project_id, b.lifted_at
FROM bans b
WHERE b.kind = 'project'
UNION ALL
SELECT p.id, b.lifted_at
FROM bans b
JOIN projects p ON p.owner_id = b.actor_id AND p.organization_id IS NULL
WHERE b.kind = 'user' AND b.project_id IS NULL;

-- The projects nobody can enter right now.
CREATE VIEW blocked_projects AS
SELECT DISTINCT project_id
FROM project_blocks
WHERE lifted_at IS NULL;

-- 2. What the platform told a project's owner to fix.
CREATE TABLE project_warnings (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    reason     TEXT NOT NULL,
    deadline   TIMESTAMPTZ,
    warned_by  UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_project_warnings_project ON project_warnings (project_id, id DESC);

-- 3. What the public reported. project_id is the project named, or the one
-- whose verified domain the website is. It has no foreign key: a report is
-- kept whether or not the project exists.
CREATE TABLE project_reports (
    id            UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id    UUID,
    website       TEXT,
    reason        TEXT NOT NULL
        CONSTRAINT chk_project_reports_reason CHECK (
            reason IN ('targets_minors', 'scam', 'illegal_content', 'privacy', 'impersonation', 'other')
        ),
    details       TEXT NOT NULL DEFAULT '',
    contact_email TEXT,
    status        TEXT NOT NULL DEFAULT 'open'
        CONSTRAINT chk_project_reports_status CHECK (status IN ('open', 'reviewing', 'resolved', 'dismissed')),
    note          TEXT NOT NULL DEFAULT '',
    handled_by    UUID,
    handled_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_project_reports_project ON project_reports (project_id, id DESC) WHERE project_id IS NOT NULL;
CREATE INDEX idx_project_reports_status ON project_reports (status, id DESC);
CREATE INDEX idx_project_reports_created ON project_reports (created_at);

-- 4. Banned people, and the users of a project nobody can enter, aren't
-- active: counts and notices leave them out.
CREATE OR REPLACE VIEW active_humans AS
SELECT a.id, a.project_id, a.email
FROM actors a
WHERE a.type = 'human'
  AND a.deleted_at IS NULL
  AND a.deactivated_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM bans b WHERE b.actor_id = a.id AND b.kind = 'user' AND b.lifted_at IS NULL)
  AND NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = a.project_id);

CREATE OR REPLACE VIEW listed_projects AS
SELECT p.id,
       p.name,
       p.description,
       p.logo_url,
       CASE WHEN p.domain_verified_at IS NOT NULL THEN p.domain END AS verified_domain
FROM projects p
WHERE p.deleted_at IS NULL
  AND p.deactivated_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = p.id);

-- A banned owner can't accept anything, so nothing is asked of them while the
-- ban stands. Otherwise a ban of an organization's owner would close its
-- projects at the next major.
CREATE OR REPLACE VIEW project_agreements AS
SELECT po.project_id,
       po.owner_id,
       po.migrated,
       signed.major AS signed_major,
       GREATEST(signed.major, CASE WHEN po.migrated THEN 1 ELSE 0 END)::int AS accepted_major,
       -- Services, machines and super admins never need to accept.
       (a.type <> 'human' OR EXISTS (
           SELECT 1 FROM platform_roles r WHERE r.actor_id = po.owner_id AND r.role = 'super_admin'
       ) OR EXISTS (
           SELECT 1 FROM bans b WHERE b.actor_id = po.owner_id AND b.kind = 'user' AND b.lifted_at IS NULL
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

-- +goose Down
CREATE OR REPLACE VIEW project_agreements AS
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
CREATE OR REPLACE VIEW listed_projects AS
SELECT p.id,
       p.name,
       p.description,
       p.logo_url,
       CASE WHEN p.domain_verified_at IS NOT NULL THEN p.domain END AS verified_domain
FROM projects p
WHERE p.deleted_at IS NULL
  AND p.deactivated_at IS NULL;
CREATE OR REPLACE VIEW active_humans AS
SELECT id, project_id, email
FROM actors
WHERE type = 'human'
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;
DROP TABLE IF EXISTS project_reports;
DROP TABLE IF EXISTS project_warnings;
DROP VIEW IF EXISTS blocked_projects;
DROP VIEW IF EXISTS project_blocks;
DROP TABLE IF EXISTS ban_identities;
DROP TABLE IF EXISTS bans;
