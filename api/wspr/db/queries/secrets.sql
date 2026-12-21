-- name: ListSecrets :many
SELECT * FROM secrets WHERE environment_id = @environment_id ORDER BY name;

-- name: UpsertSecret :one
INSERT INTO secrets (environment_id, name, ciphertext, nonce, updated_at)
VALUES (@environment_id, @name, @ciphertext, @nonce, now())
ON CONFLICT (environment_id, name)
DO UPDATE SET ciphertext = EXCLUDED.ciphertext, nonce = EXCLUDED.nonce, updated_at = now()
RETURNING *;

-- name: DeleteSecret :execrows
DELETE FROM secrets WHERE environment_id = @environment_id AND name = @name;
