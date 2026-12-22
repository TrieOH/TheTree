-- +goose Up
-- Drafts, withdrawals and notices of the legal documents (ADR-0031).

-- A published version still never changes, with one exception: a major that
-- isn't in effect yet can be withdrawn, once.
ALTER TABLE legal_documents ADD COLUMN withdrawn_at TIMESTAMPTZ;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refuse_legal_document_change() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'UPDATE'
        AND OLD.withdrawn_at IS NULL AND NEW.withdrawn_at IS NOT NULL
        AND OLD.effective_at > NOW()
        AND to_jsonb(NEW) - 'withdrawn_at' = to_jsonb(OLD) - 'withdrawn_at'
    THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'legal_documents: a published version never changes';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- What a project is still writing: one draft per document. publish_at and
-- scheduled_by are set together, while it waits for its day.
CREATE TABLE legal_document_drafts (
    project_id   UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    kind         TEXT NOT NULL
        CONSTRAINT chk_legal_drafts_kind CHECK (kind IN ('terms', 'privacy_policy')),
    change       TEXT NOT NULL
        CONSTRAINT chk_legal_drafts_change CHECK (change IN ('major', 'revision')),
    summary      TEXT NOT NULL,
    content      TEXT NOT NULL,
    effective_at TIMESTAMPTZ,
    publish_at   TIMESTAMPTZ,
    scheduled_by UUID, -- no foreign key: whoever it was is checked again when it publishes
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, kind)
);
CREATE INDEX idx_legal_drafts_scheduled ON legal_document_drafts (publish_at) WHERE publish_at IS NOT NULL;

-- An email about a major, and each person it goes to. Both are written in
-- the transaction that causes them, so these rows are the queue: a job only
-- says that there is something to send.
CREATE TABLE legal_notices (
    document_id  UUID NOT NULL REFERENCES legal_documents (id),
    purpose      TEXT NOT NULL
        CONSTRAINT chk_legal_notices_purpose CHECK (purpose IN ('announcement', 'reminder')),
    publisher_id UUID, -- who hears about failures; NULL is the platform
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at  TIMESTAMPTZ,
    PRIMARY KEY (document_id, purpose)
);
CREATE INDEX idx_legal_notices_unfinished ON legal_notices (created_at) WHERE finished_at IS NULL;

CREATE TABLE legal_notice_recipients (
    document_id     UUID NOT NULL,
    purpose         TEXT NOT NULL,
    actor_id        UUID NOT NULL REFERENCES actors (id) ON DELETE CASCADE,
    status          TEXT NOT NULL DEFAULT 'pending'
        CONSTRAINT chk_legal_notice_recipients_status CHECK (status IN ('pending', 'sent', 'failed', 'skipped')),
    attempts        INT NOT NULL DEFAULT 0,
    -- While a worker is sending, this is when another may take over.
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at         TIMESTAMPTZ,
    PRIMARY KEY (document_id, purpose, actor_id),
    FOREIGN KEY (document_id, purpose) REFERENCES legal_notices (document_id, purpose) ON DELETE CASCADE
);
CREATE INDEX idx_legal_notice_recipients_actor ON legal_notice_recipients (actor_id);
CREATE INDEX idx_legal_notice_recipients_pending
    ON legal_notice_recipients (document_id, purpose, next_attempt_at) WHERE status = 'pending';

-- The people a notice may reach. This is the one place that says who counts
-- as active.
CREATE VIEW active_humans AS
SELECT id, project_id, email
FROM actors
WHERE type = 'human'
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- The active people who have to accept their scope's documents: everyone but
-- super admins.
CREATE VIEW legal_signatories AS
SELECT h.id, h.project_id, h.email
FROM active_humans h
WHERE h.project_id IS NOT NULL
   OR NOT EXISTS (SELECT 1 FROM platform_roles r WHERE r.actor_id = h.id AND r.role = 'super_admin');

-- The newest major each person accepted of each document. It covers the
-- earlier ones.
CREATE VIEW accepted_legal_majors AS
SELECT la.actor_id, ld.kind, ld.project_id, MAX(ld.major) AS major
FROM legal_acceptances la
JOIN legal_documents ld ON ld.id = la.document_id
WHERE la.disowned_at IS NULL
GROUP BY la.actor_id, ld.kind, ld.project_id;

-- What is still worth sending. A pending recipient missing here is skipped:
-- the account is gone or has no email, the major was withdrawn, or a
-- reminder has nothing left to remind of.
CREATE VIEW deliverable_legal_notices AS
SELECT r.document_id, r.purpose, r.actor_id, r.next_attempt_at
FROM legal_notice_recipients r
JOIN legal_documents ld ON ld.id = r.document_id AND ld.withdrawn_at IS NULL
JOIN active_humans h ON h.id = r.actor_id AND h.email IS NOT NULL
WHERE r.status = 'pending'
  AND (r.purpose = 'announcement' OR (
      ld.effective_at > NOW()
      AND EXISTS (SELECT 1 FROM legal_signatories s WHERE s.id = r.actor_id)
      AND NOT EXISTS (
          SELECT 1 FROM accepted_legal_majors m
          WHERE m.actor_id = r.actor_id
            AND m.kind = ld.kind
            AND m.project_id IS NOT DISTINCT FROM ld.project_id
            AND m.major >= ld.major)));

-- +goose Down
DROP VIEW IF EXISTS deliverable_legal_notices;
DROP VIEW IF EXISTS accepted_legal_majors;
DROP VIEW IF EXISTS legal_signatories;
DROP VIEW IF EXISTS active_humans;
DROP TABLE IF EXISTS legal_notice_recipients;
DROP TABLE IF EXISTS legal_notices;
DROP TABLE IF EXISTS legal_document_drafts;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refuse_legal_document_change() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'legal_documents: a published version never changes';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
ALTER TABLE legal_documents DROP COLUMN IF EXISTS withdrawn_at;
