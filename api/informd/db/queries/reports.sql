-- name: CreateReport :one
INSERT INTO reports (form_id, reason, details, email)
VALUES (@form_id, @reason, @details, @email)
RETURNING *;

-- name: CountReportsToday :one
SELECT count(*) FROM reports
WHERE form_id = @form_id AND created_at > now() - interval '1 day';

-- name: ListReports :many
SELECT * FROM reports
WHERE (sqlc.narg(form_id)::uuid IS NULL OR form_id = sqlc.narg(form_id)::uuid)
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: SetFormBlock :one
-- @not_found ErrFormNotFound
UPDATE forms
SET blocked_at     = CASE WHEN sqlc.narg(reason)::text IS NULL THEN NULL ELSE COALESCE(blocked_at, now()) END,
    blocked_reason = sqlc.narg(reason)::text
WHERE id = @id
RETURNING *;

-- name: GetReport :one
-- @not_found ErrReportNotFound
SELECT * FROM reports
WHERE id = @id;
