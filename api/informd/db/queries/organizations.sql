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
JOIN members m ON m.organization_id = o.id
WHERE m.user_id = @user_id
  AND o.deleted_at IS NULL
ORDER BY o.name, o.id;

-- name: UpdateOrganizationName :one
UPDATE organizations
SET name = @name,
    updated_at = now()
WHERE id = @id
RETURNING *;
