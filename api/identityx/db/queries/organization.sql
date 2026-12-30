-- @not_found ErrOrganizationNotFound

-- name: CreateOrganization :one
-- @returns models.Organization
-- @conflict uniq_profiles_handle=ErrOrgSlugTaken
-- The organization and its profile, which holds its slug.
WITH org AS (
    INSERT INTO organizations (owner_id, name, metadata)
    VALUES (@owner_id, @name, @metadata)
    RETURNING *
), profile AS (
    INSERT INTO profiles (organization_id, handle, pfp_url, visibility, profile, schema_version, outdated)
    SELECT id, @slug::text, @pfp_url, @visibility, '{}'::jsonb, 1, false FROM org
    RETURNING handle, pfp_url, visibility
)
SELECT org.id, org.owner_id, org.name, org.metadata, org.created_at, org.deleted_at,
       profile.handle AS slug, profile.pfp_url, profile.visibility
FROM org, profile;

-- name: GetOrganizationByID :one
-- @returns models.Organization
SELECT o.id, o.owner_id, o.name, o.metadata, o.created_at, o.deleted_at,
       p.handle AS slug, p.pfp_url, p.visibility
FROM organizations o
INNER JOIN profiles p ON p.organization_id = o.id
WHERE o.id = @id
  AND o.deleted_at IS NULL;

-- name: ListMyOrganizations :many
-- @returns models.MyOrganization
SELECT o.id, o.name, p.handle AS slug, p.pfp_url, p.visibility, om.role
FROM org_members om
INNER JOIN organizations o ON o.id = om.organization_id
INNER JOIN profiles p ON p.organization_id = o.id
WHERE om.actor_id = @actor_id
  AND o.deleted_at IS NULL
ORDER BY o.created_at ASC;

-- name: UpdateOrganization :one
-- @returns models.Organization
-- @conflict uniq_profiles_handle=ErrOrgSlugTaken
-- A null keeps what's there, but for the picture. The profile's updated_at only moves with the profile.
WITH org AS (
    UPDATE organizations o
    SET name = COALESCE(sqlc.narg('name')::text, o.name)
    WHERE o.id = @id
      AND o.deleted_at IS NULL
    RETURNING o.*
), profile AS (
    UPDATE profiles p
    SET handle     = COALESCE(sqlc.narg('slug')::text, p.handle),
        visibility = COALESCE(sqlc.narg('visibility')::text, p.visibility),
        pfp_url    = CASE WHEN @set_pfp_url::bool THEN sqlc.narg('pfp_url')::text ELSE p.pfp_url END,
        updated_at = CASE WHEN COALESCE(sqlc.narg('slug')::text, sqlc.narg('visibility')::text) IS NULL AND NOT @set_pfp_url::bool THEN p.updated_at ELSE NOW() END
    WHERE p.organization_id = (SELECT org.id FROM org)
    RETURNING p.handle, p.pfp_url, p.visibility
)
SELECT org.id, org.owner_id, org.name, org.metadata, org.created_at, org.deleted_at,
       profile.handle AS slug, profile.pfp_url, profile.visibility
FROM org, profile;

-- name: GetOrganizationMember :one
-- @returns models.OrganizationMember
SELECT om.*
FROM org_members om
INNER JOIN organizations o ON o.id = om.organization_id AND o.deleted_at IS NULL
WHERE om.actor_id = @actor_id
  AND om.organization_id = @organization_id;

-- name: AddOrganizationMember :exec
INSERT INTO org_members (actor_id, organization_id, role, joined_at)
VALUES (@actor_id, @organization_id, @role, NOW())
ON CONFLICT (organization_id, actor_id) DO NOTHING;

-- name: UpdateOrganizationMemberRole :one
-- @returns models.OrganizationMember
UPDATE org_members om
SET role = @role
FROM organizations o
WHERE om.organization_id = @organization_id
  AND om.actor_id = @actor_id
  AND o.id = om.organization_id
  AND o.deleted_at IS NULL
RETURNING om.organization_id,
          om.actor_id,
          om.role,
          om.metadata,
          om.joined_at,
          (SELECT a.email FROM actors a WHERE a.id = om.actor_id) AS email,
          (SELECT p.handle FROM profiles p WHERE p.actor_id = om.actor_id) AS handle,
          (SELECT p.pfp_url FROM profiles p WHERE p.actor_id = om.actor_id) AS pfp_url;

-- name: RemoveOrganizationMember :exec
DELETE FROM org_members
WHERE actor_id = @actor_id
  AND organization_id = @organization_id;

-- name: ListOrganizationMembers :many
-- @returns models.OrganizationMember
SELECT om.organization_id,
       om.actor_id,
       om.role,
       om.metadata,
       om.joined_at,
       a.email,
       p.handle,
       p.pfp_url
FROM org_members om
INNER JOIN organizations o ON o.id = om.organization_id AND o.deleted_at IS NULL
LEFT JOIN actors a ON a.id = om.actor_id
LEFT JOIN profiles p ON p.actor_id = om.actor_id
WHERE om.organization_id = @organization_id;

-- name: TransferOrganizationOwnership :exec
-- The new owner becomes a member with the owner role, and owns the projects
-- too. The last one is out of all of it. A CPF is the person's who answered for them until now, so it leaves
-- with them; a CNPJ is the organization's.
WITH org AS (
    UPDATE organizations
    SET owner_id = @owner_id::uuid
    WHERE id = @id::uuid
      AND deleted_at IS NULL
), member AS (
    INSERT INTO org_members (actor_id, organization_id, role, joined_at)
    VALUES (@owner_id::uuid, @id::uuid, 'owner', NOW())
    ON CONFLICT (organization_id, actor_id) DO UPDATE SET role = EXCLUDED.role
), out_of_it AS (
    DELETE FROM org_members om
    USING organizations o
    WHERE o.id = @id::uuid
      AND om.organization_id = o.id
      AND om.actor_id = o.owner_id
      AND o.owner_id <> @owner_id::uuid
), out_of_its_projects AS (
    DELETE FROM project_members pm
    USING projects p, organizations o
    WHERE o.id = @id::uuid
      AND p.organization_id = o.id
      AND pm.project_id = p.id
      AND pm.actor_id = o.owner_id
      AND o.owner_id <> @owner_id::uuid
), personal_tax_ids AS (
    DELETE FROM project_legal_identities i
    USING projects p
    WHERE p.id = i.project_id
      AND p.organization_id = @id::uuid
      AND p.owner_id IS DISTINCT FROM @owner_id::uuid
      AND i.tax_id_type = 'cpf'
)
UPDATE projects p
SET agreement_migrated_at = CASE WHEN p.owner_id = @owner_id::uuid THEN p.agreement_migrated_at END,
    owner_id              = @owner_id::uuid
WHERE p.organization_id = @id::uuid
  AND p.deleted_at IS NULL;

-- name: OrganizationHasActiveProjects :one
SELECT EXISTS (
    SELECT 1
    FROM projects
    WHERE organization_id = @organization_id
      AND deleted_at IS NULL
      AND deactivated_at IS NULL
) AS has_active_projects;

-- name: ActorOwnsActiveOrganization :one
SELECT EXISTS (
    SELECT 1
    FROM organizations
    WHERE owner_id = @actor_id
      AND deleted_at IS NULL
) AS owns_active_organization;

-- name: SoftDeleteOrganization :exec
-- Its slug is free again, and nobody can join it anymore.
WITH org AS (
    UPDATE organizations
    SET deleted_at = NOW()
    WHERE id = @id::uuid
      AND deleted_at IS NULL
), profile AS (
    UPDATE profiles
    SET handle     = NULL,
        updated_at = NOW()
    WHERE organization_id = @id::uuid
)
UPDATE invitations i
SET status       = 'revoked',
    responded_at = NOW()
WHERE i.organization_id = @id::uuid
  AND i.status = 'pending';
