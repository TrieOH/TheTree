-- @not_found ErrTagNotFound

-- name: FindTag :one
-- @optional
-- By your app's own ID for it, or by its name when it has none.
SELECT * FROM tags
WHERE (group_id = sqlc.narg(group_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid OR owner_id = sqlc.narg(owner_id)::uuid)
  AND CASE WHEN sqlc.narg(external_id)::text IS NULL THEN external_id IS NULL AND name = @name::text
      ELSE external_id = sqlc.narg(external_id)::text END;

-- name: UpsertTagByExternalID :one
-- A new name renames it. Without one, the one it has stays.
INSERT INTO tags (owner_id, namespace_id, group_id, external_id, name)
VALUES (@owner_id, @namespace_id, @group_id, @external_id::text, COALESCE(NULLIF(@name::text, ''), @external_id::text))
ON CONFLICT (owner_id, namespace_id, group_id, external_id) WHERE external_id IS NOT NULL
DO UPDATE SET name = COALESCE(NULLIF(@name::text, ''), tags.name)
RETURNING *;

-- name: UpsertTagByName :one
-- The update changes nothing: it makes the row come back.
INSERT INTO tags (owner_id, namespace_id, group_id, name)
VALUES (@owner_id, @namespace_id, @group_id, @name)
ON CONFLICT (owner_id, namespace_id, group_id, name) WHERE external_id IS NULL
DO UPDATE SET name = EXCLUDED.name
RETURNING *;

-- name: GetTag :one
SELECT * FROM tags
WHERE id = @id;

-- name: ListTagsAt :many
-- Those of a group, a namespace or a person: only one of them is set.
SELECT * FROM tags
WHERE group_id = sqlc.narg(group_id)::uuid
   OR namespace_id = sqlc.narg(namespace_id)::uuid
   OR owner_id = sqlc.narg(owner_id)::uuid
ORDER BY name, id;

-- name: UpdateTagName :one
UPDATE tags SET name = @name
WHERE id = @id
RETURNING *;

-- name: DeleteTag :exec
DELETE FROM tags
WHERE id = @id;

-- name: ListTagsOfForms :many
-- @returns models.TagOfForm
SELECT ft.form_id, t.* FROM form_tags ft
JOIN tags t ON t.id = ft.tag_id
WHERE ft.form_id = ANY(@form_ids::uuid[])
ORDER BY t.name, t.id;

-- name: ClearFormTags :exec
DELETE FROM form_tags
WHERE form_id = @form_id;

-- name: AddFormTags :exec
INSERT INTO form_tags (form_id, tag_id)
SELECT @form_id, unnest(@tag_ids::uuid[])
ON CONFLICT DO NOTHING;

-- name: ListTagsOfResponses :many
-- @returns models.TagOfResponse
SELECT rt.response_id, t.* FROM response_tags rt
JOIN tags t ON t.id = rt.tag_id
WHERE rt.response_id = ANY(@response_ids::uuid[])
ORDER BY t.name, t.id;

-- name: ClearResponseTags :exec
DELETE FROM response_tags
WHERE response_id = @response_id;

-- name: AddResponseTags :exec
INSERT INTO response_tags (response_id, tag_id)
SELECT @response_id, unnest(@tag_ids::uuid[])
ON CONFLICT DO NOTHING;

-- name: ListTagsOnFormResponses :many
-- The tags that any response of a form has.
SELECT * FROM tags
WHERE id IN (SELECT rt.tag_id FROM response_tags rt JOIN responses r ON r.id = rt.response_id WHERE r.form_id = @form_id)
ORDER BY id;

-- name: SwapResponseTag :exec
-- One tag for another, on all the responses of a form.
UPDATE response_tags SET tag_id = @to_id
WHERE tag_id = @from_id
  AND response_id IN (SELECT id FROM responses WHERE form_id = @form_id);
