-- +goose Up
-- purchases.river_job_id held the id of the purchase's River expiry job.
-- River is gone (015_drop_river.sql) and nothing reads or writes the column.
ALTER TABLE purchases DROP COLUMN IF EXISTS river_job_id;

-- +goose Down
ALTER TABLE purchases ADD COLUMN IF NOT EXISTS river_job_id BIGINT;
