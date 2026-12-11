-- name: CreateApiKey :one
INSERT INTO api_keys (subject_id, project_id, name, display_prefix, key_hash, created_by, expires_at)
VALUES (@subject_id, @project_id, @name, @display_prefix, @key_hash, @created_by, @expires_at)
RETURNING *;

-- name: GetActorApiKeys :many
SELECT *
FROM api_keys
WHERE subject_id = @subject_id;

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

-- name: GetApiKeyByPrefix :one
SELECT *
FROM api_keys
WHERE display_prefix = @display_prefix
  AND revoked_at IS NULL;

-- name: SetApiKeyLastUsedAtByPrefix :exec
UPDATE api_keys
SET
    last_used_at = NOW()
WHERE display_prefix = @display_prefix;
