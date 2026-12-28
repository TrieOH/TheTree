-- +goose Up
-- A private link to answer a form. With an email it's that person's, and
-- without one anybody who has it can use it. The token isn't here: it's made
-- from the ID and a secret, so it can be shown again.
CREATE TABLE form_links (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    form_id    UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    email      VARCHAR(254),
    expires_at TIMESTAMPTZ,
    created_by UUID NOT NULL,
    emailed    BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uniq_form_links_email ON form_links (form_id, email) WHERE email IS NOT NULL;
CREATE INDEX idx_form_links_created_by ON form_links (created_by, created_at) WHERE emailed;

-- +goose Down
DROP TABLE form_links;
