-- @not_found ErrSellerNotFound

-- A seller is read as one app sees it: the connection of a side and a
-- collector, empty when there is none.

-- name: CreateSeller :one
INSERT INTO sellers (wallet_id, provider)
VALUES (@wallet_id, @provider)
RETURNING id;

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
-- @returns models.Seller
SELECT s.*, @sandbox::boolean AS sandbox, col.id AS collector_id, c.revoked_at,
    COALESCE(c.provider_user_id, '') AS provider_user_id, COALESCE(c.public_key, '') AS public_key,
    COALESCE(c.credentials, '{}') AS credentials, COALESCE(c.ready, false) AS ready, c.methods
FROM sellers s
LEFT JOIN collectors col ON col.id = sqlc.narg(collector_id)
LEFT JOIN seller_connections c ON c.seller_id = s.id AND c.sandbox = @sandbox AND c.collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
WHERE s.id = @id;

-- name: ListSellersByWallet :many
-- @returns models.Seller
SELECT s.*, @sandbox::boolean AS sandbox, col.id AS collector_id, c.revoked_at,
    COALESCE(c.provider_user_id, '') AS provider_user_id, COALESCE(c.public_key, '') AS public_key,
    COALESCE(c.credentials, '{}') AS credentials, COALESCE(c.ready, false) AS ready, c.methods
FROM sellers s
LEFT JOIN collectors col ON col.id = sqlc.narg(collector_id)
LEFT JOIN seller_connections c ON c.seller_id = s.id AND c.sandbox = @sandbox AND c.collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
WHERE s.wallet_id = @wallet_id
  AND (sqlc.narg(group_id)::text IS NULL OR EXISTS (
        SELECT FROM intents i WHERE i.seller_id = s.id AND i.group_id = sqlc.narg(group_id)::text))
ORDER BY s.created_at;

-- name: ListActiveSellersByProviderUserID :many
-- @returns models.Seller
-- One provider account can be a seller in several wallets.
SELECT s.*, c.sandbox, c.collector_id, c.revoked_at, c.provider_user_id, c.public_key, c.credentials, c.ready, c.methods
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE s.provider = @provider
  AND c.sandbox = @sandbox
  AND c.collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
  AND c.provider_user_id = @provider_user_id
  AND c.revoked_at IS NULL;

-- name: FindSellerAccount :one
-- @optional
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
-- @returns models.Seller
-- Tokens from before they were encrypted.
SELECT s.*, c.sandbox, c.collector_id, c.revoked_at, c.provider_user_id, c.public_key, c.credentials, c.ready, c.methods
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE jsonb_typeof(c.credentials) = 'object'
  AND c.credentials <> '{}';

-- name: PauseSeller :execrows
-- @not_found ErrSellerNotFound
UPDATE sellers SET paused = @paused WHERE id = @id AND wallet_id = @wallet_id;

-- name: ListAccountConnections :many
-- @returns models.Seller
-- Every active connection of one account to one app at the provider, in any
-- wallet. Several collectors can be the same app, so it goes by client ID.
SELECT s.*, c.sandbox, c.collector_id, c.revoked_at, c.provider_user_id, c.public_key, c.credentials, c.ready, c.methods
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
LEFT JOIN collectors col ON col.id = c.collector_id
WHERE s.provider = @provider
  AND c.sandbox = @sandbox
  AND c.provider_user_id = @provider_user_id
  AND c.revoked_at IS NULL
  AND CASE WHEN col.id IS NULL THEN @shared_client_id::text WHEN c.sandbox THEN col.sandbox_client_id ELSE col.client_id END = @client_id::text;

-- name: ListWalletConnections :many
-- @returns models.Seller
-- The wallet's active connections, to any app.
SELECT s.*, c.sandbox, c.collector_id, c.revoked_at, c.provider_user_id, c.public_key, c.credentials, c.ready, c.methods
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE s.wallet_id = @wallet_id
  AND c.revoked_at IS NULL;
