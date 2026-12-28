-- +goose Up
-- What came with the link someone answered from.
ALTER TABLE responses ADD COLUMN hidden JSONB NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE responses DROP COLUMN hidden;
