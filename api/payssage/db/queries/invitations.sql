-- @not_found ErrInvitationNotFound

-- name: ExpireInvitations :exec
UPDATE invitations SET status = 'expired' WHERE organization_id = @organization_id AND status = 'pending' AND expires_at <= now();

-- name: CountRecentInvitations :one
SELECT count(*) FROM invitations WHERE organization_id = @organization_id AND created_at > now() - interval '1 day';

-- name: CreateInvitation :one
INSERT INTO invitations (organization_id, email, role, invited_by, expires_at)
VALUES (@organization_id, @email, @role, @invited_by, @expires_at)
RETURNING *;

-- name: GetInvitation :one
-- @returns models.Invitation
SELECT i.*, o.name AS organization_name
FROM invitations i JOIN organizations o ON o.id = i.organization_id
WHERE i.id = @id;

-- name: ListInvitations :many
-- @returns models.Invitation
-- The open ones, of an organization or for an email address.
SELECT i.*, o.name AS organization_name
FROM invitations i JOIN organizations o ON o.id = i.organization_id
WHERE (i.organization_id = sqlc.narg(organization_id) OR i.email = sqlc.narg(email))
  AND i.status = 'pending' AND i.expires_at > now()
ORDER BY i.id;

-- name: AnswerInvitation :execrows
-- @not_found ErrInvitationNotFound
-- Only while it is open.
UPDATE invitations SET status = @status, responded_at = now()
WHERE id = @id AND status = 'pending' AND expires_at > now();

-- name: RevokeInvitationsBy :exec
UPDATE invitations SET status = 'revoked', responded_at = now()
WHERE organization_id = @organization_id AND invited_by = @invited_by AND status = 'pending';
