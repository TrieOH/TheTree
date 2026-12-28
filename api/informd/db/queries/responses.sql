-- @not_found ErrResponseNotFound

-- name: CreateResponse :one
INSERT INTO responses (form_id, version, email, answers, finished_at)
VALUES (@form_id, @version, @email, @answers, now())
RETURNING *;

-- name: ListResponsesByForm :many
SELECT * FROM responses
WHERE form_id = @form_id
  AND finished_at IS NOT NULL
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;
