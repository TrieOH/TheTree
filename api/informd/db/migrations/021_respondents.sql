-- +goose Up
-- Who may answer a form, and how.
ALTER TABLE forms ADD COLUMN settings JSONB NOT NULL DEFAULT '{"audience": "anyone", "once": false, "anonymous": false}';

-- respondent is who answered, when the form shows it. person is a code made
-- from them and the form, which only Informd can make: it tells if someone
-- answered already, also in an anonymous form, without saying who.
ALTER TABLE responses
    ADD COLUMN respondent JSONB,
    ADD COLUMN person TEXT,
    ADD COLUMN once BOOLEAN NOT NULL DEFAULT false;
CREATE UNIQUE INDEX uniq_responses_once ON responses (form_id, person) WHERE once;
CREATE INDEX idx_responses_person ON responses (form_id, person) WHERE person IS NOT NULL;

-- +goose Down
ALTER TABLE responses
    DROP COLUMN respondent,
    DROP COLUMN person,
    DROP COLUMN once;
ALTER TABLE forms DROP COLUMN settings;
