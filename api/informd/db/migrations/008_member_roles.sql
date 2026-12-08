-- +goose Up
-- 001 and 002 were edited after production had run them, so it still has the
-- old roles, and the old constraint name on form_members. Databases created
-- since then already match, and get the same constraints back. form_members
-- goes first: problemgen tracks constraints by name, not by table.
ALTER TABLE form_members
    DROP CONSTRAINT IF EXISTS chk_valid_namespace_member_role,
    DROP CONSTRAINT IF EXISTS chk_valid_form_member_role,
    ADD CONSTRAINT chk_valid_form_member_role CHECK (
        role in ('member', 'admin', 'owner')
    );

ALTER TABLE namespace_members
    DROP CONSTRAINT IF EXISTS chk_valid_namespace_member_role,
    ADD CONSTRAINT chk_valid_namespace_member_role CHECK (
        role in ('member', 'admin', 'owner')
    );

-- +goose Down
-- The Up state is what 001 and 002 declare, so there is nothing to undo.
SELECT 1;
