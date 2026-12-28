-- +goose Up
-- What people outside say about a form.
CREATE TABLE reports (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    form_id    UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    reason     VARCHAR(32) NOT NULL,
    details    TEXT,
    email      VARCHAR(254),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_reports_form_id ON reports (form_id, created_at);

-- A blocked form can't be answered until Informd's staff lifts it. Its people
-- still reach it.
ALTER TABLE forms
    ADD COLUMN blocked_at TIMESTAMPTZ,
    ADD COLUMN blocked_reason TEXT;

-- +goose Down
ALTER TABLE forms
    DROP COLUMN blocked_at,
    DROP COLUMN blocked_reason;
DROP TABLE reports;
