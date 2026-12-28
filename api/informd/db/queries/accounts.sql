-- name: ListOwnedOrganizations :many
SELECT * FROM organizations
WHERE owner_id = @user_id AND deleted_at IS NULL
ORDER BY name, id;

-- name: ListOwnNames :many
-- @returns row
-- The namespaces and forms that go with an account.
SELECT 'namespace'::text AS kind, n.name FROM namespaces n
WHERE n.owner_id = @user_id AND n.deleted_at IS NULL
UNION ALL
SELECT 'form', f.name FROM forms f
WHERE f.owner_id = @user_id AND f.deleted_at IS NULL
ORDER BY 1, 2;

-- name: AddClosedAccount :exec
INSERT INTO closed_accounts (user_id, closed_at)
VALUES (@user_id, @closed_at)
ON CONFLICT (user_id) DO UPDATE SET closed_at = EXCLUDED.closed_at;

-- name: GetClosedAccount :one
-- @returns row
-- @optional
SELECT closed_at FROM closed_accounts
WHERE user_id = @user_id;

-- name: DeleteClosedAccount :exec
DELETE FROM closed_accounts
WHERE user_id = @user_id;

-- name: SetOwnFormsDeleted :exec
UPDATE forms f SET deleted_at = sqlc.narg(becomes)::timestamptz
WHERE (f.owner_id = @user_id OR f.namespace_id IN (SELECT n.id FROM namespaces n WHERE n.owner_id = @user_id))
  AND f.deleted_at IS NOT DISTINCT FROM sqlc.narg(was)::timestamptz;

-- name: SetOwnGroupsDeleted :exec
UPDATE groups g SET deleted_at = sqlc.narg(becomes)::timestamptz
WHERE g.namespace_id IN (SELECT n.id FROM namespaces n WHERE n.owner_id = @user_id)
  AND g.deleted_at IS NOT DISTINCT FROM sqlc.narg(was)::timestamptz;

-- name: SetOwnNamespacesDeleted :exec
UPDATE namespaces SET deleted_at = sqlc.narg(becomes)::timestamptz
WHERE owner_id = @user_id
  AND deleted_at IS NOT DISTINCT FROM sqlc.narg(was)::timestamptz;

-- name: ListAccountsToCheck :many
-- @returns row
-- The closed ones, who may be back, and the owners nobody asked about for the
-- longest time.
SELECT user_id FROM closed_accounts
UNION
(SELECT o.owner_id FROM (
    SELECT n.owner_id FROM namespaces n WHERE n.owner_id IS NOT NULL AND n.deleted_at IS NULL
    UNION
    SELECT f.owner_id FROM forms f WHERE f.owner_id IS NOT NULL AND f.deleted_at IS NULL
    UNION
    SELECT org.owner_id FROM organizations org WHERE org.deleted_at IS NULL
) o
LEFT JOIN account_checks c ON c.user_id = o.owner_id
WHERE c.checked_at IS NULL OR c.checked_at < now() - interval '20 hours'
ORDER BY c.checked_at NULLS FIRST
LIMIT 50);

-- name: MarkAccountChecked :exec
INSERT INTO account_checks (user_id, checked_at) VALUES (@user_id, now())
ON CONFLICT (user_id) DO UPDATE SET checked_at = now();

-- name: ForgetClosedAccounts :exec
-- What is left of people whose account is gone for good. What was their own is
-- erased by the same date.
WITH gone AS (
    DELETE FROM closed_accounts WHERE closed_at < now() - interval '30 days' RETURNING user_id
), left_places AS (
    DELETE FROM members WHERE user_id IN (SELECT user_id FROM gone) AND role <> 'owner'
), followers AS (
    DELETE FROM form_followers WHERE user_id IN (SELECT user_id FROM gone)
), checks AS (
    DELETE FROM account_checks WHERE user_id IN (SELECT user_id FROM gone)
)
DELETE FROM notifications WHERE user_id IN (SELECT user_id FROM gone);
