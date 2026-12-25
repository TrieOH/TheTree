-- @not_found ErrTransferNotFound

-- name: ExpireTransfers :exec
UPDATE transfers SET status = 'expired' WHERE status = 'pending' AND expires_at <= now();

-- name: CreateTransfer :one
INSERT INTO transfers (organization_id, wallet_id, to_actor_id, to_organization_id, offered_by, expires_at)
VALUES (@organization_id, @wallet_id, @to_actor_id, @to_organization_id, @offered_by, @expires_at)
RETURNING *;

-- name: ListTransfers :many
-- @returns models.Transfer
-- The open ones someone offered, or can accept.
SELECT t.*, COALESCE(o.name, w.name)::text AS name
FROM transfers t
LEFT JOIN organizations o ON o.id = t.organization_id
LEFT JOIN wallets w ON w.id = t.wallet_id
WHERE (t.to_actor_id = @actor_id OR t.offered_by = @actor_id OR t.to_organization_id IN (
        SELECT om.organization_id FROM org_members om WHERE om.member_id = @actor_id AND om.role IN ('owner', 'admin')))
  AND t.status = 'pending' AND t.expires_at > now()
ORDER BY t.id;

-- name: GetOpenTransfer :one
-- @returns models.Transfer
SELECT t.*, COALESCE(o.name, w.name)::text AS name
FROM transfers t
LEFT JOIN organizations o ON o.id = t.organization_id
LEFT JOIN wallets w ON w.id = t.wallet_id
WHERE t.id = @id AND t.status = 'pending' AND t.expires_at > now();

-- name: AnswerTransfer :execrows
-- @not_found ErrTransferNotFound
-- Only while it is open.
UPDATE transfers SET status = @status, responded_at = now()
WHERE id = @id AND status = 'pending' AND expires_at > now();
