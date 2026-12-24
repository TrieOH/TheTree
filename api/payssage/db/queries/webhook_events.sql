-- @not_found ErrWebhookEventNotFound

-- name: CreateWebhookEvent :one
-- @optional
-- No row when the event was saved before.
INSERT INTO webhook_events (wallet_id, intent_id, provider, external_id, event_type, status_detail, payload, sandbox)
VALUES (@wallet_id, @intent_id, @provider, @external_id, @event_type, @status_detail, @payload, @sandbox)
ON CONFLICT DO NOTHING
    RETURNING *;

-- name: GetWebhookEventByID :one
SELECT *
FROM webhook_events
WHERE id = @id;

-- name: ListWebhookEventsByWallet :many
SELECT *
FROM webhook_events
WHERE wallet_id = @wallet_id
  AND (sqlc.narg(event_type)::text IS NULL OR event_type = sqlc.narg(event_type)::text)
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: ListWebhookEventsByIntent :many
SELECT * FROM webhook_events WHERE intent_id = @intent_id::uuid ORDER BY id;

-- name: DeleteOldProviderMessages :execrows
-- Only the message goes: the event stays, for the timeline and the app. The
-- payload of a refund, a dispute or a seller is ours, not the provider's.
UPDATE webhook_events SET payload = '{}'
WHERE id IN (
    SELECT e.id FROM webhook_events e
    WHERE e.event_type LIKE 'payment.%' AND e.payload <> '{}'::jsonb AND e.received_at < now() - interval '90 days'
    ORDER BY e.received_at
    LIMIT sqlc.arg(max_rows)::int
);
