-- @not_found ErrEditionNotFound

-- name: CreateEdition :one
INSERT INTO editions (event_id, edition_name, slug, starts_at, ends_at, created_by)
VALUES (@event_id, @edition_name, @slug, @starts_at, @ends_at, @created_by)
RETURNING *;

-- name: ListPublicEditions :many
SELECT *
FROM editions
WHERE is_draft = FALSE
  AND event_id = @event_id;

-- name: ListDraftEditions :many
SELECT *
FROM editions
WHERE is_draft = TRUE
  AND event_id = @event_id;

-- name: GetEditionByID :one
SELECT *
FROM editions
WHERE id = @id;

-- GetEditionNames is what an email about an edition calls it and its event.
-- name: GetEditionNames :one
SELECT editions.edition_name, events.full_name AS event_name, events.slug AS event_slug
FROM editions
JOIN events ON events.id = editions.event_id
WHERE editions.id = @id;

-- name: GetEditionBySlug :one
SELECT *
FROM editions
WHERE slug = @slug
  AND event_id = @event_id
  AND is_draft = FALSE;

-- name: PublishEdition :exec
UPDATE editions
SET
    is_draft = FALSE,
    updated_at = now()
WHERE id = @id
  AND is_draft = TRUE;

-- name: PatchEdition :one
UPDATE editions
SET
    edition_name           = COALESCE(sqlc.narg('edition_name'), edition_name),
    slug                   = COALESCE(sqlc.narg('slug'), slug),
    tagline                = CASE WHEN @set_tagline::bool THEN sqlc.narg('tagline')::text ELSE tagline END,
    description            = CASE WHEN @set_description::bool THEN sqlc.narg('description')::text ELSE description END,
    registration_opens_at  = CASE WHEN @set_registration_opens_at::bool THEN sqlc.narg('registration_opens_at')::timestamptz ELSE registration_opens_at END,
    starts_at              = COALESCE(sqlc.narg('starts_at'), starts_at),
    ends_at                = COALESCE(sqlc.narg('ends_at'), ends_at),
    location_name          = CASE WHEN @set_location_name::bool THEN sqlc.narg('location_name')::text ELSE location_name END,
    location_address       = CASE WHEN @set_location_address::bool THEN sqlc.narg('location_address')::text ELSE location_address END,
    logo_url               = CASE WHEN @set_logo_url::bool THEN sqlc.narg('logo_url')::text ELSE logo_url END,
    banner_url             = CASE WHEN @set_banner_url::bool THEN sqlc.narg('banner_url')::text ELSE banner_url END,
    contact_email          = CASE WHEN @set_contact_email::bool THEN sqlc.narg('contact_email')::text ELSE contact_email END,
    updated_at             = now()
WHERE id = @id
RETURNING *;

-- name: GetActiveEdition :one
SELECT *
FROM editions
WHERE event_id = @event_id
  AND is_draft = FALSE
  AND starts_at <= now()
  AND ends_at > now();

-- name: GetPastEditions :many
SELECT *
FROM editions
WHERE event_id = @event_id
  AND is_draft = FALSE
  AND ends_at <= now()
ORDER BY ends_at DESC;

-- name: GetUpcomingEditions :many
SELECT *
FROM editions
WHERE event_id = @event_id
  AND is_draft = FALSE
  AND starts_at > now()
ORDER BY starts_at ASC;