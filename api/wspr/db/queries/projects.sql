-- name: ListProjects :many
SELECT * FROM projects ORDER BY slug;

-- name: CreateProject :one
INSERT INTO projects (slug, name)
VALUES (@slug, @name)
RETURNING *;

-- name: GetProjectBySlug :one
SELECT * FROM projects WHERE slug = @slug;

-- name: ListEnvironments :many
SELECT * FROM environments WHERE project_id = @project_id ORDER BY slug;

-- name: CreateEnvironment :one
INSERT INTO environments (project_id, slug, name)
VALUES (@project_id, @slug, @name)
RETURNING *;

-- name: GetEnvironmentBySlugs :one
SELECT e.*
FROM environments e
JOIN projects p ON p.id = e.project_id
WHERE p.slug = @project_slug AND e.slug = @env_slug;

-- name: LockEnvironmentForUpdate :one
SELECT * FROM environments WHERE id = @id FOR UPDATE;

-- name: BumpEnvironmentVersion :one
UPDATE environments SET version = @version WHERE id = @id RETURNING *;

-- name: GetEnvironmentByID :one
SELECT * FROM environments WHERE id = @id;

-- name: GetEnvMembership :one
SELECT * FROM env_memberships WHERE environment_id = @environment_id AND lower(email) = lower(@email);

-- name: UpsertEnvMembership :one
INSERT INTO env_memberships (environment_id, email, role, actor_id)
VALUES (@environment_id, lower(@email), @role, @actor_id)
ON CONFLICT (environment_id, email)
DO UPDATE SET role = EXCLUDED.role, actor_id = COALESCE(EXCLUDED.actor_id, env_memberships.actor_id)
RETURNING *;

-- name: ListInvites :many
SELECT * FROM env_invites WHERE environment_id = @environment_id ORDER BY created_at DESC;

-- name: CreateInvite :one
INSERT INTO env_invites (environment_id, email, role, invited_by)
VALUES (@environment_id, lower(@email), @role, @invited_by)
ON CONFLICT (environment_id, email)
DO UPDATE SET role = EXCLUDED.role, invited_by = EXCLUDED.invited_by, applied_at = NULL
RETURNING *;

-- name: ListPendingInvitesByEmail :many
SELECT * FROM env_invites WHERE lower(email) = lower(@email) AND applied_at IS NULL;

-- name: MarkInviteApplied :exec
UPDATE env_invites SET applied_at = now() WHERE id = @id;
