-- +goose Up
-- A collector's login was never used by any payment, so its tokens go instead
-- of being encrypted. The collectors themselves stay.
UPDATE collectors SET credentials = '{}';

-- +goose Down
-- The tokens can't come back: the collector connects again.
SELECT 1;
