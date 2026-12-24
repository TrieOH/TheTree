-- name: InsertAuditEntry :exec
-- An entry about a project carries the organization the project is in now,
-- unless the caller names one. The same entry again is a no-op, so the
-- fallback job can repeat a write that did land.
INSERT INTO audit_log (
    id, occurred_at, action, important, outcome, actor_kind, actor_id, api_key_id,
    target_type, target_id, project_id, organization_id, ip, user_agent, before, after
)
VALUES (
    @id, @occurred_at, @action, @important, @outcome, @actor_kind, @actor_id, @api_key_id,
    @target_type, @target_id, sqlc.narg('project_id')::uuid,
    COALESCE(
        sqlc.narg('organization_id')::uuid,
        (SELECT p.organization_id FROM projects p WHERE p.id = sqlc.narg('project_id')::uuid)
    ),
    @ip, @user_agent, @before, @after
)
ON CONFLICT (id) DO NOTHING;

-- name: ListPlatformAuditEntries :many
-- @returns models.AuditEntry
SELECT *
FROM audit_log
WHERE (@include_routine::boolean OR important)
  AND (sqlc.narg('project_id')::uuid IS NULL OR project_id = sqlc.narg('project_id')::uuid)
  AND (sqlc.narg('organization_id')::uuid IS NULL
       OR organization_id = sqlc.narg('organization_id')::uuid
       OR project_id IN (SELECT p.id FROM projects p WHERE p.organization_id = sqlc.narg('organization_id')::uuid))
  AND (sqlc.narg('user_id')::uuid IS NULL
       OR actor_id = sqlc.narg('user_id')::uuid
       OR (target_type = 'user' AND target_id = sqlc.narg('user_id')::uuid))
  AND (sqlc.narg('cursor')::uuid IS NULL OR id < sqlc.narg('cursor')::uuid)
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action')::text)
  AND (sqlc.narg('actor_id')::uuid IS NULL OR actor_id = sqlc.narg('actor_id')::uuid)
  AND (sqlc.narg('target_id')::uuid IS NULL OR target_id = sqlc.narg('target_id')::uuid)
  AND (sqlc.narg('since')::timestamptz IS NULL OR occurred_at >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('until')::timestamptz IS NULL OR occurred_at < sqlc.narg('until')::timestamptz)
ORDER BY id DESC
LIMIT @lim::int;

-- name: ListOrganizationAuditEntries :many
-- @returns models.AuditEntry
-- The organization's own entries, those its projects wrote while in it, and
-- everything about the projects in it now.
SELECT *
FROM audit_log
WHERE (organization_id = @organization_id::uuid
       OR project_id IN (SELECT p.id FROM projects p WHERE p.organization_id = @organization_id::uuid))
  AND (sqlc.narg('cursor')::uuid IS NULL OR id < sqlc.narg('cursor')::uuid)
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action')::text)
  AND (sqlc.narg('actor_id')::uuid IS NULL OR actor_id = sqlc.narg('actor_id')::uuid)
  AND (sqlc.narg('target_id')::uuid IS NULL OR target_id = sqlc.narg('target_id')::uuid)
  AND (sqlc.narg('since')::timestamptz IS NULL OR occurred_at >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('until')::timestamptz IS NULL OR occurred_at < sqlc.narg('until')::timestamptz)
ORDER BY id DESC
LIMIT @lim::int;

-- name: ListProjectAuditEntries :many
-- @returns models.AuditEntry
SELECT *
FROM audit_log
WHERE project_id = @project_id::uuid
  AND (sqlc.narg('cursor')::uuid IS NULL OR id < sqlc.narg('cursor')::uuid)
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action')::text)
  AND (sqlc.narg('actor_id')::uuid IS NULL OR actor_id = sqlc.narg('actor_id')::uuid)
  AND (sqlc.narg('target_id')::uuid IS NULL OR target_id = sqlc.narg('target_id')::uuid)
  AND (sqlc.narg('since')::timestamptz IS NULL OR occurred_at >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('until')::timestamptz IS NULL OR occurred_at < sqlc.narg('until')::timestamptz)
ORDER BY id DESC
LIMIT @lim::int;

-- name: ListUserAuditEntries :many
-- @returns models.AuditEntry
-- What the user did, and what happened to their account with no known actor
-- behind it (a failed login, the system). Never what somebody else did to
-- them: that would show the other person's IP and id.
SELECT *
FROM audit_log
WHERE (actor_id = @user_id::uuid
       OR (actor_id IS NULL AND target_type = 'user' AND target_id = @user_id::uuid))
  AND (sqlc.narg('cursor')::uuid IS NULL OR id < sqlc.narg('cursor')::uuid)
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action')::text)
  AND (sqlc.narg('actor_id')::uuid IS NULL OR actor_id = sqlc.narg('actor_id')::uuid)
  AND (sqlc.narg('target_id')::uuid IS NULL OR target_id = sqlc.narg('target_id')::uuid)
  AND (sqlc.narg('since')::timestamptz IS NULL OR occurred_at >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('until')::timestamptz IS NULL OR occurred_at < sqlc.narg('until')::timestamptz)
ORDER BY id DESC
LIMIT @lim::int;

-- name: ExportUserAuditEntries :many
-- @returns models.AuditEntry
-- Every entry ListUserAuditEntries would page through.
SELECT *
FROM audit_log
WHERE (actor_id = @user_id::uuid
       OR (actor_id IS NULL AND target_type = 'user' AND target_id = @user_id::uuid))
ORDER BY id DESC;

-- name: DeleteExpiredAuditEntries :execrows
DELETE FROM audit_log
WHERE (important AND occurred_at < @important_before::timestamptz)
   OR (NOT important AND occurred_at < @routine_before::timestamptz);
