-- @not_found ErrResponseNotFound

-- name: CreateResponse :one
-- @optional
-- Nothing comes back when the key was used already.
INSERT INTO responses (form_id, version, email, answers, idempotency_key, finished_at)
VALUES (@form_id, @version, @email, @answers, @idempotency_key, now())
ON CONFLICT (form_id, idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING
RETURNING *;

-- name: GetResponseByKey :one
SELECT * FROM responses
WHERE form_id = @form_id
  AND idempotency_key = @idempotency_key;

-- name: ListResponsesByForm :many
SELECT * FROM responses
WHERE form_id = @form_id
  AND finished_at IS NOT NULL
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;
