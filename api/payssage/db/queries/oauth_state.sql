-- name: CreateOAuthState :one
INSERT INTO oauth_states (state, wallet_id, organization_id, owner_id, provider, flow, final_redirect_url, expires_at, sandbox, seller_id, collector_id, reference, provider_account)
VALUES (@state, @wallet_id, @organization_id, @owner_id, @provider, @flow, @final_redirect_url, @expires_at, @sandbox, @seller_id, @collector_id, @reference, @provider_account)
RETURNING *;

-- name: TakeOAuthState :one
-- Works once, and only until it expires.
DELETE FROM oauth_states
WHERE state = @state
  AND expires_at > now()
RETURNING *;

-- name: DeleteExpiredOAuthStates :exec
DELETE FROM oauth_states
WHERE expires_at < now() - interval '1 day';
