-- +goose Up
-- Programs are no longer sold (TRI-185): people join them through the free
-- sign-up, which checks the ticket, staff-only and access-level rules.
-- Production never sold one, so there are no program purchase lines to
-- migrate; the type check below would fail if there were.
DROP INDEX IF EXISTS uniq_purchase_items_program_line;
ALTER TABLE purchase_items DROP COLUMN participation_id;
ALTER TABLE purchase_items DROP CONSTRAINT chk_purchase_items_type_valid;
ALTER TABLE purchase_items ADD CONSTRAINT chk_purchase_items_type_valid CHECK (
    item_type IN ('ticket', 'product')
);
ALTER TABLE programs DROP COLUMN price;

-- +goose Down
ALTER TABLE programs ADD COLUMN price BIGINT NOT NULL DEFAULT 0; -- cents
ALTER TABLE purchase_items DROP CONSTRAINT chk_purchase_items_type_valid;
ALTER TABLE purchase_items ADD CONSTRAINT chk_purchase_items_type_valid CHECK (
    item_type IN ('ticket', 'product', 'program_occurrence')
);
ALTER TABLE purchase_items ADD COLUMN participation_id UUID REFERENCES program_participations(id);
CREATE UNIQUE INDEX uniq_purchase_items_program_line
    ON purchase_items (purchase_id, item_id)
    WHERE item_type = 'program_occurrence';
