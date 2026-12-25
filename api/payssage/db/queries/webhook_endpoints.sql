-- @not_found ErrWebhookEndpointNotFound

-- name: CreateWebhookEndpoint :one
INSERT INTO webhook_endpoints (wallet_id, name, url, secret, event_types)
VALUES (@wallet_id, @name, @url, @secret, @event_types)
    RETURNING *;

-- name: GetWebhookEndpointByID :one
SELECT *
FROM webhook_endpoints
WHERE id = @id;

-- name: ListWebhookEndpointsByWallet :many
SELECT *
FROM webhook_endpoints
WHERE wallet_id = @wallet_id;

-- name: UpdateWebhookEndpoint :one
UPDATE webhook_endpoints
SET name = @name, url = @url, secret = @secret, paused = @paused, event_types = @event_types
WHERE id = @id
RETURNING *;

-- name: DeleteWebhookEndpoint :exec
DELETE FROM webhook_endpoints
WHERE id = @id;
