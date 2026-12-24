-- name: CreateCollector :one
INSERT INTO collectors (wallet_id, provider, name, client_id, secrets)
VALUES (@wallet_id, @provider, @name, @client_id, @secrets)
RETURNING *;

-- name: GetCollectorByID :one
SELECT * FROM collectors WHERE id = @id;

-- name: GetEnabledCollector :one
SELECT * FROM collectors WHERE wallet_id = @wallet_id AND enabled;

-- name: ListCollectorsByWallet :many
SELECT * FROM collectors WHERE wallet_id = @wallet_id ORDER BY created_at;

-- name: UpdateCollector :one
UPDATE collectors
SET name = @name, secrets = @secrets
WHERE id = @id
RETURNING *;

-- name: DisableCollectors :exec
UPDATE collectors SET enabled = false WHERE wallet_id = @wallet_id AND enabled;

-- name: EnableCollector :one
UPDATE collectors SET enabled = true WHERE id = @id RETURNING *;

-- name: AdoptSellerConnections :exec
-- Everyone who connected through our app, back when it was a setting.
UPDATE seller_connections SET collector_id = @collector_id WHERE NOT sandbox AND collector_id IS NULL;

-- name: AdoptIntents :exec
UPDATE intents SET collector_id = @collector_id WHERE NOT sandbox AND collector_id IS NULL;
