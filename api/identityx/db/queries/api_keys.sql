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

-- name: GetApiKeyWithActorByPrefix :one
SELECT
    ak.id,
    ak.subject_id,
    ak.project_id,
    ak.name,
    ak.display_prefix,
    ak.key_hash,
    ak.metadata,
    ak.expires_at,
    ak.revoked_at,
    ak.last_used_at,
    ak.created_by,
    ak.created_at,
    a.id AS actor_id,
    a.project_id AS actor_project_id,
    a.auth_method AS actor_auth_method,
    a.verified_at AS actor_verified_at,
    a.email AS actor_email,
    a.type AS actor_type,
    a.metadata AS actor_metadata,
    a.last_login_at AS actor_last_login_at,
    a.created_at AS actor_created_at,
    a.updated_at AS actor_updated_at
FROM api_keys ak
INNER JOIN actors a ON a.id = ak.subject_id
WHERE ak.display_prefix = @display_prefix
  AND ak.revoked_at IS NULL;

-- name: SetApiKeyLastUsedAtByPrefix :exec
UPDATE api_keys
SET
    last_used_at = NOW()
WHERE display_prefix = @display_prefix;
