-- name: LockOwnWallets :exec
SELECT id FROM wallets WHERE owner_id = @owner_id AND organization_id IS NULL ORDER BY id FOR UPDATE;

-- name: ListOwnWallets :many
-- With whether a real payment or refund is in progress.
SELECT w.name, (EXISTS (
    SELECT FROM intents i WHERE i.wallet_id = w.id AND NOT i.sandbox
      AND (i.status IN ('pending', 'processing', 'in_review') OR EXISTS (SELECT FROM refunds r WHERE r.intent_id = i.id AND r.status = 'pending'))
))::boolean AS in_progress
FROM wallets w
WHERE w.owner_id = @owner_id AND w.organization_id IS NULL AND w.deleted_at IS NULL
ORDER BY w.id;

-- name: CloseAccount :exec
WITH closed AS (
    INSERT INTO closed_accounts (actor_id, closed_at) VALUES (@actor_id, @closed_at)
    ON CONFLICT (actor_id) DO UPDATE SET closed_at = EXCLUDED.closed_at
    RETURNING *
)
UPDATE wallets w SET deleted_at = c.closed_at
FROM closed c
WHERE w.owner_id = c.actor_id AND w.organization_id IS NULL AND w.deleted_at IS NULL AND w.id <> @except_wallet;

-- name: ReopenAccount :exec
-- Only the wallets that went with the account come back.
WITH reopened AS (
    DELETE FROM closed_accounts WHERE actor_id = @actor_id RETURNING *
)
UPDATE wallets w SET deleted_at = NULL
FROM reopened r
WHERE w.owner_id = r.actor_id AND w.organization_id IS NULL AND w.deleted_at = r.closed_at;

-- name: IsAccountClosed :one
SELECT EXISTS (SELECT FROM closed_accounts WHERE actor_id = @actor_id);

-- name: ListAccountsToCheck :many
-- The closed ones, who may be back, and each owner once a day.
SELECT actor_id FROM closed_accounts
UNION
(SELECT o.owner_id FROM (
    SELECT w.owner_id FROM wallets w WHERE w.organization_id IS NULL AND w.deleted_at IS NULL AND w.id <> @except_wallet
    UNION
    SELECT org.owner_id FROM organizations org WHERE org.deleted_at IS NULL
) o
LEFT JOIN account_checks c ON c.actor_id = o.owner_id
WHERE c.checked_at IS NULL OR c.checked_at < now() - interval '1 day'
LIMIT 20);

-- name: MarkAccountChecked :exec
INSERT INTO account_checks (actor_id, checked_at) VALUES (@actor_id, now())
ON CONFLICT (actor_id) DO UPDATE SET checked_at = now();

-- name: ForgetClosedAccounts :exec
-- What is left of people whose account is gone for good. Their wallets are
-- erased by the same date.
WITH gone AS (
    DELETE FROM closed_accounts WHERE closed_at <= now() - interval '30 days' RETURNING actor_id
), members AS (
    DELETE FROM org_members WHERE member_id IN (SELECT actor_id FROM gone) AND role <> 'owner'
), checks AS (
    DELETE FROM account_checks WHERE actor_id IN (SELECT actor_id FROM gone)
)
DELETE FROM notifications WHERE actor_id IN (SELECT actor_id FROM gone);
