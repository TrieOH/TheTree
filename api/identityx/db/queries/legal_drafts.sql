-- name: GetLegalDraft :one
SELECT *
FROM legal_document_drafts
WHERE project_id = @project_id
  AND kind = @kind;

-- name: GetLegalDraftForUpdate :one
SELECT *
FROM legal_document_drafts
WHERE project_id = @project_id
  AND kind = @kind
FOR UPDATE;

-- name: SaveLegalDraft :one
-- Saving takes a scheduled draft off its schedule: what was approved for
-- that day is no longer the text.
INSERT INTO legal_document_drafts (project_id, kind, change, summary, content, effective_at)
VALUES (@project_id, @kind, @change, @summary, @content, @effective_at)
ON CONFLICT (project_id, kind) DO UPDATE
SET change       = EXCLUDED.change,
    summary      = EXCLUDED.summary,
    content      = EXCLUDED.content,
    effective_at = EXCLUDED.effective_at,
    publish_at   = NULL,
    scheduled_by = NULL,
    updated_at   = NOW()
RETURNING *;

-- name: SetLegalDraftSchedule :one
UPDATE legal_document_drafts
SET publish_at   = @publish_at,
    scheduled_by = @scheduled_by
WHERE project_id = @project_id
  AND kind = @kind
RETURNING *;

-- name: DeleteLegalDraft :execrows
DELETE FROM legal_document_drafts
WHERE project_id = @project_id
  AND kind = @kind;

-- name: ListDueLegalDrafts :many
SELECT d.*
FROM legal_document_drafts d
JOIN projects p ON p.id = d.project_id AND p.deleted_at IS NULL AND p.deactivated_at IS NULL
WHERE d.publish_at <= @due_before
ORDER BY d.publish_at, d.project_id, d.kind;
