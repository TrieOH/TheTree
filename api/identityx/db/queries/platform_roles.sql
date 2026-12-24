-- @not_found ErrPlatformRoleNotFound

-- name: GivePlatformRole :one
-- @returns models.PlatformRoleRelation
INSERT INTO platform_roles (actor_id, role, metadata)
VALUES (
    @actor_id,
    @role,
    @metadata
) RETURNING *;

-- name: GetPlatformRoleByActor :one
-- @optional
SELECT role FROM platform_roles
WHERE actor_id = @actor_id;
