-- name: GetActorProfile :one
SELECT *
FROM profiles
WHERE actor_id = @actor_id;

-- name: GetProjectActorProfilesByIDs :many
SELECT p.*
FROM profiles p
JOIN actors a ON a.id = p.actor_id
WHERE a.project_id = @project_id
  AND p.actor_id = ANY(@actor_ids::uuid[]);

-- name: GetActorProfileByHandle :one
SELECT *
FROM profiles
WHERE handle = @handle
  AND actor_id IS NOT NULL;

-- name: UpsertActorProfile :one
INSERT INTO profiles (actor_id, profile, schema_version, outdated, handle, pfp_url, visibility, updated_at)
VALUES (@actor_id, @profile, @schema_version, @outdated, @handle, @pfp_url, @visibility, NOW())
ON CONFLICT (actor_id) WHERE actor_id IS NOT NULL DO UPDATE SET
    profile        = EXCLUDED.profile,
    schema_version = EXCLUDED.schema_version,
    outdated       = EXCLUDED.outdated,
    handle         = EXCLUDED.handle,
    pfp_url        = EXCLUDED.pfp_url,
    visibility     = EXCLUDED.visibility,
    updated_at     = NOW()
RETURNING *;

-- name: SetActorProfileMigrationState :one
UPDATE profiles
SET schema_version = @schema_version,
    outdated       = @outdated,
    updated_at     = NOW()
WHERE actor_id = @actor_id
RETURNING *;

-- name: ListOutdatedProfiles :many
-- Outdated profiles for the scope; @project_id NULL means the platform
-- scope (actors with no project).
SELECT p.*
FROM profiles p
JOIN actors a ON a.id = p.actor_id
WHERE p.outdated = true AND a.project_id IS NOT DISTINCT FROM @project_id
ORDER BY p.updated_at DESC;

-- name: CreateOrganizationProfile :one
INSERT INTO profiles (organization_id, handle, visibility, profile, schema_version, outdated)
VALUES (@organization_id, @handle, @visibility, '{}'::jsonb, 1, false)
RETURNING *;

-- name: GetProfileSchema :one
SELECT *
FROM project_profile_schemas
WHERE project_id IS NOT DISTINCT FROM @project_id;

-- name: UpsertProfileSchema :one
-- Idempotent, versioned upsert: setting the same schema again keeps the
-- current version; a changed schema bumps the version and appends a row to
-- profile_schema_versions (history). Runs as a single statement, so the
-- version bump and its history row commit atomically.
WITH old_schema AS (
    SELECT version
    FROM project_profile_schemas
    WHERE project_profile_schemas.project_id IS NOT DISTINCT FROM @project_id
), upserted AS (
    INSERT INTO project_profile_schemas (project_id, schema, version, active, updated_at)
    VALUES (@project_id, @schema, 1, @active, NOW())
    ON CONFLICT (project_id) DO UPDATE SET
        schema     = EXCLUDED.schema,
        version    = CASE
            WHEN project_profile_schemas.schema = EXCLUDED.schema
                THEN project_profile_schemas.version
            ELSE project_profile_schemas.version + 1
        END,
        active     = EXCLUDED.active,
        updated_at = NOW()
    RETURNING *
), history AS (
    INSERT INTO profile_schema_versions (project_id, version, schema)
    SELECT upserted.project_id, upserted.version, upserted.schema
    FROM upserted
    LEFT JOIN old_schema ON TRUE
    WHERE upserted.version IS DISTINCT FROM COALESCE(old_schema.version, -1)
)
SELECT * FROM upserted;
