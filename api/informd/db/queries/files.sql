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
-- Uploads nobody sent or saved to send later, and files whose response or form is gone.
SELECT * FROM files
WHERE response_id IS NULL
  AND created_at < now() - interval '1 day'
  AND id::text NOT IN (SELECT jsonb_path_query(u.answers, 'lax $.*[*]') #>> '{}' FROM unfinished u)
ORDER BY created_at
LIMIT 500;

-- name: DeleteFile :exec
DELETE FROM files
WHERE id = @id AND response_id IS NULL;

-- name: CreateImage :exec
INSERT INTO images (id, key, content_type, size)
VALUES (@id, @key, @content_type, @size);

-- name: ListImagesByIDs :many
-- @returns row
SELECT id, key FROM images
WHERE id = ANY(@ids::uuid[]);

-- name: ListUnusedImages :many
-- @returns row
SELECT i.id, i.key FROM images i
WHERE i.created_at < now() - interval '1 day'
  AND i.id::text NOT IN (
    SELECT jsonb_path_query(f.draft, '$.pages[*].questions[*].image.id') #>> '{}' FROM forms f
    UNION
    SELECT jsonb_path_query(v.definition, '$.pages[*].questions[*].image.id') #>> '{}' FROM form_versions v
  )
LIMIT 500;

-- name: DeleteImage :exec
DELETE FROM images
WHERE id = @id;

-- name: DetachFiles :exec
-- What a response had and doesn't any more. The daily job deletes it.
UPDATE files SET response_id = NULL
WHERE response_id = @response_id AND id <> ALL(@kept::uuid[]);

-- name: ListFilesOfResponses :many
SELECT * FROM files
WHERE response_id = ANY(@response_ids::uuid[]);
