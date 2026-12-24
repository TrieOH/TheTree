-- name: ListSecrets :many
-- @returns row
SELECT * FROM secrets WHERE environment_id = @environment_id ORDER BY name;

-- name: SetSecrets :exec
INSERT INTO secrets (environment_id, name, root_key_id, ciphertext)
SELECT @environment_id, unnest(@names::text[]), @root_key_id, unnest(@ciphertexts::bytea[])
ON CONFLICT (environment_id, name) DO UPDATE
SET root_key_id = excluded.root_key_id, ciphertext = excluded.ciphertext, updated_at = now();

-- name: DeleteSecrets :execrows
DELETE FROM secrets WHERE environment_id = @environment_id AND name = ANY(@names::text[]);

-- name: ListOtherRootKeyIDs :many
SELECT s.root_key_id FROM secrets s WHERE s.root_key_id <> @root_key_id
UNION
SELECT k.root_key_id FROM service_keys k WHERE k.root_key_id <> @root_key_id;
