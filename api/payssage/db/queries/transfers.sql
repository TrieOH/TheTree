-- name: ExpireTransfers :exec
UPDATE transfers SET status = 'expired' WHERE status = 'pending' AND expires_at <= now();

-- name: CreateTransfer :one
INSERT INTO transfers (organization_id, to_actor_id, offered_by, expires_at)
VALUES (@organization_id, @to_actor_id, @offered_by, @expires_at)
RETURNING *;

-- name: ListTransfers :many
-- The open ones someone offered, or was offered.
SELECT sqlc.embed(t), o.name
FROM transfers t JOIN organizations o ON o.id = t.organization_id
WHERE (t.to_actor_id = @actor_id OR t.offered_by = @actor_id)
  AND t.status = 'pending' AND t.expires_at > now()
ORDER BY t.id;

-- name: GetOpenTransfer :one
SELECT sqlc.embed(t), o.name
FROM transfers t JOIN organizations o ON o.id = t.organization_id
WHERE t.id = @id AND t.status = 'pending' AND t.expires_at > now();

-- name: AnswerTransfer :one
-- No row when it isn't open any more.
UPDATE transfers SET status = @status, responded_at = now()
WHERE id = @id AND status = 'pending' AND expires_at > now()
RETURNING *;
