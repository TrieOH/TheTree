-- @not_found ErrOrganizationNotFound

-- name: CreateOrganization :one
INSERT INTO organizations (owner_id, name, slug)
VALUES (@owner_id, @name, @slug)
RETURNING *;

-- name: GetOrganizationByID :one
SELECT *
FROM organizations
WHERE id = @id;

-- name: ListOwnedOrganizations :many
SELECT *
FROM organizations
WHERE owner_id = @owner_id
  AND (deleted_at IS NOT NULL) = @deleted::boolean;

-- name: ListJoinedOrganizations :many
SELECT o.*
FROM org_members om
INNER JOIN organizations o
   ON om.organization_id = o.id
WHERE om.member_id = @member_id
  AND o.owner_id != @member_id
  AND o.deleted_at IS NULL;

-- name: GetOrganizationAccess :one
-- @returns models.Access
SELECT om.role, (o.deleted_at IS NOT NULL)::boolean AS deleted
FROM org_members om JOIN organizations o ON o.id = om.organization_id
WHERE om.member_id = @actor_id
  AND om.organization_id = @organization_id;

-- name: GetOrganizationMember :one
-- @returns models.OrganizationMember
SELECT *
FROM org_members
WHERE member_id = @member_id
  AND organization_id = @organization_id;

-- name: AddOrganizationMember :exec
INSERT INTO org_members (member_id, organization_id, role, joined_at)
VALUES (@member_id, @organization_id, @role, NOW())
ON CONFLICT DO NOTHING;

-- name: SetOrganizationMemberRole :one
-- @returns models.OrganizationMember
UPDATE org_members
SET role = @role
WHERE member_id = @member_id
  AND organization_id = @organization_id
RETURNING *;

-- name: HandOverOrganization :execrows
-- @not_found ErrOrganizationNotFound
-- Only while whoever offered it still owns it. Its wallets go with it, and the
-- old owner stays as an admin.
WITH handed AS (
    UPDATE organizations SET owner_id = @new_owner
    WHERE organizations.id = @id AND organizations.owner_id = @old_owner AND organizations.deleted_at IS NULL
    RETURNING *
), roles AS (
    UPDATE org_members SET role = CASE WHEN member_id = @new_owner THEN 'owner' ELSE 'admin' END
    WHERE org_members.organization_id = (SELECT handed.id FROM handed) AND member_id IN (@new_owner, @old_owner)
), owned AS (
    UPDATE wallets SET owner_id = @new_owner WHERE wallets.organization_id = (SELECT handed.id FROM handed)
)
SELECT handed.id FROM handed;

-- name: RemoveOrganizationMember :exec
DELETE FROM org_members
WHERE member_id = @member_id
  AND organization_id = @organization_id;

-- name: ListOrganizationMembers :many
-- @returns models.OrganizationMember
SELECT *
FROM org_members
WHERE organization_id = @organization_id;
