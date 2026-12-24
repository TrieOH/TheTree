-- name: CreateWallet :one
INSERT INTO wallets (owner_id, organization_id, name, sandbox, fee_bps)
VALUES (@owner_id, @organization_id, @name, @sandbox, @fee_bps)
    RETURNING *;

-- name: GetWalletByID :one
SELECT *
FROM wallets
WHERE id = @id;

-- name: GetWalletRole :one
SELECT 'owner'::text AS role
FROM wallets
WHERE id = @id
  AND owner_id = @actor_id;

-- name: GetWalletEffectiveRole :one
-- Checks wallet existence and resolves the caller's effective role (direct
-- owner, or role in the wallet's organization) in a single round trip.
SELECT
    w.id,
    CASE
        WHEN w.owner_id = @actor_id THEN 'owner'
        ELSE COALESCE(om.role, '')
    END::text AS effective_role
FROM wallets w
LEFT JOIN org_members om
       ON om.organization_id = w.organization_id
      AND om.member_id = @actor_id
WHERE w.id = @wallet_id;

-- name: ListWallets :many
SELECT *
FROM wallets
WHERE owner_id = @owner_id
  AND organization_id IS NULL;

-- name: ListOrgWallets :many
SELECT *
FROM wallets
WHERE organization_id = @organization_id;

-- name: SetWalletSandboxState :exec
UPDATE wallets
SET
    sandbox = @sandbox
WHERE id = @id;

-- name: SetWalletFeeBPS :exec
UPDATE wallets
SET
    fee_bps = @fee_bps
WHERE id = @id;

-- name: SetWalletDefaultDeadline :one
UPDATE wallets
SET default_deadline_minutes = @default_deadline_minutes
WHERE id = @id
RETURNING *;

-- name: BindCollector :execrows
-- No row when the wallet has another collector.
UPDATE wallets
SET collector_id = @collector_id
WHERE id = @id
  AND (collector_id IS NULL OR collector_id = @collector_id);

-- name: UnbindCollector :exec
UPDATE wallets
SET collector_id = NULL
WHERE id = @id;