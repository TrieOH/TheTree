-- name: SaveCardAttempt :exec
INSERT INTO card_attempts (intent_id, fingerprint)
SELECT @intent_id, unnest(@fingerprints::bytea[]);

-- name: CountRefusedCards :one
-- The most refusals in the last day behind any of the fingerprints. One still
-- on its way counts too, so sending many at once doesn't get around it.
SELECT COALESCE(max(n), 0)::int
FROM (
    SELECT count(*) AS n
    FROM card_attempts a
    JOIN intents i ON i.id = a.intent_id
    WHERE a.fingerprint = ANY(@fingerprints::bytea[])
      AND a.created_at > now() - interval '1 day'
      AND (i.status IN ('rejected', 'failed') OR (i.status = 'pending' AND a.created_at > now() - interval '1 minute'))
    GROUP BY a.fingerprint
) refused;

-- name: DeleteOldCardAttempts :exec
DELETE FROM card_attempts
WHERE created_at < now() - interval '1 day';
