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

-- name: UpdateWalletSettings :one
-- Changes only what isn't null. A deadline of 0 turns it off.
UPDATE wallets
SET name = COALESCE(sqlc.narg('name'), name),
    fee_bps = COALESCE(sqlc.narg('fee_bps'), fee_bps),
    refunds_allowed = COALESCE(sqlc.narg('refunds_allowed'), refunds_allowed),
    donations_allowed = COALESCE(sqlc.narg('donations_allowed'), donations_allowed),
    notify = COALESCE(sqlc.narg('notify'), notify),
    card_attempt_limit = COALESCE(sqlc.narg('card_attempt_limit'), card_attempt_limit),
    default_deadline_minutes = NULLIF(COALESCE(sqlc.narg('default_deadline_minutes'), default_deadline_minutes), 0)
WHERE id = @id
RETURNING *;

-- name: HandOverWallet :one
-- Only while whoever offered it still owns it. An organization's wallets
-- belong to its owner.
UPDATE wallets
SET organization_id = sqlc.narg(to_organization)::uuid,
    owner_id = COALESCE((SELECT o.owner_id FROM organizations o WHERE o.id = sqlc.narg(to_organization)::uuid), sqlc.narg(to_actor)::uuid)
WHERE wallets.id = @id AND wallets.owner_id = @offered_by
RETURNING *;
