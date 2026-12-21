-- name: ListKeys :many
SELECT * FROM service_keys WHERE environment_id = @environment_id ORDER BY created_at DESC;

-- name: ListActiveKeysByEnvironment :many
SELECT * FROM service_keys WHERE environment_id = @environment_id AND revoked_at IS NULL ORDER BY created_at;

-- name: CreateKey :one
INSERT INTO service_keys (id, environment_id, name, lookup_hash, encrypted_bundle_key, bundle_key_nonce)
VALUES (@id, @environment_id, @name, @lookup_hash, @encrypted_bundle_key, @bundle_key_nonce)
RETURNING *;

-- name: GetKeyByID :one
SELECT * FROM service_keys WHERE id = @id AND environment_id = @environment_id;

-- name: GetKeyByLookupHash :one
SELECT * FROM service_keys WHERE lookup_hash = @lookup_hash;

-- name: RevokeKey :one
UPDATE service_keys
SET revoked_at = COALESCE(revoked_at, now())
WHERE id = @id AND environment_id = @environment_id
RETURNING *;
