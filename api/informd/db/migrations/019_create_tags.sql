-- +goose Up
-- A label on forms. It belongs to where the forms are, a group, a namespace or
-- a person, so two events with a tag of the same name don't share it.
CREATE TABLE tags (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    owner_id     UUID,
    namespace_id UUID REFERENCES namespaces(id) ON DELETE CASCADE,
    group_id     UUID REFERENCES groups(id) ON DELETE CASCADE,
    CONSTRAINT chk_tags_one_place CHECK (num_nonnulls(owner_id, namespace_id, group_id) = 1),
    external_id  VARCHAR(200),
    name         VARCHAR(100) NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- With an ID of the app's, that is what tells tags apart. Without one, the name.
CREATE UNIQUE INDEX uniq_tags_external_id ON tags (owner_id, namespace_id, group_id, external_id) NULLS NOT DISTINCT WHERE external_id IS NOT NULL;
CREATE UNIQUE INDEX uniq_tags_name ON tags (owner_id, namespace_id, group_id, name) NULLS NOT DISTINCT WHERE external_id IS NULL;

CREATE TABLE form_tags (
    form_id UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    tag_id  UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (form_id, tag_id)
);
CREATE INDEX idx_form_tags_tag_id ON form_tags (tag_id);

-- +goose Down
DROP TABLE form_tags;
DROP TABLE tags;
