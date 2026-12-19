-- +goose Up
-- Indexes for unindexed foreign-key columns across Informd.

CREATE INDEX idx_namespace_members_namespace_id ON namespace_members (namespace_id);
CREATE INDEX idx_form_members_form_id ON form_members (form_id);
CREATE INDEX idx_steps_form_id ON steps (form_id);
CREATE INDEX idx_form_invites_form_id ON form_invites (form_id);
CREATE INDEX idx_form_invites_responder_id ON form_invites (responder_id) WHERE responder_id IS NOT NULL;
CREATE INDEX idx_responses_form_id ON responses (form_id);
CREATE INDEX idx_responses_responder_id ON responses (responder_id) WHERE responder_id IS NOT NULL;
CREATE INDEX idx_responses_invite_id ON responses (invite_id) WHERE invite_id IS NOT NULL;
CREATE INDEX idx_answers_field_id ON answers (field_id) WHERE field_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_answers_field_id;
DROP INDEX IF EXISTS idx_responses_invite_id;
DROP INDEX IF EXISTS idx_responses_responder_id;
DROP INDEX IF EXISTS idx_responses_form_id;
DROP INDEX IF EXISTS idx_form_invites_responder_id;
DROP INDEX IF EXISTS idx_form_invites_form_id;
DROP INDEX IF EXISTS idx_steps_form_id;
DROP INDEX IF EXISTS idx_form_members_form_id;
DROP INDEX IF EXISTS idx_namespace_members_namespace_id;
