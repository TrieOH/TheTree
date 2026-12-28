-- @not_found ErrFormNotFound

-- name: CreateForm :one
INSERT INTO forms (namespace_id, group_id, created_by, owner_id, name, status)
VALUES (@namespace_id, @group_id, @created_by, @owner_id, @name, @status)
RETURNING *;

-- name: GetFormByID :one
SELECT * FROM forms
WHERE id = $1;

-- name: ListForms :many
-- Those of a group, of a namespace, or of a person: only one of them is set.
SELECT * FROM forms
WHERE (group_id = sqlc.narg(group_id)::uuid
    OR namespace_id = sqlc.narg(namespace_id)::uuid
    OR owner_id = sqlc.narg(owner_id)::uuid)
  AND (status = 'archived') = @archived::bool
ORDER BY created_at DESC, id DESC;

-- name: CountFormResponses :one
SELECT COUNT(*) FROM responses
WHERE form_id = $1;

-- name: OpenForm :one
UPDATE forms
SET status = 'open',
    opened_at = NOW(),
    updated_at = NOW()
WHERE id = @id
  AND status = 'draft'
RETURNING *;

-- name: CloseForm :one
UPDATE forms
SET status = 'closed',
    closed_at = NOW(),
    updated_at = NOW()
WHERE id = @id
  AND status = 'open'
RETURNING *;

-- name: ArchiveForm :one
UPDATE forms
SET status = 'archived',
    archived_at = NOW(),
    updated_at = NOW()
WHERE id = @id
  AND status = 'closed'
RETURNING *;

-- name: DraftForm :one
UPDATE forms
SET status = 'draft',
    opened_at = NULL,
    updated_at = NOW()
WHERE id = @id
  AND status = 'open'
RETURNING *;

-- name: UpdateFormPlace :one
UPDATE forms
SET namespace_id = @namespace_id,
    group_id     = @group_id,
    owner_id     = NULL,
    updated_at   = now()
WHERE id = @id
RETURNING *;
