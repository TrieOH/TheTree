-- @not_found ErrInvalidEmailChangeToken

-- name: DeleteActiveEmailChangeRequestByActor :exec
DELETE FROM email_change_requests
WHERE actor_id = @actor_id
  AND completed_at IS NULL;

-- name: CreateEmailChangeRequest :one
INSERT INTO email_change_requests (
    actor_id,
    old_email,
    new_email,
    old_token_hash,
    new_token_hash,
    expires_at
)
VALUES (
    @actor_id,
    @old_email,
    @new_email,
    @old_token_hash,
    @new_token_hash,
    @expires_at
)
RETURNING *;

-- name: GetEmailChangeRequestByTokenHash :one
SELECT *
FROM email_change_requests
WHERE old_token_hash = @token_hash
   OR new_token_hash = @token_hash
FOR UPDATE;

-- name: ConfirmEmailChangeOld :one
UPDATE email_change_requests
SET old_confirmed_at = COALESCE(old_confirmed_at, NOW())
WHERE id = @id
  AND completed_at IS NULL
RETURNING *;

-- name: ConfirmEmailChangeNew :one
UPDATE email_change_requests
SET new_confirmed_at = COALESCE(new_confirmed_at, NOW())
WHERE id = @id
  AND completed_at IS NULL
RETURNING *;

-- name: CompleteEmailChangeRequest :one
UPDATE email_change_requests
SET completed_at = NOW()
WHERE id = @id
  AND completed_at IS NULL
RETURNING *;

-- name: DeleteExpiredEmailChangeRequests :exec
-- Completed rows go too once past expiry: their tokens are dead and they
-- only hold the old/new addresses, which should not outlive the request.
DELETE FROM email_change_requests
WHERE expires_at <= NOW();
