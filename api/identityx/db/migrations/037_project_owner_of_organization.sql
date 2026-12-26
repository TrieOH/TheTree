-- +goose Up
-- A project of an organization is owned by the organization's owner. Every
-- handover keeps it so, and the code reads the owner from the project alone, so
-- one that some older version left behind is put right.
UPDATE projects p
SET owner_id = o.owner_id
FROM organizations o
WHERE o.id = p.organization_id
  AND p.deleted_at IS NULL
  AND p.owner_id IS DISTINCT FROM o.owner_id;

-- +goose Down
SELECT 1;
