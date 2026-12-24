-- name: CreateWebhookDelivery :one
INSERT INTO webhook_deliveries (endpoint_id, event_id, status)
VALUES (@endpoint_id, @event_id, @status)
    RETURNING *;

-- name: GetWebhookDeliveryByID :one
SELECT *
FROM webhook_deliveries
WHERE id = @id;

-- name: ListWebhookDeliveriesByEndpoint :many
SELECT *
FROM webhook_deliveries
WHERE endpoint_id = @endpoint_id
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: MarkDeliveryDelivered :one
UPDATE webhook_deliveries
SET
    status = 'delivered',
    last_attempted_at = NOW(),
    attempts = attempts + 1
WHERE id = @id
    RETURNING *;

-- name: MarkDeliveryFailed :one
UPDATE webhook_deliveries
SET
    status = 'failed',
    last_attempted_at = NOW(),
    attempts = attempts + 1
WHERE id = @id
    RETURNING *;

-- name: IncrementDeliveryAttempt :one
UPDATE webhook_deliveries
SET
    attempts = attempts + 1,
    last_attempted_at = NOW()
WHERE id = @id
    RETURNING *;

-- name: UpdateWebhookDelivery :one
UPDATE webhook_deliveries
SET status            = @status,
    attempts          = @attempts,
    last_attempted_at = @last_attempted_at,
    response_status   = @response_status,
    response_body     = @response_body,
    updated_at        = NOW()
WHERE id = @id
    RETURNING *;

-- name: ListUnsentWebhookDeliveries :many
SELECT *
FROM webhook_deliveries
WHERE status = 'pending'
  AND attempts = 0
  AND created_at < sqlc.arg(created_before)::timestamptz
ORDER BY created_at
LIMIT sqlc.arg(max_rows)::int;

-- name: ListWaitingWebhookDeliveries :many
-- What an endpoint missed while it was paused.
SELECT *
FROM webhook_deliveries
WHERE endpoint_id = @endpoint_id
  AND status = 'pending'
  AND attempts = 0
ORDER BY created_at;

-- name: ResetWebhookDelivery :one
UPDATE webhook_deliveries
SET status = 'pending', attempts = 0, updated_at = NOW()
WHERE id = @id
RETURNING *;
