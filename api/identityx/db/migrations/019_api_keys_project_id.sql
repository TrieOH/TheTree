-- +goose Up
ALTER TABLE api_keys
    ADD COLUMN project_id UUID REFERENCES projects(id) ON DELETE CASCADE;

UPDATE api_keys ak
SET project_id = a.project_id
FROM actors a
WHERE ak.subject_id = a.id
  AND a.project_id IS NOT NULL;

CREATE INDEX idx_api_keys_project_id ON api_keys (project_id);

-- +goose Down
DROP INDEX IF EXISTS idx_api_keys_project_id;
ALTER TABLE api_keys DROP COLUMN IF EXISTS project_id;
