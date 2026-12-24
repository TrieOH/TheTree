-- @not_found ErrTransferNotFound

-- name: CreateOwnershipTransfer :one
INSERT INTO ownership_transfers (project_id, organization_id, to_organization_id, from_owner_id, to_owner_id, expires_at)
VALUES (@project_id, @organization_id, @to_organization_id, @from_owner_id, @to_owner_id, @expires_at)
RETURNING id;

-- name: GetOwnershipTransfer :one
-- @returns models.OwnershipTransfer
SELECT t.*, COALESCE(p.name, o.name, '')::text AS name, p.logo_url
FROM ownership_transfers t
LEFT JOIN projects p ON p.id = t.project_id
LEFT JOIN organizations o ON o.id = t.organization_id
WHERE t.id = @id;

-- name: GetPendingTransferOf :one
-- @returns models.OwnershipTransfer
-- What a project, or an organization, is waiting on.
SELECT t.*, COALESCE(p.name, o.name, '')::text AS name, p.logo_url
FROM ownership_transfers t
LEFT JOIN projects p ON p.id = t.project_id
LEFT JOIN organizations o ON o.id = t.organization_id
WHERE (t.project_id = sqlc.narg('project_id')::uuid OR t.organization_id = sqlc.narg('organization_id')::uuid)
  AND t.status = 'pending'
  AND t.expires_at > NOW();

-- name: ListPendingTransfersToOwner :many
-- @returns models.OwnershipTransfer
-- What a person was offered and can still accept.
SELECT t.*, COALESCE(p.name, o.name, '')::text AS name, p.logo_url
FROM ownership_transfers t
LEFT JOIN projects p ON p.id = t.project_id
LEFT JOIN organizations o ON o.id = t.organization_id
WHERE t.to_owner_id = @to_owner_id
  AND t.status = 'pending'
  AND t.expires_at > NOW()
  AND (p.id IS NULL OR (p.deleted_at IS NULL AND p.deactivated_at IS NULL))
  AND (o.id IS NULL OR o.deleted_at IS NULL)
ORDER BY t.id DESC;

-- name: CloseOwnershipTransfer :execrows
-- @not_found ErrTransferNotPending
-- Ends a pending transfer. Of two answers at once, only one closes it.
UPDATE ownership_transfers
SET status       = @status,
    responded_at = NOW()
WHERE id = @id
  AND status = 'pending';

-- name: ExpireOwnershipTransfers :many
UPDATE ownership_transfers
SET status       = 'expired',
    responded_at = NOW()
WHERE status = 'pending'
  AND expires_at <= NOW()
RETURNING id;

-- name: CancelTransfersOf :many
-- Ends what is pending of a project, or of an organization, its projects, and
-- the projects offered to it.
UPDATE ownership_transfers
SET status       = 'cancelled',
    responded_at = NOW()
WHERE status = 'pending'
  AND (project_id = sqlc.narg('project_id')::uuid
    OR organization_id = sqlc.narg('organization_id')::uuid
    OR to_organization_id = sqlc.narg('organization_id')::uuid
    OR project_id IN (SELECT p.id FROM projects p WHERE p.organization_id = sqlc.narg('organization_id')::uuid))
RETURNING id;

-- name: CancelTransfersOfBanned :many
-- Ends what a banned person was offered, and what they offered of their own
-- projects. An organization they were giving away can still go.
UPDATE ownership_transfers t
SET status       = 'cancelled',
    responded_at = NOW()
WHERE t.status = 'pending'
  AND (t.to_owner_id = @actor_id
    OR (t.from_owner_id = @actor_id AND t.project_id IN (
        SELECT p.id FROM projects p WHERE p.organization_id IS NULL)))
RETURNING t.id;
