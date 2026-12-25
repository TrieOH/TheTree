-- What the erasure of accounts, projects and organizations does for good
-- (ADR-0035). Every Lock query checks again that the row may go, and skips it
-- while another run has it.

-- name: ListAccountsToErase :many
SELECT id
FROM actors
WHERE deactivated_at <= @before::timestamptz
ORDER BY deactivated_at, id;

-- name: LockAccountToErase :one
-- @optional
SELECT *
FROM actors
WHERE id = @id
  AND deactivated_at <= @before::timestamptz
FOR UPDATE SKIP LOCKED;

-- name: DeletePausedProjectsOf :many
-- The paused personal projects of an account that is being erased become
-- deleted ones, as of the day the account was closed: their own 30 days ran
-- with the account's.
UPDATE projects
SET deleted_at = @deleted_at::timestamptz,
    data_protection_name = NULL,
    data_protection_email = NULL
WHERE owner_id = @owner_id
  AND organization_id IS NULL
  AND deactivated_at IS NOT NULL
  AND deleted_at IS NULL
RETURNING *;

-- name: HardDeleteActorsByIDs :many
DELETE FROM actors
WHERE id = ANY(@actor_ids::uuid[])
RETURNING id, project_id;

-- name: ListProjectsToErase :many
SELECT id
FROM projects
WHERE deleted_at <= @before::timestamptz
ORDER BY deleted_at, id;

-- name: LockProjectToErase :one
-- @optional
SELECT id, name, brand_slug
FROM projects
WHERE id = @id
  AND deleted_at <= @before::timestamptz
FOR UPDATE SKIP LOCKED;

-- name: ListProjectActorsToErase :many
SELECT id, email
FROM actors
WHERE project_id = @project_id
ORDER BY id
LIMIT @lim::int
FOR UPDATE;

-- name: ListOrphanedActorsToErase :many
-- The users of projects that are gone. actors.project_id has no foreign key,
-- so until ADR-0035 the purge of an owner left them behind.
SELECT a.id, a.email
FROM actors a
WHERE a.project_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.id = a.project_id)
ORDER BY a.id
LIMIT @lim::int
FOR UPDATE SKIP LOCKED;

-- name: DeleteProjectLegalNotices :exec
-- The documents stay, the emails about them don't.
DELETE FROM legal_notices n
USING legal_documents d
WHERE d.id = n.document_id
  AND d.project_id = @project_id::uuid;

-- name: HardDeleteProject :exec
DELETE FROM projects
WHERE id = @id
  AND deleted_at IS NOT NULL;

-- name: ListOrganizationsToErase :many
-- projects.organization_id cascades, so an organization waits until no project
-- is left in it, deleted or not.
SELECT o.id
FROM organizations o
WHERE o.deleted_at <= @before::timestamptz
  AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.organization_id = o.id)
ORDER BY o.deleted_at, o.id;

-- name: LockOrganizationToErase :one
-- @optional
SELECT o.id, o.name
FROM organizations o
WHERE o.id = @id
  AND o.deleted_at <= @before::timestamptz
  AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.organization_id = o.id)
FOR UPDATE SKIP LOCKED;

-- name: HardDeleteOrganization :exec
DELETE FROM organizations
WHERE id = @id
  AND deleted_at IS NOT NULL;

-- name: DeleteNotificationsOfInvitations :exec
-- An invitation's notifications repeat it, the invited email included, so
-- they go with it. This is for the invitations that go in a cascade.
DELETE FROM notifications n
USING invitations i
WHERE n.reference_id = i.id
  AND n.kind IN ('org_invitation', 'project_invitation', 'invitation_accepted', 'invitation_declined')
  AND (i.invited_by = sqlc.narg('invited_by')::uuid
    OR i.project_id = sqlc.narg('project_id')::uuid
    OR i.organization_id = sqlc.narg('organization_id')::uuid);
