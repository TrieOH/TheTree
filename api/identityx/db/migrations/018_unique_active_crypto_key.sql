-- +goose Up
-- A scope holds exactly one active key per type. Without this, two runs
-- that both found no key each created one, and the worker, which keeps one
-- per scope, rotated one of them and left the other active for good
-- (production held three such encryption keys from 2026-11-01).
--
-- Keep the newest active key of each scope and type; move the others to
-- retiring now, so whatever they signed keeps verifying through the normal
-- grace period before the sweep retires them.
UPDATE crypto_keys k
SET status = 'retiring', rotated_at = NOW()
WHERE k.status = 'active'
  AND EXISTS (
      SELECT 1 FROM crypto_keys newer
      WHERE newer.status = 'active'
        AND newer.type = k.type
        AND newer.project_id IS NOT DISTINCT FROM k.project_id
        AND (newer.created_at, newer.id) > (k.created_at, k.id)
  );

CREATE UNIQUE INDEX uniq_crypto_keys_active
    ON crypto_keys (type, project_id) NULLS NOT DISTINCT
    WHERE status = 'active';

-- +goose Down
DROP INDEX IF EXISTS uniq_crypto_keys_active;
