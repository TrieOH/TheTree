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
    opened_at = now(),
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: CloseForm :one
UPDATE forms
SET status = 'closed',
    closed_at = now(),
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: ArchiveForm :one
UPDATE forms
SET status = 'archived',
    archived_at = now(),
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: UpdateFormPlace :one
UPDATE forms
SET namespace_id = @namespace_id,
    group_id     = @group_id,
    owner_id     = NULL,
    updated_at   = now()
WHERE id = @id
RETURNING *;

-- name: GetDraft :one
-- @returns row
SELECT draft, draft_revision FROM forms
WHERE id = @id;

-- name: SaveDraft :one
-- @optional
-- Only on top of the revision it was made from.
UPDATE forms
SET draft          = @draft,
    draft_revision = draft_revision + 1,
    updated_at     = now()
WHERE id = @id
  AND draft_revision = @revision
RETURNING draft_revision;

-- name: LockForm :one
-- So two people can't publish at once.
SELECT * FROM forms
WHERE id = @id
FOR UPDATE;

-- name: SetFormVersion :one
-- The first version opens the form.
UPDATE forms
SET version    = @version,
    status     = CASE WHEN status = 'draft' THEN 'open' ELSE status END,
    opened_at  = CASE WHEN status = 'draft' THEN now() ELSE opened_at END,
    updated_at = now()
WHERE id = @id
RETURNING *;
