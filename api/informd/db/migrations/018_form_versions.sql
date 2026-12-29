-- +goose Up
-- A form is one document: its pages, their questions and their options. The
-- draft is what its people edit, and a version is what was published, which
-- never changes. IDs of questions and options stay the same between versions,
-- so their answers can be put together.
ALTER TABLE forms
    ADD COLUMN draft JSONB NOT NULL DEFAULT '{"pages": []}',
    ADD COLUMN draft_revision INT NOT NULL DEFAULT 1,
    ADD COLUMN version INT;

CREATE TABLE form_versions (
    form_id      UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    number       INT NOT NULL,
    definition   JSONB NOT NULL,
    published_by UUID,
    published_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (form_id, number)
);

-- +goose StatementBegin
CREATE FUNCTION keep_form_versions() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'a published version never changes';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER trg_keep_form_versions BEFORE UPDATE ON form_versions
    FOR EACH ROW EXECUTE FUNCTION keep_form_versions();

-- Informd had no answers to keep when this was written, so nothing is
-- converted: every form starts again as an empty draft. It stops if there are
-- answers after all.
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM responses) THEN
        RAISE EXCEPTION 'there are responses, and this would delete them; on a local database, start again with an empty one';
    END IF;
END $$;
-- +goose StatementEnd
UPDATE forms SET status = 'draft', opened_at = NULL;

-- A response holds its answers, by question.
ALTER TABLE responses
    DROP COLUMN responder_id,
    ADD COLUMN version INT NOT NULL,
    ADD COLUMN answers JSONB NOT NULL,
    ADD CONSTRAINT fk_responses_version FOREIGN KEY (form_id, version) REFERENCES form_versions (form_id, number) ON DELETE CASCADE;

DROP TABLE answers;
DROP TABLE responders;
DROP TABLE field_select_config;
DROP TABLE fields;
DROP TABLE steps;

-- +goose Down
-- The old tables can't hold what forms are now.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'form_versions can''t be undone: restore a backup'; END $$;
-- +goose StatementEnd
