-- @not_found ErrLegalDocumentNotFound

-- name: LockLegalPublishing :exec
-- One publisher at a time per document, until the transaction ends.
SELECT pg_advisory_xact_lock(hashtextextended(
    'legal_documents:' || @kind::text || ':' || COALESCE(sqlc.narg('project_id')::uuid::text, 'platform'), 0));

-- name: GetCurrentLegalDocument :one
SELECT *
FROM legal_documents
WHERE kind = @kind
  AND project_id IS NOT DISTINCT FROM sqlc.narg('project_id')::uuid
ORDER BY major DESC, revision DESC
LIMIT 1;

-- name: GetLegalDocumentVersion :one
SELECT *
FROM legal_documents
WHERE kind = @kind
  AND project_id IS NOT DISTINCT FROM sqlc.narg('project_id')::uuid
  AND major = @major
  AND revision = @revision;

-- name: GetLegalDocumentByID :one
SELECT *
FROM legal_documents
WHERE id = @id;

-- name: ListLegalDocumentVersions :many
-- @returns models.LegalDocumentVersion
SELECT id, kind, project_id, major, revision, change, summary, content_hash, effective_at, published_at
FROM legal_documents
WHERE kind = @kind
  AND project_id IS NOT DISTINCT FROM sqlc.narg('project_id')::uuid
ORDER BY major DESC, revision DESC;

-- name: InsertLegalDocument :one
INSERT INTO legal_documents (kind, project_id, major, revision, change, summary, content, content_hash, effective_at)
VALUES (@kind, sqlc.narg('project_id')::uuid, @major, @revision, @change, @summary, @content, @content_hash, @effective_at)
RETURNING *;

-- name: InsertLegalAcceptance :execrows
-- Accepting a version again changes nothing: the first record stands.
INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source, ip, user_agent, email_hash)
VALUES (@actor_id, @document_id, @content_hash, @source, @ip, @user_agent, @email_hash)
ON CONFLICT (actor_id, document_id) WHERE disowned_at IS NULL DO NOTHING;

-- name: GetLegalAcceptance :one
-- @returns models.LegalAcceptance
SELECT la.*, ld.kind, ld.project_id, ld.major, ld.revision
FROM legal_acceptances la
JOIN legal_documents ld ON ld.id = la.document_id
WHERE la.actor_id = @actor_id
  AND la.document_id = @document_id
  AND la.disowned_at IS NULL;

-- name: HasAcceptedLegalMajor :one
-- A later major covers the earlier ones.
SELECT EXISTS (
    SELECT 1
    FROM legal_acceptances la
    JOIN legal_documents ld ON ld.id = la.document_id
    WHERE la.actor_id = @actor_id
      AND la.disowned_at IS NULL
      AND ld.kind = @kind
      AND ld.project_id IS NOT DISTINCT FROM sqlc.narg('project_id')::uuid
      AND ld.major >= @major
) AS accepted;

-- name: ListLegalAcceptances :many
-- @returns models.LegalAcceptance
SELECT la.*, ld.kind, ld.project_id, ld.major, ld.revision, a.email AS actor_email
FROM legal_acceptances la
JOIN legal_documents ld ON ld.id = la.document_id
LEFT JOIN actors a ON a.id = la.actor_id
WHERE ld.kind = @kind
  AND ld.project_id IS NOT DISTINCT FROM sqlc.narg('project_id')::uuid
ORDER BY la.accepted_at DESC, la.id DESC;

-- name: DisownLegalAcceptances :exec
UPDATE legal_acceptances
SET disowned_at = NOW()
WHERE actor_id = @actor_id
  AND disowned_at IS NULL;

-- name: ListPurgedActorsWithLegalAcceptances :many
-- The accounts a purge of @actor_ids is about to delete, those of their
-- paused personal projects included, that have acceptances to keep.
SELECT a.id, a.email
FROM actors a
WHERE (a.id = ANY(@actor_ids::uuid[])
    OR a.project_id IN (
        SELECT p.id
        FROM projects p
        WHERE p.owner_id = ANY(@actor_ids::uuid[])
          AND p.organization_id IS NULL
          AND p.deactivated_at IS NOT NULL))
  AND EXISTS (SELECT 1 FROM legal_acceptances la WHERE la.actor_id = a.id);

-- name: CloseLegalAcceptances :exec
-- The account is being deleted: its records keep a keyed hash of its last
-- email, and their retention starts.
UPDATE legal_acceptances
SET account_deleted_at = NOW(),
    last_email_hash = @last_email_hash
WHERE actor_id = @actor_id
  AND account_deleted_at IS NULL;

-- name: ForgetLegalAcceptanceClients :execrows
UPDATE legal_acceptances
SET ip = NULL,
    user_agent = NULL
WHERE account_deleted_at <= @deleted_before
  AND (ip IS NOT NULL OR user_agent IS NOT NULL);

-- name: DeleteExpiredLegalAcceptances :execrows
DELETE FROM legal_acceptances
WHERE account_deleted_at <= @deleted_before;

-- name: ListExportLegalAcceptancesByActorID :many
-- @returns models.ExportedLegalAcceptance
SELECT ld.kind, ld.project_id, ld.major, ld.revision, la.content_hash, la.source, la.accepted_at
FROM legal_acceptances la
JOIN legal_documents ld ON ld.id = la.document_id
WHERE la.actor_id = @actor_id
  AND la.disowned_at IS NULL
ORDER BY la.accepted_at ASC;
