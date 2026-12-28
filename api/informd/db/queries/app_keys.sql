-- @not_found ErrAppKeyNotFound

-- name: CreateAppKey :one
INSERT INTO app_keys (organization_id, namespace_id, group_id, name, prefix, hash, created_by, sites)
VALUES (@organization_id, @namespace_id, @group_id, @name, @prefix, @hash, @created_by, @sites)
RETURNING *;

-- name: ListAppKeysAt :many
SELECT * FROM app_keys
WHERE organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
   OR group_id = sqlc.narg(group_id)::uuid
ORDER BY id;

-- name: CountAppKeysAt :one
-- The ones that work.
SELECT COUNT(*) FROM app_keys
WHERE (organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
    OR group_id = sqlc.narg(group_id)::uuid)
  AND revoked_at IS NULL;

-- name: GetAppKey :one
SELECT * FROM app_keys
WHERE id = @id;

-- name: GetActiveAppKey :one
-- @optional
SELECT * FROM app_keys
WHERE prefix = @prefix
  AND revoked_at IS NULL;

-- name: PatchAppKey :one
UPDATE app_keys
SET name  = COALESCE(sqlc.narg(name), name),
    sites = CASE WHEN @set_sites::bool THEN @sites::text[] ELSE sites END
WHERE id = @id
RETURNING *;

-- name: RevokeAppKey :exec
UPDATE app_keys
SET revoked_at = COALESCE(revoked_at, now())
WHERE id = @id;

-- name: TouchAppKey :exec
-- At most once an hour, so a busy app doesn't write on every request.
UPDATE app_keys
SET last_used_at = now()
WHERE id = @id
  AND (last_used_at IS NULL OR last_used_at < now() - interval '1 hour');

-- name: KeyReaches :one
-- If a place is the key's own, or inside of it.
WITH place AS (
    SELECT f.group_id, f.namespace_id, n.organization_id
    FROM forms f LEFT JOIN namespaces n ON n.id = f.namespace_id
    WHERE f.id = sqlc.narg(form_id)::uuid
    UNION ALL
    SELECT g.id, g.namespace_id, n.organization_id
    FROM groups g JOIN namespaces n ON n.id = g.namespace_id
    WHERE g.id = sqlc.narg(group_id)::uuid
    UNION ALL
    SELECT NULL, n.id, n.organization_id FROM namespaces n
    WHERE n.id = sqlc.narg(namespace_id)::uuid
    UNION ALL
    SELECT NULL, NULL, o.id FROM organizations o
    WHERE o.id = sqlc.narg(organization_id)::uuid
)
SELECT EXISTS (
    SELECT 1 FROM place p JOIN app_keys k
      ON k.organization_id = p.organization_id OR k.namespace_id = p.namespace_id OR k.group_id = p.group_id
    WHERE k.id = @key_id
);
