-- +goose Up
-- What a response said before one of the form's people changed it. It goes
-- with the response.
CREATE TABLE corrections (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    response_id  UUID NOT NULL REFERENCES responses(id) ON DELETE CASCADE,
    corrected_by UUID NOT NULL,
    before       JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_corrections_response_id ON corrections (response_id);
ALTER TABLE responses ADD COLUMN corrected_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE responses DROP COLUMN corrected_at;
DROP TABLE corrections;
