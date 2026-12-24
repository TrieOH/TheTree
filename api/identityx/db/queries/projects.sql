-- @not_found ErrProjectNotFound

-- name: ListProjects :many
-- @queue
SELECT * FROM projects
WHERE deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: CreateProject :one
INSERT INTO projects (organization_id, owner_id, brand_slug, name, domain, domain_token, logo_url, metadata)
VALUES (@organization_id, @owner_id, @brand_slug, @name, @domain, @domain_token, @logo_url, @metadata)
RETURNING *;

-- name: UpdateProject :one
UPDATE projects
SET name     = COALESCE(sqlc.narg('name'), name),
    logo_url = COALESCE(sqlc.narg('logo_url'), logo_url)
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
UPDATE projects
SET organization_id = @organization_id,
    owner_id        = @owner_id
WHERE id = @id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
RETURNING *;

-- name: SoftDeleteProject :exec
-- Nobody can join it anymore either.
WITH project AS (
    UPDATE projects
    SET deleted_at = NOW()
    WHERE id = @id::uuid
      AND deleted_at IS NULL
      AND deactivated_at IS NULL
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

-- name: DeleteDeactivatedPersonalProjectsByOwners :exec
DELETE FROM projects
WHERE owner_id = ANY(@actor_ids::uuid[])
  AND organization_id IS NULL
  AND deactivated_at IS NOT NULL;

-- name: GetProjectServiceAccount :one
-- @not_found ErrActorNotFound
SELECT * FROM actors
WHERE project_id = @project_id
  AND type = 'service';