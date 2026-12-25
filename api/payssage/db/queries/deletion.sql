-- @not_found ErrNothingToRestore

-- Each of these is about one wallet, or all the wallets of an organization.

-- name: LockWallets :exec
-- No payment starts on them until the transaction ends.
SELECT id FROM wallets
WHERE id = sqlc.narg(wallet_id)::uuid OR organization_id = sqlc.narg(organization_id)::uuid
ORDER BY id
FOR UPDATE;

-- name: CountContents :one
-- @returns models.Deletion
WITH w AS (
    SELECT id FROM wallets WHERE id = sqlc.narg(wallet_id)::uuid OR organization_id = sqlc.narg(organization_id)::uuid
), i AS (
    SELECT id, status FROM intents WHERE wallet_id IN (SELECT id FROM w) AND NOT sandbox
)
SELECT (SELECT count(*) FROM w) AS wallets,
    (SELECT count(*) FROM i) AS payments,
    (SELECT count(*) FROM i WHERE status IN ('pending', 'processing', 'in_review')) AS open_payments,
    (SELECT count(*) FROM refunds r WHERE r.status = 'pending' AND r.intent_id IN (SELECT id FROM i)) AS open_refunds,
    (SELECT count(*) FROM sellers s WHERE s.wallet_id IN (SELECT id FROM w)) AS sellers;

-- name: SetWalletDeleted :execrows
-- @not_found ErrNothingToRestore
-- Null restores it, for 30 days. No row when there is nothing to do, or it's
-- too late.
UPDATE wallets SET deleted_at = sqlc.narg(deleted_at)::timestamptz
WHERE id = @id
  AND (deleted_at IS NULL) = (sqlc.narg(deleted_at)::timestamptz IS NOT NULL)
  AND (deleted_at IS NULL OR deleted_at > now() - interval '30 days');

-- name: SetOrganizationDeleted :execrows
-- @not_found ErrNothingToRestore
UPDATE organizations SET deleted_at = sqlc.narg(deleted_at)::timestamptz
WHERE id = @id
  AND (deleted_at IS NULL) = (sqlc.narg(deleted_at)::timestamptz IS NOT NULL)
  AND (deleted_at IS NULL OR deleted_at > now() - interval '30 days');

-- name: ListWalletsToErase :many
SELECT w.id FROM wallets w
LEFT JOIN organizations o ON o.id = w.organization_id
WHERE LEAST(w.deleted_at, o.deleted_at) <= now() - interval '30 days'
LIMIT 50;

-- name: ListOrganizationsToErase :many
SELECT id FROM organizations WHERE deleted_at <= now() - interval '30 days' LIMIT 50;

-- name: EraseWalletPayments :exec
DELETE FROM intents WHERE wallet_id = @wallet_id;

-- name: EraseNotifications :exec
DELETE FROM notifications WHERE details->>'wallet_id' = @about::text OR details->>'organization_id' = @about::text;

-- name: EraseWallet :exec
DELETE FROM wallets WHERE id = @id;

-- name: EraseOrganization :exec
DELETE FROM organizations WHERE id = @id;
