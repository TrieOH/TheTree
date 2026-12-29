-- name: FindReportedProject :one
-- @optional
-- The project whose verified domain is the website, or the closest one above
-- it. @domains are the website's host and its parents.
SELECT id
FROM projects
WHERE domain = ANY(@domains::text[])
  AND domain_verified_at IS NOT NULL
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
ORDER BY char_length(domain) DESC
LIMIT 1;

-- name: CreateProjectReport :exec
INSERT INTO project_reports (id, project_id, website, reason, details, contact_email)
VALUES (@id, @project_id, @website, @reason, @details, @contact_email);

-- name: GetProjectReport :one
-- @not_found ErrReportNotFound
-- @returns models.Report
SELECT r.*, p.name AS project_name
FROM project_reports r
LEFT JOIN projects p ON p.id = r.project_id
WHERE r.id = @id;

-- name: ListProjectReports :many
-- @returns models.Report
SELECT r.*, p.name AS project_name
FROM project_reports r
LEFT JOIN projects p ON p.id = r.project_id
WHERE (sqlc.narg('status')::text IS NULL OR r.status = sqlc.narg('status')::text)
  AND (sqlc.narg('reason')::text IS NULL OR r.reason = sqlc.narg('reason')::text)
  AND (sqlc.narg('project_id')::uuid IS NULL OR r.project_id = sqlc.narg('project_id')::uuid)
  AND (sqlc.narg('cursor')::uuid IS NULL OR r.id < sqlc.narg('cursor')::uuid)
ORDER BY r.id DESC
LIMIT @lim::int;

-- name: HandleProjectReport :execrows
-- @not_found ErrReportNotFound
UPDATE project_reports
SET status     = @status,
    note       = CASE WHEN @set_note::bool THEN COALESCE(sqlc.narg('note'), '') ELSE note END,
    handled_by = @handled_by,
    handled_at = NOW()
WHERE id = @id;

-- name: NotifyPlatformAdmins :execrows
INSERT INTO notifications (actor_id, kind, category, payload, reference_id)
SELECT h.id, @kind::text, @category::text, @payload::jsonb, @reference_id::uuid
FROM active_humans h
JOIN platform_roles r ON r.actor_id = h.id AND r.role IN ('admin', 'super_admin')
WHERE h.project_id IS NULL;

-- name: DeleteOldProjectReports :execrows
-- The report goes whole: its text, the reporter's email and the note.
DELETE FROM project_reports
WHERE created_at < @before::timestamptz;
