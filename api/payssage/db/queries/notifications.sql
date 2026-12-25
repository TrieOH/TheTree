-- @not_found ErrNotificationNotFound

-- name: CreateNotification :one
-- @optional
-- No row when they were told already.
INSERT INTO notifications (actor_id, kind, reference_id, details, occasion)
VALUES (@actor_id, @kind, @reference_id, @details, @occasion)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetNotification :one
SELECT * FROM notifications WHERE id = @id;

-- name: ListNotifications :many
SELECT * FROM notifications
WHERE actor_id = @actor_id
  AND (NOT @unread_only::boolean OR read_at IS NULL)
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: CountUnreadNotifications :one
SELECT count(*) FROM notifications WHERE actor_id = @actor_id AND read_at IS NULL;

-- name: ReadNotifications :execrows
-- One of them, or all.
UPDATE notifications
SET read_at = COALESCE(read_at, now())
WHERE actor_id = @actor_id
  AND (sqlc.narg(id)::uuid IS NULL OR id = sqlc.narg(id)::uuid);

-- name: ListWalletNotified :many
-- The wallet's owner, and its organization's owner and admins if they hear too.
SELECT owner_id AS actor_id FROM wallets WHERE wallets.id = @wallet_id
UNION
SELECT om.member_id FROM wallets w
JOIN org_members om ON om.organization_id = w.organization_id
WHERE w.id = @wallet_id AND w.notify = 'admins' AND om.role IN ('owner', 'admin');

-- name: SellerRefundRate :one
-- @returns models.RefundRate
-- The last 30 days of the seller who got a payment.
SELECT i.seller_id, count(*) AS paid, count(*) FILTER (WHERE i.refunded_cents > 0) AS refunded
FROM intents i
JOIN intents this ON this.seller_id = i.seller_id AND this.sandbox = i.sandbox
WHERE this.id = @intent_id
  AND i.status IN ('succeeded', 'refunded', 'charged_back')
  AND i.created_at > now() - interval '30 days'
GROUP BY i.seller_id;
