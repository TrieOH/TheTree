-- name: CreateSeller :one
INSERT INTO sellers (wallet_id, provider, provider_user_id, credentials)
VALUES (@wallet_id, @provider, @provider_user_id, @credentials)
RETURNING *;

-- name: GetSellerByID :one
SELECT *
FROM sellers
WHERE id = @id;

-- name: ListSellers :many
SELECT *
FROM sellers;

-- name: ListSellersByWallet :many
SELECT *
FROM sellers
WHERE wallet_id = @wallet_id;

-- name: RevokeSeller :exec
UPDATE sellers
SET revoked_at = NOW(),
    credentials = '{}'
WHERE id = @id
  AND revoked_at IS NULL;

-- name: ReplaceSellerCredentials :execrows
-- Compare-and-swap: only what started from the stored credentials replaces
-- them.
UPDATE sellers
SET credentials = @credentials
WHERE id = @id
  AND revoked_at IS NULL
  AND credentials = @old_credentials;

-- name: ListPlainSellers :many
-- Tokens from before they were encrypted.
SELECT *
FROM sellers
WHERE jsonb_typeof(credentials) = 'object'
  AND credentials <> '{}';

-- name: ListActiveSellersByProviderUserID :many
-- One provider account can be a seller in several wallets.
SELECT *
FROM sellers
WHERE provider = @provider
  AND provider_user_id = @provider_user_id
  AND revoked_at IS NULL;
