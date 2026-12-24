-- name: SaveDispute :one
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
