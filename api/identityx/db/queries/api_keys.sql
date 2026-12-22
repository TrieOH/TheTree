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

-- name: ListPlatformApiKeys :many
SELECT ak.*
FROM api_keys ak
INNER JOIN actors a ON a.id = ak.subject_id
WHERE ak.project_id IS NULL
  AND a.project_id IS NULL
  AND a.type <> 'human'
ORDER BY ak.created_at DESC;

-- name: RevokePlatformApiKey :one
UPDATE api_keys ak
SET revoked_at = COALESCE(ak.revoked_at, NOW())
FROM actors a
WHERE ak.id = @id
  AND a.id = ak.subject_id
  AND ak.project_id IS NULL
  AND a.project_id IS NULL
  AND a.type <> 'human'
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

-- name: SetApiKeyLastUsedAtByPrefix :exec
UPDATE api_keys
SET
    last_used_at = NOW()
WHERE display_prefix = @display_prefix;
