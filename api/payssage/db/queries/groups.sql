-- @not_found ErrGroupNotFound

-- name: SaveGroup :exec
-- Leaves the row alone when nothing changes, so payments of the same group
-- don't wait for each other.
INSERT INTO groups (wallet_id, id, label)
VALUES (@wallet_id, @id, COALESCE(sqlc.narg(label)::text, ''))
ON CONFLICT (wallet_id, id) DO UPDATE SET label = sqlc.narg(label)::text
WHERE sqlc.narg(label)::text IS NOT NULL AND groups.label <> sqlc.narg(label)::text;

-- name: GetGroup :one
SELECT * FROM groups WHERE wallet_id = @wallet_id AND id = @id;

-- name: ListGroups :many
SELECT * FROM groups WHERE wallet_id = @wallet_id ORDER BY created_at DESC, id;

-- name: GroupTotals :many
-- @returns models.Totals
SELECT currency,
    count(*) FILTER (WHERE NOT donation) AS sales,
    COALESCE(sum(amount_cents) FILTER (WHERE NOT donation), 0)::bigint AS sales_cents,
    count(*) FILTER (WHERE donation) AS donations,
    COALESCE(sum(amount_cents) FILTER (WHERE donation), 0)::bigint AS donations_cents,
    COALESCE(sum(refunded_cents), 0)::bigint AS refunded_cents,
    COALESCE(sum(amount_cents - refunded_cents) FILTER (WHERE status = 'charged_back'), 0)::bigint AS charged_back_cents,
    COALESCE(sum(fee_received_cents - fee_refunded_cents), 0)::bigint AS fee_cents
FROM intents
WHERE wallet_id = @wallet_id
  AND group_id = @group_id::text
  AND sandbox = @sandbox
  AND status IN ('succeeded', 'refunded', 'charged_back')
GROUP BY currency
ORDER BY currency;
