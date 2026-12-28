-- @not_found ErrCryptoKeyNotFound

-- name: CreateCryptoKey :one
-- @purge SigningKeys
INSERT INTO crypto_keys (project_id, type, status, public_key, encrypted_private_key, algorithm, expires_at) VALUES (
    @project_id,
    @type,
    'active',
    @public_key,
    @encrypted_private_key,
    @algorithm,
    @expires_at
) RETURNING *;

-- name: GetActiveCryptoKey :one
SELECT *
FROM crypto_keys
WHERE type = @type
  AND status = 'active'
  AND (project_id = @project_id OR (project_id IS NULL AND @project_id IS NULL));

-- name: GetCryptoKeyByID :one
-- A key made by another process may not be here yet, and an error is never
-- kept, so the next token asks again.
-- @not_found ErrOutdatedToken
-- @cache 5m SigningKeys
SELECT *
FROM crypto_keys
WHERE id = @id;

-- name: GetActiveSigningKeys :many
-- @returns models.ActiveSigningKey
-- One scope's keys: a project's, or the platform's when project_id is null.
SELECT id, public_key, algorithm
FROM crypto_keys
WHERE (project_id = @project_id OR (project_id IS NULL AND @project_id IS NULL))
  AND type = 'signing'
  AND status IN ('active', 'retiring');

-- name: RetireCryptoKey :execrows
-- @purge SigningKeys
-- Moves the active key to retiring. When a concurrent rotation already retired
-- it, no row matches: the caller then skips creating a replacement, so
-- overlapping workers can't create two.
UPDATE crypto_keys
SET status = 'retiring', rotated_at = @rotated_at
WHERE id = @id
  AND status = 'active';

-- name: SweepRetiringCryptoKeys :execrows
-- @purge SigningKeys
-- Retires the scope's keys whose grace period has elapsed: one RefreshTTL
-- after rotation nothing valid is signed by them anymore.
UPDATE crypto_keys
SET status = 'retired'
WHERE status = 'retiring'
  AND rotated_at IS NOT NULL
  AND rotated_at < @before
  AND (project_id = @project_id OR (project_id IS NULL AND @project_id IS NULL));

-- name: ListActiveCryptoKeys :many
-- @queue
-- Every scope's, so a pass over all of them costs one round trip.
SELECT *
FROM crypto_keys
WHERE status = 'active';

-- name: SweepAllRetiringCryptoKeys :execrows
-- @purge SigningKeys
-- @queue
UPDATE crypto_keys
SET status = 'retired'
WHERE status = 'retiring'
  AND rotated_at IS NOT NULL
  AND rotated_at < @before;
