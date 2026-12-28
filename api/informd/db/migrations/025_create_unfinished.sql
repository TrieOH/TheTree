-- +goose Up
-- Answers someone saved to finish later. They aren't a response: nobody who
-- manages the form sees them.
CREATE TABLE unfinished (
    id         UUID PRIMARY KEY,
    form_id    UUID NOT NULL,
    version    INT NOT NULL,
    CONSTRAINT fk_unfinished_version FOREIGN KEY (form_id, version) REFERENCES form_versions (form_id, number) ON DELETE CASCADE,
    person     TEXT,
    answers    JSONB NOT NULL,
    page_id    UUID,
    saved_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uniq_unfinished_person UNIQUE (form_id, person)
);
CREATE INDEX idx_unfinished_saved_at ON unfinished (saved_at);

-- +goose Down
DROP TABLE unfinished;
