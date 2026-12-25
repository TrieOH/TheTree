-- @not_found ErrWalletKeyNotFound

-- name: CreateWalletKey :one
INSERT INTO wallet_keys (wallet_id, name, prefix, hash, can_refund, created_by)
VALUES (@wallet_id, @name, @prefix, @hash, @can_refund, @created_by)
RETURNING *;

-- name: ListWalletKeys :many
SELECT *
FROM wallet_keys
WHERE wallet_id = @wallet_id
ORDER BY created_at;

-- name: GetActiveWalletKey :one
-- @optional
-- A deleted wallet's keys don't work until it is restored.
SELECT k.*
FROM wallet_keys k
JOIN wallets w ON w.id = k.wallet_id
LEFT JOIN organizations o ON o.id = w.organization_id
WHERE k.prefix = @prefix
  AND k.revoked_at IS NULL
  AND w.deleted_at IS NULL
  AND o.deleted_at IS NULL;

-- name: SetWalletKeyRefunds :one
UPDATE wallet_keys
SET can_refund = @can_refund
WHERE id = @id
  AND wallet_id = @wallet_id
  AND revoked_at IS NULL
RETURNING *;

-- name: RevokeWalletKey :execrows
-- @not_found ErrWalletKeyNotFound
UPDATE wallet_keys
SET revoked_at = COALESCE(revoked_at, now())
WHERE id = @id
  AND wallet_id = @wallet_id;

-- name: TouchWalletKey :exec
-- At most once an hour, so a busy app doesn't write on every request.
UPDATE wallet_keys
SET last_used_at = now()
WHERE id = @id
  AND (last_used_at IS NULL OR last_used_at < now() - interval '1 hour');
