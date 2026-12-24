-- name: CreateIntent :one
INSERT INTO intents (id, wallet_id, seller_id, collector_id, amount_cents, currency, sandbox, provider, status, status_detail, provider_data, metadata, external_id, group_id, fee_bps, fee_cents, expires_at, check_at, method, donation)
VALUES (@id, @wallet_id, @seller_id, @collector_id, @amount_cents, @currency, @sandbox, @provider, @status, @status_detail, @provider_data, @metadata, @external_id, @group_id, @fee_bps, @fee_cents, @expires_at, @check_at, @method, @donation)
RETURNING *;

-- name: GetIntentByID :one
SELECT *
FROM intents
WHERE id = @id;

-- name: GetIntentBySellerID :one
SELECT *
FROM intents
WHERE seller_id = @seller_id
LIMIT 1;

-- name: GetIntentByCollectorID :one
SELECT *
FROM intents
WHERE collector_id = @collector_id
LIMIT 1;

-- name: ListIntents :many
SELECT *
FROM intents
WHERE wallet_id = ANY(@wallet_ids::uuid[])
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(group_id)::text IS NULL OR group_id = sqlc.narg(group_id)::text)
  AND (sqlc.narg(seller_id)::uuid IS NULL OR seller_id = sqlc.narg(seller_id)::uuid)
  AND (sqlc.narg(method)::text IS NULL OR method = sqlc.narg(method)::text)
  AND (sqlc.narg(sandbox)::boolean IS NULL OR sandbox = sqlc.narg(sandbox)::boolean)
  AND (sqlc.narg(donation)::boolean IS NULL OR donation = sqlc.narg(donation)::boolean)
  AND (sqlc.narg(since)::timestamptz IS NULL OR created_at >= sqlc.narg(since)::timestamptz)
  AND (sqlc.narg(until)::timestamptz IS NULL OR created_at < sqlc.narg(until)::timestamptz)
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: UpdateIntent :one
-- Provider data is merged, so keys written since the intent was read (a
-- refund's, say) stay. A test-mode intent can hold JSON null, which || would
-- turn into an array, so anything but an object is replaced instead.
--
-- The provider is read before this runs, so an answer can be older than what
-- a webhook wrote since: an open payment never replaces a finished one, nor a
-- paid one a refunded one.
UPDATE intents
SET status = CASE WHEN old.stale THEN intents.status ELSE @status END,
    checkout = CASE WHEN old.stale THEN intents.checkout ELSE @checkout END,
    status_detail = CASE WHEN old.stale THEN intents.status_detail ELSE @status_detail END,
    paid_at = COALESCE(paid_at, @paid_at),
    fee_received_cents = COALESCE(@fee_received_cents, fee_received_cents),
    fee_refunded_cents = GREATEST(@fee_refunded_cents, fee_refunded_cents),
    provider_data = CASE
        WHEN jsonb_typeof(provider_data) = 'object' AND jsonb_typeof(@provider_data::jsonb) = 'object'
            THEN provider_data || @provider_data::jsonb
        ELSE @provider_data::jsonb
    END,
    updated_at = NOW()
FROM (
    SELECT i.id,
        (@status IN ('pending', 'processing', 'in_review') AND i.status NOT IN ('pending', 'processing', 'in_review'))
            OR (@status = 'succeeded' AND i.status = 'refunded') AS stale
    FROM intents i
    WHERE i.id = @id
    FOR UPDATE
) old
WHERE intents.id = old.id
RETURNING intents.*;

-- name: GetIntentByProviderTransactionID :one
SELECT *
FROM intents
WHERE provider = @provider
  AND sandbox = @sandbox
  AND provider_data->>'transaction_id' = @transaction_id::text;

-- name: LockIntentExternalID :exec
-- Held until the transaction ends.
SELECT pg_advisory_xact_lock(hashtextextended(@order_key::text, 0));

-- name: GetIntentByExternalID :one
-- An order can have several attempts: the paid one wins, then the open one,
-- then the newest. Sandbox and real payments never mix: the same order can
-- have been tried on both sides.
SELECT *
FROM intents
WHERE wallet_id = @wallet_id
  AND external_id = @external_id::text
  AND sandbox = @sandbox
ORDER BY (status = 'succeeded') DESC,
    (status IN ('pending', 'processing', 'in_review')) DESC,
    created_at DESC
LIMIT 1;

-- name: FailUnchargedIntent :exec
UPDATE intents
SET status = 'failed', updated_at = NOW()
WHERE id = @id
  AND status = 'pending'
  AND provider_data->>'transaction_id' IS NULL;

-- name: SetIntentCheckAt :exec
UPDATE intents
SET check_at = @check_at
WHERE id = @id;

-- name: ListOverdueIntents :many
SELECT id
FROM intents
WHERE check_at < sqlc.arg(before)::timestamptz
ORDER BY check_at
LIMIT sqlc.arg(max_rows)::int;

-- name: CountOpenIntents :one
SELECT count(*)
FROM intents
WHERE wallet_id = @wallet_id
  AND status IN ('pending', 'processing', 'in_review');

-- name: LockIntent :one
-- Held until the transaction ends.
SELECT *
FROM intents
WHERE id = @id
FOR UPDATE;

-- name: ListOpenIntentsBySeller :many
SELECT *
FROM intents
WHERE seller_id = @seller_id
  AND sandbox = @sandbox
  AND collector_id IS NOT DISTINCT FROM sqlc.narg(collector_id)
  AND status IN ('pending', 'processing', 'in_review');

-- name: UnfollowIntent :exec
UPDATE intents
SET unfollowed = true, check_at = NULL, updated_at = now()
WHERE id = @id;
