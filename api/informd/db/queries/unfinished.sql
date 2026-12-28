-- @not_found ErrUnfinishedNotFound

-- name: SaveUnfinished :one
-- Someone we know has one in each form, whatever ID it comes with.
INSERT INTO unfinished (id, form_id, version, person, topic, answers, page_id)
VALUES (@id, @form_id, @version, @person, @topic, @answers, @page_id)
ON CONFLICT (form_id, person, topic) DO UPDATE
SET version = EXCLUDED.version, answers = EXCLUDED.answers, page_id = EXCLUDED.page_id, saved_at = now()
RETURNING *;

-- name: UpdateUnfinished :one
-- @optional
UPDATE unfinished
SET version = @version, answers = @answers, page_id = @page_id, saved_at = now()
WHERE id = @id AND form_id = @form_id
RETURNING *;

-- name: GetUnfinished :one
-- By its ID, or by whose it is.
SELECT * FROM unfinished
WHERE form_id = @form_id
  AND (id = sqlc.narg(id)::uuid OR person = sqlc.narg(person)::text AND topic = @topic)
ORDER BY id = sqlc.narg(id)::uuid DESC NULLS LAST
LIMIT 1;

-- name: DeleteUnfinished :exec
DELETE FROM unfinished
WHERE form_id = @form_id
  AND (id = sqlc.narg(id)::uuid OR person = sqlc.narg(person)::text AND topic = @topic);

-- name: DeleteOldUnfinished :exec
DELETE FROM unfinished
WHERE saved_at < now() - interval '30 days';
