-- +goose Up
-- Invites and these two form settings were never used: no route wrote or read
-- them.
ALTER TABLE responses DROP COLUMN invite_id;
DROP TABLE form_invites;
ALTER TABLE forms
    DROP COLUMN is_public,
    DROP COLUMN is_multi_response;

-- +goose Down
ALTER TABLE forms
    ADD COLUMN is_public BOOLEAN DEFAULT FALSE,
    ADD COLUMN is_multi_response BOOLEAN DEFAULT FALSE;

CREATE TABLE form_invites (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    form_id UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE,
    responder_id UUID REFERENCES responders(id) ON DELETE SET NULL,
    email TEXT,
    CONSTRAINT chk_invite_not_both_named
        CHECK (NOT (responder_id IS NOT NULL AND email IS NOT NULL)),
    expires_at TIMESTAMPTZ,
    accepted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_form_invites_form_id ON form_invites (form_id);
CREATE INDEX idx_form_invites_responder_id ON form_invites (responder_id) WHERE responder_id IS NOT NULL;

ALTER TABLE responses ADD COLUMN invite_id UUID REFERENCES form_invites(id) ON DELETE SET NULL;
CREATE INDEX idx_responses_invite_id ON responses (invite_id) WHERE invite_id IS NOT NULL;
