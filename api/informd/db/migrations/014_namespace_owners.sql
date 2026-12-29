-- +goose Up
-- A namespace belongs to a person or to an organization. Its name is only a
-- label: an app tells its namespaces apart by its own ID for them.
ALTER TABLE namespaces
    DROP CONSTRAINT uniq_namespace_name_per_user,
    ALTER COLUMN owner_id DROP NOT NULL,
    ADD COLUMN organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    ADD COLUMN external_id VARCHAR(200),
    ADD CONSTRAINT chk_namespaces_one_owner CHECK ((owner_id IS NULL) <> (organization_id IS NULL));
CREATE UNIQUE INDEX uniq_namespaces_external_id_per_person ON namespaces (owner_id, external_id) WHERE owner_id IS NOT NULL;
CREATE UNIQUE INDEX uniq_namespaces_external_id_per_organization ON namespaces (organization_id, external_id) WHERE organization_id IS NOT NULL;

-- A form in a namespace belongs to the namespace, and any other to a person.
ALTER TABLE forms ALTER COLUMN owner_id DROP NOT NULL;
UPDATE forms SET owner_id = NULL WHERE namespace_id IS NOT NULL;
ALTER TABLE forms
    DROP CONSTRAINT uniq_form_name_per_namespace,
    ADD CONSTRAINT chk_forms_one_owner CHECK ((owner_id IS NULL) <> (namespace_id IS NULL));
CREATE INDEX idx_forms_namespace_id ON forms (namespace_id) WHERE namespace_id IS NOT NULL;

-- +goose Down
DROP INDEX idx_forms_namespace_id;
ALTER TABLE forms DROP CONSTRAINT chk_forms_one_owner;
UPDATE forms f SET owner_id = COALESCE(n.owner_id, o.owner_id)
FROM namespaces n LEFT JOIN organizations o ON o.id = n.organization_id
WHERE n.id = f.namespace_id;
ALTER TABLE forms
    ALTER COLUMN owner_id SET NOT NULL,
    ADD CONSTRAINT uniq_form_name_per_namespace UNIQUE (namespace_id, name);
UPDATE namespaces n SET owner_id = o.owner_id FROM organizations o WHERE o.id = n.organization_id;
ALTER TABLE namespaces
    DROP COLUMN organization_id,
    DROP COLUMN external_id,
    ALTER COLUMN owner_id SET NOT NULL,
    ADD CONSTRAINT uniq_namespace_name_per_user UNIQUE (owner_id, name);
