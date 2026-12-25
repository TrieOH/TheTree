-- @not_found ErrEventNotFound

-- name: CreateEvent :one
INSERT INTO events (owner_id, full_name, acronym, slug, description, status, contact_email)
VALUES (@owner_id, @full_name, @acronym, @slug, @description, @status, @contact_email)
RETURNING *;

-- name: GetEventByID :one
SELECT *
FROM events
WHERE id = @id;

-- name: ListPublicEvents :many
SELECT *
FROM events
WHERE status != 'draft';

-- name: GetEventBySlug :one
SELECT *
FROM events
WHERE slug = @slug
  AND status != 'draft';

-- name: ListOwnedEvents :many
SELECT *
FROM events
WHERE owner_id = @owner_id;

-- name: ListJoinedEvents :many
SELECT e.*
FROM events e
JOIN event_members em ON em.event_id = e.id
WHERE em.user_id = @user_id
  AND em.deleted_at IS NULL
  AND e.deleted_at IS NULL;

-- name: PublishEvent :exec
UPDATE events
SET
    status = 'active',
    updated_at = now()
WHERE id = @id
  AND status = 'draft';

-- name: DiscontinueEvent :exec
UPDATE events
SET
    status = 'discontinued',
    updated_at = now()
WHERE id = @id
  AND status = 'active';

-- name: PatchEvent :one
UPDATE events
SET
    full_name     = COALESCE(sqlc.narg('full_name'), full_name),
    acronym       = CASE WHEN @set_acronym::bool THEN sqlc.narg('acronym')::text ELSE acronym END,
    slug          = COALESCE(sqlc.narg('slug'), slug),
    description   = CASE WHEN @set_description::bool THEN sqlc.narg('description')::text ELSE description END,
    logo_url      = CASE WHEN @set_logo_url::bool THEN sqlc.narg('logo_url')::text ELSE logo_url END,
    banner_url    = CASE WHEN @set_banner_url::bool THEN sqlc.narg('banner_url')::text ELSE banner_url END,
    contact_email = CASE WHEN @set_contact_email::bool THEN sqlc.narg('contact_email')::text ELSE contact_email END,
    updated_at    = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;

-- name: SetEventPaymentsConfig :one
UPDATE events
SET
    payssage_seller_id   = @payssage_seller_id,
    payssage_public_key  = @payssage_public_key,
    updated_at           = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;

-- name: ClearEventPaymentsConfig :one
UPDATE events
SET
    payssage_seller_id  = NULL,
    payssage_public_key = NULL,
    updated_at          = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;

-- name: GetEventMember :one
-- @optional
SELECT *
FROM event_members
WHERE event_id = @event_id
  AND user_id = @user_id
  AND deleted_at IS NULL;

-- name: AddEventMember :one
INSERT INTO event_members (event_id, user_id, role)
VALUES (@event_id, @user_id, @role)
RETURNING *;

-- name: RemoveEventMember :exec
UPDATE event_members
SET
    deleted_at = now(),
    updated_at = now()
WHERE event_id = @event_id
  AND user_id = @user_id
  AND deleted_at IS NULL;

-- name: ListEventMembers :many
SELECT *
FROM event_members
WHERE event_id = @event_id
  AND deleted_at IS NULL
ORDER BY created_at;