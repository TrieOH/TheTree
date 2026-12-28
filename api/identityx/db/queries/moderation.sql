-- @not_found ErrBanNotFound

-- name: CreateBan :one
-- @purge ApiKeys
INSERT INTO bans (kind, project_id, actor_id, reason, banned_by)
VALUES (@kind, @project_id, @actor_id, @reason, @banned_by)
RETURNING id;

-- name: ListActiveBans :many
-- @returns models.Ban
-- The bans a scope's admins see. Without a project, those are the projects
-- and the accounts of IdentityX itself. @hash finds whose ban keeps an email
-- away, also when the account is gone.
SELECT b.id, b.kind, b.project_id, b.actor_id, b.reason, b.banned_by, b.banned_at,
       p.name AS project_name, a.email
FROM bans b
LEFT JOIN projects p ON p.id = b.project_id
LEFT JOIN actors a ON a.id = b.actor_id
WHERE b.lifted_at IS NULL
  AND CASE WHEN sqlc.narg('project_id')::uuid IS NULL THEN b.kind = 'project' OR b.project_id IS NULL
           ELSE b.kind = 'user' AND b.project_id = sqlc.narg('project_id')::uuid END
  AND (sqlc.narg('hash')::text IS NULL OR EXISTS (
      SELECT 1 FROM ban_identities i WHERE i.ban_id = b.id AND i.hash = sqlc.narg('hash')::text))
ORDER BY b.id DESC;

-- name: GetActiveProjectBan :one
-- @returns models.Ban
SELECT b.id, b.kind, b.project_id, b.actor_id, b.reason, b.banned_by, b.banned_at,
       p.name AS project_name, a.email
FROM bans b
LEFT JOIN projects p ON p.id = b.project_id
LEFT JOIN actors a ON a.id = b.actor_id
WHERE b.kind = 'project'
  AND b.project_id = @project_id
  AND b.lifted_at IS NULL;

-- name: GetActiveUserBan :one
-- @returns models.Ban
SELECT b.id, b.kind, b.project_id, b.actor_id, b.reason, b.banned_by, b.banned_at,
       p.name AS project_name, a.email
FROM bans b
LEFT JOIN projects p ON p.id = b.project_id
LEFT JOIN actors a ON a.id = b.actor_id
WHERE b.kind = 'user'
  AND b.actor_id = @actor_id
  AND b.project_id IS NOT DISTINCT FROM sqlc.narg('project_id')::uuid
  AND b.lifted_at IS NULL;

-- name: IsBanByBackend :one
-- Whether a service or machine made the ban, and not a person.
SELECT EXISTS (
    SELECT 1 FROM bans b
    INNER JOIN actors a ON a.id = b.banned_by
    WHERE b.id = @id AND a.type <> 'human') AS by_backend;

-- name: LiftBan :execrows
-- @not_found ErrBanNotFound
UPDATE bans
SET lifted_at = NOW(),
    lifted_by = @lifted_by
WHERE id = @id
  AND lifted_at IS NULL;

-- name: DeleteBanIdentities :exec
DELETE FROM ban_identities
WHERE ban_id = @ban_id;

-- name: AddBanIdentities :exec
INSERT INTO ban_identities (ban_id, hash)
SELECT @ban_id, h FROM unnest(@hashes::text[]) AS h
ON CONFLICT DO NOTHING;

-- name: CopyAcceptanceHashesToBan :exec
-- The emails the account had when it accepted a legal document, which are
-- hashed with the same key.
INSERT INTO ban_identities (ban_id, hash)
SELECT DISTINCT @ban_id::uuid, la.email_hash
FROM legal_acceptances la
WHERE la.actor_id = @actor_id
  AND la.disowned_at IS NULL
  AND la.email_hash IS NOT NULL
ON CONFLICT DO NOTHING;

-- name: ListActorEmails :many
-- Every email known of an account: its own, those it changed from lately, and
-- those of its linked sign-ins.
SELECT a.email::text AS email FROM actors a WHERE a.id = @actor_id AND a.email IS NOT NULL
UNION
SELECT r.old_email FROM email_change_requests r WHERE r.actor_id = @actor_id AND r.completed_at IS NOT NULL
UNION
SELECT e.email::text FROM actor_external_identities e WHERE e.actor_id = @actor_id AND e.email IS NOT NULL;

-- name: ListActiveUserBansOf :many
SELECT id, actor_id::uuid AS actor_id
FROM bans
WHERE kind = 'user'
  AND lifted_at IS NULL
  AND actor_id = ANY(@actor_ids::uuid[]);

-- name: GetSessionBlock :one
-- What keeps an account from starting a session: its own ban, or its
-- project's.
SELECT b.reason AS ban_reason,
       p.support_email,
       EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = a.project_id) AS project_blocked
FROM actors a
LEFT JOIN projects p ON p.id = a.project_id
LEFT JOIN bans b ON b.actor_id = a.id AND b.kind = 'user' AND b.lifted_at IS NULL
WHERE a.id = @actor_id;

-- name: IsProjectBlocked :one
SELECT EXISTS (SELECT 1 FROM blocked_projects WHERE project_id = @project_id) AS blocked;

-- name: IsActorBanned :one
SELECT EXISTS (SELECT 1 FROM bans WHERE actor_id = @actor_id AND kind = 'user' AND lifted_at IS NULL) AS banned;

-- name: FindIdentityBan :one
-- @optional
-- @returns models.PersonBan
-- The ban that keeps any of the hashes out of the scope.
SELECT b.reason, p.support_email
FROM ban_identities i
JOIN bans b ON b.id = i.ban_id AND b.lifted_at IS NULL
LEFT JOIN projects p ON p.id = b.project_id
WHERE i.hash = ANY(@hashes::text[])
  AND b.project_id IS NOT DISTINCT FROM sqlc.narg('project_id')::uuid
ORDER BY b.id
LIMIT 1;

-- name: CreateProjectWarning :one
-- @returns models.ProjectWarning
INSERT INTO project_warnings (project_id, reason, deadline, warned_by)
VALUES (@project_id, @reason, @deadline, @warned_by)
RETURNING *;

-- name: ListProjectWarnings :many
-- @returns models.ProjectWarning
SELECT *
FROM project_warnings
WHERE project_id = @project_id
ORDER BY id DESC;

-- name: DeleteOldLiftedBans :execrows
DELETE FROM bans
WHERE lifted_at < @before::timestamptz;

-- name: DeleteOldProjectWarnings :execrows
DELETE FROM project_warnings
WHERE created_at < @before::timestamptz;

-- name: ForgetIdentitiesOfDeletedProjects :execrows
-- Nobody signs up to a deleted project, so there is nobody to keep out.
DELETE FROM ban_identities i
USING bans b, projects p
WHERE b.id = i.ban_id
  AND p.id = b.project_id
  AND p.deleted_at IS NOT NULL;
