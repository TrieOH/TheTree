-- @not_found ErrWebhookNotFound

-- name: CreateWebhook :one
INSERT INTO webhooks (organization_id, namespace_id, group_id, name, url, event_types)
VALUES (@organization_id, @namespace_id, @group_id, @name, @url, @event_types)
RETURNING *;

-- name: GetWebhook :one
SELECT * FROM webhooks
WHERE id = @id;

-- name: ListWebhooksAt :many
SELECT * FROM webhooks
WHERE organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
   OR group_id = sqlc.narg(group_id)::uuid
ORDER BY id;

-- name: SaveWebhook :one
UPDATE webhooks
SET name = @name, url = @url, event_types = @event_types, paused = @paused, secret_version = @secret_version
WHERE id = @id
RETURNING *;

-- name: DeleteWebhook :exec
DELETE FROM webhooks
WHERE id = @id;

-- name: SaveEvent :many
-- @returns row
-- A delivery for each webhook around the form that wants this type of event.
INSERT INTO webhook_deliveries (webhook_id, event_id, event_type, body)
SELECT w.id, @event_id::uuid, @event_type::text, @body::jsonb || jsonb_build_object('group_id', f.group_id, 'namespace_id', f.namespace_id, 'organization_id', n.organization_id)
FROM forms f
JOIN namespaces n ON n.id = f.namespace_id
JOIN webhooks w ON w.group_id = f.group_id OR w.namespace_id = f.namespace_id OR w.organization_id = n.organization_id
WHERE f.id = @form_id
  AND (cardinality(w.event_types) = 0 OR @event_type::text = ANY(w.event_types) OR split_part(@event_type::text, '.', 1) || '.*' = ANY(w.event_types))
RETURNING id;

-- name: CreateDelivery :one
-- @not_found ErrDeliveryNotFound
INSERT INTO webhook_deliveries (webhook_id, event_id, event_type, body)
VALUES (@webhook_id, @event_id, @event_type, @body)
RETURNING *;

-- name: GetDelivery :one
-- @not_found ErrDeliveryNotFound
SELECT * FROM webhook_deliveries
WHERE id = @id;

-- name: ListDeliveries :many
SELECT * FROM webhook_deliveries
WHERE webhook_id = @webhook_id
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: RecordDelivery :one
-- @not_found ErrDeliveryNotFound
UPDATE webhook_deliveries
SET status = @status, attempts = attempts + 1, last_attempted_at = now(), response_status = @response_status, response_body = @response_body
WHERE id = @id
RETURNING *;

-- name: FailDelivery :exec
UPDATE webhook_deliveries SET status = 'failed'
WHERE id = @id AND status = 'pending';

-- name: ResetDelivery :one
-- @not_found ErrDeliveryNotFound
UPDATE webhook_deliveries SET status = 'pending', attempts = 0
WHERE id = @id
RETURNING *;

-- name: ListUnsentDeliveries :many
-- Those whose job was lost, or that waited for a webhook to go on.
SELECT d.* FROM webhook_deliveries d
JOIN webhooks w ON w.id = d.webhook_id
WHERE d.status = 'pending' AND d.attempts = 0 AND NOT w.paused
  AND (sqlc.narg(webhook_id)::uuid IS NULL OR d.webhook_id = sqlc.narg(webhook_id)::uuid)
  AND d.created_at < @created_before
  AND d.id > @after
ORDER BY d.id
LIMIT 500;

-- name: DeleteOldDeliveries :exec
DELETE FROM webhook_deliveries
WHERE created_at < now() - interval '30 days';
