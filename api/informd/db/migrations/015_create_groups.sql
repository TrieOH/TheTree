-- +goose Up
-- A part of a namespace with its own forms, like one event of a university.
CREATE TABLE groups (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    namespace_id UUID NOT NULL REFERENCES namespaces(id) ON DELETE CASCADE,
    external_id  VARCHAR(200),
    name         VARCHAR(255) NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uniq_groups_external_id_per_namespace UNIQUE (namespace_id, external_id),
    CONSTRAINT uniq_groups_namespace UNIQUE (namespace_id, id)
);

-- A form's group is always one of its namespace.
ALTER TABLE forms
    ADD COLUMN group_id UUID,
    ADD CONSTRAINT fk_forms_group FOREIGN KEY (namespace_id, group_id) REFERENCES groups (namespace_id, id) ON UPDATE CASCADE;
CREATE INDEX idx_forms_group_id ON forms (group_id) WHERE group_id IS NOT NULL;

ALTER TABLE audit_log ADD COLUMN group_id UUID;
CREATE INDEX idx_audit_log_group ON audit_log (group_id, id DESC) WHERE group_id IS NOT NULL;

-- +goose Down
ALTER TABLE audit_log DROP COLUMN group_id;
ALTER TABLE forms DROP COLUMN group_id;
DROP TABLE groups;
