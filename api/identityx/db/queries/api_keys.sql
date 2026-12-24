-- @not_found ErrAPIKeyNotFound

-- name: CreateApiKey :one
INSERT INTO api_keys (subject_id, project_id, name, display_prefix, key_hash, created_by, expires_at)
VALUES (@subject_id, @project_id, @name, @display_prefix, @key_hash, @created_by, @expires_at)
RETURNING *;

-- name: ListProjectApiKeys :many
SELECT ak.*
FROM api_keys ak
LEFT JOIN actors a ON a.id = ak.subject_id
WHERE ak.project_id = @project_id
   OR a.project_id = @project_id
ORDER BY ak.created_at DESC;

-- name: RevokeProjectApiKey :one
UPDATE api_keys ak
SET revoked_at = COALESCE(ak.revoked_at, NOW())
FROM actors a
WHERE ak.id = @id
  AND a.id = ak.subject_id
  AND (ak.project_id = @project_id OR a.project_id = @project_id)
RETURNING ak.*;

-- name: GetApiKeyWithActorByPrefix :one
-- What authenticating with a key takes: the key, and the actor it acts as.
SELECT
    ak.id,
    ak.project_id,
    ak.display_prefix,
    ak.key_hash,
    ak.expires_at,
    a.id AS actor_id,
    a.project_id AS actor_project_id,
    a.email AS actor_email,
    a.type AS actor_type,
    a.metadata AS actor_metadata,
    (a.password_hash IS NOT NULL)::boolean AS actor_has_password
FROM api_keys ak
INNER JOIN actors a ON a.id = ak.subject_id
LEFT JOIN projects p_ak ON p_ak.id = ak.project_id
LEFT JOIN projects p_a ON p_a.id = a.project_id
WHERE ak.display_prefix = @display_prefix
  AND ak.revoked_at IS NULL
  AND a.deactivated_at IS NULL
  AND (ak.project_id IS NULL OR (p_ak.deleted_at IS NULL AND p_ak.deactivated_at IS NULL))
  AND (a.project_id IS NULL OR (p_a.deleted_at IS NULL AND p_a.deactivated_at IS NULL))
  -- A key stops with the project it's for, and with the person it acts as.
  AND NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id IN (ak.project_id, a.project_id))
  AND NOT EXISTS (SELECT 1 FROM bans b WHERE b.actor_id = a.id AND b.kind = 'user' AND b.lifted_at IS NULL);
