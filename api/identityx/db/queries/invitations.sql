-- name: CreateInvitation :one
INSERT INTO invitations (
    target_kind,
    organization_id,
    project_id,
    email,
    role,
    invited_by,
    token_hash,
    expires_at
)
VALUES (
    @target_kind,
    @organization_id,
    @project_id,
    @email,
    @role,
    @invited_by,
    @token_hash,
    @expires_at
)
RETURNING *;

-- name: GetInvitationByID :one
SELECT *
FROM invitations
WHERE id = @id;

-- name: GetInvitationByTokenHash :one
SELECT *
FROM invitations
WHERE token_hash = @token_hash;

-- name: GetInvitationPreviewByTokenHash :one
SELECT
    i.id,
    i.target_kind,
    COALESCE(o.name, pr.name, '')::text AS target_name,
    COALESCE(op.pfp_url, pr.logo_url) AS target_pfp_url,
    i.role,
    ip.handle AS inviter_handle,
    ip.pfp_url AS inviter_pfp_url,
    i.expires_at
FROM invitations i
LEFT JOIN organizations o ON o.id = i.organization_id AND o.deleted_at IS NULL
LEFT JOIN profiles op ON op.organization_id = o.id
LEFT JOIN projects pr ON pr.id = i.project_id AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
LEFT JOIN profiles ip ON ip.actor_id = i.invited_by
WHERE i.token_hash = @token_hash
  AND i.status = 'pending'
  AND i.expires_at > NOW()
  AND (
      (i.target_kind = 'organization' AND o.id IS NOT NULL)
      OR (i.target_kind = 'project' AND pr.id IS NOT NULL)
  );

-- name: ListOrganizationInvitations :many
SELECT
    id,
    target_kind,
    organization_id,
    project_id,
    email,
    role,
    invited_by,
    (CASE WHEN status = 'pending' AND expires_at <= NOW() THEN 'expired' ELSE status END)::text AS status,
    token_hash,
    expires_at,
    created_at,
    responded_at,
    accepted_by
FROM invitations
WHERE organization_id = @organization_id
  AND (
      sqlc.narg('status')::text IS NULL
      OR (CASE WHEN status = 'pending' AND expires_at <= NOW() THEN 'expired' ELSE status END) = sqlc.narg('status')::text
  )
ORDER BY created_at DESC, id DESC;

-- name: CountActivePendingOrganizationInvitations :one
SELECT COUNT(*)::int
FROM invitations
WHERE organization_id = @organization_id
  AND status = 'pending'
  AND expires_at > NOW();

-- name: ExpireStaleOrgEmailInvitations :many
UPDATE invitations
SET status = 'expired'
WHERE organization_id = @organization_id
  AND LOWER(email) = LOWER(@email)
  AND status = 'pending'
  AND expires_at <= NOW()
RETURNING id;

-- name: RevokeOrganizationInvitation :one
UPDATE invitations
SET status       = 'revoked',
    responded_at = NOW()
WHERE id = @id
  AND organization_id = @organization_id
  AND status = 'pending'
  AND expires_at > NOW()
RETURNING *;

-- name: ResendOrganizationInvitation :one
UPDATE invitations
SET token_hash = @token_hash,
    expires_at = @expires_at
WHERE id = @id
  AND organization_id = @organization_id
  AND status = 'pending'
  AND expires_at > NOW()
RETURNING *;

-- name: ListProjectInvitations :many
SELECT
    id,
    target_kind,
    organization_id,
    project_id,
    email,
    role,
    invited_by,
    (CASE WHEN status = 'pending' AND expires_at <= NOW() THEN 'expired' ELSE status END)::text AS status,
    token_hash,
    expires_at,
    created_at,
    responded_at,
    accepted_by
FROM invitations
WHERE project_id = @project_id
  AND (
      sqlc.narg('status')::text IS NULL
      OR (CASE WHEN status = 'pending' AND expires_at <= NOW() THEN 'expired' ELSE status END) = sqlc.narg('status')::text
  )
ORDER BY created_at DESC, id DESC;

-- name: CountActivePendingProjectInvitations :one
SELECT COUNT(*)::int
FROM invitations
WHERE project_id = @project_id
  AND status = 'pending'
  AND expires_at > NOW();

-- name: ExpireStaleProjectEmailInvitations :many
UPDATE invitations
SET status = 'expired'
WHERE project_id = @project_id
  AND LOWER(email) = LOWER(@email)
  AND status = 'pending'
  AND expires_at <= NOW()
RETURNING id;

-- name: RevokeProjectInvitation :one
UPDATE invitations
SET status       = 'revoked',
    responded_at = NOW()
WHERE id = @id
  AND project_id = @project_id
  AND status = 'pending'
  AND expires_at > NOW()
RETURNING *;

-- name: ResendProjectInvitation :one
UPDATE invitations
SET token_hash = @token_hash,
    expires_at = @expires_at
WHERE id = @id
  AND project_id = @project_id
  AND status = 'pending'
  AND expires_at > NOW()
RETURNING *;

-- name: AcceptInvitation :one
UPDATE invitations
SET status       = 'accepted',
    responded_at = NOW(),
    accepted_by  = @accepted_by
WHERE id = @id
  AND status = 'pending'
  AND expires_at > NOW()
RETURNING *;

-- name: DeclineInvitation :one
UPDATE invitations
SET status       = 'declined',
    responded_at = NOW()
WHERE id = @id
  AND status = 'pending'
  AND expires_at > NOW()
RETURNING *;

-- name: ListPendingInvitationsForEmail :many
SELECT
    i.id,
    i.target_kind,
    i.organization_id,
    i.project_id,
    i.email,
    i.role,
    i.invited_by,
    i.expires_at,
    COALESCE(o.name, pr.name, '')::text AS target_name,
    COALESCE(op.pfp_url, pr.logo_url) AS target_pfp_url
FROM invitations i
LEFT JOIN organizations o ON o.id = i.organization_id AND o.deleted_at IS NULL
LEFT JOIN profiles op ON op.organization_id = o.id
LEFT JOIN projects pr ON pr.id = i.project_id AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
WHERE LOWER(i.email) = LOWER(@email)
  AND i.status = 'pending'
  AND i.expires_at > NOW()
  AND (
      (i.target_kind = 'organization' AND o.id IS NOT NULL)
      OR (i.target_kind = 'project' AND pr.id IS NOT NULL)
  )
ORDER BY i.created_at ASC;

-- name: ExpirePendingInvitations :many
UPDATE invitations
SET status = 'expired'
WHERE status = 'pending'
  AND expires_at <= NOW()
RETURNING id, target_kind;

-- name: RevokeInvitationsSentBy :many
UPDATE invitations
SET status       = 'revoked',
    responded_at = NOW()
WHERE invited_by = @actor_id
  AND status = 'pending'
RETURNING id, target_kind;

-- name: DeleteEndedInvitations :execrows
-- Every invitation that ended by then, with the notifications that repeat it.
-- One that expired has no responded_at.
WITH ended AS (
    DELETE FROM invitations
    WHERE status <> 'pending'
      AND COALESCE(responded_at, expires_at) <= @before::timestamptz
    RETURNING id
), notified AS (
    DELETE FROM notifications
    WHERE reference_id IN (SELECT id FROM ended)
      AND kind IN ('org_invitation', 'project_invitation', 'invitation_accepted', 'invitation_declined')
)
SELECT id FROM ended;
