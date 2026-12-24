-- name: ExportPayments :many
-- A page of a wallet's payments on one side, the oldest first.
SELECT * FROM intents i
WHERE i.wallet_id = @wallet_id
  AND i.sandbox = @sandbox
  AND (sqlc.narg(group_id)::text IS NULL OR i.group_id = sqlc.narg(group_id)::text)
  AND (sqlc.narg(since)::timestamptz IS NULL OR i.created_at >= sqlc.narg(since)::timestamptz)
  AND (sqlc.narg(until)::timestamptz IS NULL OR i.created_at < sqlc.narg(until)::timestamptz)
  AND i.id > @after::uuid
ORDER BY i.id
LIMIT sqlc.arg(max_rows)::int;

-- name: ReportSellers :many
-- @returns models.SellerReport
-- What each seller was paid, per currency. The provider tells its net some
-- time after the payment, so the ones without it are counted apart.
SELECT i.seller_id, i.currency,
    count(*) FILTER (WHERE NOT i.donation) AS sales,
    COALESCE(sum(i.amount_cents) FILTER (WHERE NOT i.donation), 0)::bigint AS sales_cents,
    count(*) FILTER (WHERE i.donation) AS donations,
    COALESCE(sum(i.amount_cents) FILTER (WHERE i.donation), 0)::bigint AS donations_cents,
    COALESCE(sum(i.refunded_cents), 0)::bigint AS refunded_cents,
    COALESCE(sum(i.amount_cents - i.refunded_cents) FILTER (WHERE i.status = 'charged_back'), 0)::bigint AS charged_back_cents,
    COALESCE(sum(i.fee_received_cents - i.fee_refunded_cents), 0)::bigint AS fee_cents,
    COALESCE(sum(i.amount_cents - n.net_cents - COALESCE(i.fee_received_cents, 0)), 0)::bigint AS provider_fee_cents,
    COALESCE(sum(n.net_cents - (i.refunded_cents - i.fee_refunded_cents)
        - CASE WHEN i.status = 'charged_back' THEN i.amount_cents - i.refunded_cents ELSE 0 END), 0)::bigint AS net_cents,
    COALESCE(sum(n.net_cents) FILTER (WHERE n.released_at > now() AND i.status = 'succeeded'), 0)::bigint AS to_release_cents,
    count(*) FILTER (WHERE n.net_cents IS NULL) AS net_unknown,
    count(*) FILTER (WHERE i.refunded_cents > 0) AS refunded_payments,
    count(*) FILTER (WHERE EXISTS (SELECT FROM disputes d WHERE d.intent_id = i.id)) AS disputed_payments
FROM intents i
CROSS JOIN LATERAL (SELECT
    (i.provider_data->>'net_received_amount_cents')::bigint AS net_cents,
    NULLIF(i.provider_data->>'money_release_date', '')::timestamptz AS released_at
) n
WHERE i.wallet_id = @wallet_id
  AND i.sandbox = @sandbox
  AND i.status IN ('succeeded', 'refunded', 'charged_back')
  AND (sqlc.narg(group_id)::text IS NULL OR i.group_id = sqlc.narg(group_id)::text)
  AND (sqlc.narg(since)::timestamptz IS NULL OR i.created_at >= sqlc.narg(since)::timestamptz)
  AND (sqlc.narg(until)::timestamptz IS NULL OR i.created_at < sqlc.narg(until)::timestamptz)
GROUP BY i.seller_id, i.currency
ORDER BY i.seller_id, i.currency;
