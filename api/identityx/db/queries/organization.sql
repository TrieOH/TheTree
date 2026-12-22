-- name: CreateOrganization :one
INSERT INTO organizations (owner_id, name, metadata)
VALUES (@owner_id, @name, @metadata)
RETURNING *;

-- name: GetOrganizationByID :one
SELECT o.id, o.owner_id, o.name, o.metadata, o.created_at, o.deleted_at,
       p.handle AS slug, p.pfp_url, p.visibility
FROM organizations o
INNER JOIN profiles p ON p.organization_id = o.id
WHERE o.id = @id
  AND o.deleted_at IS NULL;

-- name: ListMyOrganizations :many
SELECT o.id, o.name, p.handle AS slug, p.pfp_url, p.visibility, om.role
FROM org_members om
INNER JOIN organizations o ON o.id = om.organization_id
INNER JOIN profiles p ON p.organization_id = o.id
WHERE om.actor_id = @actor_id
  AND o.deleted_at IS NULL
ORDER BY o.created_at ASC;

-- name: UpdateOrganizationName :exec
UPDATE organizations
SET name = COALESCE(sqlc.narg('name'), name)
WHERE id = @id
  AND deleted_at IS NULL;

-- name: UpdateOrganizationProfileMeta :exec
UPDATE profiles
SET handle     = COALESCE(sqlc.narg('handle'), handle),
    visibility = COALESCE(sqlc.narg('visibility'), visibility),
    pfp_url    = COALESCE(sqlc.narg('pfp_url'), pfp_url),
    updated_at = NOW()
WHERE organization_id = @organization_id;

-- name: GetOrganizationMember :one
SELECT om.*
FROM org_members om
INNER JOIN organizations o ON o.id = om.organization_id AND o.deleted_at IS NULL
WHERE om.actor_id = @actor_id
  AND om.organization_id = @organization_id;

-- name: AddOrganizationMember :exec
INSERT INTO org_members (actor_id, organization_id, role, joined_at)
VALUES (@actor_id, @organization_id, @role, NOW())
ON CONFLICT (organization_id, actor_id) DO NOTHING;

-- name: UpsertOrganizationMemberRole :exec
INSERT INTO org_members (actor_id, organization_id, role, joined_at)
VALUES (@actor_id, @organization_id, @role, NOW())
ON CONFLICT (organization_id, actor_id) DO UPDATE SET role = EXCLUDED.role;

-- name: UpdateOrganizationMemberRole :one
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

-- name: SetOrganizationOwner :exec
UPDATE organizations
SET owner_id = @owner_id
WHERE id = @id
  AND deleted_at IS NULL;

-- name: DeleteOrganizationPersonalTaxIDs :exec
-- A CPF is the person's who answered for the projects until now, so it
-- leaves with them. A CNPJ is the organization's.
DELETE FROM project_legal_identities i
USING projects p
WHERE p.id = i.project_id
  AND p.organization_id = @organization_id
  AND p.owner_id IS DISTINCT FROM @owner_id::uuid
  AND i.tax_id_type = 'cpf';

-- name: TransferOrganizationProjectsOwner :exec
UPDATE projects
SET agreement_migrated_at = CASE WHEN owner_id = @owner_id THEN agreement_migrated_at END,
    owner_id              = @owner_id
WHERE organization_id = @organization_id
  AND deleted_at IS NULL;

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
UPDATE organizations
SET deleted_at = NOW()
WHERE id = @id
  AND deleted_at IS NULL;

-- name: ClearOrganizationProfileHandle :exec
UPDATE profiles
SET handle     = NULL,
    updated_at = NOW()
WHERE organization_id = @organization_id;

-- name: RevokePendingOrganizationInvitations :exec
UPDATE invitations
SET status       = 'revoked',
    responded_at = NOW()
WHERE organization_id = @organization_id
  AND status = 'pending';
