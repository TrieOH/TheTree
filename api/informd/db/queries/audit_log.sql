-- name: AppendAuditEntry :exec
-- An entry carries everything it is inside of now: a form's group, namespace
-- and organization. The same
-- entry again does nothing, so a job can repeat a write that did land.
INSERT INTO audit_log (id, occurred_at, action, important, failed, actor_kind, actor_id, key_name, claimed_user, ip, target_id, form_id, group_id, namespace_id, organization_id, before, after)
VALUES (@id, @occurred_at, @action, @important, @failed, @actor_kind, @actor_id, @key_name, @claimed_user, @ip, @target_id, sqlc.narg(form_id)::uuid,
    COALESCE(sqlc.narg(group_id)::uuid, (SELECT f.group_id FROM forms f WHERE f.id = sqlc.narg(form_id)::uuid)),
    COALESCE(sqlc.narg(namespace_id)::uuid, (SELECT f.namespace_id FROM forms f WHERE f.id = sqlc.narg(form_id)::uuid)),
    COALESCE(sqlc.narg(organization_id)::uuid, (SELECT n.organization_id FROM namespaces n
        WHERE n.id = COALESCE(sqlc.narg(namespace_id)::uuid, (SELECT f.namespace_id FROM forms f WHERE f.id = sqlc.narg(form_id)::uuid)))), @before, @after)
ON CONFLICT (id) DO NOTHING;

-- name: ListAuditEntries :many
-- @returns models.AuditEntry
-- Whoever asks names one scope: a form, a group, a namespace or an
-- organization with all that is in it, or what one person did.
SELECT * FROM audit_log
WHERE (form_id = sqlc.narg(form_id)::uuid
    OR group_id = sqlc.narg(group_id)::uuid
    OR namespace_id = sqlc.narg(namespace_id)::uuid
    OR organization_id = sqlc.narg(organization_id)::uuid
    OR actor_id = sqlc.narg(actor_id)::uuid)
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
  AND (sqlc.narg(target_id)::uuid IS NULL OR target_id = sqlc.narg(target_id)::uuid)
  AND (sqlc.narg(since)::timestamptz IS NULL OR occurred_at >= sqlc.narg(since)::timestamptz)
  AND (sqlc.narg(until)::timestamptz IS NULL OR occurred_at < sqlc.narg(until)::timestamptz)
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: DeleteExpiredAuditEntries :exec
DELETE FROM audit_log
WHERE (important AND occurred_at < now() - interval '5 years')
   OR (NOT important AND occurred_at < now() - interval '6 months');
