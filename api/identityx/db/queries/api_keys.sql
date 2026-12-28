-- @not_found ErrAPIKeyNotFound

-- name: CreateApiKey :one
INSERT INTO api_keys (subject_id, project_id, name, display_prefix, key_hash, created_by, created_with, expires_at)
VALUES (@subject_id, @project_id, @name, @display_prefix, @key_hash, @created_by, @created_with, @expires_at)
RETURNING *;

-- name: HoldApiKey :one
-- The key, held until the transaction ends so that nobody revokes it before.
-- It isn't found once it is revoked.
SELECT id FROM api_keys
WHERE id = @id
  AND revoked_at IS NULL
FOR SHARE;

-- name: ListProjectApiKeys :many
-- With of_users, it leaves out the keys of services and machines.
SELECT ak.*
FROM api_keys ak
INNER JOIN actors a ON a.id = ak.subject_id
WHERE (ak.project_id = @project_id OR a.project_id = @project_id)
  AND (NOT @of_users::boolean OR (a.type = 'human' AND a.project_id = @project_id))
  AND (sqlc.narg('subject_id')::uuid IS NULL OR ak.subject_id = sqlc.narg('subject_id')::uuid)
ORDER BY ak.created_at DESC;

-- name: RevokeProjectApiKey :one
-- @purge ApiKeys
UPDATE api_keys ak
SET revoked_at = COALESCE(ak.revoked_at, NOW())
FROM actors a
WHERE ak.id = @id
  AND a.id = ak.subject_id
  AND (ak.project_id = @project_id OR a.project_id = @project_id)
  AND (NOT @of_users::boolean OR (a.type = 'human' AND a.project_id = @project_id))
RETURNING ak.*;

-- name: RevokeApiKeysMadeWith :execrows
-- @purge ApiKeys
-- The keys that a service or machine made with another one.
UPDATE api_keys
SET revoked_at = NOW()
WHERE created_with = @created_with
  AND revoked_at IS NULL;

-- name: RevokeApiKeysOf :execrows
-- @purge ApiKeys
UPDATE api_keys
SET revoked_at = NOW()
WHERE subject_id = @subject_id
  AND revoked_at IS NULL;

-- name: RevokeApiKeysMadeBy :execrows
-- @purge ApiKeys
-- The keys of services and machines that a member made, in a project or in an
-- organization's projects.
UPDATE api_keys ak
SET revoked_at = NOW()
FROM actors a, projects p
WHERE a.id = ak.subject_id
  AND a.type <> 'human'
  AND p.id = ak.project_id
  AND ak.created_by = @created_by
  AND ak.revoked_at IS NULL
  AND (p.id = sqlc.narg('project_id')::uuid OR p.organization_id = sqlc.narg('organization_id')::uuid);

-- name: NotifyApiKeysLeft :execrows
-- Tells each project's owner that somebody who is gone made keys of its
-- services and machines that still work. Without a project or an organization,
-- it is for every project.
INSERT INTO notifications (actor_id, kind, category, payload, reference_id)
SELECT p.owner_id, @kind::text, @category::text,
       jsonb_build_object('project_id', p.id, 'project_name', p.name, 'member_id', @created_by::uuid, 'keys', count(*)), p.id
FROM api_keys ak
INNER JOIN actors a ON a.id = ak.subject_id AND a.type <> 'human'
INNER JOIN projects p ON p.id = ak.project_id AND p.deleted_at IS NULL
INNER JOIN active_humans h ON h.id = p.owner_id
WHERE ak.created_by = @created_by::uuid
  AND p.owner_id <> @created_by::uuid
  AND ak.revoked_at IS NULL
  AND (ak.expires_at IS NULL OR ak.expires_at > NOW())
  AND (sqlc.narg('project_id')::uuid IS NULL OR p.id = sqlc.narg('project_id')::uuid)
  AND (sqlc.narg('organization_id')::uuid IS NULL OR p.organization_id = sqlc.narg('organization_id')::uuid)
GROUP BY p.id;

-- name: GetApiKeyWithActorByPrefix :one
-- @cache 30s ApiKeys
-- What authenticating with a key takes: the key, and the actor it acts as,
-- who is always one of the key's own project.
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
    a.verified_at AS actor_verified_at,
    (a.password_hash IS NOT NULL)::boolean AS actor_has_password
FROM api_keys ak
INNER JOIN projects p ON p.id = ak.project_id
INNER JOIN actors a ON a.id = ak.subject_id AND a.project_id = p.id
WHERE ak.display_prefix = @display_prefix
  AND ak.revoked_at IS NULL
  AND a.deactivated_at IS NULL
  AND p.deleted_at IS NULL
  AND p.deactivated_at IS NULL
  -- A key stops with the project it's for, and with the person it acts as.
  AND NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = p.id)
  AND NOT EXISTS (SELECT 1 FROM bans b WHERE b.actor_id = a.id AND b.kind = 'user' AND b.lifted_at IS NULL);
