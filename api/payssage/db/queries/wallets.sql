-- @not_found ErrWalletNotFound

-- name: CreateWallet :one
INSERT INTO wallets (owner_id, organization_id, name, sandbox, fee_bps)
VALUES (@owner_id, @organization_id, @name, @sandbox, @fee_bps)
    RETURNING *;

-- name: GetWalletByID :one
SELECT *
FROM wallets
WHERE id = @id;

-- name: GetWalletAccess :one
-- @returns models.Access
-- Checks wallet existence and resolves the caller's effective role (direct
-- owner, or role in the wallet's organization) in a single round trip. An
-- empty role is no access.
SELECT
    CASE
        WHEN w.owner_id = @actor_id THEN 'owner'
        ELSE COALESCE(om.role, '')
    END::text AS role,
    (w.deleted_at IS NOT NULL OR o.deleted_at IS NOT NULL)::boolean AS deleted
FROM wallets w
LEFT JOIN organizations o ON o.id = w.organization_id
LEFT JOIN org_members om
       ON om.organization_id = w.organization_id
      AND om.member_id = @actor_id
WHERE w.id = @wallet_id;

-- name: IsWalletDeleted :one
SELECT (w.deleted_at IS NOT NULL OR o.deleted_at IS NOT NULL)::boolean AS deleted
FROM wallets w
LEFT JOIN organizations o ON o.id = w.organization_id
WHERE w.id = @id;

-- name: ListWallets :many
SELECT *
FROM wallets
WHERE owner_id = @owner_id
  AND organization_id IS NULL
  AND (deleted_at IS NOT NULL) = @deleted::boolean;

-- name: ListOrgWallets :many
SELECT *
FROM wallets
WHERE organization_id = @organization_id
  AND (deleted_at IS NOT NULL) = @deleted::boolean;

-- name: SetWalletSandboxState :exec
UPDATE wallets
SET
    sandbox = @sandbox
WHERE id = @id;

-- name: UpdateWalletSettings :one
-- Changes only what isn't null, but for the deadline, which 0 and null turn off.
UPDATE wallets
SET name = COALESCE(sqlc.narg('name'), name),
    fee_bps = COALESCE(sqlc.narg('fee_bps'), fee_bps),
    refunds_allowed = COALESCE(sqlc.narg('refunds_allowed'), refunds_allowed),
    donations_allowed = COALESCE(sqlc.narg('donations_allowed'), donations_allowed),
    notify = COALESCE(sqlc.narg('notify'), notify),
    card_attempt_limit = COALESCE(sqlc.narg('card_attempt_limit'), card_attempt_limit),
    default_deadline_minutes = CASE WHEN @set_default_deadline_minutes::bool THEN NULLIF(@default_deadline_minutes, 0) ELSE default_deadline_minutes END
WHERE id = @id
RETURNING *;

-- name: HandOverWallet :execrows
-- @not_found ErrWalletNotFound
-- Only while whoever offered it still owns it. An organization's wallets
-- belong to its owner.
UPDATE wallets
SET organization_id = sqlc.narg(to_organization)::uuid,
    owner_id = COALESCE((SELECT o.owner_id FROM organizations o WHERE o.id = sqlc.narg(to_organization)::uuid), sqlc.narg(to_actor)::uuid)
WHERE wallets.id = @id AND wallets.owner_id = @offered_by AND wallets.deleted_at IS NULL;
