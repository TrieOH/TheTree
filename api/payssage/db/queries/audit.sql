-- name: AppendAuditEntry :exec
-- An entry about a wallet carries the organization the wallet is in now. The
-- same entry again does nothing, so a job can repeat a write that did land.
INSERT INTO audit_log (id, occurred_at, action, important, failed, actor_kind, actor_id, key_name, claimed_user, ip, target_id, wallet_id, organization_id, before, after)
VALUES (@id, @occurred_at, @action, @important, @failed, @actor_kind, @actor_id, @key_name, @claimed_user, @ip, @target_id, sqlc.narg(wallet_id)::uuid,
    COALESCE(sqlc.narg(organization_id)::uuid, (SELECT w.organization_id FROM wallets w WHERE w.id = sqlc.narg(wallet_id)::uuid)),
    @before, @after)
ON CONFLICT (id) DO NOTHING;

-- name: ListAuditEntries :many
-- @returns models.AuditEntry
-- Whoever asks names one scope: a wallet, an organization with the wallets it
-- has now, or what one person did.
SELECT * FROM audit_log
WHERE (wallet_id = sqlc.narg(wallet_id)::uuid
    OR organization_id = sqlc.narg(organization_id)::uuid
    OR wallet_id IN (SELECT w.id FROM wallets w WHERE w.organization_id = sqlc.narg(organization_id)::uuid)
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
