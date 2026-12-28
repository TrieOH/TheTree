-- Each query is about one place: only one of its four IDs is set.

-- name: ListRolesAt :many
-- @returns row
-- A person's roles in a place and in everything around it, and if any of it
-- was deleted. A plain member of
-- an organization sees the organization, and not what is in it.
WITH place AS (
    SELECT f.id AS form_id, f.group_id, f.namespace_id, n.organization_id,
        (f.deleted_at IS NOT NULL OR g.deleted_at IS NOT NULL OR n.deleted_at IS NOT NULL OR o.deleted_at IS NOT NULL) AS deleted
    FROM forms f LEFT JOIN groups g ON g.id = f.group_id LEFT JOIN namespaces n ON n.id = f.namespace_id LEFT JOIN organizations o ON o.id = n.organization_id
    WHERE f.id = sqlc.narg(form_id)::uuid
    UNION ALL
    SELECT NULL, g.id, g.namespace_id, n.organization_id, (g.deleted_at IS NOT NULL OR n.deleted_at IS NOT NULL OR o.deleted_at IS NOT NULL)
    FROM groups g JOIN namespaces n ON n.id = g.namespace_id LEFT JOIN organizations o ON o.id = n.organization_id
    WHERE g.id = sqlc.narg(group_id)::uuid
    UNION ALL
    SELECT NULL, NULL, n.id, n.organization_id, (n.deleted_at IS NOT NULL OR o.deleted_at IS NOT NULL)
    FROM namespaces n LEFT JOIN organizations o ON o.id = n.organization_id
    WHERE n.id = sqlc.narg(namespace_id)::uuid
    UNION ALL
    SELECT NULL, NULL, NULL, o.id, o.deleted_at IS NOT NULL FROM organizations o
    WHERE o.id = sqlc.narg(organization_id)::uuid
)
SELECT m.role, p.deleted::bool AS deleted FROM place p
JOIN members m ON m.form_id = p.form_id
    OR m.group_id = p.group_id
    OR m.namespace_id = p.namespace_id
    OR (m.organization_id = p.organization_id AND (m.role <> 'member' OR p.namespace_id IS NULL))
WHERE m.user_id = @user_id;

-- name: AddMember :exec
-- Someone who is already there keeps the role they have.
INSERT INTO members (organization_id, namespace_id, group_id, form_id, user_id, role, added_by)
VALUES (@organization_id, @namespace_id, @group_id, @form_id, @user_id, @role, @added_by)
ON CONFLICT DO NOTHING;

-- name: GetMember :one
-- @not_found ErrNotAMember
SELECT * FROM members
WHERE (organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
    OR group_id = sqlc.narg(group_id)::uuid OR form_id = sqlc.narg(form_id)::uuid)
  AND user_id = @user_id;

-- name: ListMembersAt :many
SELECT * FROM members
WHERE organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
   OR group_id = sqlc.narg(group_id)::uuid OR form_id = sqlc.narg(form_id)::uuid
ORDER BY added_at, user_id;

-- name: UpdateMemberRole :one
-- @not_found ErrNotAMember
UPDATE members SET role = @role
WHERE (organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
    OR group_id = sqlc.narg(group_id)::uuid OR form_id = sqlc.narg(form_id)::uuid)
  AND user_id = @user_id
RETURNING *;

-- name: DeleteMember :exec
DELETE FROM members
WHERE (organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
    OR group_id = sqlc.narg(group_id)::uuid OR form_id = sqlc.narg(form_id)::uuid)
  AND user_id = @user_id;

-- name: ListMyMemberships :many
-- @returns models.Membership
SELECT m.organization_id, m.namespace_id, m.group_id, m.form_id, m.role, m.added_at,
    COALESCE(o.name, n.name, g.name, f.name)::text AS name
FROM members m
LEFT JOIN organizations o ON o.id = m.organization_id
LEFT JOIN namespaces n ON n.id = m.namespace_id
LEFT JOIN groups g ON g.id = m.group_id
LEFT JOIN forms f ON f.id = m.form_id
WHERE m.user_id = @user_id
  AND COALESCE(o.deleted_at, n.deleted_at, g.deleted_at, f.deleted_at) IS NULL
ORDER BY m.added_at DESC, 7;
