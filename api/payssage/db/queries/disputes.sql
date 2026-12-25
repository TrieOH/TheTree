-- name: SaveDispute :one
-- @optional
-- No row when nothing changed.
INSERT INTO disputes (intent_id, provider_dispute_id, amount_cents, status, reason, respond_by)
VALUES (@intent_id, @provider_dispute_id, @amount_cents, @status, @reason, @respond_by)
ON CONFLICT (intent_id, provider_dispute_id) DO UPDATE
SET status = EXCLUDED.status, amount_cents = EXCLUDED.amount_cents, reason = EXCLUDED.reason,
    respond_by = EXCLUDED.respond_by, updated_at = now()
WHERE disputes.status <> EXCLUDED.status
RETURNING *;

-- name: ListDisputes :many
SELECT * FROM disputes WHERE intent_id = @intent_id ORDER BY created_at;

-- name: ListWalletDisputes :many
SELECT d.* FROM disputes d JOIN intents i ON i.id = d.intent_id
WHERE i.wallet_id = @wallet_id
  AND (sqlc.narg(status)::text IS NULL OR d.status = sqlc.narg(status)::text)
  AND (sqlc.narg(group_id)::text IS NULL OR i.group_id = sqlc.narg(group_id)::text)
  AND (sqlc.narg(seller_id)::uuid IS NULL OR i.seller_id = sqlc.narg(seller_id)::uuid)
  AND (sqlc.narg(sandbox)::boolean IS NULL OR i.sandbox = sqlc.narg(sandbox)::boolean)
  AND (sqlc.narg(cursor)::uuid IS NULL OR d.id < sqlc.narg(cursor)::uuid)
ORDER BY d.id DESC
LIMIT sqlc.arg(max_rows)::int;
