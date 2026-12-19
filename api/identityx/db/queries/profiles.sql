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

-- name: GetProfileByHandle :one
SELECT
    p.id,
    p.actor_id,
    p.organization_id,
    o.name AS organization_name,
    p.handle,
    p.pfp_url,
    p.visibility,
    p.profile,
    p.schema_version,
    p.outdated,
    p.updated_at
FROM profiles p
LEFT JOIN organizations o ON o.id = p.organization_id
WHERE p.handle = @handle
  AND (
      (sqlc.narg('organization')::boolean IS NOT TRUE AND p.actor_id IS NOT NULL)
      OR (
          sqlc.narg('organization')::boolean IS NOT FALSE
          AND p.organization_id IS NOT NULL
          AND o.deleted_at IS NULL
          AND (
              p.visibility = 'public'
              OR (
                  sqlc.narg('caller_id')::uuid IS NOT NULL
                  AND EXISTS (
                      SELECT 1
                      FROM org_members om
                      WHERE om.organization_id = o.id
                        AND om.actor_id = sqlc.narg('caller_id')::uuid
                  )
              )
          )
      )
  );

-- name: ListPublicOrgProjectsByHandle :many
SELECT
    o.id AS organization_id,
    p.visibility AS organization_visibility,
    pr.id AS project_id,
    pr.name AS project_name,
    pr.brand_slug AS project_brand_slug,
    pr.logo_url AS project_logo_url,
    pr.created_at AS project_created_at
FROM profiles p
INNER JOIN organizations o ON o.id = p.organization_id
LEFT JOIN projects pr
    ON pr.organization_id = o.id
   AND pr.deleted_at IS NULL
WHERE p.handle = @handle
  AND p.organization_id IS NOT NULL
  AND o.deleted_at IS NULL
  AND (
      p.visibility = 'public'
      OR (
          sqlc.narg('caller_id')::uuid IS NOT NULL
          AND EXISTS (
              SELECT 1
              FROM org_members om
              WHERE om.organization_id = o.id
                AND om.actor_id = sqlc.narg('caller_id')::uuid
          )
      )
  )
ORDER BY pr.created_at ASC;

-- name: HandleExists :one
SELECT EXISTS (
    SELECT 1
    FROM profiles
    WHERE handle = @handle
) AS exists;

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
INSERT INTO profiles (organization_id, handle, pfp_url, visibility, profile, schema_version, outdated)
VALUES (@organization_id, @handle, @pfp_url, @visibility, '{}'::jsonb, 1, false)
RETURNING *;

-- name: GetOrganizationProfile :one
SELECT *
FROM profiles
WHERE organization_id = @organization_id;

-- name: UpdateOrganizationProfile :one
UPDATE profiles
SET profile        = @profile,
    schema_version = @schema_version,
    outdated       = @outdated,
    pfp_url        = COALESCE(sqlc.narg('pfp_url'), pfp_url),
    updated_at     = NOW()
WHERE organization_id = @organization_id
RETURNING *;

-- name: SetOrganizationProfileMigrationState :one
UPDATE profiles
SET schema_version = @schema_version,
    outdated       = @outdated,
    updated_at     = NOW()
WHERE organization_id = @organization_id
RETURNING *;

-- name: ListOrgProfilesBehindVersion :many
SELECT *
FROM profiles
WHERE organization_id IS NOT NULL
  AND schema_version < @schema_version
ORDER BY updated_at ASC;

-- name: GetProfileSchema :one
SELECT *
FROM project_profile_schemas
WHERE scope = @scope
  AND project_id IS NOT DISTINCT FROM @project_id;

-- name: UpsertProfileSchema :one
-- Idempotent, versioned upsert: setting the same schema again keeps the
-- current version; a changed schema bumps the version and appends a row to
-- profile_schema_versions (history). Runs as a single statement, so the
-- version bump and its history row commit atomically.
WITH old_schema AS (
    SELECT version
    FROM project_profile_schemas
    WHERE project_profile_schemas.scope = @scope
      AND project_profile_schemas.project_id IS NOT DISTINCT FROM @project_id
), upserted AS (
    INSERT INTO project_profile_schemas (scope, project_id, schema, version, active, updated_at)
    VALUES (@scope, @project_id, @schema, 1, @active, NOW())
    ON CONFLICT (scope, project_id) DO UPDATE SET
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
    INSERT INTO profile_schema_versions (scope, project_id, version, schema)
    SELECT upserted.scope, upserted.project_id, upserted.version, upserted.schema
    FROM upserted
    LEFT JOIN old_schema ON TRUE
    WHERE upserted.version IS DISTINCT FROM COALESCE(old_schema.version, -1)
)
SELECT * FROM upserted;
