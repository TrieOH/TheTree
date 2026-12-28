-- @not_found ErrVersionNotFound

-- name: CreateFormVersion :exec
INSERT INTO form_versions (form_id, number, definition, published_by)
VALUES (@form_id, @number, @definition, @published_by);

-- name: GetFormVersion :one
SELECT * FROM form_versions
WHERE form_id = @form_id
  AND number = @number;

-- name: ListFormVersions :many
SELECT * FROM form_versions
WHERE form_id = @form_id
ORDER BY number DESC;

-- name: ListFormVersionSummaries :many
-- @returns models.FormVersionSummary
SELECT number, published_by, published_at FROM form_versions
WHERE form_id = @form_id
ORDER BY number DESC;
