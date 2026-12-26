-- @not_found ErrActionTokenNotFound

-- name: InsertActionToken :one
INSERT INTO action_tokens (jti, purpose, actor_id, expires_at)
VALUES (@jti, @purpose, @actor_id, @expires_at)
RETURNING *;

-- name: GetActionTokenByJTI :one
-- @optional
SELECT *
FROM action_tokens
WHERE jti = @jti;

-- name: ConsumeActionToken :one
-- @optional
UPDATE action_tokens
SET used_at = NOW()
WHERE jti = @jti
  AND used_at IS NULL
RETURNING *;

-- name: DeleteEmailedLinksOf :exec
-- The links sent to an account's email, for when it moves to another. Support
-- email links went to an address of the project's.
DELETE FROM action_tokens
WHERE actor_id = @actor_id
  AND purpose IN ('email_verify', 'password_reset');

-- name: DeleteExpiredActionTokens :exec
DELETE FROM action_tokens WHERE expires_at <= NOW();
