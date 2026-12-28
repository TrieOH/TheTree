-- +goose Up
ALTER TABLE responses ADD COLUMN edited_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE responses DROP COLUMN edited_at;
