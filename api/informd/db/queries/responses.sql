-- @not_found ErrResponseNotFound

-- name: CreateResponse :one
-- @optional
-- Nothing comes back when the key was used already.
INSERT INTO responses (id, form_id, version, email, respondent, person, topic, once, answers, hidden, idempotency_key, started_at, finished_at)
VALUES (@id, @form_id, @version, @email, @respondent, @person, @topic, @once, @answers, @hidden, @idempotency_key, @at, @at)
ON CONFLICT (form_id, idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING
RETURNING *;

-- name: GetResponseByKey :one
-- @optional
SELECT * FROM responses
WHERE form_id = @form_id
  AND idempotency_key = @idempotency_key;

-- name: ListResponsesByForm :many
-- An answer matches an option, also among several, or a whole text, number or
-- yes and no.
SELECT * FROM responses
WHERE form_id = @form_id
  AND finished_at IS NOT NULL
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
  AND (sqlc.narg(since)::timestamptz IS NULL OR finished_at >= sqlc.narg(since)::timestamptz)
  AND (sqlc.narg(until)::timestamptz IS NULL OR finished_at < sqlc.narg(until)::timestamptz)
  AND (sqlc.narg(respondent_id)::text IS NULL OR respondent->>'id' = sqlc.narg(respondent_id)::text)
  AND (sqlc.narg(email)::text IS NULL OR lower(sqlc.narg(email)::text) IN (lower(email), lower(respondent->>'email')))
  AND ((sqlc.narg(tag_id)::uuid IS NULL AND sqlc.narg(external_tag_id)::text IS NULL) OR EXISTS (
    SELECT 1 FROM response_tags rt JOIN tags t ON t.id = rt.tag_id
    WHERE rt.response_id = responses.id AND (t.id = sqlc.narg(tag_id)::uuid OR t.external_id = sqlc.narg(external_tag_id)::text)))
  AND (sqlc.narg(question_id)::text IS NULL OR (answers ? sqlc.narg(question_id)::text AND (
    sqlc.narg(answer)::text IS NULL
    OR answers->>sqlc.narg(question_id)::text = sqlc.narg(answer)::text
    OR answers->sqlc.narg(question_id)::text @> to_jsonb(sqlc.narg(answer)::text))))
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: HasAnswered :one
SELECT EXISTS (SELECT 1 FROM responses WHERE form_id = @form_id AND person = @person AND topic = @topic);

-- name: GetMyResponse :one
-- By its ID, or the newest one of whoever is asking.
SELECT * FROM responses
WHERE form_id = @form_id
  AND (id = sqlc.narg(id)::uuid OR sqlc.narg(id)::uuid IS NULL AND person = sqlc.narg(person)::text AND topic = @topic)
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

-- name: LockResponse :one
-- So what a correction says was there before is what it replaced.
SELECT * FROM responses
WHERE id = @id
FOR UPDATE;

-- name: CorrectAnswers :one
UPDATE responses
SET answers      = @answers,
    corrected_at = now()
WHERE id = @id
RETURNING *;

-- name: AddCorrection :exec
INSERT INTO corrections (response_id, corrected_by, before)
VALUES (@response_id, @corrected_by, @before);

-- name: ListCorrections :many
SELECT * FROM corrections
WHERE response_id = @response_id
ORDER BY id DESC;

-- name: DeleteResponse :exec
DELETE FROM responses
WHERE id = @id;
