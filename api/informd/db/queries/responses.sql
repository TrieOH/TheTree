-- @not_found ErrResponseNotFound

-- name: CreateResponse :one
-- @optional
-- Nothing comes back when the key was used already.
INSERT INTO responses (id, form_id, version, email, respondent, person, once, answers, hidden, idempotency_key, started_at, finished_at)
VALUES (@id, @form_id, @version, @email, @respondent, @person, @once, @answers, @hidden, @idempotency_key, @at, @at)
ON CONFLICT (form_id, idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING
RETURNING *;

-- name: GetResponseByKey :one
-- @optional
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

-- name: HasAnswered :one
SELECT EXISTS (SELECT 1 FROM responses WHERE form_id = @form_id AND person = @person);

-- name: GetMyResponse :one
-- By its ID, or the newest one of whoever is asking.
SELECT * FROM responses
WHERE form_id = @form_id
  AND (id = sqlc.narg(id)::uuid OR sqlc.narg(id)::uuid IS NULL AND person = sqlc.narg(person)::text)
ORDER BY finished_at DESC, id DESC
LIMIT 1;

-- name: UpdateAnswers :one
UPDATE responses
SET answers   = @answers,
    edited_at = @edited_at
WHERE id = @id
RETURNING *;

-- name: GetResponse :one
SELECT * FROM responses
WHERE id = @id;
