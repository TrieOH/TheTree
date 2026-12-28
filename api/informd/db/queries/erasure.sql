-- name: ListFormsInside :many
-- @returns row
-- Every form in a place, also the deleted ones.
SELECT f.id FROM forms f LEFT JOIN namespaces n ON n.id = f.namespace_id
WHERE f.id = sqlc.narg(form_id)::uuid OR f.group_id = sqlc.narg(group_id)::uuid OR f.namespace_id = sqlc.narg(namespace_id)::uuid
   OR n.organization_id = sqlc.narg(organization_id)::uuid
ORDER BY f.id;

-- name: ListPeopleByEmail :many
-- @returns models.RespondentName
-- Everyone who has a proven address in some forms, or one their app said.
SELECT DISTINCT (r.respondent->>'kind')::text AS kind, (r.respondent->>'id')::text AS id
FROM responses r
WHERE r.form_id = ANY(@form_ids::uuid[]) AND lower(r.respondent->>'email') = lower(@email::text)
UNION
SELECT 'invited', l.id::text FROM form_links l
WHERE l.form_id = ANY(@form_ids::uuid[]) AND lower(l.email) = lower(@email::text)
UNION
SELECT 'app_user', (s.app_user->>'id')::text FROM form_sessions s
WHERE s.form_id = ANY(@form_ids::uuid[]) AND lower(s.app_user->>'email') = lower(@email::text);

-- name: ErasePerson :many
-- @returns row
-- A person has another code in each form, so people has one for each. It finds
-- them in anonymous forms too.
DELETE FROM responses
WHERE form_id = ANY(@form_ids::uuid[]) AND person = ANY(@people::text[])
RETURNING id;

-- name: EraseUnfinished :execrows
DELETE FROM unfinished
WHERE form_id = ANY(@form_ids::uuid[]) AND person = ANY(@people::text[]);

-- name: EraseSessions :exec
DELETE FROM form_sessions
WHERE form_id = ANY(@form_ids::uuid[]) AND app_user->>'id' = ANY(@user_ids::text[]);

-- name: EraseLinks :exec
DELETE FROM form_links
WHERE form_id = ANY(@form_ids::uuid[]) AND id::text = ANY(@link_ids::text[]);

-- name: EraseDeliveries :exec
-- What apps were told about responses that are gone.
DELETE FROM webhook_deliveries
WHERE body->>'response_id' = ANY(@response_ids::text[]);
