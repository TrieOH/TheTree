-- +goose Up
-- The files people answer with. The file itself is in storage, under key. A row
-- outlives its form and its response, so a job can still find what to delete.
CREATE TABLE files (
    id           UUID PRIMARY KEY,
    form_id      UUID REFERENCES forms(id) ON DELETE SET NULL,
    question_id  UUID NOT NULL,
    response_id  UUID REFERENCES responses(id) ON DELETE SET NULL,
    key          TEXT NOT NULL,
    name         VARCHAR(255) NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    size         BIGINT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_files_form_id ON files (form_id) WHERE form_id IS NOT NULL;
CREATE INDEX idx_files_response_id ON files (response_id) WHERE response_id IS NOT NULL;
CREATE INDEX idx_files_unused ON files (created_at) WHERE response_id IS NULL;

-- +goose Down
DROP TABLE files;
