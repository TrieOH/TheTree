-- +goose Up
-- The key a service or machine made this one with, so that a leaked key's
-- copies can be revoked with it.
ALTER TABLE api_keys
    ADD COLUMN created_with UUID REFERENCES api_keys(id) ON DELETE SET NULL;
CREATE INDEX idx_api_keys_created_with ON api_keys (created_with) WHERE created_with IS NOT NULL;

-- Only a project's own actors have keys. One of an IdentityX account doesn't
-- work any more, and the lists should say so.
UPDATE api_keys ak
SET revoked_at = NOW()
FROM actors a
WHERE a.id = ak.subject_id
  AND a.project_id IS NULL
  AND ak.revoked_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_api_keys_created_with;
ALTER TABLE api_keys DROP COLUMN IF EXISTS created_with;
