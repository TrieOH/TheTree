-- @not_found ErrProjectNotFound

-- name: GetProjectRequirements :one
-- @returns models.ProjectStanding
-- What the project has of what verification asks for. No rows for one that is
-- paused or deleted.
SELECT r.project_id, r.owner_id::uuid AS owner_id, r.verified_domain, r.terms, r.privacy_policy, r.legal_identity,
       r.support_email, r.data_protection_contact, r.agreement, p.name AS project_name,
       EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = p.id) AS blocked
FROM project_requirements r
JOIN projects p ON p.id = r.project_id
WHERE r.project_id = @project_id;

-- name: EnsureProjectVerification :exec
INSERT INTO project_verifications (project_id)
VALUES (@project_id)
ON CONFLICT (project_id) DO NOTHING;

-- name: GetProjectVerification :one
-- @optional
-- @returns models.VerificationState
SELECT *
FROM project_verifications
WHERE project_id = @project_id;

-- name: LockProjectVerification :one
-- @returns models.VerificationState
SELECT *
FROM project_verifications
WHERE project_id = @project_id
FOR UPDATE;

-- name: SaveProjectVerification :exec
UPDATE project_verifications
SET verified          = @verified,
    verified_since    = @verified_since,
    grace_reason      = @grace_reason,
    grace_ends_at     = @grace_ends_at,
    grace_told_at     = @grace_told_at,
    grace_reminded_at = @grace_reminded_at,
    lapsed_at         = @lapsed_at,
    limit_warned_at   = @limit_warned_at
WHERE project_id = @project_id;

-- name: IsExemptFromUserLimit :one
-- Whether the project takes any number of users: it's verified, or in its
-- grace. One that was verified when last looked at still is here: what it
-- lost since hasn't started its grace yet.
SELECT (EXISTS (SELECT 1 FROM verified_projects v WHERE v.project_id = p.id)
        OR COALESCE(pv.verified, FALSE)
        OR COALESCE(pv.grace_ends_at > NOW(), FALSE))::boolean AS exempt
FROM projects p
LEFT JOIN project_verifications pv ON pv.project_id = p.id
WHERE p.id = @project_id;

-- name: LockProjectSignUps :exec
-- One sign-up at a time to a project with the limit, until the transaction
-- ends. Nothing else takes this lock, so it can't deadlock with a row's.
SELECT pg_advisory_xact_lock(hashtextextended('project_sign_ups:' || CAST(@project_id AS uuid)::text, 0));

-- name: CountProjectHumans :one
-- The people with an account in the project, up to @lim. Banned and
-- deactivated accounts count: both can come back. A deleted one doesn't.
SELECT COUNT(*)::int
FROM (
    SELECT 1
    FROM actors
    WHERE project_id = @project_id
      AND type = 'human'
      AND deleted_at IS NULL
    LIMIT @lim::int
) people;

-- name: ListVerifiableProjects :many
-- Every active project somebody can enter.
SELECT project_id
FROM project_agreements pa
WHERE NOT EXISTS (SELECT 1 FROM blocked_projects bp WHERE bp.project_id = pa.project_id)
ORDER BY project_id;

-- name: ListOwnedProjectIDs :many
-- The active projects a person answers for, their organizations' included.
SELECT project_id
FROM project_agreements
WHERE owner_id = @owner_id
ORDER BY project_id;

-- name: GetActiveHumanEmail :one
-- @optional
SELECT email::text AS email
FROM active_humans
WHERE id = @actor_id
  AND email IS NOT NULL;

-- name: ConfirmSupportEmail :execrows
-- @not_found ErrActionTokenInvalid
-- Only the address the link was sent to.
UPDATE projects
SET support_email_confirmed_at = NOW()
WHERE id = @project_id
  AND support_email = @email::text
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: SetDataProtectionContact :one
-- Without a name and an email it clears the contact.
UPDATE projects
SET data_protection_name  = @name,
    data_protection_email = @email
WHERE id = @project_id
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
RETURNING *;

-- name: GetPublicDataProtectionContact :one
-- @optional
-- @returns models.DataProtectionContact
-- What the project's privacy policy shows, also while the project is paused.
SELECT data_protection_name::text AS name, data_protection_email::text AS email
FROM projects
WHERE id = @project_id
  AND data_protection_email IS NOT NULL
  AND deleted_at IS NULL;
