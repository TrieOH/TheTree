-- name: CreateIntent :one
INSERT INTO intents (id, wallet_id, seller_id, collector_id, amount_cents, currency, sandbox, provider, status, status_detail, provider_data, metadata, external_id, external_group)
VALUES (@id, @wallet_id, @seller_id, @collector_id, @amount_cents, @currency, @sandbox, @provider, @status, @status_detail, @provider_data, @metadata, @external_id, @external_group)
RETURNING *;

-- name: GetIntentByID :one
SELECT *
FROM intents
WHERE id = @id;

-- name: ListIntentsByWallet :many
SELECT *
FROM intents
WHERE wallet_id = @wallet_id
ORDER BY created_at DESC;

-- name: MergeIntentProviderData :one
-- Writes only the patch's keys, so it can't undo a status or provider data
-- that a webhook wrote in the meantime.
UPDATE intents
SET provider_data = provider_data || @patch::jsonb, updated_at = NOW()
WHERE id = @id
RETURNING *;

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

-- name: ListIntentsByOwner :many
SELECT i.*
FROM intents i
JOIN wallets w ON i.wallet_id = w.id
WHERE w.owner_id = @owner_id
  AND w.organization_id IS NULL
ORDER BY i.created_at DESC;

-- name: ListIntentsByOrg :many
SELECT i.*
FROM intents i
JOIN wallets w ON i.wallet_id = w.id
WHERE w.organization_id = @organization_id
ORDER BY i.created_at DESC;

-- name: UpdateIntent :one
-- Provider data is merged, so keys written since the intent was read (a
-- refund's, say) stay. A test-mode intent can hold JSON null, which || would
-- turn into an array, so anything but an object is replaced instead.
UPDATE intents
SET status = @status,
    status_detail = @status_detail,
    provider_data = CASE
        WHEN jsonb_typeof(provider_data) = 'object' AND jsonb_typeof(@provider_data::jsonb) = 'object'
            THEN provider_data || @provider_data::jsonb
        ELSE @provider_data::jsonb
    END,
    updated_at = NOW()
WHERE id = @id
    RETURNING *;

-- name: GetIntentByProviderTransactionID :one
SELECT *
FROM intents
WHERE provider = @provider
  AND provider_data->>'transaction_id' = @transaction_id::text;

-- name: LockIntentExternalID :exec
-- Held until the transaction ends.
SELECT pg_advisory_xact_lock(hashtextextended(@order_key::text, 0));

-- name: GetActiveIntentByExternalID :one
SELECT *
FROM intents
WHERE wallet_id = @wallet_id
  AND external_id = @external_id::text
  AND status IN ('pending', 'processing', 'succeeded')
ORDER BY (status = 'succeeded') DESC, created_at DESC
LIMIT 1;

-- name: FailUnchargedIntent :exec
UPDATE intents
SET status = 'failed', updated_at = NOW()
WHERE id = @id
  AND status = 'pending'
  AND provider_data->>'transaction_id' IS NULL;
