-- +goose Up
-- The ToS version current when the OAuth flow started (NULL: the project had
-- no terms, or a platform login). The callback registers a new identity only
-- while it is still current, so the ledger never records a version the user
-- did not see at connect.
ALTER TABLE oauth_login_states ADD COLUMN tos_version integer;

-- +goose Down
ALTER TABLE oauth_login_states DROP COLUMN tos_version;
