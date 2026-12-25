-- @not_found ErrProjectNotFound

-- name: GetProjectAgreement :one
-- @returns models.AgreementStanding
-- Where a project stands with the agreement. The deadline is when the first
-- major its owner hasn't accepted takes effect.
SELECT pa.project_id, pa.owner_id, pa.migrated, pa.signed_major, pa.accepted_major, pa.exempt,
       due.effective_at AS due_at
FROM project_agreements pa
LEFT JOIN legal_documents due ON due.id = (
    SELECT ld.id
    FROM legal_documents ld
    WHERE ld.kind = 'project_agreement'
      AND ld.withdrawn_at IS NULL
      AND ld.major > pa.accepted_major
      AND NOT pa.exempt
    ORDER BY ld.effective_at, ld.major, ld.revision
    LIMIT 1)
WHERE pa.project_id = @project_id;

-- name: ListOwnerAgreements :many
-- @returns models.AgreementStanding
-- The same for every project a person owns.
SELECT pa.project_id, pa.owner_id, pa.migrated, pa.signed_major, pa.accepted_major, pa.exempt,
       due.effective_at AS due_at
FROM project_agreements pa
LEFT JOIN legal_documents due ON due.id = (
    SELECT ld.id
    FROM legal_documents ld
    WHERE ld.kind = 'project_agreement'
      AND ld.withdrawn_at IS NULL
      AND ld.major > pa.accepted_major
      AND NOT pa.exempt
    ORDER BY ld.effective_at, ld.major, ld.revision
    LIMIT 1)
WHERE pa.owner_id = @owner_id
ORDER BY pa.project_id;

-- name: CountProjectOwners :one
-- The active people who own an active project.
SELECT COUNT(*)::int
FROM active_humans h
WHERE EXISTS (SELECT 1 FROM project_agreements pa WHERE pa.owner_id = h.id);

-- name: ListAgreementVersionStats :many
-- @returns models.LegalVersionStats
-- ListLegalVersionStats for the agreement. An owner accepted a version once
-- it's accepted for every project they own.
WITH people AS (
    SELECT s.id, MIN(pa.accepted_major) AS major
    FROM project_agreements pa
    JOIN legal_signatories s ON s.id = pa.owner_id
    GROUP BY s.id
)
SELECT ld.major, ld.revision, ld.change, ld.published_at, ld.effective_at, ld.withdrawn_at,
       (SELECT COUNT(*) FROM people WHERE people.major >= ld.major)::int AS accepted,
       (SELECT COUNT(*) FROM people WHERE people.major < ld.major)::int AS pending
FROM legal_documents ld
WHERE ld.kind = 'project_agreement'
ORDER BY ld.major DESC, ld.revision DESC;
