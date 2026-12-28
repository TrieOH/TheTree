-- Each query is about one place: only one of its four IDs is set. from and
-- becomes are when it was deleted, before and after: null is not deleted.

-- name: SetOrganizationsDeleted :exec
UPDATE organizations SET deleted_at = sqlc.narg(becomes)::timestamptz
WHERE id = sqlc.narg(organization_id)::uuid
  AND deleted_at IS NOT DISTINCT FROM sqlc.narg(was)::timestamptz;

-- name: SetNamespacesDeleted :exec
UPDATE namespaces SET deleted_at = sqlc.narg(becomes)::timestamptz
WHERE (id = sqlc.narg(namespace_id)::uuid OR organization_id = sqlc.narg(organization_id)::uuid)
  AND deleted_at IS NOT DISTINCT FROM sqlc.narg(was)::timestamptz;

-- name: SetGroupsDeleted :exec
UPDATE groups g SET deleted_at = sqlc.narg(becomes)::timestamptz
FROM namespaces n
WHERE n.id = g.namespace_id
  AND (g.id = sqlc.narg(group_id)::uuid OR n.id = sqlc.narg(namespace_id)::uuid OR n.organization_id = sqlc.narg(organization_id)::uuid)
  AND g.deleted_at IS NOT DISTINCT FROM sqlc.narg(was)::timestamptz;

-- name: SetFormsDeleted :exec
UPDATE forms SET deleted_at = sqlc.narg(becomes)::timestamptz
WHERE (id = sqlc.narg(form_id)::uuid OR group_id = sqlc.narg(group_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
    OR namespace_id IN (SELECT n.id FROM namespaces n WHERE n.organization_id = sqlc.narg(organization_id)::uuid))
  AND deleted_at IS NOT DISTINCT FROM sqlc.narg(was)::timestamptz;

-- name: GetDeletable :one
-- @returns models.Deletable
-- @not_found ErrFormNotFound
-- What it's called, when it was deleted, and if what it's in was too.
SELECT f.name, f.deleted_at, (g.deleted_at IS NOT NULL OR n.deleted_at IS NOT NULL OR o.deleted_at IS NOT NULL)::bool AS inside_deleted
FROM forms f LEFT JOIN groups g ON g.id = f.group_id LEFT JOIN namespaces n ON n.id = f.namespace_id LEFT JOIN organizations o ON o.id = n.organization_id
WHERE f.id = sqlc.narg(form_id)::uuid
UNION ALL
SELECT g.name, g.deleted_at, (n.deleted_at IS NOT NULL OR o.deleted_at IS NOT NULL)::bool
FROM groups g JOIN namespaces n ON n.id = g.namespace_id LEFT JOIN organizations o ON o.id = n.organization_id
WHERE g.id = sqlc.narg(group_id)::uuid
UNION ALL
SELECT n.name, n.deleted_at, (o.deleted_at IS NOT NULL)::bool
FROM namespaces n LEFT JOIN organizations o ON o.id = n.organization_id
WHERE n.id = sqlc.narg(namespace_id)::uuid
UNION ALL
SELECT o.name, o.deleted_at, false FROM organizations o
WHERE o.id = sqlc.narg(organization_id)::uuid;

-- name: CountContents :one
-- @returns models.Deletion
WITH inside AS (
    SELECT f.id FROM forms f LEFT JOIN namespaces n ON n.id = f.namespace_id
    WHERE f.id = sqlc.narg(form_id)::uuid OR f.group_id = sqlc.narg(group_id)::uuid OR f.namespace_id = sqlc.narg(namespace_id)::uuid
       OR n.organization_id = sqlc.narg(organization_id)::uuid
)
SELECT
    (SELECT count(*) FROM namespaces n WHERE n.organization_id = sqlc.narg(organization_id)::uuid OR n.id = sqlc.narg(namespace_id)::uuid) AS namespaces,
    (SELECT count(*) FROM groups g JOIN namespaces n ON n.id = g.namespace_id WHERE g.id = sqlc.narg(group_id)::uuid
        OR n.id = sqlc.narg(namespace_id)::uuid OR n.organization_id = sqlc.narg(organization_id)::uuid) AS groups,
    (SELECT count(*) FROM inside) AS forms,
    (SELECT count(*) FROM responses r WHERE r.form_id IN (SELECT id FROM inside)) AS responses,
    (SELECT count(*) FROM files s WHERE s.form_id IN (SELECT id FROM inside)) AS files,
    now()::timestamptz AS erased_at;

-- name: ListDeletedOf :many
-- @returns models.DeletedThing
-- What someone can restore. What was deleted together shows once, as the
-- outermost.
SELECT 'organization'::text AS kind, o.id, o.name, o.deleted_at::timestamptz AS deleted_at
FROM organizations o
WHERE o.deleted_at > now() - interval '30 days'
  AND EXISTS (SELECT 1 FROM members m WHERE m.user_id = @user_id AND m.role = 'owner' AND m.organization_id = o.id)
UNION ALL
SELECT 'namespace', n.id, n.name, n.deleted_at
FROM namespaces n LEFT JOIN organizations o ON o.id = n.organization_id
WHERE n.deleted_at > now() - interval '30 days' AND o.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM members m WHERE m.user_id = @user_id AND m.role = 'owner' AND (m.namespace_id = n.id OR m.organization_id = o.id))
UNION ALL
SELECT 'group', g.id, g.name, g.deleted_at
FROM groups g JOIN namespaces n ON n.id = g.namespace_id
WHERE g.deleted_at > now() - interval '30 days' AND n.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM members m WHERE m.user_id = @user_id AND m.role IN ('admin', 'owner')
    AND (m.group_id = g.id OR m.namespace_id = n.id OR m.organization_id = n.organization_id))
UNION ALL
SELECT 'form', f.id, f.name, f.deleted_at
FROM forms f LEFT JOIN groups g ON g.id = f.group_id LEFT JOIN namespaces n ON n.id = f.namespace_id
WHERE f.deleted_at > now() - interval '30 days' AND g.deleted_at IS NULL AND n.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM members m WHERE m.user_id = @user_id
    AND (m.role = 'owner' OR (m.role = 'admin' AND f.namespace_id IS NOT NULL))
    AND (m.form_id = f.id OR m.group_id = f.group_id OR m.namespace_id = f.namespace_id OR m.organization_id = n.organization_id))
ORDER BY 4 DESC, 2;

-- name: ForgetErased :exec
-- What people were told about what is about to be erased.
DELETE FROM notifications
WHERE reference_id IN (SELECT id FROM forms WHERE deleted_at < now() - interval '30 days'
    UNION ALL SELECT id FROM groups WHERE deleted_at < now() - interval '30 days'
    UNION ALL SELECT id FROM namespaces WHERE deleted_at < now() - interval '30 days'
    UNION ALL SELECT id FROM organizations WHERE deleted_at < now() - interval '30 days');

-- name: EraseForms :exec
-- With all that is theirs. Their files are left to the job that empties the
-- storage. Also the ones in something that goes next.
DELETE FROM forms f
WHERE f.deleted_at < now() - interval '30 days'
   OR f.group_id IN (SELECT g.id FROM groups g WHERE g.deleted_at < now() - interval '30 days')
   OR f.namespace_id IN (SELECT n.id FROM namespaces n LEFT JOIN organizations o ON o.id = n.organization_id
        WHERE n.deleted_at < now() - interval '30 days' OR o.deleted_at < now() - interval '30 days');

-- name: EraseGroups :exec
DELETE FROM groups
WHERE deleted_at < now() - interval '30 days';

-- name: EraseNamespaces :exec
DELETE FROM namespaces
WHERE deleted_at < now() - interval '30 days';

-- name: EraseOrganizations :exec
DELETE FROM organizations
WHERE deleted_at < now() - interval '30 days';
