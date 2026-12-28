-- @not_found ErrFormSessionNotFound

-- name: CreateFormSession :one
INSERT INTO form_sessions (id, form_id, version, key_id, app_user, answers, locked, hidden, tags, return_url, expires_at)
VALUES (@id, @form_id, @version, @key_id, @app_user, @answers, @locked, @hidden, @tags, @return_url, @expires_at)
RETURNING *;

-- name: GetFormSession :one
SELECT * FROM form_sessions
WHERE id = @id;

-- name: UseFormSession :execrows
-- @not_found ErrSessionUsed
-- An anonymous form's session doesn't say which response it made.
UPDATE form_sessions
SET used_at = @used_at, response_id = @response_id
WHERE id = @id AND used_at IS NULL;

-- name: DeleteOldFormSessions :exec
DELETE FROM form_sessions
WHERE expires_at < now() - interval '1 day';
