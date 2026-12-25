-- @not_found ErrNotificationNotFound

-- name: CreateNotification :one
INSERT INTO notifications (actor_id, kind, category, payload, reference_id)
VALUES (@actor_id, @kind, @category, @payload, @reference_id)
RETURNING *;

-- name: ListNotificationsForActor :many
SELECT *
FROM notifications
WHERE actor_id = @actor_id
  AND (NOT @unread_only::boolean OR read_at IS NULL)
  AND (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind')::text)
ORDER BY created_at DESC, id DESC
LIMIT @lim::int OFFSET @off::int;

-- name: CountUnreadNotificationsForActor :one
SELECT COUNT(*)::int
FROM notifications
WHERE actor_id = @actor_id
  AND read_at IS NULL;

-- name: MarkNotificationRead :one
UPDATE notifications
SET read_at = COALESCE(read_at, NOW())
WHERE id = @id
  AND actor_id = @actor_id
RETURNING *;

-- name: MarkAllNotificationsRead :exec
UPDATE notifications
SET read_at = NOW()
WHERE actor_id = @actor_id
  AND read_at IS NULL;

-- name: ResolveNotificationsByReference :exec
UPDATE notifications
SET payload = jsonb_set(payload, '{status}', to_jsonb(@status::text)),
    read_at = COALESCE(read_at, NOW())
WHERE kind = @kind
  AND reference_id = @reference_id;

-- name: NotificationExistsForActorAndReference :one
SELECT EXISTS (
    SELECT 1
    FROM notifications
    WHERE actor_id = @actor_id
      AND kind = @kind
      AND reference_id = @reference_id
) AS exists;
