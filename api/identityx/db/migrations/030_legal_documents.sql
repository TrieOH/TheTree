-- +goose Up
-- Legal documents and their acceptances (ADR-0030). They replace
-- terms_of_service, tos_acceptances and oauth_login_states.tos_version, which
-- stay until a later release drops them: the running release still reads them.

-- Every published version of a document, forever. project_id NULL is the
-- platform's own. It has no foreign key, on purpose: acceptances outlive the
-- project, and need the text they were given for.
CREATE TABLE legal_documents (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    kind         TEXT NOT NULL
        CONSTRAINT chk_legal_documents_kind CHECK (kind IN ('terms', 'privacy_policy')),
    project_id   UUID,
    major        INT NOT NULL,
    revision     INT NOT NULL,
    CONSTRAINT chk_legal_documents_version CHECK (major >= 1 AND revision >= 0),
    change       TEXT NOT NULL
        CONSTRAINT chk_legal_documents_change CHECK (change IN ('major', 'revision')),
    summary      TEXT NOT NULL,
    content      TEXT NOT NULL, -- Markdown
    CONSTRAINT chk_legal_documents_text CHECK (length(summary) > 0 AND length(content) > 0),
    content_hash TEXT NOT NULL, -- hex SHA-256 of content
    effective_at TIMESTAMPTZ NOT NULL,
    published_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uniq_legal_documents_version
    ON legal_documents (kind, project_id, major, revision) NULLS NOT DISTINCT;

-- +goose StatementBegin
CREATE FUNCTION refuse_legal_document_change() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'legal_documents: a published version never changes';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_legal_documents_immutable
    BEFORE UPDATE OR DELETE ON legal_documents
    FOR EACH ROW EXECUTE FUNCTION refuse_legal_document_change();

-- Who accepted which version, when, from where and how. actor_id has no
-- foreign key: the record outlives the account.
CREATE TABLE legal_acceptances (
    id                 UUID PRIMARY KEY DEFAULT uuidv7(),
    actor_id           UUID NOT NULL,
    document_id        UUID NOT NULL REFERENCES legal_documents (id),
    content_hash       TEXT NOT NULL,
    source             TEXT NOT NULL
        CONSTRAINT chk_legal_acceptances_source CHECK (source IN ('sign_up', 'set_password', 'signed_in')),
    accepted_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ip                 TEXT,
    user_agent         TEXT,
    email_hash         TEXT, -- keyed hash of the email at acceptance
    -- Set once, when the account proves to belong to somebody else than
    -- whoever accepted. The record stays and no longer counts.
    disowned_at        TIMESTAMPTZ,
    -- Set once, when the account is deleted: retention counts from here.
    account_deleted_at TIMESTAMPTZ,
    last_email_hash    TEXT -- keyed hash of the account's last email
);

CREATE UNIQUE INDEX uniq_legal_acceptances_actor_document
    ON legal_acceptances (actor_id, document_id) WHERE disowned_at IS NULL;
CREATE INDEX idx_legal_acceptances_actor ON legal_acceptances (actor_id);
CREATE INDEX idx_legal_acceptances_document ON legal_acceptances (document_id, accepted_at DESC);
CREATE INDEX idx_legal_acceptances_email_hash ON legal_acceptances (email_hash);
CREATE INDEX idx_legal_acceptances_last_email_hash ON legal_acceptances (last_email_hash) WHERE last_email_hash IS NOT NULL;
CREATE INDEX idx_legal_acceptances_deleted ON legal_acceptances (account_deleted_at) WHERE account_deleted_at IS NOT NULL;

-- Append-only: what was accepted never changes. The three columns above are
-- filled once, and a deleted account's record may lose its IP and user agent,
-- then the row itself.
-- +goose StatementBegin
CREATE FUNCTION guard_legal_acceptance() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.account_deleted_at IS NULL THEN
            RAISE EXCEPTION 'legal_acceptances: the record of an existing account is never deleted';
        END IF;
        RETURN OLD;
    END IF;
    IF (NEW.id, NEW.actor_id, NEW.document_id, NEW.content_hash, NEW.source, NEW.accepted_at, NEW.email_hash)
        IS DISTINCT FROM (OLD.id, OLD.actor_id, OLD.document_id, OLD.content_hash, OLD.source, OLD.accepted_at, OLD.email_hash)
        OR (OLD.disowned_at IS NOT NULL AND NEW.disowned_at IS DISTINCT FROM OLD.disowned_at)
        OR (OLD.account_deleted_at IS NOT NULL AND NEW.account_deleted_at IS DISTINCT FROM OLD.account_deleted_at)
        OR (OLD.last_email_hash IS NOT NULL AND NEW.last_email_hash IS DISTINCT FROM OLD.last_email_hash)
        OR (NEW.ip IS DISTINCT FROM OLD.ip AND (NEW.ip IS NOT NULL OR OLD.account_deleted_at IS NULL))
        OR (NEW.user_agent IS DISTINCT FROM OLD.user_agent AND (NEW.user_agent IS NOT NULL OR OLD.account_deleted_at IS NULL))
    THEN
        RAISE EXCEPTION 'legal_acceptances is append-only';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_legal_acceptances_append_only
    BEFORE UPDATE OR DELETE ON legal_acceptances
    FOR EACH ROW EXECUTE FUNCTION guard_legal_acceptance();

-- However an account is deleted (the purge, a project's cascade, by hand),
-- the retention of its records starts.
-- +goose StatementBegin
CREATE FUNCTION start_legal_acceptance_retention() RETURNS trigger AS $$
BEGIN
    UPDATE legal_acceptances SET account_deleted_at = NOW()
    WHERE actor_id = OLD.id AND account_deleted_at IS NULL;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_actors_legal_retention
    AFTER DELETE ON actors
    FOR EACH ROW EXECUTE FUNCTION start_legal_acceptance_retention();

-- +goose Down
DROP TRIGGER IF EXISTS trg_actors_legal_retention ON actors;
DROP FUNCTION IF EXISTS start_legal_acceptance_retention();
DROP TABLE IF EXISTS legal_acceptances;
DROP FUNCTION IF EXISTS guard_legal_acceptance();
DROP TABLE IF EXISTS legal_documents;
DROP FUNCTION IF EXISTS refuse_legal_document_change();
