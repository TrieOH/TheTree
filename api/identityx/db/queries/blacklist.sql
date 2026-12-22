-- name: AppendBlacklistEntry :one
INSERT INTO blacklist_entries (created_by_actor_id, project_id, type, target, reason, metadata, expires_at)
VALUES (
   @created_by_actor_id,
   @project_id,
   @type,
   @target,
   @reason,
   @metadata,
   @expires_at
)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: PutBlacklistEntry :exec
-- Adds the entry, or restarts it when it is already there: created_at moves
-- to now, so an actor entry blocks every token signed before this call.
INSERT INTO blacklist_entries (created_by_actor_id, project_id, type, target, reason, metadata, expires_at)
VALUES (
   @created_by_actor_id,
   @project_id,
   @type,
   @target,
   @reason,
   @metadata,
   @expires_at
)
ON CONFLICT (type, target, project_id) DO UPDATE
SET created_at = NOW(), reason = EXCLUDED.reason, expires_at = EXCLUDED.expires_at;

-- name: GetBlacklistEntryByTarget :one
SELECT * FROM blacklist_entries
WHERE target = @target
  AND (expires_at IS NULL OR expires_at > NOW());

-- name: GetBlacklistEntryByTargetAndType :one
SELECT * FROM blacklist_entries
WHERE target = @target
  AND type = @type
  AND (expires_at IS NULL OR expires_at > NOW());

-- name: ListActiveBlacklistEntriesForVerify :many
-- Checks token jti(s) and the actor's session-end entry in one index scan on
-- idx_blacklist_entries_target; the caller matches each row's (type, target).
--
-- A ban ends sessions here too, so no login that raced it leaves one alive.
-- It counts as an entry made tomorrow while it stands, which covers every
-- token, and as one made when it was lifted afterwards. 'project' is a ban
-- that closes the actor's project.
SELECT type, target, created_at
FROM blacklist_entries
WHERE target = ANY(@targets::text[])
  AND type IN ('token', 'actor')
  AND (expires_at IS NULL OR expires_at > NOW())
UNION ALL
SELECT 'actor', b.actor_id::text, COALESCE(b.lifted_at, NOW() + INTERVAL '1 day')
FROM bans b
WHERE b.kind = 'user'
  AND b.actor_id = @actor_id
UNION ALL
SELECT 'project', a.id::text, COALESCE(pb.lifted_at, NOW() + INTERVAL '1 day')
FROM actors a
JOIN project_blocks pb ON pb.project_id = a.project_id
WHERE a.id = @actor_id;

-- name: DeleteExpiredBlacklistEntries :exec
DELETE FROM blacklist_entries WHERE expires_at IS NOT NULL AND expires_at <= NOW();