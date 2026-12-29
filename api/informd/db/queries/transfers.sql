-- @not_found ErrTransferNotFound

-- name: ExpireTransfers :exec
-- So an old offer doesn't keep a new one out.
UPDATE transfers SET status = 'expired'
WHERE status = 'pending' AND expires_at <= now();

-- name: CountTransfersToday :one
SELECT count(*) FROM transfers
WHERE offered_by = @offered_by AND created_at > now() - interval '1 day';

-- name: CreateTransfer :one
INSERT INTO transfers (organization_id, namespace_id, group_id, form_id, to_email, to_organization_id, to_namespace_id, to_group_id, offered_by, expires_at)
VALUES (@organization_id, @namespace_id, @group_id, @form_id, @to_email, @to_organization_id, @to_namespace_id, @to_group_id, @offered_by, @expires_at)
RETURNING id;

-- name: GetOpenTransfer :one
-- @returns models.Transfer
SELECT t.*, COALESCE(o.name, n.name, g.name, f.name)::text AS name
FROM transfers t
LEFT JOIN organizations o ON o.id = t.organization_id
LEFT JOIN namespaces n ON n.id = t.namespace_id
LEFT JOIN groups g ON g.id = t.group_id
LEFT JOIN forms f ON f.id = t.form_id
WHERE t.id = @id AND t.status = 'pending' AND t.expires_at > now();

-- name: ListOpenTransfers :many
-- @returns models.Transfer
-- What someone offered, what their address was offered, and what the places
-- they are an admin of were.
SELECT t.*, COALESCE(o.name, n.name, g.name, f.name)::text AS name
FROM transfers t
LEFT JOIN organizations o ON o.id = t.organization_id
LEFT JOIN namespaces n ON n.id = t.namespace_id
LEFT JOIN groups g ON g.id = t.group_id
LEFT JOIN forms f ON f.id = t.form_id
WHERE t.status = 'pending' AND t.expires_at > now()
  AND (t.offered_by = @user_id OR t.to_email = sqlc.narg(email)::text OR EXISTS (
    SELECT 1 FROM members m
    LEFT JOIN groups tg ON tg.id = t.to_group_id
    LEFT JOIN namespaces tn ON tn.id = COALESCE(t.to_namespace_id, tg.namespace_id)
    WHERE m.user_id = @user_id AND m.role IN ('admin', 'owner')
      AND (m.group_id = t.to_group_id OR m.namespace_id = tn.id OR m.organization_id = COALESCE(t.to_organization_id, tn.organization_id))))
ORDER BY t.id;

-- name: AnswerTransfer :execrows
-- @not_found ErrTransferNotFound
-- Only while it is open.
UPDATE transfers SET status = @status, answered_at = now()
WHERE id = @id AND status = 'pending' AND expires_at > now();

-- name: SetOrganizationOwner :exec
UPDATE organizations SET owner_id = @owner_id, updated_at = now()
WHERE id = @id;

-- name: SetNamespaceOwner :exec
UPDATE namespaces SET owner_id = @owner_id, organization_id = @organization_id, updated_at = now()
WHERE id = @id;

-- name: SetFormOwner :exec
UPDATE forms SET owner_id = @owner_id, updated_at = now()
WHERE id = @id;

-- name: OwnerToAdmin :exec
-- Whoever owned it stays, as one of its admins.
UPDATE members SET role = 'admin'
WHERE role = 'owner'
  AND (organization_id = sqlc.narg(organization_id)::uuid OR namespace_id = sqlc.narg(namespace_id)::uuid OR form_id = sqlc.narg(form_id)::uuid);

-- name: PutOwner :exec
INSERT INTO members (organization_id, namespace_id, form_id, user_id, role)
VALUES (@organization_id, @namespace_id, @form_id, @user_id, 'owner')
ON CONFLICT (user_id, organization_id, namespace_id, group_id, form_id) DO UPDATE SET role = 'owner';

-- name: HasAppAccess :one
-- If any app key works in a place or in the groups inside of it, or a webhook
-- hears of it.
SELECT EXISTS (
    SELECT 1 FROM app_keys k LEFT JOIN groups g ON g.id = k.group_id
    WHERE k.revoked_at IS NULL AND (k.organization_id = sqlc.narg(organization_id)::uuid
        OR k.namespace_id = sqlc.narg(namespace_id)::uuid OR g.namespace_id = sqlc.narg(namespace_id)::uuid OR k.group_id = sqlc.narg(group_id)::uuid)
) OR EXISTS (
    SELECT 1 FROM webhooks w LEFT JOIN groups g ON g.id = w.group_id
    WHERE w.organization_id = sqlc.narg(organization_id)::uuid
        OR w.namespace_id = sqlc.narg(namespace_id)::uuid OR g.namespace_id = sqlc.narg(namespace_id)::uuid OR w.group_id = sqlc.narg(group_id)::uuid
) AS has_access;
