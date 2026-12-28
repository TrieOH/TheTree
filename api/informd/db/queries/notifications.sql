-- @not_found ErrNotificationNotFound

-- name: CreateNotification :one
-- @optional
-- Nothing comes back when they were told already.
INSERT INTO notifications (user_id, kind, reference_id, details, occasion)
VALUES (@user_id, @kind, @reference_id, @details, @occasion)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetNotification :one
SELECT * FROM notifications
WHERE id = @id;

-- name: ListNotifications :many
SELECT * FROM notifications
WHERE user_id = @user_id
  AND (NOT @unread_only::boolean OR read_at IS NULL)
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: CountUnreadNotifications :one
SELECT count(*) FROM notifications
WHERE user_id = @user_id AND read_at IS NULL;

-- name: ReadNotification :execrows
-- @not_found ErrNotificationNotFound
UPDATE notifications
SET read_at = COALESCE(read_at, now())
WHERE user_id = @user_id AND id = @id;

-- name: ReadAllNotifications :exec
UPDATE notifications
SET read_at = now()
WHERE user_id = @user_id AND read_at IS NULL;

-- name: DeleteOldNotifications :exec
DELETE FROM notifications
WHERE created_at < now() - interval '1 year';

-- name: ListAdminsNear :many
-- @returns row
-- The admins of a place. When it has none of its own, those of what it's in.
WITH place AS (
    SELECT f.id AS form_id, f.group_id, f.namespace_id, n.organization_id
    FROM forms f LEFT JOIN namespaces n ON n.id = f.namespace_id
    WHERE f.id = sqlc.narg(form_id)::uuid
    UNION ALL
    SELECT NULL, g.id, g.namespace_id, n.organization_id
    FROM groups g JOIN namespaces n ON n.id = g.namespace_id
    WHERE g.id = sqlc.narg(group_id)::uuid
    UNION ALL
    SELECT NULL, NULL, n.id, n.organization_id FROM namespaces n
    WHERE n.id = sqlc.narg(namespace_id)::uuid
    UNION ALL
    SELECT NULL, NULL, NULL, o.id FROM organizations o
    WHERE o.id = sqlc.narg(organization_id)::uuid
), admins AS (
    SELECT m.user_id, num_nonnulls(m.form_id) * 4 + num_nonnulls(m.group_id) * 3 + num_nonnulls(m.namespace_id) * 2 AS near
    FROM place p
    JOIN members m ON m.form_id = p.form_id OR m.group_id = p.group_id OR m.namespace_id = p.namespace_id OR m.organization_id = p.organization_id
    WHERE m.role IN ('admin', 'owner')
)
SELECT user_id FROM admins
WHERE near = (SELECT max(near) FROM admins)
ORDER BY user_id;

-- name: FollowForm :exec
INSERT INTO form_followers (form_id, user_id)
VALUES (@form_id, @user_id)
ON CONFLICT DO NOTHING;

-- name: UnfollowForm :exec
DELETE FROM form_followers
WHERE form_id = @form_id AND user_id = @user_id;

-- name: ListFollowedForms :many
-- @returns row
SELECT form_id FROM form_followers
WHERE user_id = @user_id
ORDER BY form_id;

-- name: ListNewResponses :many
-- @returns models.NewResponses
-- How many each followed form got in a day.
SELECT ff.user_id, f.id AS form_id, f.name AS title, r.count
FROM (
    SELECT form_id, count(*)::int AS count FROM responses
    WHERE finished_at >= @since AND finished_at < @until
    GROUP BY form_id
) r
JOIN form_followers ff ON ff.form_id = r.form_id
JOIN forms f ON f.id = r.form_id AND f.deleted_at IS NULL;
