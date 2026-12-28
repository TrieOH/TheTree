-- +goose Up
-- Labels on responses, like the activity a feedback is about.
CREATE TABLE response_tags (
    response_id UUID NOT NULL REFERENCES responses(id) ON DELETE CASCADE,
    tag_id      UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (response_id, tag_id)
);
CREATE INDEX idx_response_tags_tag_id ON response_tags (tag_id);

-- +goose Down
DROP TABLE response_tags;
