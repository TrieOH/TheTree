-- @not_found ErrProjectNotFound

-- name: ListProjects :many
-- @queue
SELECT * FROM projects
WHERE deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: CreateProject :one
INSERT INTO projects (organization_id, owner_id, brand_slug, name, description, domain, domain_token, logo_url, support_email, metadata)
VALUES (@organization_id, @owner_id, @brand_slug, @name, @description, @domain, @domain_token, @logo_url, @support_email, @metadata)
RETURNING *;

-- name: UpdateProject :one
-- Another support email has to be confirmed again.
UPDATE projects
SET name            = COALESCE(sqlc.narg('name'), name),
    logo_url        = COALESCE(sqlc.narg('logo_url'), logo_url),
    description     = COALESCE(sqlc.narg('description'), description),
    support_email   = COALESCE(sqlc.narg('support_email'), support_email),
    show_on_profile = COALESCE(sqlc.narg('show_on_profile'), show_on_profile),
    support_email_confirmed_at = CASE
        WHEN COALESCE(sqlc.narg('support_email'), support_email) = support_email THEN support_email_confirmed_at
    END
WHERE id = @id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
RETURNING *;

-- name: GetProjectByID :one
SELECT *
FROM projects
WHERE id = @id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: ListProjectsByOrganizationID :many
SELECT *
FROM projects
WHERE organization_id = @organization_id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
  AND organization_id IS NOT NULL;

-- name: ListOwnedProjects :many
SELECT *
FROM projects
WHERE owner_id = @owner_id
  AND organization_id IS NULL
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: ListJoinedProjects :many
SELECT p.*
FROM project_members pm
INNER JOIN projects p
ON pm.project_id = p.id
WHERE pm.actor_id = @actor_id
  AND p.owner_id != @actor_id
  AND p.deleted_at IS NULL
  AND p.deactivated_at IS NULL;

-- name: AddProjectMember :exec
INSERT INTO project_members (project_id, actor_id, role, metadata, joined_at)
VALUES (@project_id, @actor_id, @role, @metadata, NOW())
ON CONFLICT (project_id, actor_id) DO NOTHING;

-- name: UpsertProjectMemberRole :exec
INSERT INTO project_members (project_id, actor_id, role, metadata, joined_at)
VALUES (@project_id, @actor_id, @role, @metadata, NOW())
ON CONFLICT (project_id, actor_id) DO UPDATE SET role = EXCLUDED.role;

-- name: UpdateProjectMemberRole :one
-- @returns models.ProjectMember
UPDATE project_members pm
SET role = @role
FROM projects pr
WHERE pm.project_id = @project_id
  AND pm.actor_id = @actor_id
  AND pr.id = pm.project_id
  AND pr.deleted_at IS NULL
  AND pr.deactivated_at IS NULL
RETURNING pm.project_id,
          pm.actor_id,
          pm.role,
          pm.metadata,
          pm.joined_at,
          (SELECT a.email FROM actors a WHERE a.id = pm.actor_id) AS email,
          (SELECT p.handle FROM profiles p WHERE p.actor_id = pm.actor_id) AS handle,
          (SELECT p.pfp_url FROM profiles p WHERE p.actor_id = pm.actor_id) AS pfp_url;

-- name: RemoveProjectMember :exec
DELETE FROM project_members
WHERE project_id = @project_id
  AND actor_id = @actor_id;

-- name: RemoveProjectMembersInOrganization :exec
DELETE FROM project_members
WHERE project_id = @project_id
  AND actor_id IN (
      SELECT actor_id
      FROM org_members
      WHERE organization_id = @organization_id
  );

-- name: GetProjectMemberByID :one
SELECT pm.*
FROM project_members pm
INNER JOIN projects p ON p.id = pm.project_id AND p.deleted_at IS NULL AND p.deactivated_at IS NULL
WHERE pm.project_id = @project_id
  AND pm.actor_id = @actor_id;

-- name: ListProjectMembers :many
-- @returns models.ProjectMember
SELECT pm.project_id,
       pm.actor_id,
       pm.role,
       pm.metadata,
       pm.joined_at,
       a.email,
       p.handle,
       p.pfp_url
FROM project_members pm
INNER JOIN projects pr ON pr.id = pm.project_id AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
LEFT JOIN actors a ON a.id = pm.actor_id
LEFT JOIN profiles p ON p.actor_id = pm.actor_id
WHERE pm.project_id = @project_id;

-- name: TransferProject :one
-- What the project had through its last owner ends with a new one: the
-- agreement the migration gave it, and their choice to show it.
UPDATE projects
SET organization_id       = @organization_id,
    owner_id              = @owner_id,
    agreement_migrated_at = CASE WHEN owner_id = @owner_id THEN agreement_migrated_at END,
    show_on_profile       = FALSE
WHERE id = @id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
RETURNING *;

-- name: SoftDeleteProject :exec
-- Nobody can join it anymore either, and nobody answers for it.
WITH project AS (
    UPDATE projects
    SET deleted_at = NOW(),
        data_protection_name = NULL,
        data_protection_email = NULL
    WHERE id = @id::uuid
      AND deleted_at IS NULL
      AND deactivated_at IS NULL
), legal_identity AS (
    DELETE FROM project_legal_identities
    WHERE project_id = @id::uuid
)
UPDATE invitations i
SET status       = 'revoked',
    responded_at = NOW()
WHERE i.project_id = @id::uuid
  AND i.status = 'pending';

-- name: DeactivatePersonalProjectsByOwner :exec
UPDATE projects
SET deactivated_at = NOW()
WHERE owner_id = @owner_id
  AND organization_id IS NULL
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: ReactivatePersonalProjectsByOwner :exec
UPDATE projects
SET deactivated_at = NULL
WHERE owner_id = @owner_id
  AND organization_id IS NULL
  AND deleted_at IS NULL
  AND deactivated_at IS NOT NULL;

-- name: DeleteDeactivatedPersonalProjectsByOwners :many
DELETE FROM projects
WHERE owner_id = ANY(@actor_ids::uuid[])
  AND organization_id IS NULL
  AND deactivated_at IS NOT NULL
RETURNING *;

-- name: GetProjectLegalIdentity :one
-- @not_found ErrLegalIdentityNotFound
-- @returns models.StoredLegalIdentity
SELECT *
FROM project_legal_identities
WHERE project_id = @project_id;

-- name: SetProjectLegalIdentity :one
-- @returns models.StoredLegalIdentity
INSERT INTO project_legal_identities (project_id, legal_name, tax_id_type, encrypted_tax_id)
VALUES (@project_id, @legal_name, @tax_id_type, @encrypted_tax_id)
ON CONFLICT (project_id) DO UPDATE
SET legal_name       = EXCLUDED.legal_name,
    tax_id_type      = EXCLUDED.tax_id_type,
    encrypted_tax_id = EXCLUDED.encrypted_tax_id,
    updated_at       = NOW()
RETURNING *;

-- name: DeleteProjectLegalIdentity :exec
DELETE FROM project_legal_identities
WHERE project_id = @project_id;

-- name: ListListedProjects :many
-- @returns models.ListedProject
-- The public directory, newest first. listed_projects has nothing private in
-- it, so neither the search nor its answer can show more. @pattern is an
-- escaped ILIKE pattern, '%' for everything.
SELECT id, name, description, logo_url, verified_domain AS domain, verified
FROM listed_projects
WHERE (name ILIKE @pattern OR description ILIKE @pattern OR verified_domain ILIKE @pattern)
  AND (sqlc.narg('before')::uuid IS NULL OR id < sqlc.narg('before')::uuid)
ORDER BY id DESC
LIMIT @lim::int;

-- name: GetListedProject :one
-- @returns models.ListedProjectPage
SELECT lp.id, lp.name, lp.description, lp.logo_url, lp.verified_domain AS domain, lp.verified,
       EXISTS (SELECT 1 FROM legal_documents d WHERE d.project_id = lp.id AND d.kind = 'terms' AND d.withdrawn_at IS NULL) AS has_terms,
       EXISTS (SELECT 1 FROM legal_documents d WHERE d.project_id = lp.id AND d.kind = 'privacy_policy' AND d.withdrawn_at IS NULL) AS has_privacy_policy
FROM listed_projects lp
WHERE lp.id = @id;
