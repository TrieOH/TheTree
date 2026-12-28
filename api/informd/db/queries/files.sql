-- @not_found ErrFileNotFound

-- name: CreateFile :one
INSERT INTO files (id, form_id, question_id, key, name, content_type, size)
VALUES (@id, @form_id, @question_id, @key, @name, @content_type, @size)
RETURNING *;

-- name: GetFile :one
SELECT * FROM files
WHERE id = @id;

-- name: ListFilesByIDs :many
SELECT * FROM files
WHERE id = ANY(@ids::uuid[]);

-- name: SizeOfFormFiles :one
SELECT COALESCE(sum(size), 0)::bigint FROM files
WHERE form_id = @form_id;

-- name: AttachFiles :exec
-- A file belongs to the first response it was sent with.
UPDATE files SET response_id = @response_id
WHERE id = ANY(@ids::uuid[]) AND response_id IS NULL;

-- name: ListUnusedFiles :many
-- Uploads nobody sent, and files whose response or form is gone.
SELECT * FROM files
WHERE response_id IS NULL
  AND created_at < now() - interval '1 day'
ORDER BY created_at
LIMIT 500;

-- name: DeleteFile :exec
DELETE FROM files
WHERE id = @id AND response_id IS NULL;
