-- @not_found ErrOrganizationNotFound

-- name: CreateOrganization :one
INSERT INTO organizations (owner_id, name)
VALUES (@owner_id, @name)
RETURNING *;

-- name: GetOrganizationByID :one
SELECT * FROM organizations
WHERE id = @id;

-- name: ListOrganizationsOf :many
SELECT o.* FROM organizations o
JOIN organization_members m ON m.organization_id = o.id
WHERE m.user_id = @user_id
ORDER BY o.name, o.id;

-- name: UpdateOrganizationName :one
UPDATE organizations
SET name = @name,
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: AddOrganizationMember :exec
INSERT INTO organization_members (organization_id, user_id, role)
VALUES (@organization_id, @user_id, @role);

-- name: GetOrganizationMember :one
-- @optional
SELECT * FROM organization_members
WHERE organization_id = @organization_id
  AND user_id = @user_id;

-- name: ListOrganizationMembers :many
SELECT * FROM organization_members
WHERE organization_id = @organization_id
ORDER BY joined_at, user_id;

-- name: UpdateOrganizationMemberRole :one
-- @not_found ErrNotAnOrganizationMember
UPDATE organization_members
SET role = @role
WHERE organization_id = @organization_id
  AND user_id = @user_id
RETURNING *;

-- name: DeleteOrganizationMember :exec
DELETE FROM organization_members
WHERE organization_id = @organization_id
  AND user_id = @user_id;
