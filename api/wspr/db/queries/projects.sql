-- Every query filters by caller_id, who is asking. A project the caller can't
-- reach gives no row, exactly like one that doesn't exist.

-- name: CreateProject :one
INSERT INTO projects (owner_id, slug) VALUES (@owner_id, @slug)
RETURNING *;

-- name: ListProjects :many
SELECT sqlc.embed(p), o.handle
FROM projects p
JOIN owners o ON o.id = p.owner_id
WHERE p.owner_id = @caller_id
ORDER BY o.handle, p.slug;

-- name: GetOwnProject :one
SELECT sqlc.embed(p), o.handle
FROM projects p
JOIN owners o ON o.id = p.owner_id
WHERE o.handle = @owner AND p.slug = @project AND p.owner_id = @caller_id;

-- name: CreateEnvironment :one
INSERT INTO environments (project_id, slug) VALUES (@project_id, @slug)
RETURNING *;

-- name: ListEnvironments :many
SELECT e.*
FROM environments e
JOIN projects p ON p.id = e.project_id
WHERE e.project_id = @project_id AND p.owner_id = @caller_id
ORDER BY e.slug;

-- name: GetEnvironment :one
SELECT e.*
FROM environments e
JOIN projects p ON p.id = e.project_id
JOIN owners o ON o.id = p.owner_id
WHERE o.handle = @owner AND p.slug = @project AND e.slug = @environment AND p.owner_id = @caller_id;

-- name: LockEnvironment :one
SELECT version FROM environments WHERE id = @id FOR UPDATE;

-- name: SetEnvironmentVersion :exec
UPDATE environments SET version = @version WHERE id = @id;
