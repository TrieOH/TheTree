-- @not_found ErrProfileNotFound

-- name: GetActorProfile :one
-- @optional
-- @returns models.ActorProfile
SELECT *
FROM profiles
WHERE actor_id = @actor_id;

-- name: GetVisiblePlatformProfile :one
-- @returns models.ActorProfile
SELECT p.*
FROM profiles p
JOIN actors a ON a.id = p.actor_id
WHERE p.actor_id = @actor_id
  AND a.project_id IS NULL
  AND a.deleted_at IS NULL
  AND a.deactivated_at IS NULL
  AND (
      p.visibility = 'public'
      OR (
          sqlc.narg('caller_id')::uuid IS NOT NULL
          AND (
              a.id = sqlc.narg('caller_id')::uuid
              OR EXISTS (
                  SELECT 1
                  FROM org_members m1
                  JOIN org_members m2 ON m1.organization_id = m2.organization_id
                  JOIN organizations o ON o.id = m1.organization_id AND o.deleted_at IS NULL
                  WHERE m1.actor_id = sqlc.narg('caller_id')::uuid
                    AND m2.actor_id = a.id
              )
              OR EXISTS (
                  SELECT 1
                  FROM projects pr
                  WHERE pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
                    AND (
                        EXISTS (
                            SELECT 1 FROM project_members pm1
                            WHERE pm1.project_id = pr.id
                              AND pm1.actor_id = sqlc.narg('caller_id')::uuid
                        )
                        OR (
                            pr.organization_id IS NOT NULL
                            AND EXISTS (
                                SELECT 1 FROM org_members om1
                                JOIN organizations o1 ON o1.id = om1.organization_id AND o1.deleted_at IS NULL
                                WHERE om1.organization_id = pr.organization_id
                                  AND om1.actor_id = sqlc.narg('caller_id')::uuid
                            )
                        )
                    )
                    AND (
                        EXISTS (
                            SELECT 1 FROM project_members pm2
                            WHERE pm2.project_id = pr.id
                              AND pm2.actor_id = a.id
                        )
                        OR (
                            pr.organization_id IS NOT NULL
                            AND EXISTS (
                                SELECT 1 FROM org_members om2
                                JOIN organizations o2 ON o2.id = om2.organization_id AND o2.deleted_at IS NULL
                                WHERE om2.organization_id = pr.organization_id
                                  AND om2.actor_id = a.id
                            )
                        )
                    )
              )
              OR EXISTS (
                  SELECT 1
                  FROM invitations i
                  JOIN actors ca ON ca.id = sqlc.narg('caller_id')::uuid
                  WHERE i.invited_by = a.id
                    AND i.status = 'pending'
                    AND i.expires_at > NOW()
                    AND ca.email IS NOT NULL
                    AND LOWER(i.email) = LOWER(ca.email)
              )
          )
      )
  );

-- name: GetVisibleProjectProfile :one
-- @returns models.ActorProfile
SELECT p.*
FROM profiles p
JOIN actors a ON a.id = p.actor_id
WHERE p.actor_id = @actor_id
  AND a.project_id = @project_id
  AND a.deleted_at IS NULL
  AND a.deactivated_at IS NULL
  AND (
      p.visibility = 'public'
      OR (
          sqlc.narg('caller_id')::uuid IS NOT NULL
          AND (
              a.id = sqlc.narg('caller_id')::uuid
              OR (
                  a.project_id = sqlc.narg('caller_project_id')::uuid
                  AND sqlc.narg('caller_type')::text = 'service'
              )
              OR EXISTS (
                  SELECT 1
                  FROM projects pr
                  WHERE pr.id = a.project_id
                    AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
                    AND (
                        EXISTS (
                            SELECT 1 FROM project_members pm
                            WHERE pm.project_id = pr.id
                              AND pm.actor_id = sqlc.narg('caller_id')::uuid
                        )
                        OR (
                            pr.organization_id IS NOT NULL
                            AND EXISTS (
                                SELECT 1 FROM org_members om
                                JOIN organizations o ON o.id = om.organization_id AND o.deleted_at IS NULL
                                WHERE om.organization_id = pr.organization_id
                                  AND om.actor_id = sqlc.narg('caller_id')::uuid
                            )
                        )
                    )
              )
          )
      )
  );

-- name: GetProjectActorProfilesByIDs :many
-- @returns models.ActorProfile
SELECT p.*
FROM profiles p
JOIN actors a ON a.id = p.actor_id
WHERE a.project_id = @project_id
  AND a.deleted_at IS NULL
  AND a.deactivated_at IS NULL
  AND p.actor_id = ANY(@actor_ids::uuid[])
  AND (
      p.visibility = 'public'
      OR (
          sqlc.narg('caller_id')::uuid IS NOT NULL
          AND (
              a.id = sqlc.narg('caller_id')::uuid
              OR (
                  a.project_id = sqlc.narg('caller_project_id')::uuid
                  AND sqlc.narg('caller_type')::text = 'service'
              )
              OR EXISTS (
                  SELECT 1
                  FROM projects pr
                  WHERE pr.id = a.project_id
                    AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
                    AND (
                        EXISTS (
                            SELECT 1 FROM project_members pm
                            WHERE pm.project_id = pr.id
                              AND pm.actor_id = sqlc.narg('caller_id')::uuid
                        )
                        OR (
                            pr.organization_id IS NOT NULL
                            AND EXISTS (
                                SELECT 1 FROM org_members om
                                JOIN organizations o ON o.id = om.organization_id AND o.deleted_at IS NULL
                                WHERE om.organization_id = pr.organization_id
                                  AND om.actor_id = sqlc.narg('caller_id')::uuid
                            )
                        )
                    )
              )
          )
      )
  );

-- name: GetPlatformActorProfilesByIDs :many
-- @returns models.ActorProfile
SELECT p.*
FROM profiles p
JOIN actors a ON a.id = p.actor_id
WHERE a.project_id IS NULL
  AND a.deleted_at IS NULL
  AND a.deactivated_at IS NULL
  AND p.actor_id = ANY(@actor_ids::uuid[])
  AND (
      p.visibility = 'public'
      OR (
          sqlc.narg('caller_id')::uuid IS NOT NULL
          AND (
              a.id = sqlc.narg('caller_id')::uuid
              OR EXISTS (
                  SELECT 1
                  FROM org_members m1
                  JOIN org_members m2 ON m1.organization_id = m2.organization_id
                  JOIN organizations o ON o.id = m1.organization_id AND o.deleted_at IS NULL
                  WHERE m1.actor_id = sqlc.narg('caller_id')::uuid
                    AND m2.actor_id = a.id
              )
              OR EXISTS (
                  SELECT 1
                  FROM projects pr
                  WHERE pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
                    AND (
                        EXISTS (
                            SELECT 1 FROM project_members pm1
                            WHERE pm1.project_id = pr.id
                              AND pm1.actor_id = sqlc.narg('caller_id')::uuid
                        )
                        OR (
                            pr.organization_id IS NOT NULL
                            AND EXISTS (
                                SELECT 1 FROM org_members om1
                                JOIN organizations o1 ON o1.id = om1.organization_id AND o1.deleted_at IS NULL
                                WHERE om1.organization_id = pr.organization_id
                                  AND om1.actor_id = sqlc.narg('caller_id')::uuid
                            )
                        )
                    )
                    AND (
                        EXISTS (
                            SELECT 1 FROM project_members pm2
                            WHERE pm2.project_id = pr.id
                              AND pm2.actor_id = a.id
                        )
                        OR (
                            pr.organization_id IS NOT NULL
                            AND EXISTS (
                                SELECT 1 FROM org_members om2
                                JOIN organizations o2 ON o2.id = om2.organization_id AND o2.deleted_at IS NULL
                                WHERE om2.organization_id = pr.organization_id
                                  AND om2.actor_id = a.id
                            )
                        )
                    )
              )
              OR EXISTS (
                  SELECT 1
                  FROM invitations i
                  JOIN actors ca ON ca.id = sqlc.narg('caller_id')::uuid
                  WHERE i.invited_by = a.id
                    AND i.status = 'pending'
                    AND i.expires_at > NOW()
                    AND ca.email IS NOT NULL
                    AND LOWER(i.email) = LOWER(ca.email)
              )
          )
      )
  );

-- name: GetProfileByHandle :one
-- @returns models.HandleProfile
SELECT
    p.id,
    p.actor_id,
    a.project_id AS actor_project_id,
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
LEFT JOIN actors a ON a.id = p.actor_id
LEFT JOIN organizations o ON o.id = p.organization_id
WHERE p.handle = @handle
  AND (
      (
          sqlc.narg('organization')::boolean IS NOT TRUE
          AND p.actor_id IS NOT NULL
          AND a.deleted_at IS NULL
          AND a.deactivated_at IS NULL
          AND (
              p.visibility = 'public'
              OR (
                  sqlc.narg('caller_id')::uuid IS NOT NULL
                  AND (
                      a.id = sqlc.narg('caller_id')::uuid
                      OR (
                          a.project_id IS NULL
                          AND (
                              EXISTS (
                                  SELECT 1
                                  FROM org_members m1
                                  JOIN org_members m2 ON m1.organization_id = m2.organization_id
                                  JOIN organizations org ON org.id = m1.organization_id AND org.deleted_at IS NULL
                                  WHERE m1.actor_id = sqlc.narg('caller_id')::uuid
                                    AND m2.actor_id = a.id
                              )
                              OR EXISTS (
                                  SELECT 1
                                  FROM projects pr
                                  WHERE pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
                                    AND (
                                        EXISTS (
                                            SELECT 1 FROM project_members pm1
                                            WHERE pm1.project_id = pr.id
                                              AND pm1.actor_id = sqlc.narg('caller_id')::uuid
                                        )
                                        OR (
                                            pr.organization_id IS NOT NULL
                                            AND EXISTS (
                                                SELECT 1 FROM org_members om1
                                                JOIN organizations o1 ON o1.id = om1.organization_id AND o1.deleted_at IS NULL
                                                WHERE om1.organization_id = pr.organization_id
                                                  AND om1.actor_id = sqlc.narg('caller_id')::uuid
                                            )
                                        )
                                    )
                                    AND (
                                        EXISTS (
                                            SELECT 1 FROM project_members pm2
                                            WHERE pm2.project_id = pr.id
                                              AND pm2.actor_id = a.id
                                        )
                                        OR (
                                            pr.organization_id IS NOT NULL
                                            AND EXISTS (
                                                SELECT 1 FROM org_members om2
                                                JOIN organizations o2 ON o2.id = om2.organization_id AND o2.deleted_at IS NULL
                                                WHERE om2.organization_id = pr.organization_id
                                                  AND om2.actor_id = a.id
                                            )
                                        )
                                    )
                              )
                              OR EXISTS (
                                  SELECT 1
                                  FROM invitations i
                                  JOIN actors ca ON ca.id = sqlc.narg('caller_id')::uuid
                                  WHERE i.invited_by = a.id
                                    AND i.status = 'pending'
                                    AND i.expires_at > NOW()
                                    AND ca.email IS NOT NULL
                                    AND LOWER(i.email) = LOWER(ca.email)
                              )
                          )
                      )
                      OR (
                          a.project_id IS NOT NULL
                          AND (
                              (
                                  a.project_id = sqlc.narg('caller_project_id')::uuid
                                  AND sqlc.narg('caller_type')::text = 'service'
                              )
                              OR EXISTS (
                                  SELECT 1
                                  FROM projects pr
                                  WHERE pr.id = a.project_id
                                    AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
                                    AND (
                                        EXISTS (
                                            SELECT 1 FROM project_members pm
                                            WHERE pm.project_id = pr.id
                                              AND pm.actor_id = sqlc.narg('caller_id')::uuid
                                        )
                                        OR (
                                            pr.organization_id IS NOT NULL
                                            AND EXISTS (
                                                SELECT 1 FROM org_members om
                                                JOIN organizations o3 ON o3.id = om.organization_id AND o3.deleted_at IS NULL
                                                WHERE om.organization_id = pr.organization_id
                                                  AND om.actor_id = sqlc.narg('caller_id')::uuid
                                            )
                                        )
                                    )
                              )
                          )
                      )
                  )
              )
          )
      )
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
   AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = pr.id)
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

-- name: ListProjectsShownByHandle :many
-- The personal projects a platform person chose to show, on a profile the
-- caller can read: a public one, or their own.
SELECT
    a.id AS actor_id,
    p.visibility AS profile_visibility,
    pr.id AS project_id,
    pr.name AS project_name,
    pr.brand_slug AS project_brand_slug,
    pr.logo_url AS project_logo_url,
    pr.created_at AS project_created_at
FROM profiles p
INNER JOIN actors a ON a.id = p.actor_id
LEFT JOIN projects pr
    ON pr.owner_id = a.id
   AND pr.organization_id IS NULL
   AND pr.show_on_profile
   AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = pr.id)
WHERE p.handle = @handle
  AND a.project_id IS NULL
  AND a.deleted_at IS NULL
  AND a.deactivated_at IS NULL
  AND (p.visibility = 'public' OR a.id = sqlc.narg('caller_id')::uuid)
ORDER BY pr.created_at ASC;

-- name: HandleExists :one
SELECT EXISTS (
    SELECT 1
    FROM profiles
    WHERE handle = @handle
) AS exists;

-- name: UpsertActorProfile :one
-- @returns models.ActorProfile
INSERT INTO profiles (actor_id, profile, schema_version, outdated, handle, pfp_url, visibility, updated_at)
VALUES (
    @actor_id,
    @profile,
    @schema_version,
    @outdated,
    @handle,
    @pfp_url,
    COALESCE(
        sqlc.narg('visibility')::text,
        (SELECT CASE WHEN a.project_id IS NULL THEN 'private' ELSE 'public' END FROM actors a WHERE a.id = @actor_id)
    ),
    NOW()
)
ON CONFLICT (actor_id) WHERE actor_id IS NOT NULL DO UPDATE SET
    profile        = EXCLUDED.profile,
    schema_version = EXCLUDED.schema_version,
    outdated       = EXCLUDED.outdated,
    handle         = EXCLUDED.handle,
    pfp_url        = EXCLUDED.pfp_url,
    visibility     = COALESCE(sqlc.narg('visibility')::text, profiles.visibility),
    updated_at     = NOW()
RETURNING *;

-- name: SetActorProfileMigrationState :one
-- @returns models.ActorProfile
UPDATE profiles
SET schema_version = @schema_version,
    outdated       = @outdated,
    updated_at     = NOW()
WHERE actor_id = @actor_id
RETURNING *;

-- name: ListOutdatedProfiles :many
-- @returns models.ActorProfile
-- Outdated profiles for the scope; @project_id NULL means the platform
-- scope (actors with no project).
SELECT p.*
FROM profiles p
JOIN actors a ON a.id = p.actor_id
WHERE p.outdated = true AND a.project_id IS NOT DISTINCT FROM @project_id
ORDER BY p.updated_at DESC;

-- name: UpdateOrganizationProfile :one
-- @returns models.OrganizationProfile
UPDATE profiles
SET profile        = @profile,
    schema_version = @schema_version,
    outdated       = @outdated,
    pfp_url        = COALESCE(sqlc.narg('pfp_url'), pfp_url),
    updated_at     = NOW()
WHERE organization_id = @organization_id
RETURNING *;

-- name: SetOrganizationProfileMigrationState :one
-- @returns models.OrganizationProfile
UPDATE profiles
SET schema_version = @schema_version,
    outdated       = @outdated,
    updated_at     = NOW()
WHERE organization_id = @organization_id
RETURNING *;

-- name: ListOrgProfilesBehindActive :many
-- @returns models.OrganizationProfile
-- @queue
-- ListOrgProfilesBehindVersion against the organization schema's own version,
-- so startup can ask for it in the batch that writes that schema.
SELECT p.*
FROM profiles p
INNER JOIN organizations o ON o.id = p.organization_id AND o.deleted_at IS NULL
WHERE p.organization_id IS NOT NULL
  AND p.schema_version < (
      SELECT s.version FROM project_profile_schemas s
      WHERE s.scope = 'organization' AND s.project_id IS NULL
  )
ORDER BY p.updated_at ASC;

-- name: ListPlatformActorProfilesBehindActive :many
-- @returns models.ActorProfile
-- @queue
-- The platform actors' profiles behind their schema's own version, so startup
-- can ask for them in the batch that writes that schema.
SELECT p.*
FROM profiles p
INNER JOIN actors a ON a.id = p.actor_id AND a.deleted_at IS NULL AND a.deactivated_at IS NULL
WHERE p.actor_id IS NOT NULL
  AND a.project_id IS NULL
  AND p.schema_version < (
      SELECT s.version FROM project_profile_schemas s
      WHERE s.scope = 'actor' AND s.project_id IS NULL
  )
ORDER BY p.updated_at ASC;

-- name: GetProfileSchema :one
-- @optional
SELECT *
FROM project_profile_schemas
WHERE scope = @scope
  AND project_id IS NOT DISTINCT FROM @project_id;

-- name: ListPlatformProfileSchemas :many
-- @queue
-- The schemas of no project: the organizations' and the platform actors'.
SELECT *
FROM project_profile_schemas
WHERE project_id IS NULL;

-- name: UpsertProfileSchema :one
-- @returns models.ProjectProfileSchema
-- @queue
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
