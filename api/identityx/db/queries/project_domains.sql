-- @not_found ErrProjectNotFound

-- name: SetProjectDomain :one
-- A new domain (or none) starts over: unverified, with a fresh token.
UPDATE projects
SET domain = @domain,
    domain_token = @domain_token,
    domain_verified_at = NULL,
    domain_checked_at = NULL,
    domain_check_failed_at = NULL
WHERE id = @id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
RETURNING *;

-- name: GetVerifiedDomainHolder :one
-- @optional
SELECT *
FROM projects
WHERE domain = @domain
  AND domain_verified_at IS NOT NULL
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: MarkProjectDomainVerified :one
-- Guarded by the domain the caller checked, so a concurrent change of
-- domain isn't marked verified with the old proof.
UPDATE projects
SET domain_verified_at = @now,
    domain_checked_at = @now,
    domain_check_failed_at = NULL
WHERE id = @id
  AND domain = @domain
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
RETURNING *;

-- name: UnverifyProjectDomain :exec
UPDATE projects
SET domain_verified_at = NULL,
    domain_check_failed_at = NULL
WHERE id = @id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: ListVerifiedProjectDomains :many
SELECT *
FROM projects
WHERE domain_verified_at IS NOT NULL
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
ORDER BY id;

-- name: RecordProjectDomainCheck :exec
UPDATE projects
SET domain_checked_at = @checked_at,
    domain_check_failed_at = sqlc.narg(check_failed_at)
WHERE id = @id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;
