-- @not_found ErrNamespaceNotFound

-- name: CreateNamespace :one
INSERT INTO namespaces (owner_id, organization_id, external_id, name)
VALUES (@owner_id, @organization_id, @external_id, @name)
RETURNING *;

-- name: GetNamespaceByID :one
SELECT *
FROM namespaces
WHERE id = $1;

-- name: AddNamespaceMember :exec
INSERT INTO namespace_members (user_id, namespace_id, role, added_at, added_by)
VALUES ($1, $2, $3, $4, $5);

-- name: RemoveNamespaceMember :exec
DELETE FROM namespace_members
WHERE user_id = $1 AND namespace_id = $2;

-- name: GetNamespaceMember :one
-- @optional
SELECT *
FROM namespace_members
WHERE user_id = $1 AND namespace_id = $2;

-- name: ListNamespaceMembers :many
SELECT *
FROM namespace_members
WHERE namespace_id = $1
ORDER BY added_at, user_id;

-- name: ListNamespacesOf :many
-- The ones a person is in, and those of the organizations they manage.
SELECT n.* FROM namespaces n
WHERE (EXISTS (SELECT 1 FROM namespace_members m WHERE m.namespace_id = n.id AND m.user_id = @user_id)
    OR EXISTS (SELECT 1 FROM organization_members o WHERE o.organization_id = n.organization_id AND o.user_id = @user_id AND o.role IN ('admin', 'owner')))
  AND (sqlc.narg(organization_id)::uuid IS NULL OR n.organization_id = sqlc.narg(organization_id)::uuid)
  AND (sqlc.narg(external_id)::text IS NULL OR n.external_id = sqlc.narg(external_id)::text)
ORDER BY n.name, n.id;

-- name: PatchNamespace :one
UPDATE namespaces
SET name        = COALESCE(sqlc.narg(name), name),
    external_id = CASE WHEN @set_external_id::bool THEN sqlc.narg(external_id)::text ELSE external_id END,
    updated_at  = now()
WHERE id = @id
RETURNING *;

