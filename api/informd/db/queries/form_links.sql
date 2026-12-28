-- @not_found ErrFormLinkNotFound

-- name: CreateFormLinks :many
-- Someone who has a link already keeps it, with the new date.
INSERT INTO form_links (form_id, email, expires_at, created_by, emailed)
SELECT @form_id, unnest(@emails::text[]), @expires_at, @created_by, @emailed
ON CONFLICT (form_id, email) WHERE email IS NOT NULL
DO UPDATE SET expires_at = EXCLUDED.expires_at, emailed = form_links.emailed OR EXCLUDED.emailed
RETURNING *;

-- name: CreateOpenFormLink :one
INSERT INTO form_links (form_id, expires_at, created_by, emailed)
VALUES (@form_id, @expires_at, @created_by, false)
RETURNING *;

-- name: GetFormLink :one
SELECT * FROM form_links
WHERE id = @id;

-- name: ListFormLinks :many
SELECT * FROM form_links
WHERE form_id = @form_id
  AND (sqlc.narg(cursor)::uuid IS NULL OR id < sqlc.narg(cursor)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: DeleteFormLink :execrows
-- @not_found ErrFormLinkNotFound
DELETE FROM form_links
WHERE id = @id AND form_id = @form_id;

-- name: CountLinksEmailedToday :one
SELECT count(*) FROM form_links
WHERE created_by = @created_by AND emailed AND created_at > now() - interval '1 day';
