-- name: CreateSeller :one
INSERT INTO sellers (wallet_id, provider)
VALUES (@wallet_id, @provider)
RETURNING *;

-- name: SaveSellerConnection :exec
-- Connects a seller on one side, or replaces that side's connection.
INSERT INTO seller_connections (seller_id, sandbox, wallet_id, provider_user_id, credentials)
VALUES (@seller_id, @sandbox, @wallet_id, @provider_user_id, @credentials)
ON CONFLICT (seller_id, sandbox) DO UPDATE
SET provider_user_id = EXCLUDED.provider_user_id,
    credentials = EXCLUDED.credentials,
    created_at = now(),
    revoked_at = NULL;

-- name: GetSeller :one
-- The seller with its connection of one side, empty when it has none.
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.revoked_at,
    EXISTS (SELECT 1 FROM seller_connections l WHERE l.seller_id = s.id AND NOT l.sandbox AND l.revoked_at IS NULL) AS live,
    EXISTS (SELECT 1 FROM seller_connections b WHERE b.seller_id = s.id AND b.sandbox AND b.revoked_at IS NULL) AS test
FROM sellers s
LEFT JOIN seller_connections c ON c.seller_id = s.id AND c.sandbox = sqlc.arg(sandbox)
WHERE s.id = @id;

-- name: ListSellersByWallet :many
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.revoked_at,
    EXISTS (SELECT 1 FROM seller_connections l WHERE l.seller_id = s.id AND NOT l.sandbox AND l.revoked_at IS NULL) AS live,
    EXISTS (SELECT 1 FROM seller_connections b WHERE b.seller_id = s.id AND b.sandbox AND b.revoked_at IS NULL) AS test
FROM sellers s
LEFT JOIN seller_connections c ON c.seller_id = s.id AND c.sandbox = sqlc.arg(sandbox)
WHERE s.wallet_id = @wallet_id
ORDER BY s.created_at;

-- name: RevokeSeller :exec
UPDATE seller_connections
SET revoked_at = NOW(),
    credentials = '{}'
WHERE seller_id = @seller_id
  AND sandbox = @sandbox
  AND revoked_at IS NULL;

-- name: ReplaceSellerCredentials :execrows
-- Compare-and-swap: only what started from the stored credentials replaces
-- them.
UPDATE seller_connections
SET credentials = @credentials
WHERE seller_id = @seller_id
  AND sandbox = @sandbox
  AND revoked_at IS NULL
  AND credentials = @old_credentials;

-- name: ListPlainSellers :many
-- Tokens from before they were encrypted.
SELECT sqlc.embed(s), c.provider_user_id, c.credentials, c.sandbox
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE jsonb_typeof(c.credentials) = 'object'
  AND c.credentials <> '{}';

-- name: ListActiveSellersByProviderUserID :many
-- One provider account can be a seller in several wallets.
SELECT sqlc.embed(s), c.provider_user_id, c.credentials
FROM seller_connections c
JOIN sellers s ON s.id = c.seller_id
WHERE s.provider = @provider
  AND c.sandbox = @sandbox
  AND c.provider_user_id = @provider_user_id
  AND c.revoked_at IS NULL;
