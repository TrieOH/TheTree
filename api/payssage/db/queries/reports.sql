-- name: ExportPayments :many
-- A page of a wallet's real payments, the oldest first.
SELECT * FROM intents
WHERE wallet_id = @wallet_id
  AND NOT sandbox
  AND id > @after::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows)::int;
