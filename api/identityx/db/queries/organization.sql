-- name: CreateOrganization :one
INSERT INTO organizations (owner_id, name, metadata)
VALUES (@owner_id, @name, @metadata)
RETURNING *;

-- name: GetOrganizationByID :one
SELECT o.id, o.owner_id, o.name, o.metadata, o.created_at, o.deleted_at,
       p.handle AS slug, p.pfp_url, p.visibility
FROM organizations o
INNER JOIN profiles p ON p.organization_id = o.id
WHERE o.id = @id;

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
SELECT *
FROM org_members
WHERE actor_id = @actor_id
  AND organization_id = @organization_id;

-- name: AddOrganizationMember :exec
INSERT INTO org_members (actor_id, organization_id, role, joined_at)
VALUES (@actor_id, @organization_id, @role, NOW())
ON CONFLICT (organization_id, actor_id) DO NOTHING;

-- name: RemoveOrganizationMember :exec
DELETE FROM org_members
WHERE actor_id = @actor_id
  AND organization_id = @organization_id;

-- name: ListOrganizationMembers :many
SELECT *
FROM org_members
WHERE organization_id = @organization_id;
