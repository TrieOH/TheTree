-- +goose Up
-- Where someone goes back to from Informd's page.
ALTER TABLE form_sessions ADD COLUMN return_url TEXT;

-- +goose Down
ALTER TABLE form_sessions DROP COLUMN return_url;
