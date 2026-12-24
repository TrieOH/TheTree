-- @not_found ErrActorNotFound

-- name: RegisterActor :one
INSERT INTO actors (project_id, auth_method, password_hash, email, type, metadata, verified_at)
VALUES (
    @project_id,
    @auth_method,
    @password_hash,
    @email,
    @type,
    @metadata,
    @verified_at
) RETURNING *;

-- name: GetActorByEmail :one
-- A scope holds at most one human per email (uniq_human_email_per_scope),
-- whatever its sign-in methods. The match is case-insensitive like the
-- index; a human wins over a service or machine actor sharing the email.
SELECT *
FROM actors
WHERE LOWER(email) = LOWER(@email::text)
  AND project_id IS NOT DISTINCT FROM @project_id
ORDER BY (type = 'human') DESC, created_at
LIMIT 1;

-- name: GetActorByID :one
SELECT *
FROM actors
WHERE id = @id;

-- name: GetActorByIDForUpdate :one
-- Locks the actor row until the transaction ends, so checks on its sign-in
-- methods (password, linked identities) and the change they guard cannot
-- interleave with another such change.
SELECT *
FROM actors
WHERE id = @id
FOR UPDATE;

-- name: UpdateActorLastLoginAt :exec
UPDATE actors
SET last_login_at = NOW()
WHERE id = @actor_id;

-- name: UpdateActorVerifiedAt :exec
UPDATE actors
SET verified_at = @verified_at,
    updated_at = NOW()
WHERE id = @actor_id;

-- name: UpdateActorPasswordHash :exec
UPDATE actors
SET password_hash = @password_hash,
    updated_at = NOW()
WHERE id = @actor_id;

-- name: SetActorPasswordHashIfUnset :execrows
-- First password of an account that has none (OAuth-only). Zero rows means
-- a password is already set, so a concurrent set cannot overwrite it.
UPDATE actors
SET password_hash = @password_hash,
    updated_at = NOW()
WHERE id = @actor_id
  AND password_hash IS NULL;

-- name: ClearActorPasswordAndVerify :exec
-- An OAuth sign-in proved the email of an account registered with a
-- password nobody verified: the unproven password goes and the account is
-- verified, so whoever pre-registered the email cannot sign in with it.
UPDATE actors
SET password_hash = NULL,
    verified_at = NOW(),
    updated_at = NOW()
WHERE id = @actor_id;

-- name: UpdateActorEmail :exec
UPDATE actors
SET email = @email,
    verified_at = @verified_at,
    updated_at = NOW()
WHERE id = @actor_id;

-- name: HasAnyActor :one
-- @queue
SELECT EXISTS (SELECT 1 FROM actors LIMIT 1) AS exists;

-- name: LockSetup :exec
-- Holds the setup lock until the transaction ends, so two setups can't both
-- see an empty database. The key is any fixed number only setup uses.
SELECT pg_advisory_xact_lock(7151209001);

-- name: GetExternalIdentityByProviderAndSubject :one
-- @not_found ErrExternalIdentityNotFound
-- @returns models.ActorExternalIdentities
-- Scoped by the identity's actor project: a platform login (NULL project)
-- only sees platform identities, a project login only sees identities whose
-- actor lives in that project. Mirrors GetActorByEmail's scope check.
SELECT e.*
FROM actor_external_identities e
JOIN actors a ON a.id = e.actor_id
WHERE e.provider = @provider
  AND e.subject = @subject
  AND a.project_id IS NOT DISTINCT FROM @project_id
ORDER BY e.created_at
LIMIT 1;

-- name: CreateExternalIdentity :one
-- @not_found ErrExternalIdentityNotFound
-- @returns models.ActorExternalIdentities
INSERT INTO actor_external_identities (actor_id, provider, subject, email, encrypted_access_token, encrypted_refresh_token, token_expires_at)
VALUES (@actor_id, @provider, @subject, @email, @encrypted_access_token, @encrypted_refresh_token, @token_expires_at)
    RETURNING *;

-- name: UpdateExternalIdentityTokens :one
-- @not_found ErrExternalIdentityNotFound
-- @returns models.ActorExternalIdentities
-- Same scope rule as the read: only the row whose actor lives in the given
-- project scope is refreshed, so a platform login can never touch a
-- project's identity (and vice versa).
UPDATE actor_external_identities
SET encrypted_access_token = @encrypted_access_token,
    encrypted_refresh_token = @encrypted_refresh_token,
    token_expires_at = @token_expires_at,
    updated_at = NOW()
WHERE id = (
    SELECT e.id
    FROM actor_external_identities e
    JOIN actors a ON a.id = e.actor_id
    WHERE e.provider = @provider
      AND e.subject = @subject
      AND a.project_id IS NOT DISTINCT FROM @project_id
    ORDER BY e.created_at
    LIMIT 1
)
RETURNING *;

-- name: ListExternalIdentitiesByActor :many
-- @returns models.ActorExternalIdentities
SELECT *
FROM actor_external_identities
WHERE actor_id = @actor_id
ORDER BY created_at, provider;

-- name: DeleteExternalIdentityByActorAndProvider :execrows
-- @not_found ErrExternalIdentityNotFound
DELETE FROM actor_external_identities
WHERE actor_id = @actor_id
  AND provider = @provider;

-- name: ListActorsFromProject :many
SELECT *
FROM actors
WHERE project_id = @project_id;

-- name: ListPlatformActors :many
SELECT *
FROM actors
WHERE project_id IS NULL
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: ListActorsByIDsFromProject :many
SELECT *
FROM actors
WHERE project_id = @project_id
  AND id = ANY(@actor_ids::uuid[]);

-- name: DeactivateActor :exec
UPDATE actors
SET deactivated_at = NOW(),
    updated_at     = NOW()
WHERE id = @actor_id
  AND deactivated_at IS NULL;

-- name: ReactivateActor :exec
UPDATE actors
SET deactivated_at = NULL,
    updated_at     = NOW()
WHERE id = @actor_id;

-- name: ListDeactivatedActorIDsPastGrace :many
SELECT id
FROM actors
WHERE deactivated_at IS NOT NULL
  AND deactivated_at <= NOW() - INTERVAL '30 days';

-- name: HardDeleteActorsByIDs :many
DELETE FROM actors
WHERE id = ANY(@actor_ids::uuid[])
RETURNING id, project_id;

-- name: ListExportExternalIdentitiesByActorID :many
-- @returns models.ExportedExternalIdentity
SELECT provider, email, created_at, updated_at
FROM actor_external_identities
WHERE actor_id = @actor_id
ORDER BY created_at ASC;

-- name: ListExportOrganizationsByActorID :many
-- @returns models.ExportedOrganizationMembership
SELECT
    o.id AS organization_id,
    o.name,
    COALESCE(p.handle, '')::text AS slug,
    om.role,
    om.joined_at
FROM org_members om
INNER JOIN organizations o ON o.id = om.organization_id AND o.deleted_at IS NULL
LEFT JOIN profiles p ON p.organization_id = o.id
WHERE om.actor_id = @actor_id
ORDER BY om.joined_at ASC;

-- name: ListExportProjectsByActorID :many
-- @returns models.ExportedProjectMembership
SELECT
    pr.id AS project_id,
    pr.name,
    pr.brand_slug,
    pm.role,
    pm.joined_at
FROM project_members pm
INNER JOIN projects pr
    ON pr.id = pm.project_id
   AND pr.deleted_at IS NULL
   AND pr.deactivated_at IS NULL
WHERE pm.actor_id = @actor_id
ORDER BY pm.joined_at ASC;

-- name: ListExportTosAcceptancesByActorID :many
-- @returns models.ExportedTosAcceptance
SELECT project_id, tos_version, accepted_at
FROM tos_acceptances
WHERE actor_id = @actor_id
ORDER BY accepted_at ASC;

-- name: ListExportNotificationsByActorID :many
-- @returns models.ExportedNotification
SELECT id, kind, category, payload, read_at, created_at
FROM notifications
WHERE actor_id = @actor_id
ORDER BY created_at DESC, id DESC;