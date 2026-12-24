-- A seller is read as one app sees it: the connection of a side and a
-- collector, empty when there is none.

-- name: CreateSeller :one
INSERT INTO sellers (wallet_id, provider)
VALUES (@wallet_id, @provider)
RETURNING *;

-- name: SaveSellerConnection :exec
-- Connects a seller to an app, or replaces the connection.
INSERT INTO seller_connections (seller_id, sandbox, collector_id, wallet_id, provider_user_id, credentials, public_key, ready, methods)
VALUES (@seller_id, @sandbox, @collector_id, @wallet_id, @provider_user_id, @credentials, @public_key, @ready, @methods)
ON CONFLICT (seller_id, sandbox, collector_id) DO UPDATE
SET provider_user_id = EXCLUDED.provider_user_id,
    credentials = EXCLUDED.credentials,
    public_key = EXCLUDED.public_key,
    ready = EXCLUDED.ready,
    methods = EXCLUDED.methods,
    created_at = now(),
    revoked_at = NULL;

-- name: GetSeller :one
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.revoked_at, c.public_key, c.ready, c.methods
FROM sellers s
LEFT JOIN seller_connections c ON c.seller_id = s.id AND c.sandbox = @sandbox AND c.collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
WHERE s.id = @id;

-- name: ListSellersByWallet :many
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.revoked_at, c.public_key, c.ready, c.methods
FROM sellers s
LEFT JOIN seller_connections c ON c.seller_id = s.id AND c.sandbox = @sandbox AND c.collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
WHERE s.wallet_id = @wallet_id
  AND (sqlc.narg(group_id)::text IS NULL OR EXISTS (
        SELECT FROM intents i WHERE i.seller_id = s.id AND i.group_id = sqlc.narg(group_id)::text))
ORDER BY s.created_at;

-- name: ListActiveSellersByProviderUserID :many
-- One provider account can be a seller in several wallets.
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.ready, c.methods
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE s.provider = @provider
  AND c.sandbox = @sandbox
  AND c.collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
  AND c.provider_user_id = @provider_user_id
  AND c.revoked_at IS NULL;

-- name: FindSellerAccount :one
-- The wallet's seller for a provider account, connected or not.
SELECT s.id
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE s.wallet_id = @wallet_id
  AND c.sandbox = @sandbox
  AND c.collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
  AND c.provider_user_id = @provider_user_id
ORDER BY c.revoked_at DESC NULLS FIRST
LIMIT 1;

-- name: RevokeSeller :exec
UPDATE seller_connections
SET revoked_at = NOW(),
    credentials = '{}'
WHERE seller_id = @seller_id
  AND sandbox = @sandbox
  AND collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
  AND revoked_at IS NULL;

-- name: ReplaceSellerCredentials :execrows
-- Compare-and-swap: only what started from the stored credentials replaces
-- them.
UPDATE seller_connections
SET credentials = @credentials
WHERE seller_id = @seller_id
  AND sandbox = @sandbox
  AND collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
  AND revoked_at IS NULL
  AND credentials = @old_credentials;

-- name: ListPlainSellers :many
-- Tokens from before they were encrypted.
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.sandbox, c.collector_id
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE jsonb_typeof(c.credentials) = 'object'
  AND c.credentials <> '{}';

-- name: PauseSeller :one
UPDATE sellers SET paused = @paused WHERE id = @id AND wallet_id = @wallet_id
RETURNING id;

-- name: ListAccountConnections :many
-- Every active connection of one account to one app at the provider, in any
-- wallet. Several collectors can be the same app, so it goes by client ID.
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.ready, c.methods, c.sandbox, c.collector_id
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
LEFT JOIN collectors col ON col.id = c.collector_id
WHERE s.provider = @provider
  AND c.sandbox = @sandbox
  AND c.provider_user_id = @provider_user_id
  AND c.revoked_at IS NULL
  AND CASE WHEN col.id IS NULL THEN @shared_client_id::text WHEN c.sandbox THEN col.sandbox_client_id ELSE col.client_id END = @client_id::text;

-- name: ListWalletConnections :many
-- The wallet's active connections, to any app.
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.ready, c.methods, c.sandbox, c.collector_id
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE s.wallet_id = @wallet_id
  AND c.revoked_at IS NULL;
