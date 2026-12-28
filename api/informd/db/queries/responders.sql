-- @not_found ErrResponderNotFound

-- name: UpsertResponder :one
-- The responder with this email, made on their first response. The update
-- changes nothing: it makes the row come back when two responses race.
INSERT INTO responders (email)
VALUES (@email)
ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
RETURNING *;

-- name: GetRespondersByFormID :many
SELECT DISTINCT rp.* FROM responders rp
INNER JOIN responses r ON rp.id = r.responder_id
WHERE r.form_id = @form_id
  AND r.finished_at IS NOT NULL;
