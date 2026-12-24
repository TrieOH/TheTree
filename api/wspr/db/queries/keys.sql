-- @not_found ErrServiceKeyNotFound

-- name: CreateServiceKey :one
INSERT INTO service_keys (id, environment_id, name, lookup_hash, root_key_id, bundle_key)
VALUES (@id, @environment_id, @name, @lookup_hash, @root_key_id, @bundle_key)
RETURNING *;

-- name: ListServiceKeys :many
SELECT * FROM service_keys WHERE environment_id = @environment_id ORDER BY created_at, id;

-- Revoking is for good. Revoking a revoked key changes nothing.
-- name: RevokeServiceKey :execrows
-- @not_found ErrServiceKeyNotFound
UPDATE service_keys SET revoked_at = coalesce(revoked_at, now())
WHERE id = @id AND environment_id = @environment_id;

-- A key that still works is not found.
-- name: DeleteRevokedServiceKey :execrows
-- @not_found ErrServiceKeyNotFound
DELETE FROM service_keys
WHERE id = @id AND environment_id = @environment_id AND revoked_at IS NOT NULL;

-- name: GetActiveKeyID :one
-- @not_found ErrInvalidServiceKey
SELECT id FROM service_keys WHERE lookup_hash = @lookup_hash AND revoked_at IS NULL;

-- One statement, so the version and the secrets are from the same moment even
-- while a write commits. An environment with no secrets gives one row, with
-- the secret's columns null.
-- name: GetKeyWithSecrets :many
SELECT sqlc.embed(k), e.version, s.name AS secret_name, s.root_key_id AS secret_root_key_id, s.ciphertext AS secret_ciphertext
FROM service_keys k
JOIN environments e ON e.id = k.environment_id
LEFT JOIN secrets s ON s.environment_id = e.id
WHERE k.id = @id AND k.revoked_at IS NULL;
