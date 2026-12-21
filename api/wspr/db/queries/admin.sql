-- name: CreateAdmin :one
INSERT INTO admins (email, password_hash)
VALUES (lower(@email), @password_hash)
RETURNING *;

-- name: GetAdminByEmail :one
SELECT * FROM admins WHERE lower(email) = lower(@email);

-- name: CreateAdminSession :one
INSERT INTO admin_sessions (admin_id, token_hash, expires_at)
VALUES (@admin_id, @token_hash, @expires_at)
RETURNING *;

-- name: GetAdminSessionByHash :one
SELECT s.id, s.admin_id, s.expires_at, a.email
FROM admin_sessions s
JOIN admins a ON a.id = s.admin_id
WHERE s.token_hash = @token_hash AND s.expires_at > now();

-- name: GetIdxConfig :one
SELECT * FROM idx_config WHERE id = 1;

-- name: UpsertIdxConfig :one
INSERT INTO idx_config (id, issuer, jwks_url, project_id, service_actor_id, api_key_ciphertext, api_key_nonce, updated_at)
VALUES (1, @issuer, @jwks_url, @project_id, @service_actor_id, @api_key_ciphertext, @api_key_nonce, now())
ON CONFLICT (id)
DO UPDATE SET
  issuer = EXCLUDED.issuer,
  jwks_url = EXCLUDED.jwks_url,
  project_id = EXCLUDED.project_id,
  service_actor_id = EXCLUDED.service_actor_id,
  api_key_ciphertext = EXCLUDED.api_key_ciphertext,
  api_key_nonce = EXCLUDED.api_key_nonce,
  updated_at = now()
RETURNING *;
