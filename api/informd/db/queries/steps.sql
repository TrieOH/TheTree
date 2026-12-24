-- @not_found ErrStepNotFound

-- name: CreateStep :one
INSERT INTO steps (form_id, title, description, position_hint)
VALUES (@form_id, @title, @description, @position_hint)
    RETURNING *;

-- name: GetStepInForm :one
SELECT * FROM steps
WHERE id = @id
  AND form_id = @form_id;

-- name: ListStepsByFormID :many
SELECT * FROM steps
WHERE form_id = $1
ORDER BY position_hint ASC;

-- name: BulkEditSteps :batchexec
-- @item id
UPDATE steps
SET title = @title,
    description = @description,
    position_hint = @position_hint
WHERE id = @id
  AND form_id = @form_id;