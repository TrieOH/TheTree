-- @not_found ErrLegalDocumentNotFound

-- name: NotifyActiveHumans :execrows
-- An in-app notification for every active person of a scope.
INSERT INTO notifications (actor_id, kind, category, payload, reference_id)
SELECT h.id, @kind::text, @category::text, @payload::jsonb, @reference_id::uuid
FROM active_humans h
WHERE h.project_id IS NOT DISTINCT FROM sqlc.narg('project_id')::uuid;

-- name: NotifyProjectOwners :execrows
-- The same for the owners of active projects. With @below_major, only those
-- with a project that major isn't accepted for.
INSERT INTO notifications (actor_id, kind, category, payload, reference_id)
SELECT h.id, @kind::text, @category::text, @payload::jsonb, @reference_id::uuid
FROM active_humans h
WHERE EXISTS (
    SELECT 1
    FROM project_agreements pa
    WHERE pa.owner_id = h.id
      AND (sqlc.narg('below_major')::int IS NULL OR pa.accepted_major < sqlc.narg('below_major')::int));

-- name: NotifyActiveHumanOnce :execrows
-- NotifyActiveHuman, unless they already have it.
INSERT INTO notifications (actor_id, kind, category, payload, reference_id)
SELECT h.id, @kind::text, @category::text, @payload::jsonb, @reference_id::uuid
FROM active_humans h
WHERE h.id = @actor_id
  AND NOT EXISTS (
      SELECT 1 FROM notifications n
      WHERE n.actor_id = h.id AND n.kind = @kind::text AND n.reference_id = @reference_id::uuid);

-- name: NotifyActiveHuman :execrows
-- The same for one person, or nobody when the account isn't active.
INSERT INTO notifications (actor_id, kind, category, payload, reference_id)
SELECT h.id, @kind::text, @category::text, @payload::jsonb, @reference_id::uuid
FROM active_humans h
WHERE h.id = @actor_id;

-- name: NotifySuperAdmins :execrows
INSERT INTO notifications (actor_id, kind, category, payload, reference_id)
SELECT h.id, @kind::text, @category::text, @payload::jsonb, @reference_id::uuid
FROM active_humans h
JOIN platform_roles r ON r.actor_id = h.id AND r.role = 'super_admin'
WHERE h.project_id IS NULL;

-- name: InsertLegalNotice :execrows
-- One notice of each purpose per major. A reminder's failures go to whoever
-- published the major.
INSERT INTO legal_notices (document_id, purpose, publisher_id)
VALUES (@document_id, @purpose, COALESCE(sqlc.narg('publisher_id')::uuid,
    (SELECT n.publisher_id FROM legal_notices n WHERE n.document_id = @document_id AND n.purpose = 'announcement')))
ON CONFLICT (document_id, purpose) DO NOTHING;

-- name: AddAnnouncementRecipients :execrows
INSERT INTO legal_notice_recipients (document_id, purpose, actor_id)
SELECT ld.id, 'announcement', h.id
FROM legal_documents ld
JOIN active_humans h ON h.project_id IS NOT DISTINCT FROM ld.project_id
WHERE ld.id = @document_id
  AND (ld.kind <> 'project_agreement' OR EXISTS (
      SELECT 1 FROM project_agreements pa WHERE pa.owner_id = h.id AND pa.accepted_major < ld.major))
ON CONFLICT DO NOTHING;

-- name: AddReminderRecipients :execrows
-- Only who hasn't accepted this major or a later one. The project
-- agreement's go to the owners of projects.
INSERT INTO legal_notice_recipients (document_id, purpose, actor_id)
SELECT ld.id, 'reminder', s.id
FROM legal_documents ld
JOIN legal_signatories s ON s.project_id IS NOT DISTINCT FROM ld.project_id
LEFT JOIN accepted_legal_majors m
    ON m.actor_id = s.id
   AND m.kind = ld.kind
   AND m.project_id IS NOT DISTINCT FROM ld.project_id
WHERE ld.id = @document_id
  AND COALESCE(m.major, 0) < ld.major
  AND (ld.kind <> 'project_agreement' OR EXISTS (
      SELECT 1 FROM project_agreements pa WHERE pa.owner_id = s.id AND pa.accepted_major < ld.major))
ON CONFLICT DO NOTHING;

-- name: ListLegalMajorsToRemind :many
SELECT ld.id
FROM legal_documents ld
LEFT JOIN projects p ON p.id = ld.project_id
WHERE ld.change = 'major'
  AND ld.withdrawn_at IS NULL
  AND ld.effective_at > NOW()
  AND ld.effective_at < @effective_before
  AND (ld.project_id IS NULL OR (p.id IS NOT NULL AND p.deleted_at IS NULL AND p.deactivated_at IS NULL))
  AND NOT EXISTS (SELECT 1 FROM legal_notices n WHERE n.document_id = ld.id AND n.purpose = 'reminder')
ORDER BY ld.effective_at, ld.id;

-- name: GetLegalNotice :one
SELECT *
FROM legal_notices
WHERE document_id = @document_id
  AND purpose = @purpose;

-- name: GetLegalMajorText :one
-- The newest revision of the major a version introduced.
SELECT cur.*
FROM legal_documents intro
JOIN legal_documents cur
    ON cur.kind = intro.kind
   AND cur.project_id IS NOT DISTINCT FROM intro.project_id
   AND cur.major = intro.major
WHERE intro.id = @id
ORDER BY cur.revision DESC
LIMIT 1;

-- name: ListUnfinishedLegalNotices :many
-- @returns models.LegalNotice
SELECT document_id, purpose
FROM legal_notices
WHERE finished_at IS NULL
ORDER BY created_at;

-- name: ClaimLegalNoticeRecipient :one
-- @optional
-- @returns models.LegalNoticeRecipient
-- Takes one recipient whose turn it is, until @lease_until. Of two workers
-- after the same row, the second waits, sees the new next_attempt_at, and
-- gets nothing.
UPDATE legal_notice_recipients r
SET attempts = r.attempts + 1,
    next_attempt_at = @lease_until
FROM actors a
WHERE r.document_id = @document_id
  AND r.purpose = @purpose
  AND r.status = 'pending'
  AND r.next_attempt_at <= NOW()
  AND r.actor_id = (
      SELECT d.actor_id
      FROM deliverable_legal_notices d
      WHERE d.document_id = @document_id
        AND d.purpose = @purpose
        AND d.next_attempt_at <= NOW()
      ORDER BY d.next_attempt_at, d.actor_id
      LIMIT 1)
  AND a.id = r.actor_id
RETURNING r.actor_id, r.attempts, COALESCE(a.email, '')::text AS email;

-- name: MarkLegalNoticeSent :exec
UPDATE legal_notice_recipients
SET status = 'sent',
    sent_at = NOW()
WHERE document_id = @document_id
  AND purpose = @purpose
  AND actor_id = @actor_id;

-- name: MarkLegalNoticeAttemptFailed :exec
UPDATE legal_notice_recipients
SET status = CASE WHEN @give_up::boolean THEN 'failed' ELSE 'pending' END,
    next_attempt_at = @next_attempt_at
WHERE document_id = @document_id
  AND purpose = @purpose
  AND actor_id = @actor_id;

-- name: SkipLegalNoticeRecipients :exec
-- With @everyone, all who are left; otherwise only those there is nothing to
-- send to any more.
UPDATE legal_notice_recipients r
SET status = 'skipped'
WHERE r.document_id = @document_id
  AND r.purpose = @purpose
  AND r.status = 'pending'
  AND (@everyone::boolean OR NOT EXISTS (
      SELECT 1
      FROM deliverable_legal_notices d
      WHERE d.document_id = r.document_id
        AND d.purpose = r.purpose
        AND d.actor_id = r.actor_id));

-- name: GetLegalNoticeProgress :one
-- @returns models.LegalNoticeProgress
SELECT COUNT(*) FILTER (WHERE status = 'pending')::int AS pending,
       COUNT(*) FILTER (WHERE status = 'failed')::int AS failed,
       COALESCE(MIN(next_attempt_at) FILTER (WHERE status = 'pending'), NOW())::timestamptz AS next_attempt_at
FROM legal_notice_recipients
WHERE document_id = @document_id
  AND purpose = @purpose;

-- name: FinishLegalNotice :execrows
UPDATE legal_notices
SET finished_at = NOW()
WHERE document_id = @document_id
  AND purpose = @purpose
  AND finished_at IS NULL;
