-- name: CreateOAuthState :one
INSERT INTO oauth_states (state, wallet_id, organization_id, owner_id, provider, flow, final_redirect_url, expires_at, sandbox, seller_id, collector_id)
VALUES (@state, @wallet_id, @organization_id, @owner_id, @provider, @flow, @final_redirect_url, @expires_at, @sandbox, @seller_id, @collector_id)
RETURNING *;

-- name: GetOAuthState :one
SELECT *
FROM oauth_states
WHERE state = @state;

-- name: DeleteOAuthState :exec
DELETE FROM oauth_states
WHERE state = @state;
