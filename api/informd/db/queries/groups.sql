-- @not_found ErrGroupNotFound

-- name: CreateGroup :one
INSERT INTO groups (namespace_id, external_id, name)
VALUES (@namespace_id, @external_id, @name)
RETURNING *;

-- name: GetGroupByID :one
SELECT * FROM groups
WHERE id = @id;

-- name: ListGroupsByNamespace :many
SELECT * FROM groups
WHERE namespace_id = @namespace_id
  AND deleted_at IS NULL
  AND (sqlc.narg(external_id)::text IS NULL OR external_id = sqlc.narg(external_id)::text)
ORDER BY name, id;

-- name: PatchGroup :one
UPDATE groups
SET name        = COALESCE(sqlc.narg(name), name),
    external_id = CASE WHEN @set_external_id::bool THEN sqlc.narg(external_id)::text ELSE external_id END,
    updated_at  = now()
WHERE id = @id
RETURNING *;

-- name: UpdateGroupNamespace :one
-- Its forms go along: their foreign key follows the group's namespace.
UPDATE groups
SET namespace_id = @namespace_id,
    updated_at   = now()
WHERE id = @id
RETURNING *;
