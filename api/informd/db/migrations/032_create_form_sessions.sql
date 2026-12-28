-- +goose Up
-- What an app starts so one of its people can answer a form inside of it. It's
-- deleted a day after it expires.
CREATE TABLE form_sessions (
    id          UUID PRIMARY KEY,
    form_id     UUID NOT NULL,
    version     INT NOT NULL,
    CONSTRAINT fk_form_sessions_version FOREIGN KEY (form_id, version) REFERENCES form_versions (form_id, number) ON DELETE CASCADE,
    key_id      UUID NOT NULL,
    app_user    JSONB,
    answers     JSONB NOT NULL,
    locked      UUID[] NOT NULL,
    hidden      JSONB NOT NULL,
    tags        JSONB NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at     TIMESTAMPTZ,
    response_id UUID REFERENCES responses(id) ON DELETE SET NULL
);
CREATE INDEX idx_form_sessions_form_id ON form_sessions (form_id);
CREATE INDEX idx_form_sessions_expires_at ON form_sessions (expires_at);
CREATE INDEX idx_form_sessions_response_id ON form_sessions (response_id) WHERE response_id IS NOT NULL;

-- topic is what the app's tags say an answer is about, as a code: "once" is
-- once for each. It's empty without them.
ALTER TABLE responses ADD COLUMN topic TEXT NOT NULL DEFAULT '';
DROP INDEX uniq_responses_once;
CREATE UNIQUE INDEX uniq_responses_once ON responses (form_id, person, topic) WHERE once;
ALTER TABLE unfinished
    ADD COLUMN topic TEXT NOT NULL DEFAULT '',
    DROP CONSTRAINT uniq_unfinished_person,
    ADD CONSTRAINT uniq_unfinished_person UNIQUE (form_id, person, topic);

-- +goose Down
DELETE FROM unfinished;
ALTER TABLE unfinished
    DROP CONSTRAINT uniq_unfinished_person,
    DROP COLUMN topic,
    ADD CONSTRAINT uniq_unfinished_person UNIQUE (form_id, person);
DROP INDEX uniq_responses_once;
UPDATE responses SET once = false WHERE topic <> '';
CREATE UNIQUE INDEX uniq_responses_once ON responses (form_id, person) WHERE once;
ALTER TABLE responses DROP COLUMN topic;
DROP TABLE form_sessions;
