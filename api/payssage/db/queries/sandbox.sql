-- name: LockSandboxAccount :one
-- Creates the made-up seller the first time, and locks it.
INSERT INTO sandbox_accounts (seller, data)
VALUES (@seller, '{}')
ON CONFLICT (seller) DO UPDATE SET updated_at = now()
RETURNING data;

-- name: SaveSandboxAccount :exec
UPDATE sandbox_accounts
SET data = @data, updated_at = now()
WHERE seller = @seller;

-- name: DeleteOldSandboxAccounts :exec
DELETE FROM sandbox_accounts
WHERE updated_at < @before;

-- name: DeleteOldSandboxIntents :exec
DELETE FROM intents
WHERE sandbox
  AND updated_at < @before;
