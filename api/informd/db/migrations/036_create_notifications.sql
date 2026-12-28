-- +goose Up
-- What people should know. occasion keeps the same news from being told twice.
CREATE TABLE notifications (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id      UUID NOT NULL,
    kind         VARCHAR(32) NOT NULL,
    reference_id UUID NOT NULL,
    details      JSONB NOT NULL,
    occasion     VARCHAR(32) NOT NULL DEFAULT '',
    read_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uniq_notifications_occasion ON notifications (user_id, kind, reference_id, occasion);
CREATE INDEX idx_notifications_user_id ON notifications (user_id, id DESC);

-- Who wants to hear of a form's new responses.
CREATE TABLE form_followers (
    form_id UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    PRIMARY KEY (form_id, user_id)
);
CREATE INDEX idx_form_followers_user_id ON form_followers (user_id);
CREATE INDEX idx_responses_finished_at ON responses (finished_at);

-- +goose Down
DROP INDEX idx_responses_finished_at;
DROP TABLE form_followers;
DROP TABLE notifications;
