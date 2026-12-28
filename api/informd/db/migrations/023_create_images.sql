-- +goose Up
-- The pictures a form shows. A copy of a form shows the same ones, so they
-- belong to nobody: a job deletes the ones no draft or version has.
CREATE TABLE images (
    id           UUID PRIMARY KEY,
    key          TEXT NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    size         BIGINT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE images;
