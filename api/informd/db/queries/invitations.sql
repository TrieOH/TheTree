-- @not_found ErrInvitationNotFound

-- name: ExpireInvitation :exec
-- So an old one doesn't keep a new one out.
UPDATE invitations SET status = 'expired'
WHERE email = @email AND status = 'pending' AND expires_at <= now();

-- name: CountInvitationsToday :one
SELECT count(*) FROM invitations
WHERE invited_by = @invited_by AND created_at > now() - interval '1 day';

-- name: CreateInvitation :one
INSERT INTO invitations (organization_id, namespace_id, group_id, form_id, email, role, invited_by, expires_at)
VALUES (@organization_id, @namespace_id, @group_id, @form_id, @email, @role, @invited_by, @expires_at)
RETURNING id;

-- name: GetInvitation :one
-- @returns models.Invitation
SELECT i.*, COALESCE(o.name, n.name, g.name, f.name)::text AS place_name
FROM invitations i
LEFT JOIN organizations o ON o.id = i.organization_id
LEFT JOIN namespaces n ON n.id = i.namespace_id
LEFT JOIN groups g ON g.id = i.group_id
LEFT JOIN forms f ON f.id = i.form_id
WHERE i.id = @id;

-- name: ListInvitations :many
-- @returns models.Invitation
-- The open ones, to a place or for an email address.
SELECT i.*, COALESCE(o.name, n.name, g.name, f.name)::text AS place_name
FROM invitations i
LEFT JOIN organizations o ON o.id = i.organization_id
LEFT JOIN namespaces n ON n.id = i.namespace_id
LEFT JOIN groups g ON g.id = i.group_id
LEFT JOIN forms f ON f.id = i.form_id
WHERE (i.organization_id = sqlc.narg(organization_id)::uuid OR i.namespace_id = sqlc.narg(namespace_id)::uuid
    OR i.group_id = sqlc.narg(group_id)::uuid OR i.form_id = sqlc.narg(form_id)::uuid
    OR i.email = sqlc.narg(email)::text)
  AND i.status = 'pending' AND i.expires_at > now()
ORDER BY i.id;

-- name: AnswerInvitation :execrows
-- @not_found ErrInvitationNotFound
-- Only while it is open.
UPDATE invitations SET status = @status, answered_at = now()
WHERE id = @id AND status = 'pending' AND expires_at > now();

-- name: RevokeInvitationsBy :exec
-- What someone offered in a place goes when they lose the right to offer it.
UPDATE invitations SET status = 'revoked', answered_at = now()
WHERE invited_by = @invited_by AND status = 'pending'
  AND (organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid
    OR group_id = sqlc.narg(group_id)::uuid OR form_id = sqlc.narg(form_id)::uuid);
