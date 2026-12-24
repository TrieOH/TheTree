-- @not_found ErrRefundNotFound

-- name: CreateIntentItem :exec
INSERT INTO intent_items (intent_id, item_id, name, quantity, unit_price_cents)
VALUES (@intent_id, @item_id, @name, @quantity, @unit_price_cents);

-- name: ListIntentItems :many
-- @returns models.Item
-- Each item with how many of it were refunded, or are being refunded.
SELECT i.*, COALESCE((
    SELECT sum(ri.quantity) FROM refund_items ri JOIN refunds r ON r.id = ri.refund_id
    WHERE ri.item_id = i.id AND r.status <> 'failed'
), 0)::int AS refunded_quantity
FROM intent_items i
WHERE i.intent_id = @intent_id
ORDER BY i.id;

-- name: CreateRefund :one
INSERT INTO refunds (intent_id, amount_cents, fee_cents, status, reason, requested_by_kind, requested_by_id, idempotency_key, provider_refund_id)
VALUES (@intent_id, @amount_cents, @fee_cents, @status, @reason, @requested_by_kind, @requested_by_id, @idempotency_key, @provider_refund_id)
RETURNING *;

-- name: CreateRefundItem :exec
INSERT INTO refund_items (refund_id, item_id, quantity)
VALUES (@refund_id, @item_id, @quantity);

-- name: GetRefund :one
SELECT * FROM refunds WHERE id = @id;

-- name: ListRefunds :many
SELECT * FROM refunds WHERE intent_id = @intent_id ORDER BY created_at, id;

-- name: ListRefundItems :many
-- @returns row
SELECT ri.*
FROM refund_items ri
JOIN refunds r ON r.id = ri.refund_id
WHERE r.intent_id = @intent_id;

-- name: ListStalePendingRefunds :many
SELECT id FROM refunds
WHERE status = 'pending'
  AND created_at < @before
LIMIT sqlc.arg(max_rows)::int;

-- name: SucceedRefund :one
UPDATE refunds
SET status = 'succeeded', provider_refund_id = @provider_refund_id, fee_cents = @fee_cents, failure = '', updated_at = now()
WHERE id = @id
RETURNING *;

-- name: FailRefund :one
-- Only while nobody knows better: a webhook can have confirmed it meanwhile.
UPDATE refunds
SET status = 'failed', failure = @failure, updated_at = now()
WHERE id = @id
  AND status = 'pending'
RETURNING *;

-- name: SumIntentRefunds :one
-- @not_found ErrIntentNotFound
-- Keeps the payment's total in step with its refunds.
UPDATE intents
SET refunded_cents = (SELECT COALESCE(sum(amount_cents), 0) FROM refunds WHERE intent_id = @id AND status = 'succeeded')
WHERE intents.id = @id
RETURNING *;

-- name: ListWalletRefunds :many
SELECT r.* FROM refunds r JOIN intents i ON i.id = r.intent_id
WHERE i.wallet_id = @wallet_id
  AND (sqlc.narg(status)::text IS NULL OR r.status = sqlc.narg(status)::text)
  AND (sqlc.narg(group_id)::text IS NULL OR i.group_id = sqlc.narg(group_id)::text)
  AND (sqlc.narg(seller_id)::uuid IS NULL OR i.seller_id = sqlc.narg(seller_id)::uuid)
  AND (sqlc.narg(sandbox)::boolean IS NULL OR i.sandbox = sqlc.narg(sandbox)::boolean)
  AND (sqlc.narg(cursor)::uuid IS NULL OR r.id < sqlc.narg(cursor)::uuid)
ORDER BY r.id DESC
LIMIT sqlc.arg(max_rows)::int;
