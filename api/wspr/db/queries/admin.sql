-- @not_found ErrNoAdmin

-- name: CreateAdmin :one
-- @returns models.Admin
WITH owner AS (
    INSERT INTO owners (handle, kind) VALUES (@handle, 'user')
    RETURNING id, handle
), admin AS (
    INSERT INTO admins (owner_id, email, password_hash)
    SELECT id, @email, @password_hash FROM owner
    RETURNING email, password_hash
)
SELECT owner.id AS owner_id, owner.handle, admin.email, admin.password_hash
FROM owner, admin;

-- name: GetAdmin :one
-- @returns models.Admin
SELECT o.id AS owner_id, o.handle, a.email, a.password_hash
FROM admins a
JOIN owners o ON o.id = a.owner_id;

-- name: SetAdminPassword :execrows
-- @not_found ErrNoAdmin
UPDATE admins SET password_hash = @password_hash;

-- name: CreateAdminSession :exec
INSERT INTO admin_sessions (token_hash, expires_at) VALUES (@token_hash, @expires_at);

-- name: GetAdminBySession :one
-- @not_found ErrInvalidToken
-- @returns models.Admin
SELECT o.id AS owner_id, o.handle, a.email, a.password_hash
FROM admin_sessions s
CROSS JOIN admins a
JOIN owners o ON o.id = a.owner_id
WHERE s.token_hash = @token_hash AND s.expires_at > now();

-- name: DeleteAdminSession :exec
DELETE FROM admin_sessions WHERE token_hash = @token_hash;

-- name: DeleteAdminSessions :exec
DELETE FROM admin_sessions;

-- name: DeleteExpiredAdminSessions :exec
DELETE FROM admin_sessions WHERE expires_at <= now();
